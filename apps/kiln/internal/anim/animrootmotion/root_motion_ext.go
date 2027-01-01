package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Modes for ProcessGLBRootMotion.
const (
	RootMotionExtInPlace = "inplace"
	RootMotionExtExtract = "extract"
	RootMotionExtCurve   = "curve"
	RootMotionExtBake    = "bake"
)

// RootMotionExtOptions configures ProcessGLBRootMotion.
type RootMotionExtOptions struct {
	// Clip names the animation clip in the GLB, or gives its 0-based index; empty selects the clip at ClipIndex, the first by default.
	Clip string
	// ClipIndex is the 0-based index of the clip to process when Clip is empty.
	ClipIndex int
	// Mode is "inplace" (default), "extract", "curve", or "bake".
	Mode string
	// RootBone optionally names the source hips/root bone; empty auto-detects via DetectRigBoneMap with fallbacks.
	RootBone string
	// TargetRootBone names the ground-level root bone for "extract" mode (default "Root").
	TargetRootBone string
	// LockXZ strips or extracts horizontal XZ travel.
	LockXZ bool
	// LockX and LockZ strip or extract travel along one horizontal axis, as LockXZ does along both.
	LockX, LockZ bool
	// LockY strips or extracts vertical Y travel (false preserves natural walk bounce).
	LockY bool
	// LockYaw strips or extracts Y-axis yaw heading rotation.
	LockYaw bool
	// BakeVelocity is the world-space travel in m/s that "bake" mode adds to an in-place clip, turned along by BakeYawRateDegPerSec.
	BakeVelocity [3]float64
	// BakeYawRateDegPerSec is the constant heading turn in degrees per second that "bake" mode adds around the hips' starting ground point.
	BakeYawRateDegPerSec float64
	// FPS optionally resamples the clip uniformly in Hz; 0 preserves original keyframe timestamps.
	FPS float64
	// MatchCurves names the distance-matching curves to add to the samples, any of MatchCurveNames.
	MatchCurves []string
}

// Distance-matching curves ProcessGLBRootMotion can add to its samples: the hips' ground travel still to come before they come to rest, the travel since the clip started, and the turn still to come.
const (
	MatchDistanceToStop    = "distance-to-stop"
	MatchDistanceFromStart = "distance-from-start"
	MatchRemainingTurn     = "remaining-turn"
)

// MatchCurveNames lists the distance-matching curves in the order help text gives them.
var MatchCurveNames = []string{MatchDistanceToStop, MatchDistanceFromStart, MatchRemainingTurn}

// DefaultRootMotionExtOptions returns the default root-motion processing options (in-place XZ lock, Y bounce preserved).
func DefaultRootMotionExtOptions() RootMotionExtOptions {
	return RootMotionExtOptions{
		Mode:           RootMotionExtInPlace,
		TargetRootBone: "Root",
		LockXZ:         true,
		LockY:          false,
		LockYaw:        false,
		FPS:            0,
	}
}

// RootMotionSample holds per-frame world-space root kinematics for one sampled frame.
type RootMotionSample struct {
	Time             float64    `json:"time"`
	Pos              [3]float64 `json:"pos"`
	DeltaPos         [3]float64 `json:"deltaPos"`
	Vel              [3]float64 `json:"vel"`
	SpeedXZ          float64    `json:"speedXZ"`
	YawDeg           float64    `json:"yawDeg"`
	YawRateDegPerSec float64    `json:"yawRateDegPerSec"`
	// DistanceToStop, DistanceFromStart and RemainingTurnDeg are the distance-matching curves MatchCurves asks for, nil otherwise.
	DistanceToStop    *float64 `json:"distanceToStop,omitempty"`
	DistanceFromStart *float64 `json:"distanceFromStart,omitempty"`
	RemainingTurnDeg  *float64 `json:"remainingTurnDeg,omitempty"`
}

// RootMotionCurveManifest is the JSON-serializable velocity and yaw-rate curve manifest and summary report.
type RootMotionCurveManifest struct {
	Clip            string             `json:"clip"`
	Mode            string             `json:"mode"`
	RootBone        string             `json:"rootBone"`
	TargetRootBone  string             `json:"targetRootBone,omitempty"`
	RootCreated     bool               `json:"rootCreated,omitempty"`
	LockXZ          bool               `json:"lockXZ"`
	LockX           bool               `json:"lockX,omitempty"`
	LockZ           bool               `json:"lockZ,omitempty"`
	LockY           bool               `json:"lockY"`
	LockYaw         bool               `json:"lockYaw"`
	Duration        float64            `json:"duration"`
	Frames          int                `json:"frames"`
	TotalDistanceXZ float64            `json:"totalDistanceXZ"`
	NetDisplacement [3]float64         `json:"netDisplacement"`
	AvgSpeedXZ      float64            `json:"avgSpeedXZ"`
	PeakSpeedXZ     float64            `json:"peakSpeedXZ"`
	TotalYawDeg     float64            `json:"totalYawDeg"`
	IsCyclicLoop    bool               `json:"isCyclicLoop"`
	Samples         []RootMotionSample `json:"samples"`

	// The Bake fields describe the travel "bake" mode added; the fields above describe the input clip.
	BakeVelocity         *[3]float64 `json:"bakeVelocity,omitempty"`
	BakeYawRateDegPerSec float64     `json:"bakeYawRateDegPerSec,omitempty"`
	BakedBone            string      `json:"bakedBone,omitempty"`
	BakedDisplacement    *[3]float64 `json:"bakedDisplacement,omitempty"`
}

