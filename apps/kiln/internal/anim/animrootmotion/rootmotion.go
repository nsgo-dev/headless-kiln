package animrootmotion

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Clip operations and modes for root-motion extraction and speed-curve remapping.
const (
	EditRootMotion = "rootmotion"
	EditSpeedCurve = "speedcurve"

	RootMotionInPlace = "in-place"
	RootMotionExtract = "extract"

	SpeedCurveEaseIn    = "ease-in"
	SpeedCurveEaseOut   = "ease-out"
	SpeedCurveEaseInOut = "ease-in-out"
	SpeedCurveHitstop   = "hitstop"
	SpeedCurveCustom    = "custom"
)

// RootMotionOptions configures ExtractRootMotion.
type RootMotionOptions struct {
	// Clip names the animation clip in the document.
	Clip string
	// Mode is RootMotionInPlace (default) or RootMotionExtract.
	Mode string
	// BakeYaw strips or extracts Y-axis yaw rotation in addition to horizontal XZ translation.
	BakeYaw bool
	// RootBone names the target root bone for RootMotionExtract (default "Root").
	RootBone string
	// FixFlips unwraps any 180/360-degree quaternion hemisphere flips across consecutive frames.
	FixFlips bool
	// Map maps humanoid roles to rig bone names; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// FPS is the output sample rate in frames per second.
	FPS int
}

// RootMotionReport describes what ExtractRootMotion produced.
type RootMotionReport struct {
	Source         string               `json:"source"`
	Mode           string               `json:"mode"`
	HipsBone       string               `json:"hipsBone"`
	RootBone       string               `json:"rootBone,omitempty"`
	RootCreated    bool                 `json:"rootCreated,omitempty"`
	BakeYaw        bool                 `json:"bakeYaw,omitempty"`
	FixFlips       bool                 `json:"fixFlips,omitempty"`
	FlipsFixed     int                  `json:"flipsFixed,omitempty"`
	Duration       float64              `json:"duration"`
	Frames         int                  `json:"frames"`
	Displacement   [3]float64           `json:"displacement"`
	PeakHorizSpeed float64              `json:"peakHorizSpeed"`
	AvgSpeed       float64              `json:"avgSpeed"`
	YawDeltaDeg    float64              `json:"yawDeltaDeg"`
	Events         []animcore.GaitEvent `json:"events,omitempty"`
}

// SpeedCurvePoint is one normalized control point (U: output time in [0,1], S: source time in [0,1]).
type SpeedCurvePoint struct {
	U float64 `json:"u"`
	S float64 `json:"s"`
}

// SpeedCurveOptions configures ApplySpeedCurve.
type SpeedCurveOptions struct {
	// Clip names the animation clip in the document.
	Clip string
	// Curve selects the preset: ease-in, ease-out, ease-in-out, hitstop, or custom.
	Curve string
	// HitstopAt is the normalized source time in (0, 1) where the hitstop hold occurs (default 0.5).
	HitstopAt float64
	// HitstopHold is the freeze duration in seconds added at HitstopAt (default 0.15).
	HitstopHold float64
	// Points are the custom control points when Curve is SpeedCurveCustom.
	Points []SpeedCurvePoint
	// Duration optionally overrides the output clip duration in seconds (<= 0 keeps source duration, or source + HitstopHold for hitstop).
	Duration float64
	// FPS is the output sample rate in frames per second.
	FPS int
}

// SpeedCurveReport describes what ApplySpeedCurve produced.
type SpeedCurveReport struct {
	Source         string               `json:"source"`
	Curve          string               `json:"curve"`
	SourceDuration float64              `json:"sourceDuration"`
	Duration       float64              `json:"duration"`
	Frames         int                  `json:"frames"`
	HitstopAt      float64              `json:"hitstopAt,omitempty"`
	HitstopHold    float64              `json:"hitstopHold,omitempty"`
	Points         []SpeedCurvePoint    `json:"points,omitempty"`
	Events         []animcore.GaitEvent `json:"events,omitempty"`
}

