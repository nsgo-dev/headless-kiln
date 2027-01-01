package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SpringBakeOptions configures BakeSpringBones, the Blender Wiggle / Spring-Bone
// secondary motion animation baker.
type SpringBakeOptions struct {
	// Clip names the animation clip in the GLB to process, by name or 0-based index; empty selects the only clip, and fails on a GLB of several.
	Clip string
	// Bones lists explicit bone names or glob/substring patterns (e.g. "Tail", "Hair_*").
	// When empty, common secondary-motion bone names are auto-detected.
	Bones []string
	// Preset selects tuned physics defaults: hair, tail, cape, chain, antenna, or stiff.
	// Explicit Stiffness, Damping, Gravity, and MaxAngle values override the preset.
	Preset string
	// Stiffness controls the spring restoring force in [0, 1] (default 0.35).
	Stiffness    float64
	HasStiffness bool
	// Damping controls velocity drag in [0, 1] (default 0.25).
	Damping    float64
	HasDamping bool
	// Gravity is vertical acceleration along world Y in m/s² (default -9.81).
	Gravity    float64
	HasGravity bool
	// Wind is an optional constant world-space acceleration vector [X, Y, Z] in m/s².
	Wind [3]float64
	// MaxAngle caps angular swing relative to the bone's rest direction in degrees (default 45).
	MaxAngle    float64
	HasMaxAngle bool
	// FPS is the output bake frame rate in Hz (default 30, max MaxFPS).
	FPS int
	// Substeps is the number of fixed physics substeps per frame (default 4).
	Substeps int
	// Loop plays the clip over until the swing repeats, carrying the bones along with the clip's travel, and turns out what is left of the seam, so cyclic clips loop cleanly. A clip that does not bring the chains' parents back to where they started, but for travel and a turn about the vertical, is baked once through instead.
	Loop bool
}

// DefaultSpringBakeOptions returns the default spring-bone baker options.
func DefaultSpringBakeOptions() SpringBakeOptions {
	return SpringBakeOptions{
		Stiffness: 0.35,
		Damping:   0.25,
		Gravity:   -9.81,
		MaxAngle:  45,
		FPS:       30,
		Substeps:  4,
		Loop:      true,
	}
}

// SpringBakeReport summarizes the baked spring-bone secondary motion pass.
type SpringBakeReport struct {
	Clip             string   `json:"clip"`
	FPS              int      `json:"fps"`
	Frames           int      `json:"frames"`
	Chains           []string `json:"chains"`
	BonesBaked       int      `json:"bonesBaked"`
	MaxDeflectionDeg float64  `json:"maxDeflectionDeg"`
	// Looped reports that the last key of every baked bone equals its first.
	Looped bool `json:"looped"`
	// SeamDeg is the largest angle there was between a bone's last key and its first before the pass turned it out.
	SeamDeg float64 `json:"seamDeg"`
	// OpenDeg is the largest angle left between them, and LoopProblem says why a clip baked with Loop does not close.
	OpenDeg     float64 `json:"openDeg,omitempty"`
	LoopProblem string  `json:"loopProblem,omitempty"`
	Preset      string  `json:"preset,omitempty"`
}

type springBonePreset struct {
	stiffness float64
	damping   float64
	gravity   float64
	maxAngle  float64
}

var springPresets = map[string]springBonePreset{
	"hair":    {stiffness: 0.30, damping: 0.35, gravity: -6.0, maxAngle: 40},
	"tail":    {stiffness: 0.35, damping: 0.22, gravity: -4.5, maxAngle: 55},
	"cape":    {stiffness: 0.20, damping: 0.30, gravity: -9.81, maxAngle: 60},
	"chain":   {stiffness: 0.08, damping: 0.15, gravity: -9.81, maxAngle: 75},
	"antenna": {stiffness: 0.65, damping: 0.10, gravity: -2.0, maxAngle: 45},
	"stiff":   {stiffness: 0.80, damping: 0.55, gravity: -3.0, maxAngle: 20},
}

// SpringPresetNames returns the supported preset names in canonical order.
func SpringPresetNames() []string {
	return []string{"hair", "tail", "cape", "chain", "antenna", "stiff"}
}

const (
	springStiffnessScale = 220.0 // maps stiffness in [0,1] to spring constant k (s^-2)
	springDampingScale   = 18.0  // maps damping in [0,1] to exponential decay rate (s^-1)
	springDefaultTipLen  = 0.15  // fallback virtual tip length in metres for leaf bones
	springMaxCycles      = 12    // how many times a looping clip is played for its swing to repeat
	springSettledDeg     = 0.25  // a swing whose last key is this near its first repeats
	springLoopTiltDeg    = 2.0   // how far a looping chain's parent may end tilted from its start
	springClosedDeg      = 0.1   // a seam this small is closed
)