// ProcessGLBRootMotion analyzes root motion in a binary glTF (.glb) clip, computes per-frame
// XZ velocity and yaw-rate curves, and optionally converts the clip in-place ("inplace") or
// transfers ground-projected travel onto a dedicated Root bone ("extract").
// In "curve" mode it is read-only and returns nil GLB bytes alongside the curve manifest.
// "bake" mode is the inverse of "inplace": it adds a constant velocity and yaw rate back onto the target root bone when it is an ancestor of the hips, otherwise onto the hips.
func ProcessGLBRootMotion(glb []byte, opts RootMotionExtOptions) ([]byte, RootMotionCurveManifest, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	switch mode {
	case "", RootMotionExtInPlace, RootMotionInPlace:
		mode = RootMotionExtInPlace
	case RootMotionExtExtract:
		mode = RootMotionExtExtract
	case RootMotionExtCurve:
		mode = RootMotionExtCurve
	case RootMotionExtBake:
		mode = RootMotionExtBake
	default:
		return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: unknown mode %q (want inplace, extract, curve, or bake)", opts.Mode)
	}
	if mode == RootMotionExtBake {
		for _, v := range append(opts.BakeVelocity[:], opts.BakeYawRateDegPerSec) {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, RootMotionCurveManifest{}, errors.New("rootmotion: bake velocity and yaw rate must be finite")
			}
		}
	}
	for _, c := range opts.MatchCurves {
		if !slices.Contains(MatchCurveNames, c) {
			return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: unknown curve %q (want %s)", c, strings.Join(MatchCurveNames, ", "))
		}
	}
	if opts.FPS < 0 || math.IsNaN(opts.FPS) || math.IsInf(opts.FPS, 0) || opts.FPS > float64(animcore.MaxFPS) {
		return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: fps must be in [0, %d], got %v", animcore.MaxFPS, opts.FPS)
	}
	targetRootName := strings.TrimSpace(opts.TargetRootBone)
	if targetRootName == "" {
		targetRootName = "Root"
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, RootMotionCurveManifest{}, errors.New("rootmotion: input GLB contains no animations")
	}

	ai := opts.ClipIndex
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: clip index %d out of range (the model has %d clips)", ai, len(doc.Animations))
	}
	if strings.TrimSpace(opts.Clip) != "" {
		ai = animcore.FindClipIndex(doc, opts.Clip)
		if ai < 0 {
			return nil, RootMotionCurveManifest{}, diag.Usagef("rootmotion: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
	}

	hipsNode, hipsName, err := resolveRootMotionBone(doc, ai, opts.RootBone)
	if err != nil {
		return nil, RootMotionCurveManifest{}, err
	}

	workGLB := glb
	rootNode := -1
	rootCreated := false
	resolvedTargetRoot := ""
	if mode == RootMotionExtExtract {
		workGLB, rootNode, rootCreated, err = EnsureGLBRootBone(glb, targetRootName, hipsNode)
		if err != nil {
			return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: %w", err)
		}
		doc, err = modelfile.Load(workGLB, nil)
		if err != nil {
			return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: reload glb after root insert: %w", err)
		}
		resolvedTargetRoot = doc.Nodes[rootNode].Name
		if resolvedTargetRoot == "" {
			resolvedTargetRoot = targetRootName
		}
	}
	carrier := hipsNode
	// A ground root above the hips (what extract mode made) carries the travel, so bake moves it and curve leaves it out of the loop check, as extract does.
	if mode == RootMotionExtBake || mode == RootMotionExtCurve {
		for p := doc.Nodes[hipsNode].Parent; p >= 0 && p < len(doc.Nodes); p = doc.Nodes[p].Parent {
			if strings.EqualFold(doc.Nodes[p].Name, targetRootName) {
				carrier, rootNode = p, p
				break
			}
		}
	}

	tree := newGLTFNodeTree(doc)
	animClip := doc.Animations[ai]
	times := collectRootMotionTimes(animClip, hipsNode, rootNode, opts.FPS)
	n := len(times)
	if n == 0 {
		return nil, RootMotionCurveManifest{}, fmt.Errorf("rootmotion: clip %q has no keyframes", animClip.Name)
	}

	local := make([][]math3d.Transform, n)
	globals := make([][]math3d.Transform, n)
	for k, t := range times {
		frame := slices.Clone(tree.restLocal)
		for _, ch := range animClip.Channels {
			if ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) || len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}
			v := animcore.SampleOrigChannelFlat(ch, t)
			switch ch.Path {
			case gltf.PathTranslation:
				if len(v) >= 3 {
					frame[ch.TargetNode].Pos = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
				}
			case gltf.PathRotation:
				if len(v) >= 4 {
					frame[ch.TargetNode].Rot = math3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}.Norm()
				}
			case gltf.PathScale:
				if len(v) >= 3 {
					frame[ch.TargetNode].Scale = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
				}
			}
		}
		local[k] = frame
		globals[k] = tree.Globals(frame)
	}

	// Extract world-space positions and unwrapped yaw angles for hipsNode.
	pos := make([][3]float64, n)
	yawsRad := make([]float64, n)
	yawsDeg := make([]float64, n)
	for k := range n {
		p := globals[k][hipsNode].Pos
		pos[k] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		rawYaw := ExtractYaw(globals[k][hipsNode].Rot)
		if k == 0 {
			yawsRad[0] = rawYaw
		} else {
			prevRaw := ExtractYaw(globals[k-1][hipsNode].Rot)
			yawsRad[k] = yawsRad[k-1] + wrapPi(rawYaw-prevRaw)
		}
		yawsDeg[k] = yawsRad[k] * 180.0 / math.Pi
	}

	// Compute per-frame deltaPos, analytical finite-difference velocity, speedXZ, and yaw rate.
	samples := make([]RootMotionSample, n)
	var totalDistXZ, peakSpeedXZ float64
	for k := range n {
		var dp [3]float64
		if k > 0 {
			dp = [3]float64{
				pos[k][0] - pos[k-1][0],
				pos[k][1] - pos[k-1][1],
				pos[k][2] - pos[k-1][2],
			}
			totalDistXZ += math.Hypot(dp[0], dp[2])
		}

		var vel [3]float64
		var yawRate float64
		if n >= 2 {
			i0, i1 := k-1, k+1
			if k == 0 {
				i0, i1 = 0, 1
			} else if k == n-1 {
				i0, i1 = n-2, n-1
			}
			dt := float64(times[i1]) - float64(times[i0])
			if dt > 1e-9 {
				vel[0] = (pos[i1][0] - pos[i0][0]) / dt
				vel[1] = (pos[i1][1] - pos[i0][1]) / dt
				vel[2] = (pos[i1][2] - pos[i0][2]) / dt
				yawRate = (yawsDeg[i1] - yawsDeg[i0]) / dt
			}
		}

		speedXZ := math.Hypot(vel[0], vel[2])
		if speedXZ > peakSpeedXZ {
			peakSpeedXZ = speedXZ
		}

		samples[k] = RootMotionSample{
			Time:             animcore.R6(float64(times[k])),
			Pos:              [3]float64{animcore.R6(pos[k][0]), animcore.R6(pos[k][1]), animcore.R6(pos[k][2])},
			DeltaPos:         [3]float64{animcore.R6(dp[0]), animcore.R6(dp[1]), animcore.R6(dp[2])},
			Vel:              [3]float64{animcore.R6(vel[0]), animcore.R6(vel[1]), animcore.R6(vel[2])},
			SpeedXZ:          animcore.R6(speedXZ),
			YawDeg:           animcore.R6(yawsDeg[k]),
			YawRateDegPerSec: animcore.R6(yawRate),
		}
	}

	addMatchCurves(samples, pos, yawsDeg, opts.MatchCurves)

	dur := 0.0
	if n > 1 {
		dur = float64(times[n-1]) - float64(times[0])
	} else {
		dur = float64(animClip.Duration)
	}
	netDisp := [3]float64{
		pos[n-1][0] - pos[0][0],
		pos[n-1][1] - pos[0][1],
		pos[n-1][2] - pos[0][2],
	}
	avgSpeedXZ := 0.0
	if dur > 1e-9 {
		avgSpeedXZ = totalDistXZ / dur
	}
	totalYawDeg := yawsDeg[n-1] - yawsDeg[0]
	isCyclic := detectCyclicLoop(local, globals, animClip, hipsNode, rootNode, yawsRad, netDisp, totalYawDeg, dur)

	manifest := RootMotionCurveManifest{
		Clip:            animClip.Name,
		Mode:            mode,
		RootBone:        hipsName,
		TargetRootBone:  resolvedTargetRoot,
		RootCreated:     rootCreated,
		LockXZ:          opts.LockXZ,
		LockX:           opts.LockX && !opts.LockXZ,
		LockZ:           opts.LockZ && !opts.LockXZ,
		LockY:           opts.LockY,
		LockYaw:         opts.LockYaw,
		Duration:        animcore.R6(dur),
		Frames:          n,
		TotalDistanceXZ: animcore.R6(totalDistXZ),
		NetDisplacement: [3]float64{animcore.R6(netDisp[0]), animcore.R6(netDisp[1]), animcore.R6(netDisp[2])},
		AvgSpeedXZ:      animcore.R6(avgSpeedXZ),
		PeakSpeedXZ:     animcore.R6(peakSpeedXZ),
		TotalYawDeg:     animcore.R6(totalYawDeg),
		IsCyclicLoop:    isCyclic,
		Samples:         samples,
	}

	if mode == RootMotionExtCurve {
		return nil, manifest, nil
	}

	// Apply in-place stripping or root-bone extraction to local transforms.
	p0 := globals[0][hipsNode].Pos
	p0xz := math3d.Vec3{X: p0.X, Y: 0, Z: p0.Z}

	if mode == RootMotionExtBake {
		omega := opts.BakeYawRateDegPerSec * math.Pi / 180
		var end math3d.Vec3
		for k := range n {
			d, th := bakeTravel(opts.BakeVelocity, omega, float64(times[k])-float64(times[0]))
			q := animcore.RotY(th)
			m := math3d.Transform{Pos: p0xz.Add(d).Sub(q.RotateVec3(p0xz)), Rot: q, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
			parentG := tree.ParentG(globals[k], carrier)
			local[k][carrier] = parentG.Inverse().Mul(m.Mul(globals[k][carrier]))
			local[k][carrier].Rot = local[k][carrier].Rot.Norm()
			end = d
		}
		vel := opts.BakeVelocity
		manifest.BakeVelocity = &vel
		manifest.BakeYawRateDegPerSec = opts.BakeYawRateDegPerSec
		manifest.BakedBone = doc.Nodes[carrier].Name
		manifest.BakedDisplacement = &[3]float64{animcore.R6(float64(end.X)), animcore.R6(float64(end.Y)), animcore.R6(float64(end.Z))}
	}

	lockX, lockZ := opts.LockXZ || opts.LockX, opts.LockXZ || opts.LockZ
	for k := range n {
		if mode == RootMotionExtBake {
			break
		}
		pk := globals[k][hipsNode].Pos
		qYaw := math3d.QuatIdentity()
		if opts.LockYaw {
			qYaw = animcore.RotY(yawsRad[k] - yawsRad[0])
		}

		if mode == RootMotionExtInPlace {
			newHipsG := globals[k][hipsNode]
			if lockX {
				newHipsG.Pos.X = p0.X
			}
			if lockZ {
				newHipsG.Pos.Z = p0.Z
			}
			if opts.LockY {
				newHipsG.Pos.Y = p0.Y
			}
			if opts.LockYaw {
				newHipsG.Rot = qYaw.Inverse().Mul(newHipsG.Rot).Norm()
			}
			parentG := tree.ParentG(globals[k], hipsNode)
			local[k][hipsNode].Pos = parentG.Inverse().TransformPoint(newHipsG.Pos)
			local[k][hipsNode].Rot = parentG.Rot.Inverse().Mul(newHipsG.Rot).Norm()
		} else {
			// Extract ground-projected motion onto rootNode while preserving exact world pose of hips and all descendants.
			var tx, ty, tz float32
			if lockX || lockZ {
				rotP0 := qYaw.RotateVec3(p0xz)
				if lockX {
					tx = pk.X - rotP0.X
				}
				if lockZ {
					tz = pk.Z - rotP0.Z
				}
			}
			if opts.LockY {
				ty = pk.Y - p0.Y
			}
			mk := math3d.Transform{
				Pos:   math3d.Vec3{X: tx, Y: ty, Z: tz},
				Rot:   qYaw,
				Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
			}
			newRootG := mk.Mul(globals[0][rootNode])
			rootParentG := tree.ParentG(globals[k], rootNode)
			local[k][rootNode] = rootParentG.Inverse().Mul(newRootG)
			local[k][rootNode].Rot = local[k][rootNode].Rot.Norm()

			gAfter := tree.Globals(local[k])
			hipsParentG := tree.ParentG(gAfter, hipsNode)
			local[k][hipsNode] = hipsParentG.Inverse().Mul(globals[k][hipsNode])
			local[k][hipsNode].Rot = local[k][hipsNode].Rot.Norm()
		}
	}

	// Build replacement channels, preserving all non-modified channels verbatim (or resampled at opts.FPS).
	outChannels := make([]animcore.CompressedChannel, 0, len(animClip.Channels)+4)
	isReplacedChannel := func(node int, path gltf.TargetPath) bool {
		if path != gltf.PathTranslation && path != gltf.PathRotation {
			return false
		}
		if mode == RootMotionExtBake {
			return node == carrier
		}
		if node == hipsNode {
			return true
		}
		return mode == RootMotionExtExtract && node == rootNode
	}

	var hipsHadRot, rootHadRot, carrierHadPos bool
	for _, ch := range animClip.Channels {
		if ch.TargetNode == carrier && ch.Path == gltf.PathTranslation {
			carrierHadPos = true
		}
		if ch.TargetNode == hipsNode && ch.Path == gltf.PathRotation {
			hipsHadRot = true
		}
		if rootNode >= 0 && ch.TargetNode == rootNode && ch.Path == gltf.PathRotation {
			rootHadRot = true
		}
		if isReplacedChannel(ch.TargetNode, ch.Path) {
			continue
		}
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		cTimes, cVals, interp := animcore.PrepareChannelSamples(ch, opts.FPS)
		outChannels = append(outChannels, animcore.CompressedChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         cTimes,
			Values:        cVals,
			Stride:        ch.Stride,
		})
	}

	appendNodePosChannel := func(node int) {
		vals := make([]float32, 0, n*3)
		for k := range n {
			p := local[k][node].Pos
			vals = append(vals, p.X, p.Y, p.Z)
		}
		outChannels = append(outChannels, animcore.CompressedChannel{
			Node:          node,
			Path:          "translation",
			Interpolation: "LINEAR",
			Times:         slices.Clone(times),
			Values:        vals,
			Stride:        3,
		})
	}
	appendNodeRotChannel := func(node int) {
		vals := make([]float32, 0, n*4)
		for k := range n {
			q := local[k][node].Rot.Norm()
			vals = append(vals, q.X, q.Y, q.Z, q.W)
		}
		animcore.NormalizeAndUnwrapQuats(vals)
		outChannels = append(outChannels, animcore.CompressedChannel{
			Node:          node,
			Path:          "rotation",
			Interpolation: "LINEAR",
			Times:         slices.Clone(times),
			Values:        vals,
			Stride:        4,
		})
	}

	if mode == RootMotionExtBake {
		hadRot := hipsHadRot
		if carrier != hipsNode {
			hadRot = rootHadRot
		}
		if carrierHadPos || opts.BakeVelocity != [3]float64{} || opts.BakeYawRateDegPerSec != 0 {
			appendNodePosChannel(carrier)
		}
		if hadRot || opts.BakeYawRateDegPerSec != 0 {
			appendNodeRotChannel(carrier)
		}
	} else if mode == RootMotionExtExtract {
		appendNodePosChannel(rootNode)
		if opts.LockYaw || rootHadRot {
			appendNodeRotChannel(rootNode)
		}
	}
	if mode != RootMotionExtBake {
		appendNodePosChannel(hipsNode)
		if hipsHadRot || opts.LockYaw {
			appendNodeRotChannel(hipsNode)
		}
	}

	outGLB, err := animcore.RepackGLBAnimations(workGLB, map[int]animcore.CompressedAnimation{
		ai: {
			Index:    ai,
			Name:     animClip.Name,
			Channels: outChannels,
		},
	})
	if err != nil {
		return nil, manifest, fmt.Errorf("rootmotion: repack glb: %w", err)
	}
	return outGLB, manifest, nil
}