// FindHipsNode resolves the hips/pelvis joint node index on doc, using boneMap, inferred humanoid roles, name matching, or falling back to the first skeleton root.
func FindHipsNode(doc *gltf.Document, m *anim3d.BoneMap) (int, string, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return -1, "", err
	}
	rp := animclipedit.NewRigPose(rig)
	hips := findHipsJoint(doc, rig, rp, m)
	if hips < 0 {
		return -1, "", errors.New("rootmotion: could not locate a hips or root bone on the rig")
	}
	return hips, rig.BoneName(hips), nil
}

func findHipsJoint(doc *gltf.Document, rig *anim3d.Rig, rp *animclipedit.RigPose, m *anim3d.BoneMap) int {
	if m == nil {
		m = animcore.InferredBoneMap(doc, rig)
	}
	if name, ok := m.Bones["Hips"]; ok && name != "" {
		if j, ok := rig.BoneIndex(name); ok {
			return j
		}
	}
	for j := range rig.JointCount() {
		low := strings.ToLower(rig.BoneName(j))
		if low == "hips" || low == "pelvis" || strings.Contains(low, "hips") || strings.Contains(low, "pelvis") {
			return j
		}
	}
	for j := range rp.Parents {
		if rp.Parents[j] < 0 {
			return j
		}
	}
	return -1
}

// EnsureGLBRootBone ensures a root node named rootName exists as an ancestor of hipsNode in glb.
// If an ancestor of hipsNode already matches rootName (case-insensitively), it returns glb unchanged with created=false.
// Otherwise it inserts a new identity node named rootName directly above hipsNode, updates scene roots / parent children / skin skeleton roots, and returns the updated GLB bytes.
func EnsureGLBRootBone(glb []byte, rootName string, hipsNode int) ([]byte, int, bool, error) {
	if rootName == "" {
		rootName = "Root"
	}
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, -1, false, errors.New("ensure root bone: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, -1, false, errors.New("ensure root bone: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, -1, false, errors.New("ensure root bone: malformed BIN chunk")
		}
		bin = append([]byte(nil), rest[8:8+bLen]...)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, -1, false, fmt.Errorf("ensure root bone: %w", err)
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, -1, false, fmt.Errorf("ensure root bone: nodes: %w", err)
		}
	}
	if hipsNode < 0 || hipsNode >= len(nodes) {
		return nil, -1, false, fmt.Errorf("ensure root bone: hips node %d out of range [0, %d)", hipsNode, len(nodes))
	}

	parentOf := make([]int, len(nodes))
	for i := range parentOf {
		parentOf[i] = -1
	}
	for i, nd := range nodes {
		if raw, ok := nd["children"]; ok {
			var kids []int
			if err := json.Unmarshal(raw, &kids); err == nil {
				for _, c := range kids {
					if c >= 0 && c < len(nodes) {
						parentOf[c] = i
					}
				}
			}
		}
	}

	// Check if an ancestor of hipsNode already matches rootName.
	for p := parentOf[hipsNode]; p >= 0; p = parentOf[p] {
		var name string
		if raw, ok := nodes[p]["name"]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		if strings.EqualFold(name, rootName) {
			return glb, p, false, nil
		}
	}

	// Insert new identity root node directly above hipsNode.
	rootIdx := len(nodes)
	nameRaw, _ := json.Marshal(rootName)
	kidsRaw, _ := json.Marshal([]int{hipsNode})
	nodes = append(nodes, map[string]json.RawMessage{
		"name":     nameRaw,
		"children": kidsRaw,
	})

	if p := parentOf[hipsNode]; p >= 0 {
		var kids []int
		if err := json.Unmarshal(nodes[p]["children"], &kids); err == nil {
			for i, c := range kids {
				if c == hipsNode {
					kids[i] = rootIdx
				}
			}
			nodes[p]["children"], _ = json.Marshal(kids)
		}
	} else if rawScenes, ok := doc["scenes"]; ok {
		var scenes []map[string]json.RawMessage
		if err := json.Unmarshal(rawScenes, &scenes); err == nil {
			for _, sc := range scenes {
				if rawRoots, ok := sc["nodes"]; ok {
					var roots []int
					if err := json.Unmarshal(rawRoots, &roots); err == nil {
						changed := false
						for i, r := range roots {
							if r == hipsNode {
								roots[i] = rootIdx
								changed = true
							}
						}
						if changed {
							sc["nodes"], _ = json.Marshal(roots)
						}
					}
				}
			}
			doc["scenes"], _ = json.Marshal(scenes)
		}
	}

	// Point skins referencing hipsNode as skeleton (or containing hipsNode without skeleton) to rootIdx so anim3d.NewRigAllSkins indexes it.
	if rawSkins, ok := doc["skins"]; ok {
		var skins []map[string]json.RawMessage
		if err := json.Unmarshal(rawSkins, &skins); err == nil {
			for _, sk := range skins {
				var joints []int
				if rawJ, ok := sk["joints"]; ok {
					_ = json.Unmarshal(rawJ, &joints)
				}
				if rawSkel, ok := sk["skeleton"]; ok {
					var skel int
					if err := json.Unmarshal(rawSkel, &skel); err == nil && skel == hipsNode {
						sk["skeleton"], _ = json.Marshal(rootIdx)
					}
				} else if slices.Contains(joints, hipsNode) {
					sk["skeleton"], _ = json.Marshal(rootIdx)
				}
			}
			doc["skins"], _ = json.Marshal(skins)
		}
	}

	doc["nodes"], _ = json.Marshal(nodes)
	outJSON, err := json.Marshal(doc)
	if err != nil {
		return nil, -1, false, fmt.Errorf("ensure root bone: marshal json: %w", err)
	}
	return packGLBBytes(outJSON, bin), rootIdx, true, nil
}