type springResolvedOpts struct {
	clip      string
	bones     []string
	preset    string
	stiffness float64
	damping   float64
	gravity   float64
	wind      springVec3
	maxAngle  float64
	fps       int
	substeps  int
	loop      bool
}

func springResolveOptions(opts SpringBakeOptions) (springResolvedOpts, error) {
	res := springResolvedOpts{
		clip:      strings.TrimSpace(opts.Clip),
		stiffness: 0.35,
		damping:   0.25,
		gravity:   -9.81,
		maxAngle:  45.0,
		fps:       opts.FPS,
		substeps:  opts.Substeps,
		loop:      opts.Loop,
	}

	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset != "" {
		p, ok := springPresets[preset]
		if !ok {
			return res, fmt.Errorf("spring: unknown preset %q (want one of %s)", opts.Preset, strings.Join(SpringPresetNames(), ", "))
		}
		res.preset = preset
		res.stiffness = p.stiffness
		res.damping = p.damping
		res.gravity = p.gravity
		res.maxAngle = p.maxAngle
	}

	if opts.HasStiffness || opts.Stiffness != 0 {
		res.stiffness = opts.Stiffness
	}
	if opts.HasDamping || opts.Damping != 0 {
		res.damping = opts.Damping
	}
	if opts.HasGravity || opts.Gravity != 0 {
		res.gravity = opts.Gravity
	}
	if opts.HasMaxAngle || opts.MaxAngle != 0 {
		res.maxAngle = opts.MaxAngle
	}

	if res.fps == 0 {
		res.fps = 30
	}
	if res.substeps == 0 {
		res.substeps = 4
	}

	for _, b := range opts.Bones {
		if t := strings.TrimSpace(b); t != "" {
			res.bones = append(res.bones, t)
		}
	}

	if math.IsNaN(res.stiffness) || math.IsInf(res.stiffness, 0) || res.stiffness < 0 || res.stiffness > 1 {
		return res, fmt.Errorf("spring: stiffness must be in [0, 1], got %g", res.stiffness)
	}
	if math.IsNaN(res.damping) || math.IsInf(res.damping, 0) || res.damping < 0 || res.damping > 1 {
		return res, fmt.Errorf("spring: damping must be in [0, 1], got %g", res.damping)
	}
	if math.IsNaN(res.gravity) || math.IsInf(res.gravity, 0) {
		return res, fmt.Errorf("spring: gravity must be finite, got %g", res.gravity)
	}
	for i, w := range opts.Wind {
		if math.IsNaN(w) || math.IsInf(w, 0) {
			return res, fmt.Errorf("spring: wind component %d must be finite, got %g", i, w)
		}
	}
	res.wind = springVec3{opts.Wind[0], opts.Wind[1], opts.Wind[2]}
	if math.IsNaN(res.maxAngle) || math.IsInf(res.maxAngle, 0) || res.maxAngle < 0 || res.maxAngle > 180 {
		return res, fmt.Errorf("spring: max-angle must be in [0, 180], got %g", res.maxAngle)
	}
	if res.fps < 1 || res.fps > animcore.MaxFPS {
		return res, fmt.Errorf("spring: fps must be between 1 and %d, got %d", animcore.MaxFPS, res.fps)
	}
	if res.substeps < 1 || res.substeps > 64 {
		return res, fmt.Errorf("spring: substeps must be between 1 and 64, got %d", res.substeps)
	}
	return res, nil
}