// bakeTravel integrates a velocity that turns at a constant yaw rate omega (rad/s) for t seconds, returning the displacement and the heading reached.
func bakeTravel(v [3]float64, omega, t float64) (math3d.Vec3, float64) {
	th := omega * t
	dx, dz := v[0]*t, v[2]*t
	if math.Abs(th) > 1e-9 {
		s, c := math.Sin(th)/omega, (1-math.Cos(th))/omega
		dx = v[0]*s + v[2]*c
		dz = -v[0]*c + v[2]*s
	}
	return math3d.Vec3{X: float32(dx), Y: float32(v[1] * t), Z: float32(dz)}, th
}

// gltfNodeTree holds topological parent-child structure and rest transforms for every node in a gltf.Document.
type gltfNodeTree struct {
	parents   []int
	order     []int
	restLocal []math3d.Transform
}

func newGLTFNodeTree(doc *gltf.Document) *gltfNodeTree {
	n := len(doc.Nodes)
	t := &gltfNodeTree{
		parents:   make([]int, n),
		restLocal: make([]math3d.Transform, n),
	}
	for i := range n {
		t.parents[i] = -1
		t.restLocal[i] = NodeRestTransform(doc.Nodes[i])
	}
	for i, nd := range doc.Nodes {
		for _, c := range nd.Children {
			if c >= 0 && c < n {
				t.parents[c] = i
			}
		}
	}
	visited := make([]bool, n)
	var visit func(int)
	visit = func(i int) {
		if visited[i] {
			return
		}
		visited[i] = true
		t.order = append(t.order, i)
		for _, c := range doc.Nodes[i].Children {
			if c >= 0 && c < n {
				visit(c)
			}
		}
	}
	for i := range n {
		if t.parents[i] < 0 {
			visit(i)
		}
	}
	for i := range n {
		if !visited[i] {
			visit(i)
		}
	}
	return t
}