func packGLBBytes(jsonBytes, binBytes []byte) []byte {
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	for len(binBytes)%4 != 0 {
		binBytes = append(binBytes, 0)
	}
	total := 12 + 8 + len(jsonBytes)
	if len(binBytes) > 0 {
		total += 8 + len(binBytes)
	}
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jsonBytes)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jsonBytes...)
	if len(binBytes) > 0 {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(binBytes)))
		out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
		out = append(out, binBytes...)
	}
	return out
}

// ExtractRootMotion strips horizontal hips motion (in-place) or extracts it onto a dedicated root bone (extract), preserving vertical motion, morph weights and clip events.
func ExtractRootMotion(doc *gltf.Document, o RootMotionOptions) (scenecore4.GLBNodeAnimation, RootMotionReport, error) {
	mode := o.Mode
	if mode == "" {
		mode = RootMotionInPlace
	}
	rootName := o.RootBone
	if rootName == "" {
		rootName = "Root"
	}
	rep := RootMotionReport{
		Source:   o.Clip,
		Mode:     mode,
		BakeYaw:  o.BakeYaw,
		FixFlips: o.FixFlips,
	}
	var none scenecore4.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip rootmotion: fps must be positive")
	}
	if mode != RootMotionInPlace && mode != RootMotionExtract {
		return none, rep, fmt.Errorf("clip rootmotion: unknown mode %q (want in-place or extract)", mode)
	}
	ai := animcore.FindAnimationIndex(doc, o.Clip)
	if ai < 0 {
		return none, rep, fmt.Errorf("clip rootmotion: the model has no clip %q (it has %v)", o.Clip, animcore.AvailableClipNames(doc))
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip rootmotion: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	hips := findHipsJoint(doc, rig, rp, o.Map)
	if hips < 0 {
		return none, rep, errors.New("clip rootmotion: could not locate a hips or root bone on the rig")
	}
	rep.HipsBone = rig.BoneName(hips)

	rootIdx := -1
	if mode == RootMotionExtract {
		for p := rp.Parents[hips]; p >= 0; p = rp.Parents[p] {
			if strings.EqualFold(rig.BoneName(p), rootName) {
				rootIdx = p
				break
			}
		}
		if rootIdx < 0 && rp.Parents[hips] >= 0 {
			p := rp.Parents[hips]
			for rp.Parents[p] >= 0 {
				p = rp.Parents[p]
			}
			rootIdx = p
		}
		if rootIdx < 0 {
			return none, rep, fmt.Errorf("clip rootmotion: -mode extract requires a parent root bone above %q (call EnsureGLBRootBone first)", rep.HipsBone)
		}
		rep.RootBone = rig.BoneName(rootIdx)
	}

	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip rootmotion: %w", err)
	}
	player.SetLoop(false)
	srcClip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, rep, fmt.Errorf("clip rootmotion: %w", err)
	}

	dur := player.Duration().Seconds()
	if dur <= 0 {
		return none, rep, fmt.Errorf("clip rootmotion: %q has no length", o.Clip)
	}

	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, o.FPS)}
	n := len(c.Times)
	c.Frames = make([][]math3d.Transform, n)
	globals := make([][]math3d.Transform, n)
	for k, t := range c.Times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		c.Frames[k] = slices.Clone(player.LocalTransforms())
		globals[k] = rp.Globals(c.Frames[k])
	}

	// Extract unwrapped hips yaw and horizontal kinematics.
	yaws := make([]float64, n)
	var totalHorizDist, peakSpeed float64
	for k := range n {
		rawYaw := ExtractYaw(globals[k][hips].Rot)
		if k == 0 {
			yaws[0] = rawYaw
		} else {
			yaws[k] = yaws[k-1] + wrapPi(rawYaw-ExtractYaw(globals[k-1][hips].Rot))
			dp := globals[k][hips].Pos.Sub(globals[k-1][hips].Pos)
			stepDist := math.Hypot(float64(dp.X), float64(dp.Z))
			totalHorizDist += stepDist
			if dt := c.Times[k] - c.Times[k-1]; dt > 1e-9 {
				peakSpeed = max(peakSpeed, stepDist/dt)
			}
		}
	}

	p0 := globals[0][hips].Pos
	pEnd := globals[n-1][hips].Pos
	p0xz := math3d.Vec3{X: p0.X, Y: 0, Z: p0.Z}
	rep.Displacement = [3]float64{animcore.R6(float64(pEnd.X - p0.X)), 0, animcore.R6(float64(pEnd.Z - p0.Z))}
	rep.PeakHorizSpeed = animcore.R6(peakSpeed)
	rep.AvgSpeed = animcore.R6(totalHorizDist / dur)
	rep.YawDeltaDeg = animcore.R6((yaws[n-1] - yaws[0]) * 180.0 / math.Pi)

	for k := range n {
		pk := globals[k][hips].Pos
		qYaw := math3d.QuatIdentity()
		if o.BakeYaw {
			qYaw = animcore.RotY(yaws[k] - yaws[0])
		}
		if mode == RootMotionInPlace {
			newHipsG := globals[k][hips]
			newHipsG.Pos = math3d.Vec3{X: p0.X, Y: pk.Y, Z: p0.Z}
			if o.BakeYaw {
				newHipsG.Rot = qYaw.Inverse().Mul(newHipsG.Rot).Norm()
			}
			parentG := rp.ParentG(globals[k], hips)
			c.Frames[k][hips].Pos = parentG.Inverse().TransformPoint(newHipsG.Pos)
			c.Frames[k][hips].Rot = parentG.Rot.Inverse().Mul(newHipsG.Rot).Norm()
		} else {
			// Factor world horizontal motion M_k onto rootIdx while preserving exact world pose of hips and all descendants.
			mk := math3d.Transform{
				Pos:   math3d.Vec3{X: pk.X, Y: 0, Z: pk.Z}.Sub(qYaw.RotateVec3(p0xz)),
				Rot:   qYaw,
				Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
			}
			newRootG := mk.Mul(globals[0][rootIdx])
			rootParentG := rp.ParentG(globals[k], rootIdx)
			c.Frames[k][rootIdx] = rootParentG.Inverse().Mul(newRootG)
			c.Frames[k][rootIdx].Rot = c.Frames[k][rootIdx].Rot.Norm()

			gAfter := rp.Globals(c.Frames[k])
			hipsParentG := rp.ParentG(gAfter, hips)
			c.Frames[k][hips] = hipsParentG.Inverse().Mul(globals[k][hips])
			c.Frames[k][hips].Rot = c.Frames[k][hips].Rot.Norm()
		}
	}

	an := rp.Animation("", c)
	sampleMorphsAt(&an, doc, ai, c.Times, func(t float64) float64 { return t })

	if o.FixFlips {
		srcFlips := countSourceQuatFlips(doc, ai)
		outFlips := FixQuatFlips(&an)
		rep.FlipsFixed = srcFlips + outFlips
	}

	for _, ev := range srcClip.Events {
		t := float64(ev.Time)
		if t >= -1e-6 && t <= dur+1e-6 {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scenecore2.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, animcore.GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	rep.Duration, rep.Frames = animcore.R6(dur), n
	return an, rep, nil
}

// extractYaw extracts the Y-axis twist (yaw) angle in radians from q.
func ExtractYaw(q math3d.Quat) float64 {
	q = q.Norm()
	mag := math.Hypot(float64(q.Y), float64(q.W))
	if mag < 1e-6 {
		fwd := q.RotateVec3(math3d.Vec3{X: 0, Y: 0, Z: 1})
		return math.Atan2(float64(fwd.X), float64(fwd.Z))
	}
	return 2.0 * math.Atan2(float64(q.Y)/mag, float64(q.W)/mag)
}

func wrapPi(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

// ParseSpeedCurvePoints parses "u0:s0,u1:s1,..." control points in [0, 1].
func ParseSpeedCurvePoints(s string) ([]SpeedCurvePoint, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, errors.New("points must not be empty (expected u0:s0,u1:s1,...)")
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) < 2 {
		return nil, fmt.Errorf("points needs at least 2 control points, got %q", s)
	}
	pts := make([]SpeedCurvePoint, 0, len(parts))
	for i, raw := range parts {
		kv := strings.Split(strings.TrimSpace(raw), ":")
		if len(kv) != 2 {
			return nil, fmt.Errorf("points[%d]: expected u:s, got %q", i, strings.TrimSpace(raw))
		}
		u, err1 := strconv.ParseFloat(strings.TrimSpace(kv[0]), 64)
		sv, err2 := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64)
		if err1 != nil || err2 != nil || math.IsNaN(u) || math.IsInf(u, 0) || math.IsNaN(sv) || math.IsInf(sv, 0) {
			return nil, fmt.Errorf("points[%d]: invalid numbers in %q", i, strings.TrimSpace(raw))
		}
		if u < 0 || u > 1 || sv < 0 || sv > 1 {
			return nil, fmt.Errorf("points[%d]: u and s must be in [0, 1], got %g:%g", i, u, sv)
		}
		if i > 0 && u <= pts[i-1].U {
			return nil, fmt.Errorf("points[%d]: u must strictly increase (%g <= %g)", i, u, pts[i-1].U)
		}
		pts = append(pts, SpeedCurvePoint{U: u, S: sv})
	}
	if pts[0].U > 1e-9 || pts[len(pts)-1].U < 1-1e-9 {
		return nil, fmt.Errorf("points must span u from 0 to 1 (got %g to %g)", pts[0].U, pts[len(pts)-1].U)
	}
	return pts, nil
}