// BakeSpringBones simulates damped spring-pendulum secondary motion on matched bone chains
// in a rigged animated .glb and bakes the resulting minimal-twist local rotation keyframes
// back into the glTF animation channel.
func BakeSpringBones(glb []byte, opts SpringBakeOptions) ([]byte, SpringBakeReport, error) {
	var rep SpringBakeReport
	cfg, err := springResolveOptions(opts)
	if err != nil {
		return nil, rep, err
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("spring: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("spring: input GLB contains no animations")
	}

	ai, err := animcore.OneClip(doc, cfg.clip)
	if err != nil {
		return nil, rep, fmt.Errorf("spring: %w", err)
	}
	animClip := doc.Animations[ai]

	dur := springClipDuration(animClip)
	if dur <= 0 {
		return nil, rep, fmt.Errorf("spring: clip %q has no duration", animClip.Name)
	}

	tree := newGLTFNodeTree(doc)
	bones, chainNames, err := springDiscoverBones(doc, tree, cfg.bones)
	if err != nil {
		return nil, rep, err
	}

	times64 := animcore.FrameTimes(dur, cfg.fps)
	nFrames := len(times64)
	if nFrames < 2 {
		return nil, rep, fmt.Errorf("spring: clip %q has too few frames (%d)", animClip.Name, nFrames)
	}

	// Build fast channel index lookup for clip evaluation at arbitrary substep times.
	chanByNode := springIndexChannels(animClip, len(doc.Nodes))

	// Convert rest local transforms to float64 once.
	restLocal64 := make([]springTransform, len(doc.Nodes))
	for i := range doc.Nodes {
		restLocal64[i] = springFromMath3D(tree.restLocal[i])
	}

	// Initialize spring particle state from frame 0 rest tip positions.
	nBones := len(bones)
	tipPos := make([]springVec3, nBones)
	tipVel := make([]springVec3, nBones)

	frameLocal0 := springSampleFrame(restLocal64, chanByNode, times64[0])
	frameWorld0 := springComputeGlobals(tree, frameLocal0)
	for bi, b := range bones {
		tipPos[bi] = frameWorld0[b.node].transformPoint(b.restTipLocal)
	}

	extAccel := springVec3{cfg.wind.x, cfg.gravity + cfg.wind.y, cfg.wind.z}
	maxAngleRad := cfg.maxAngle * math.Pi / 180.0

	// Allocate baked local rotations: bakedRot[bi][frame].
	bakedRot := make([][]springQuat, nBones)
	for bi := range nBones {
		bakedRot[bi] = make([]springQuat, nFrames)
	}
	// Track base local rotations on each frame for seam clamping and deflection reporting.
	baseLocalRot := make([][]springQuat, nBones)
	for bi := range nBones {
		baseLocalRot[bi] = make([]springQuat, nFrames)
	}

	stepPass := func(record bool) float64 {
		maxDefl := 0.0
		for k := range nFrames {
			if k == 0 {
				local := springSampleFrame(restLocal64, chanByNode, times64[0])
				world := springComputeGlobals(tree, local)
				for bi, b := range bones {
					baseLocalRot[bi][0] = local[b.node].rot
					parentW := springParentWorld(tree, world, b.node)
					simLocalRot, defl := springConstrainAndSolve(b, parentW, local[b.node], tipPos[bi], maxAngleRad)
					local[b.node].rot = simLocalRot
					world[b.node] = parentW.Mul(local[b.node])
					// Keep tipPos synced to constrained position at frame 0.
					tipPos[bi] = world[b.node].transformPoint(b.restTipLocal)
					if record {
						bakedRot[bi][0] = simLocalRot
						if defl > maxDefl {
							maxDefl = defl
						}
					}
				}
				continue
			}

			tPrev := times64[k-1]
			tCurr := times64[k]
			frameDt := tCurr - tPrev
			if frameDt <= 0 {
				continue
			}
			subDt := frameDt / float64(cfg.substeps)
			dragFactor := math.Exp(-cfg.damping * springDampingScale * subDt)

			for s := 1; s <= cfg.substeps; s++ {
				tSub := tPrev + frameDt*(float64(s)/float64(cfg.substeps))
				local := springSampleFrame(restLocal64, chanByNode, tSub)
				world := springComputeGlobals(tree, local)

				for bi, b := range bones {
					parentW := springParentWorld(tree, world, b.node)
					baseL := local[b.node]
					restW := parentW.Mul(baseL)
					headW := restW.pos
					restTipW := restW.transformPoint(b.restTipLocal)
					restVec := restTipW.Sub(headW)
					worldLen := restVec.Len()
					if worldLen < 1e-7 {
						worldLen = b.restLen
					}
					restDirW := restVec.Scale(1.0 / worldLen)

					// Damped spring-pendulum integration (semi-implicit Euler).
					springForce := restTipW.Sub(tipPos[bi]).Scale(cfg.stiffness * springStiffnessScale)
					accel := springForce.Add(extAccel)
					tipVel[bi] = tipVel[bi].Add(accel.Scale(subDt)).Scale(dragFactor)
					candTip := tipPos[bi].Add(tipVel[bi].Scale(subDt))

					// Project onto sphere of exact bone length and clamp within angular cone.
					dir := candTip.Sub(headW)
					if dir.lenSq() < 1e-12 {
						dir = restDirW
					} else {
						dir = dir.Norm()
					}
					dir, deflRad := springClampDirection(restDirW, dir, maxAngleRad)
					newTip := headW.Add(dir.Scale(worldLen))

					// Update velocity consistently with constraint projection.
					tipVel[bi] = newTip.Sub(tipPos[bi]).Scale(1.0 / subDt)
					tipPos[bi] = newTip

					// Minimal-twist quaternion aligning rest direction to simulated direction.
					deltaW := springQuatFromTo(restDirW, dir)
					simWorldRot := deltaW.Mul(restW.rot).Norm()
					simLocalRot := parentW.rot.inv().Mul(simWorldRot).Norm()

					local[b.node].rot = simLocalRot
					world[b.node] = parentW.Mul(local[b.node])

					if record && s == cfg.substeps {
						baseLocalRot[bi][k] = baseL.rot
						bakedRot[bi][k] = simLocalRot
						deflDeg := deflRad * 180.0 / math.Pi
						if deflDeg > maxDefl {
							maxDefl = deflDeg
						}
					}
				}
			}
		}
		return maxDefl
	}

	seam := func() float64 {
		worst := 0.0
		for bi := range nBones {
			worst = math.Max(worst, springQuatAngleDeg(bakedRot[bi][0], bakedRot[bi][nFrames-1]))
		}
		return worst
	}

	// A looping clip is played until its swing repeats. Between plays the tips are carried from where the clip left their chain's parent to where it starts, so a clip that travels swings them on and does not throw them back.
	loop := cfg.loop
	problem := ""
	var maxDeflDeg float64
	if loop {
		carry, tilt := springLoopCarry(tree, bones, frameWorld0, springComputeGlobals(tree, springSampleFrame(restLocal64, chanByNode, times64[nFrames-1])))
		if tilt > springLoopTiltDeg {
			loop = false
			problem = fmt.Sprintf("the clip leaves the bones the chains hang from tilted %.3g degrees from where it starts them, so it does not repeat", tilt)
		} else {
			for i := range springMaxCycles {
				maxDeflDeg = stepPass(true)
				if i > 0 && seam() < springSettledDeg {
					break
				}
				for bi := range bones {
					tipPos[bi] = carry[bi].point(tipPos[bi])
					tipVel[bi] = carry[bi].turn.Rotate(tipVel[bi])
				}
			}
		}
	}
	if !loop {
		maxDeflDeg = stepPass(true)
	}
	seamDeg := seam()

	// Turn what is left between the last key and the first out over the clip, so the loop has zero pop.
	if loop {
		for bi := range nBones {
			qStart := bakedRot[bi][0]
			qEnd := bakedRot[bi][nFrames-1]
			if qStart.Dot(qEnd) < 0 {
				qEnd = qEnd.Neg()
			}
			seamDeg := springQuatAngleDeg(qStart, qEnd)
			if seamDeg > 1e-4 {
				qErr := qStart.Mul(qEnd.inv()).Norm()
				for k := 1; k < nFrames; k++ {
					u := float64(k) / float64(nFrames-1)
					w := u * u // quadratic ease-in leaves frame 0 untouched and closes frame nFrames-1 exactly
					corr := springQuatSlerp(springQuatIdentity(), qErr, w)
					q := corr.Mul(bakedRot[bi][k]).Norm()
					// Re-enforce maxAngle relative to baseLocalRot[bi][k].
					q = springClampLocalSwing(bones[bi].restDirLocal, baseLocalRot[bi][k], q, maxAngleRad)
					bakedRot[bi][k] = q
				}
			}
		}
	}

	openDeg := seam()
	closed := loop && openDeg <= springClosedDeg
	if closed {
		openDeg = 0
	} else if loop {
		problem = "the clip's own keys turn the bones themselves farther than -max-angle from their first pose by its last, so it does not repeat"
	} else if !cfg.loop {
		openDeg = 0
	}

	// Build replacement animation channels: preserve all non-spring channels verbatim,
	// and replace/add rotation channels for every baked spring bone.
	bakedNodeSet := make(map[int]bool, nBones)
	for _, b := range bones {
		bakedNodeSet[b.node] = true
	}

	times32 := make([]float32, nFrames)
	for k, t := range times64 {
		times32[k] = float32(t)
	}

	outChannels := make([]animcore.CompressedChannel, 0, len(animClip.Channels)+nBones)
	for _, ch := range animClip.Channels {
		if ch.Path == gltf.PathRotation && bakedNodeSet[ch.TargetNode] {
			continue
		}
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		interp := string(ch.Interpolation)
		if interp == "" {
			interp = "LINEAR"
		}
		outChannels = append(outChannels, animcore.CompressedChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         slices.Clone(ch.Times),
			Values:        slices.Clone(ch.Values),
			Stride:        ch.Stride,
		})
	}

	for bi, b := range bones {
		vals := make([]float32, 0, nFrames*4)
		for k := range nFrames {
			q := bakedRot[bi][k].Norm()
			vals = append(vals, float32(q.X), float32(q.Y), float32(q.Z), float32(q.W))
		}
		animcore.NormalizeAndUnwrapQuats(vals)
		outChannels = append(outChannels, animcore.CompressedChannel{
			Node:          b.node,
			Path:          "rotation",
			Interpolation: "LINEAR",
			Times:         slices.Clone(times32),
			Values:        vals,
			Stride:        4,
		})
	}

	outGLB, err := animcore.RepackGLBAnimations(glb, map[int]animcore.CompressedAnimation{
		ai: {
			Index:    ai,
			Name:     animClip.Name,
			Channels: outChannels,
		},
	})
	if err != nil {
		return nil, rep, fmt.Errorf("spring: repack glb: %w", err)
	}

	rep = SpringBakeReport{
		Clip:             animClip.Name,
		FPS:              cfg.fps,
		Frames:           nFrames,
		Chains:           chainNames,
		BonesBaked:       nBones,
		MaxDeflectionDeg: animcore.R6(maxDeflDeg),
		Looped:           closed,
		SeamDeg:          animcore.R6(seamDeg),
		OpenDeg:          animcore.R6(openDeg),
		LoopProblem:      problem,
		Preset:           cfg.preset,
	}
	return outGLB, rep, nil
}