func (t *gltfNodeTree) Globals(local []math3d.Transform) []math3d.Transform {
	g := make([]math3d.Transform, len(local))
	for _, i := range t.order {
		if p := t.parents[i]; p >= 0 {
			g[i] = g[p].Mul(local[i])
		} else {
			g[i] = local[i]
		}
	}
	return g
}

func (t *gltfNodeTree) ParentG(g []math3d.Transform, i int) math3d.Transform {
	if p := t.parents[i]; p >= 0 {
		return g[p]
	}
	return math3d.TransformIdentity()
}

func (t *gltfNodeTree) depth(i int) int {
	d := 0
	for p := t.parents[i]; p >= 0 && d <= len(t.parents); p = t.parents[p] {
		d++
	}
	return d
}

func NodeRestTransform(nd gltf.Node) math3d.Transform {
	if nd.HasMatrix {
		m := nd.LocalMatrix
		pos := math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}
		c0 := math3d.Vec3{X: m[0], Y: m[1], Z: m[2]}
		c1 := math3d.Vec3{X: m[4], Y: m[5], Z: m[6]}
		c2 := math3d.Vec3{X: m[8], Y: m[9], Z: m[10]}
		sx, sy, sz := c0.Len(), c1.Len(), c2.Len()
		if sx == 0 {
			sx = 1
		}
		if sy == 0 {
			sy = 1
		}
		if sz == 0 {
			sz = 1
		}
		r0 := c0.Scale(1 / sx)
		r1 := c1.Scale(1 / sy)
		r2 := c2.Scale(1 / sz)
		return math3d.Transform{
			Pos:   pos,
			Rot:   quatFromBasis(r0, r1, r2),
			Scale: math3d.Vec3{X: sx, Y: sy, Z: sz},
		}
	}
	rot := nd.Rotation
	if rot == (math3d.Quat{}) {
		rot = math3d.QuatIdentity()
	} else {
		rot = rot.Norm()
	}
	scale := nd.Scale
	if scale == (math3d.Vec3{}) {
		scale = math3d.Vec3{X: 1, Y: 1, Z: 1}
	}
	return math3d.Transform{
		Pos:   nd.Translation,
		Rot:   rot,
		Scale: scale,
	}
}