// ApplySpeedCurve remaps a clip's pose sampling, morph weights and event timestamps using a non-uniform speed curve.
func ApplySpeedCurve(doc *gltf.Document, o SpeedCurveOptions) (scenecore4.GLBNodeAnimation, SpeedCurveReport, error) {
	rep := SpeedCurveReport{
		Source: o.Clip,
		Curve:  o.Curve,
	}
	var none scenecore4.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip speedcurve: fps must be positive")
	}
	if o.Duration < 0 || math.IsNaN(o.Duration) || math.IsInf(o.Duration, 0) {
		return none, rep, fmt.Errorf("clip speedcurve: duration must be finite and nonnegative, got %g", o.Duration)
	}
	ai := animcore.FindAnimationIndex(doc, o.Clip)
	if ai < 0 {
		return none, rep, fmt.Errorf("clip speedcurve: the model has no clip %q (it has %v)", o.Clip, animcore.AvailableClipNames(doc))
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip speedcurve: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip speedcurve: %w", err)
	}
	player.SetLoop(false)
	srcClip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, rep, fmt.Errorf("clip speedcurve: %w", err)
	}

	srcDur := player.Duration().Seconds()
	if srcDur <= 0 {
		return none, rep, fmt.Errorf("clip speedcurve: %q has no length", o.Clip)
	}
	rep.SourceDuration = animcore.R6(srcDur)

	outDur := o.Duration
	var eval func(u float64) float64
	var inv func(s float64) float64

	switch o.Curve {
	case SpeedCurveEaseIn:
		if outDur <= 0 {
			outDur = srcDur
		}
		eval = func(u float64) float64 { return u * u }
		inv = func(s float64) float64 { return math.Sqrt(max(0, min(1, s))) }
	case SpeedCurveEaseOut:
		if outDur <= 0 {
			outDur = srcDur
		}
		eval = func(u float64) float64 {
			d := 1 - u
			return 1 - d*d
		}
		inv = func(s float64) float64 { return 1 - math.Sqrt(max(0, min(1, 1-s))) }
	case SpeedCurveEaseInOut:
		if outDur <= 0 {
			outDur = srcDur
		}
		eval = func(u float64) float64 { return u * u * (3 - 2*u) }
		inv = func(s float64) float64 {
			s = max(0, min(1, s))
			lo, hi := 0.0, 1.0
			for range 60 {
				mid := 0.5 * (lo + hi)
				if mid*mid*(3-2*mid) < s {
					lo = mid
				} else {
					hi = mid
				}
			}
			return 0.5 * (lo + hi)
		}
	case SpeedCurveHitstop:
		at := o.HitstopAt
		if at == 0 {
			at = 0.5
		}
		hold := o.HitstopHold
		if hold < 0 || math.IsNaN(hold) || math.IsInf(hold, 0) {
			return none, rep, fmt.Errorf("clip speedcurve: hitstop-hold must be finite and nonnegative, got %g", hold)
		}
		if at <= 0 || at >= 1 || math.IsNaN(at) || math.IsInf(at, 0) {
			return none, rep, fmt.Errorf("clip speedcurve: hitstop-at must be strictly between 0 and 1, got %g", at)
		}
		total := srcDur + hold
		if outDur <= 0 {
			outDur = total
		}
		uStart := (at * srcDur) / total
		uEnd := (at*srcDur + hold) / total
		rep.HitstopAt = animcore.R6(at)
		rep.HitstopHold = animcore.R6(hold)
		eval = func(u float64) float64 {
			if u <= uStart {
				return (u / uStart) * at
			}
			if u < uEnd {
				return at
			}
			return at + ((u-uEnd)/(1-uEnd))*(1-at)
		}
		inv = func(s float64) float64 {
			s = max(0, min(1, s))
			if s < at-1e-12 {
				return (s / at) * uStart
			}
			if s <= at+1e-12 {
				return uStart
			}
			return uEnd + ((s-at)/(1-at))*(1-uEnd)
		}
	case SpeedCurveCustom:
		if len(o.Points) < 2 {
			return none, rep, errors.New("clip speedcurve: -curve custom requires -points with at least 2 u:s control points")
		}
		for i, pt := range o.Points {
			if math.IsNaN(pt.U) || math.IsInf(pt.U, 0) || math.IsNaN(pt.S) || math.IsInf(pt.S, 0) || pt.U < 0 || pt.U > 1 || pt.S < 0 || pt.S > 1 {
				return none, rep, fmt.Errorf("clip speedcurve: points[%d] out of [0, 1]: %+v", i, pt)
			}
			if i > 0 && pt.U <= o.Points[i-1].U {
				return none, rep, fmt.Errorf("clip speedcurve: points[%d].U must strictly increase", i)
			}
		}
		if o.Points[0].U > 1e-9 || o.Points[len(o.Points)-1].U < 1-1e-9 {
			return none, rep, errors.New("clip speedcurve: points must span u from 0 to 1")
		}
		if outDur <= 0 {
			outDur = srcDur
		}
		pts := slices.Clone(o.Points)
		rep.Points = pts
		eval = func(u float64) float64 {
			u = max(0, min(1, u))
			for i := 0; i < len(pts)-1; i++ {
				if u <= pts[i+1].U || i == len(pts)-2 {
					du := pts[i+1].U - pts[i].U
					if du <= 0 {
						return pts[i].S
					}
					f := (u - pts[i].U) / du
					return pts[i].S + f*(pts[i+1].S-pts[i].S)
				}
			}
			return pts[len(pts)-1].S
		}
		inv = func(s float64) float64 {
			s = max(0, min(1, s))
			for i := 0; i < len(pts)-1; i++ {
				s0, s1 := pts[i].S, pts[i+1].S
				lo, hi := min(s0, s1), max(s0, s1)
				if s >= lo-1e-12 && s <= hi+1e-12 {
					if math.Abs(s1-s0) <= 1e-12 {
						return pts[i].U
					}
					f := max(0, min(1, (s-s0)/(s1-s0)))
					return pts[i].U + f*(pts[i+1].U-pts[i].U)
				}
			}
			if s <= pts[0].S {
				return pts[0].U
			}
			return pts[len(pts)-1].U
		}
	default:
		return none, rep, fmt.Errorf("clip speedcurve: unknown curve %q (want ease-in, ease-out, ease-in-out, hitstop or custom)", o.Curve)
	}

	at := func(tOut float64) float64 {
		u := max(0, min(1, tOut/outDur))
		return max(0, min(srcDur, eval(u)*srcDur))
	}

	c := animcore.SampledClip{Times: animcore.FrameTimes(outDur, o.FPS)}
	c.Frames = make([][]math3d.Transform, len(c.Times))
	for k, t := range c.Times {
		srcT := at(t)
		player.Seek(time.Duration(math.Round(srcT * float64(time.Second))))
		c.Frames[k] = slices.Clone(player.LocalTransforms())
	}

	an := rp.Animation("", c)
	sampleMorphsAt(&an, doc, ai, c.Times, at)

	for _, ev := range srcClip.Events {
		tSrc := float64(ev.Time)
		if tSrc < -1e-6 || tSrc > srcDur+1e-6 {
			continue
		}
		sEv := max(0, min(1, tSrc/srcDur))
		tOut := inv(sEv) * outDur
		an.Events = append(an.Events, scenecore2.GLBClipEvent{
			Time:    float32(animcore.R6(min(outDur, max(0, tOut)))),
			Name:    ev.Name,
			Payload: ev.Payload,
			Data:    ev.Data,
		})
	}
	slices.SortStableFunc(an.Events, func(a, b scenecore2.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, animcore.GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	rep.Duration, rep.Frames = animcore.R6(outDur), len(c.Times)
	return an, rep, nil
}

// sampleMorphsAt samples all morph weight channels from doc.Animations[ai] at source times at(t).
func sampleMorphsAt(out *scenecore4.GLBNodeAnimation, doc *gltf.Document, ai int, times []float64, at func(float64) float64) {
	src := &doc.Animations[ai]
	var nodes []int
	for _, ch := range src.Channels {
		if ch.Path == gltf.PathWeights && !slices.Contains(nodes, ch.TargetNode) {
			nodes = append(nodes, ch.TargetNode)
		}
	}
	for _, node := range nodes {
		rest := gltf.ResolveWeights(doc, node)
		width := len(rest)
		if width == 0 {
			continue
		}
		ch := scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, width*len(times))}
		var buf []float32
		for _, t := range times {
			var ok bool
			buf, ok = gltf.SampleMorphWeights(*src, node, float32(at(t)), buf)
			if !ok {
				buf = append(buf[:0], rest...)
			}
			ch.Values = append(ch.Values, buf...)
		}
		out.Channels = append(out.Channels, ch)
	}
}