// springCarry moves a point rigidly from where a clip's end leaves a chain's parent to where its start has it.
type springCarry struct {
	turn     springQuat
	from, to springVec3
}

func (c springCarry) point(p springVec3) springVec3 { return c.to.Add(c.turn.Rotate(p.Sub(c.from))) }

// springLoopCarry returns each bone's springCarry, that of the parent its chain hangs from, and the most any of those parents ends tilted from its start, in degrees: a walk brings them back upright, moved and perhaps turned about the vertical, and a fall does not.
func springLoopCarry(tree *gltfNodeTree, bones []springBoneSpec, first, last []springTransform) ([]springCarry, float64) {
	out := make([]springCarry, len(bones))
	at := map[int]int{}
	tilt := 0.0
	for bi, b := range bones {
		at[b.node] = bi
		if p, ok := at[b.parent]; ok {
			out[bi] = out[p]
			continue
		}
		start, end := springParentWorld(tree, first, b.node), springParentWorld(tree, last, b.node)
		turn := start.rot.Mul(end.rot.inv()).Norm()
		out[bi] = springCarry{turn: turn, from: end.pos, to: start.pos}
		up := math.Max(-1, math.Min(1, turn.Rotate(springVec3{0, 1, 0}).y))
		tilt = math.Max(tilt, math.Acos(up)*180/math.Pi)
	}
	return out, tilt
}