// quatFromBasis converts a 3x3 orthonormal basis (columns r0, r1, r2) to a unit quaternion.
func quatFromBasis(r0, r1, r2 math3d.Vec3) math3d.Quat {
	m00, m01, m02 := float64(r0.X), float64(r1.X), float64(r2.X)
	m10, m11, m12 := float64(r0.Y), float64(r1.Y), float64(r2.Y)
	m20, m21, m22 := float64(r0.Z), float64(r1.Z), float64(r2.Z)
	tr := m00 + m11 + m22
	var x, y, z, w float64
	switch {
	case tr > 0:
		s := math.Sqrt(tr+1.0) * 2
		w = 0.25 * s
		x = (m21 - m12) / s
		y = (m02 - m20) / s
		z = (m10 - m01) / s
	case m00 > m11 && m00 > m22:
		s := math.Sqrt(1.0+m00-m11-m22) * 2
		w = (m21 - m12) / s
		x = 0.25 * s
		y = (m01 + m10) / s
		z = (m02 + m20) / s
	case m11 > m22:
		s := math.Sqrt(1.0+m11-m00-m22) * 2
		w = (m02 - m20) / s
		x = (m01 + m10) / s
		y = 0.25 * s
		z = (m12 + m21) / s
	default:
		s := math.Sqrt(1.0+m22-m00-m11) * 2
		w = (m10 - m01) / s
		x = (m02 + m20) / s
		y = (m12 + m21) / s
		z = 0.25 * s
	}
	return math3d.Quat{X: float32(x), Y: float32(y), Z: float32(z), W: float32(w)}.Norm()
}