// FixQuatFlips unwraps any 180/360-degree quaternion hemisphere flips across consecutive keyframes on all rotation channels of an, returning the number of flipped keyframes fixed.
func FixQuatFlips(an *scenecore4.GLBNodeAnimation) int {
	flips := 0
	for i := range an.Channels {
		ch := &an.Channels[i]
		if ch.Path != "rotation" {
			continue
		}
		if ch.Interpolation == "CUBICSPLINE" {
			n := len(ch.Values) / 12
			var prev math3d.Quat
			for k := range n {
				base := k * 12
				q := math3d.Quat{X: ch.Values[base+4], Y: ch.Values[base+5], Z: ch.Values[base+6], W: ch.Values[base+7]}.Norm()
				if k > 0 && prev.Dot(q) < 0 {
					for m := range 12 {
						ch.Values[base+m] = -ch.Values[base+m]
					}
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
					flips++
				}
				ch.Values[base+4], ch.Values[base+5], ch.Values[base+6], ch.Values[base+7] = q.X, q.Y, q.Z, q.W
				prev = q
			}
			continue
		}
		n := len(ch.Values) / 4
		var prev math3d.Quat
		for k := range n {
			q := animbvh.ReadQuat(ch.Values, k).Norm()
			if k > 0 && prev.Dot(q) < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				flips++
			}
			o := k * 4
			ch.Values[o], ch.Values[o+1], ch.Values[o+2], ch.Values[o+3] = q.X, q.Y, q.Z, q.W
			prev = q
		}
	}
	return flips
}

// countSourceQuatFlips counts consecutive quaternion hemisphere flips in doc.Animations[ai].
func countSourceQuatFlips(doc *gltf.Document, ai int) int {
	if ai < 0 || ai >= len(doc.Animations) {
		return 0
	}
	flips := 0
	for _, ch := range doc.Animations[ai].Channels {
		if ch.Path != gltf.PathRotation {
			continue
		}
		if ch.Interpolation == gltf.InterpolationCubicSpline {
			n := len(ch.Values) / 12
			var prev math3d.Quat
			for k := range n {
				base := k*12 + 4
				q := math3d.Quat{X: ch.Values[base], Y: ch.Values[base+1], Z: ch.Values[base+2], W: ch.Values[base+3]}.Norm()
				if k > 0 && prev.Dot(q) < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
					flips++
				}
				prev = q
			}
			continue
		}
		n := len(ch.Values) / 4
		var prev math3d.Quat
		for k := range n {
			q := animbvh.ReadQuat(ch.Values, k).Norm()
			if k > 0 && prev.Dot(q) < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				flips++
			}
			prev = q
		}
	}
	return flips
}