type springBoneSpec struct {
	node         int
	parent       int
	name         string
	restTipLocal springVec3
	restDirLocal springVec3
	restLen      float64
}

func springDiscoverBones(doc *gltf.Document, tree *gltfNodeTree, patterns []string) ([]springBoneSpec, []string, error) {
	n := len(doc.Nodes)
	isSkinJoint := make([]bool, n)
	for _, sk := range doc.Skins {
		for _, j := range sk.Joints {
			if j >= 0 && j < n {
				isSkinJoint[j] = true
			}
		}
	}

	matched := make([]bool, n)
	explicit := len(patterns) > 0
	for i, nd := range doc.Nodes {
		// Skip non-joint mesh nodes during auto-detection so a mesh named "Cape" is not mistaken for a bone.
		if !explicit && nd.Mesh >= 0 && !isSkinJoint[i] {
			continue
		}
		if explicit {
			if springMatchesAnyPattern(nd.Name, patterns) {
				matched[i] = true
			}
		} else {
			if springMatchesAutoName(nd.Name) {
				matched[i] = true
			}
		}
	}

	// Find chain roots: matched nodes with no matched ancestor, in deterministic topological order.
	var roots []int
	for _, i := range tree.order {
		if !matched[i] {
			continue
		}
		hasMatchedAncestor := false
		for p := tree.parents[i]; p >= 0; p = tree.parents[p] {
			if matched[p] {
				hasMatchedAncestor = true
				break
			}
		}
		if !hasMatchedAncestor {
			roots = append(roots, i)
		}
	}

	if len(roots) == 0 {
		if explicit {
			return nil, nil, fmt.Errorf("spring: no bones matched -joints %q", strings.Join(patterns, ","))
		}
		return nil, nil, errors.New("spring: no secondary-motion bones auto-detected (specify -joints explicitly)")
	}

	// Collect all bones in each chain in topological parent-before-child order.
	inChain := make([]bool, n)
	var chainNames []string
	var bones []springBoneSpec

	var walk func(nodeIdx int)
	walk = func(nodeIdx int) {
		if inChain[nodeIdx] {
			return
		}
		// Skip non-joint mesh attachments hanging off a bone unless explicitly matched.
		if doc.Nodes[nodeIdx].Mesh >= 0 && !isSkinJoint[nodeIdx] && !matched[nodeIdx] {
			return
		}
		inChain[nodeIdx] = true

		restTip := springRestTipLocal(doc, tree, nodeIdx, isSkinJoint)
		restLen := restTip.Len()
		if restLen < 1e-6 {
			restTip = springVec3{0, -springDefaultTipLen, 0}
			restLen = springDefaultTipLen
		}
		bones = append(bones, springBoneSpec{
			node:         nodeIdx,
			parent:       tree.parents[nodeIdx],
			name:         doc.Nodes[nodeIdx].Name,
			restTipLocal: restTip,
			restDirLocal: restTip.Scale(1.0 / restLen),
			restLen:      restLen,
		})

		for _, c := range doc.Nodes[nodeIdx].Children {
			if c >= 0 && c < n {
				walk(c)
			}
		}
	}

	for _, r := range roots {
		name := doc.Nodes[r].Name
		if name == "" {
			name = fmt.Sprintf("node_%d", r)
		}
		chainNames = append(chainNames, name)
		walk(r)
	}

	return bones, chainNames, nil
}