// resolveRootMotionBone resolves the hips/root node index using explicit name, DetectRigBoneMap,
// bone-name heuristics, or the shallowest translation-animated node in the clip.
func resolveRootMotionBone(doc *gltf.Document, ai int, explicit string) (int, string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		for i, nd := range doc.Nodes {
			if nd.Name == explicit {
				return i, nd.Name, nil
			}
		}
		for i, nd := range doc.Nodes {
			if strings.EqualFold(nd.Name, explicit) {
				return i, nd.Name, nil
			}
		}
		var names []string
		for _, nd := range doc.Nodes {
			if nd.Name != "" {
				names = append(names, nd.Name)
			}
		}
		return -1, "", fmt.Errorf("rootmotion: root bone %q not found (available: %v)", explicit, names)
	}

	jointSet := make(map[int]bool)
	for _, sk := range doc.Skins {
		for _, j := range sk.Joints {
			if j >= 0 && j < len(doc.Nodes) {
				jointSet[j] = true
			}
		}
	}

	// Pass 1: DetectRigBoneMap canonical "hips" slot.
	if bm, err := animcore.DetectRigBoneMap(doc); err == nil {
		if hipsName := bm.Bones["hips"]; hipsName != "" {
			// Prefer a skin joint with that exact name.
			for i, nd := range doc.Nodes {
				if jointSet[i] && nd.Name == hipsName {
					return i, nd.Name, nil
				}
			}
			for i, nd := range doc.Nodes {
				if nd.Name == hipsName {
					return i, nd.Name, nil
				}
			}
		}
	}

	// Pass 2: Hips/pelvis name match among skin joints.
	for i, nd := range doc.Nodes {
		if !jointSet[i] {
			continue
		}
		low := strings.ToLower(nd.Name)
		if low == "hips" || low == "pelvis" || strings.Contains(low, "hips") || strings.Contains(low, "pelvis") {
			return i, nd.Name, nil
		}
	}

	// Pass 3: Translation-animated nodes in the selected clip matching hips/pelvis/root.
	animClip := doc.Animations[ai]
	tree := newGLTFNodeTree(doc)
	transNodes := make(map[int]bool)
	anyAnimNodes := make(map[int]bool)
	for _, ch := range animClip.Channels {
		if ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) {
			continue
		}
		anyAnimNodes[ch.TargetNode] = true
		if ch.Path == gltf.PathTranslation {
			transNodes[ch.TargetNode] = true
		}
	}
	for i, nd := range doc.Nodes {
		if !transNodes[i] {
			continue
		}
		low := strings.ToLower(nd.Name)
		if low == "hips" || low == "pelvis" || low == "root" || strings.Contains(low, "hips") || strings.Contains(low, "pelvis") {
			return i, nd.Name, nil
		}
	}

	// Pass 4: Shallowest translation-animated node in the clip.
	bestNode := -1
	bestDepth := math.MaxInt
	for i := range doc.Nodes {
		if !transNodes[i] {
			continue
		}
		if d := tree.depth(i); d < bestDepth {
			bestDepth = d
			bestNode = i
		}
	}
	if bestNode >= 0 {
		name := doc.Nodes[bestNode].Name
		if name == "" {
			name = fmt.Sprintf("node_%d", bestNode)
		}
		return bestNode, name, nil
	}

	// Pass 5: Shallowest animated node in the clip.
	for i := range doc.Nodes {
		if !anyAnimNodes[i] {
			continue
		}
		if d := tree.depth(i); d < bestDepth {
			bestDepth = d
			bestNode = i
		}
	}
	if bestNode >= 0 {
		name := doc.Nodes[bestNode].Name
		if name == "" {
			name = fmt.Sprintf("node_%d", bestNode)
		}
		return bestNode, name, nil
	}
	return -1, "", errors.New("rootmotion: could not locate a hips or root bone in the clip")
}

func collectRootMotionTimes(animClip gltf.Animation, hipsNode, rootNode int, fps float64) []float32 {
	tMin := math.Inf(1)
	tMax := math.Inf(-1)
	var hipsTimes, allTimes []float32

	for _, ch := range animClip.Channels {
		if len(ch.Times) == 0 {
			continue
		}
		if float64(ch.Times[0]) < tMin {
			tMin = float64(ch.Times[0])
		}
		if float64(ch.Times[len(ch.Times)-1]) > tMax {
			tMax = float64(ch.Times[len(ch.Times)-1])
		}
		allTimes = append(allTimes, ch.Times...)
		if (ch.TargetNode == hipsNode || (rootNode >= 0 && ch.TargetNode == rootNode)) &&
			(ch.Path == gltf.PathTranslation || ch.Path == gltf.PathRotation) {
			hipsTimes = append(hipsTimes, ch.Times...)
		}
	}

	if math.IsInf(tMin, 1) || math.IsInf(tMax, -1) {
		return nil
	}

	if fps > 0 {
		if tMax <= tMin {
			return []float32{float32(tMin)}
		}
		dt := 1.0 / fps
		var out []float32
		for step := 0; ; step++ {
			t := tMin + float64(step)*dt
			if t >= tMax-1e-5*dt {
				out = append(out, float32(tMax))
				break
			}
			out = append(out, float32(t))
		}
		return out
	}

	src := hipsTimes
	if len(src) == 0 {
		src = allTimes
	}
	slices.Sort(src)
	out := make([]float32, 0, len(src))
	for _, t := range src {
		if len(out) == 0 || t-out[len(out)-1] > 1e-6 {
			out = append(out, t)
		}
	}
	return out
}