// springRestTipLocal computes the bone's rest tip position in its own local coordinate frame.
func springRestTipLocal(doc *gltf.Document, tree *gltfNodeTree, nodeIdx int, isSkinJoint []bool) springVec3 {
	nd := doc.Nodes[nodeIdx]
	var sum springVec3
	count := 0
	for _, c := range nd.Children {
		if c < 0 || c >= len(doc.Nodes) {
			continue
		}
		if doc.Nodes[c].Mesh >= 0 && !isSkinJoint[c] {
			continue
		}
		p := tree.restLocal[c].Pos
		v := springVec3{float64(p.X), float64(p.Y), float64(p.Z)}
		if v.lenSq() > 1e-10 {
			sum = sum.Add(v)
			count++
		}
	}
	if count > 0 {
		avg := sum.Scale(1.0 / float64(count))
		if avg.lenSq() > 1e-10 {
			return avg
		}
	}

	// Leaf bone: continue along the direction from its parent into this bone's local frame.
	localT := springFromMath3D(tree.restLocal[nodeIdx])
	if localT.pos.lenSq() > 1e-10 {
		ext := localT.rot.inv().Rotate(localT.pos)
		if ext.lenSq() > 1e-10 {
			return ext
		}
	}
	return springVec3{0, -springDefaultTipLen, 0}
}

var springAutoKeywords = []string{
	"tail", "hair", "pony", "braid", "cape", "cloak", "scarf",
	"ribbon", "antenna", "chain", "skirt", "tassel", "wing",
}

func springMatchesAutoName(name string) bool {
	if name == "" {
		return false
	}
	low := strings.ToLower(name)
	for _, kw := range springAutoKeywords {
		if strings.Contains(low, kw) {
			return true
		}
	}
	// Match "ear" / "ears" on token boundaries to avoid false positives like "heart", "bear", "gear".
	for _, tok := range springSplitTokens(name) {
		if tok == "ear" || tok == "ears" {
			return true
		}
	}
	return false
}

func springSplitTokens(s string) []string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}
	var prev rune
	for i, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			if i > 0 && r >= 'A' && r <= 'Z' && prev >= 'a' && prev <= 'z' {
				flush()
			}
			cur.WriteRune(r)
		} else {
			flush()
		}
		prev = r
	}
	flush()
	return tokens
}

func springMatchesAnyPattern(name string, patterns []string) bool {
	if name == "" {
		return false
	}
	lowName := strings.ToLower(name)
	for _, pat := range patterns {
		lowPat := strings.ToLower(pat)
		if strings.ContainsAny(lowPat, "*?") {
			if springMatchGlob(lowPat, lowName) {
				return true
			}
		} else if strings.Contains(lowName, lowPat) {
			return true
		}
	}
	return false
}