// rootMotionPosTol and rootMotionRotTolDeg are how far, in metres and degrees, a clip's last pose may sit from its first and still loop, and how little travel or turn counts as none.
const (
	RootMotionPosTol    = 0.02
	RootMotionRotTolDeg = 5.0
)

func detectCyclicLoop(
	local, globals [][]math3d.Transform,
	animClip gltf.Animation,
	hipsNode, rootNode int,
	yawsRad []float64,
	netDisp [3]float64,
	totalYawDeg float64,
	dur float64,
) bool {
	n := len(local)
	if n < 2 || dur <= 1e-6 {
		return false
	}

	// Hips Y height must match between start and end.
	if math.Abs(netDisp[1]) > RootMotionPosTol {
		return false
	}
	// Hips pitch/roll (orientation after removing yaw) must match between start and end.
	q0 := animcore.RotY(-yawsRad[0]).Mul(globals[0][hipsNode].Rot).Norm()
	q1 := animcore.RotY(-yawsRad[n-1]).Mul(globals[n-1][hipsNode].Rot).Norm()
	if animcore.QuatAngleDeg64(
		animcore.Quat64{X: float64(q0.X), Y: float64(q0.Y), Z: float64(q0.Z), W: float64(q0.W)},
		animcore.Quat64{X: float64(q1.X), Y: float64(q1.Y), Z: float64(q1.Z), W: float64(q1.W)},
	) > RootMotionRotTolDeg {
		return false
	}

	// Check all other animated joints for start-to-end pose continuity.
	otherAnimated := make(map[int]bool)
	for _, ch := range animClip.Channels {
		if ch.TargetNode < 0 || ch.TargetNode >= len(local[0]) {
			continue
		}
		if ch.TargetNode == hipsNode || ch.TargetNode == rootNode {
			continue
		}
		if ch.Path == gltf.PathTranslation || ch.Path == gltf.PathRotation {
			otherAnimated[ch.TargetNode] = true
		}
	}

	if len(otherAnimated) == 0 {
		// Single-bone animation without secondary joints: require closed path in XZ and yaw.
		return math.Hypot(netDisp[0], netDisp[2]) <= RootMotionPosTol && math.Abs(totalYawDeg) <= RootMotionRotTolDeg
	}

	for j := range otherAnimated {
		dp := local[n-1][j].Pos.Sub(local[0][j].Pos)
		if float64(dp.Len()) > RootMotionPosTol {
			return false
		}
		a := local[0][j].Rot.Norm()
		b := local[n-1][j].Rot.Norm()
		if animcore.QuatAngleDeg64(
			animcore.Quat64{X: float64(a.X), Y: float64(a.Y), Z: float64(a.Z), W: float64(a.W)},
			animcore.Quat64{X: float64(b.X), Y: float64(b.Y), Z: float64(b.Z), W: float64(b.W)},
		) > RootMotionRotTolDeg {
			return false
		}
	}
	return true
}

// addMatchCurves adds the distance-matching curves names asks for to samples, from the hips' positions and unwrapped yaw in degrees at each. The distances run along the hips' path on the ground, so they never turn back; the remaining turn is the most the hips still turn toward where they end, so a pelvis swaying about its heading cannot make it rise again.
func addMatchCurves(samples []RootMotionSample, pos [][3]float64, yawDeg []float64, names []string) {
	n := len(samples)
	if n == 0 || len(names) == 0 {
		return
	}
	travelled := make([]float64, n)
	for k := 1; k < n; k++ {
		travelled[k] = travelled[k-1] + math.Hypot(pos[k][0]-pos[k-1][0], pos[k][2]-pos[k-1][2])
	}
	sign := 1.0
	if yawDeg[n-1] < yawDeg[0] {
		sign = -1
	}
	remaining := make([]float64, n)
	for k := n - 2; k >= 0; k-- {
		remaining[k] = max(remaining[k+1], sign*(yawDeg[n-1]-yawDeg[k]))
	}
	for k := range samples {
		for _, name := range names {
			var v float64
			var dst **float64
			switch name {
			case MatchDistanceToStop:
				v, dst = travelled[n-1]-travelled[k], &samples[k].DistanceToStop
			case MatchDistanceFromStart:
				v, dst = travelled[k], &samples[k].DistanceFromStart
			case MatchRemainingTurn:
				v, dst = sign*remaining[k], &samples[k].RemainingTurnDeg
			}
			v = animcore.R6(v) + 0
			*dst = &v
		}
	}
}