// springMatchGlob matches a simple case-folded glob pattern supporting '*' and '?'.
func springMatchGlob(pattern, s string) bool {
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		if pi < len(pattern) && (pattern[pi] == '?' || pattern[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

func springClipDuration(clip gltf.Animation) float64 {
	dur := float64(clip.Duration)
	for _, ch := range clip.Channels {
		if len(ch.Times) > 0 {
			if last := float64(ch.Times[len(ch.Times)-1]); last > dur {
				dur = last
			}
		}
	}
	return dur
}

func springIndexChannels(clip gltf.Animation, nodeCount int) [][]gltf.AnimationChannel {
	out := make([][]gltf.AnimationChannel, nodeCount)
	for _, ch := range clip.Channels {
		if ch.TargetNode >= 0 && ch.TargetNode < nodeCount && len(ch.Times) > 0 && ch.Stride > 0 {
			out[ch.TargetNode] = append(out[ch.TargetNode], ch)
		}
	}
	return out
}

func springSampleFrame(rest []springTransform, chanByNode [][]gltf.AnimationChannel, t float64) []springTransform {
	frame := slices.Clone(rest)
	tf := float32(t)
	for node, chs := range chanByNode {
		for _, ch := range chs {
			v := animcore.SampleOrigChannelFlat(ch, tf)
			switch ch.Path {
			case gltf.PathTranslation:
				if len(v) >= 3 {
					frame[node].pos = springVec3{float64(v[0]), float64(v[1]), float64(v[2])}
				}
			case gltf.PathRotation:
				if len(v) >= 4 {
					frame[node].rot = springQuat{float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])}.Norm()
				}
			case gltf.PathScale:
				if len(v) >= 3 {
					frame[node].scale = springVec3{float64(v[0]), float64(v[1]), float64(v[2])}
				}
			}
		}
	}
	return frame
}

func springComputeGlobals(tree *gltfNodeTree, local []springTransform) []springTransform {
	g := make([]springTransform, len(local))
	for _, i := range tree.order {
		if p := tree.parents[i]; p >= 0 {
			g[i] = g[p].Mul(local[i])
		} else {
			g[i] = local[i]
		}
	}
	return g
}

func springParentWorld(tree *gltfNodeTree, world []springTransform, nodeIdx int) springTransform {
	if p := tree.parents[nodeIdx]; p >= 0 {
		return world[p]
	}
	return springTransformIdentity()
}

func springConstrainAndSolve(b springBoneSpec, parentW, baseL springTransform, tipPos springVec3, maxAngleRad float64) (springQuat, float64) {
	restW := parentW.Mul(baseL)
	headW := restW.pos
	restTipW := restW.transformPoint(b.restTipLocal)
	restVec := restTipW.Sub(headW)
	worldLen := restVec.Len()
	if worldLen < 1e-7 {
		return baseL.rot, 0
	}
	restDirW := restVec.Scale(1.0 / worldLen)
	dir := tipPos.Sub(headW)
	if dir.lenSq() < 1e-12 {
		dir = restDirW
	} else {
		dir = dir.Norm()
	}
	dir, deflRad := springClampDirection(restDirW, dir, maxAngleRad)
	deltaW := springQuatFromTo(restDirW, dir)
	simWorldRot := deltaW.Mul(restW.rot).Norm()
	simLocalRot := parentW.rot.inv().Mul(simWorldRot).Norm()
	return simLocalRot, deflRad * 180.0 / math.Pi
}

func springClampDirection(restDir, dir springVec3, maxAngleRad float64) (springVec3, float64) {
	dot := math.Max(-1.0, math.Min(1.0, restDir.Dot(dir)))
	angle := math.Acos(dot)
	if angle <= maxAngleRad {
		return dir, angle
	}
	if maxAngleRad <= 1e-9 {
		return restDir, 0
	}
	axis := restDir.Cross(dir)
	if axis.lenSq() < 1e-12 {
		axis = springPerp(restDir)
	} else {
		axis = axis.Norm()
	}
	q := springQuatAxisAngle(axis, maxAngleRad)
	return q.Rotate(restDir).Norm(), maxAngleRad
}

func springClampLocalSwing(restDirLocal springVec3, baseLocalRot, candLocalRot springQuat, maxAngleRad float64) springQuat {
	restDir := baseLocalRot.Rotate(restDirLocal).Norm()
	candDir := candLocalRot.Rotate(restDirLocal).Norm()
	clampedDir, _ := springClampDirection(restDir, candDir, maxAngleRad)
	if clampedDir.Dot(candDir) >= 1.0-1e-10 {
		return candLocalRot
	}
	delta := springQuatFromTo(restDir, clampedDir)
	return delta.Mul(baseLocalRot).Norm()
}

// --- Float64 math helpers prefixed with spring ---

type springVec3 struct {
	x, y, z float64
}

func (a springVec3) Add(b springVec3) springVec3 { return springVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func (a springVec3) Sub(b springVec3) springVec3 { return springVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func (a springVec3) Scale(s float64) springVec3 { return springVec3{a.x * s, a.y * s, a.z * s} }

func (a springVec3) Dot(b springVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a springVec3) lenSq() float64 { return a.Dot(a) }

func (a springVec3) Len() float64 { return math.Sqrt(a.lenSq()) }

func (a springVec3) Norm() springVec3 {
	l := a.Len()
	if l < 1e-12 {
		return springVec3{0, 1, 0}
	}
	return a.Scale(1.0 / l)
}

func (a springVec3) Cross(b springVec3) springVec3 {
	return springVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func springPerp(v springVec3) springVec3 {
	if math.Abs(v.x) < 0.9 {
		return v.Cross(springVec3{1, 0, 0}).Norm()
	}
	return v.Cross(springVec3{0, 1, 0}).Norm()
}

type springQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

func springQuatIdentity() springQuat { return springQuat{0, 0, 0, 1} }

func (q springQuat) Norm() springQuat {
	l := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if l < 1e-12 {
		return springQuatIdentity()
	}
	inv := 1.0 / l
	return springQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func (q springQuat) inv() springQuat {
	n := q.Norm()
	return springQuat{-n.X, -n.Y, -n.Z, n.W}
}

func (q springQuat) Neg() springQuat { return springQuat{-q.X, -q.Y, -q.Z, -q.W} }

func (q springQuat) Dot(b springQuat) float64 {
	return q.X*b.X + q.Y*b.Y + q.Z*b.Z + q.W*b.W
}

func (q springQuat) Mul(b springQuat) springQuat {
	return springQuat{
		X: q.W*b.X + q.X*b.W + q.Y*b.Z - q.Z*b.Y,
		Y: q.W*b.Y - q.X*b.Z + q.Y*b.W + q.Z*b.X,
		Z: q.W*b.Z + q.X*b.Y - q.Y*b.X + q.Z*b.W,
		W: q.W*b.W - q.X*b.X - q.Y*b.Y - q.Z*b.Z,
	}
}

func (q springQuat) Rotate(v springVec3) springVec3 {
	u := springVec3{q.X, q.Y, q.Z}
	t := u.Cross(v).Scale(2.0)
	return v.Add(t.Scale(q.W)).Add(u.Cross(t))
}

func springQuatAxisAngle(axis springVec3, rad float64) springQuat {
	half := rad * 0.5
	s := math.Sin(half)
	c := math.Cos(half)
	return springQuat{axis.x * s, axis.y * s, axis.z * s, c}.Norm()
}

// springQuatFromTo returns the shortest-arc (minimal-twist) unit quaternion rotating unit vector from to unit vector to.
func springQuatFromTo(from, to springVec3) springQuat {
	d := math.Max(-1.0, math.Min(1.0, from.Dot(to)))
	if d >= 1.0-1e-10 {
		return springQuatIdentity()
	}
	if d <= -1.0+1e-10 {
		return springQuatAxisAngle(springPerp(from), math.Pi)
	}
	c := from.Cross(to)
	return springQuat{c.x, c.y, c.z, 1.0 + d}.Norm()
}

func springQuatAngleDeg(a, b springQuat) float64 {
	d := math.Abs(a.Norm().Dot(b.Norm()))
	if d > 1.0 {
		d = 1.0
	}
	return 2.0 * math.Acos(d) * 180.0 / math.Pi
}

func springQuatSlerp(a, b springQuat, t float64) springQuat {
	a = a.Norm()
	b = b.Norm()
	dot := a.Dot(b)
	if dot < 0 {
		b = b.Neg()
		dot = -dot
	}
	if dot > 0.9995 {
		return springQuat{
			X: a.X + t*(b.X-a.X),
			Y: a.Y + t*(b.Y-a.Y),
			Z: a.Z + t*(b.Z-a.Z),
			W: a.W + t*(b.W-a.W),
		}.Norm()
	}
	theta0 := math.Acos(math.Max(-1.0, math.Min(1.0, dot)))
	sin0 := math.Sin(theta0)
	theta := theta0 * t
	s0 := math.Sin(theta0-theta) / sin0
	s1 := math.Sin(theta) / sin0
	return springQuat{
		X: s0*a.X + s1*b.X,
		Y: s0*a.Y + s1*b.Y,
		Z: s0*a.Z + s1*b.Z,
		W: s0*a.W + s1*b.W,
	}.Norm()
}

type springTransform struct {
	pos   springVec3
	rot   springQuat
	scale springVec3
}

func springTransformIdentity() springTransform {
	return springTransform{
		rot:   springQuatIdentity(),
		scale: springVec3{1, 1, 1},
	}
}

func springFromMath3D(t math3d.Transform) springTransform {
	return springTransform{
		pos:   springVec3{float64(t.Pos.X), float64(t.Pos.Y), float64(t.Pos.Z)},
		rot:   springQuat{float64(t.Rot.X), float64(t.Rot.Y), float64(t.Rot.Z), float64(t.Rot.W)}.Norm(),
		scale: springVec3{float64(t.Scale.X), float64(t.Scale.Y), float64(t.Scale.Z)},
	}
}

func (a springTransform) Mul(b springTransform) springTransform {
	scaled := springVec3{b.pos.x * a.scale.x, b.pos.y * a.scale.y, b.pos.z * a.scale.z}
	return springTransform{
		pos:   a.pos.Add(a.rot.Rotate(scaled)),
		rot:   a.rot.Mul(b.rot).Norm(),
		scale: springVec3{a.scale.x * b.scale.x, a.scale.y * b.scale.y, a.scale.z * b.scale.z},
	}
}

func (a springTransform) transformPoint(p springVec3) springVec3 {
	scaled := springVec3{p.x * a.scale.x, p.y * a.scale.y, p.z * a.scale.z}
	return a.pos.Add(a.rot.Rotate(scaled))
}
