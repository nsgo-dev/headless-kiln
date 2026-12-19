package animbvh

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// EditTween is the clip operation for pose-to-pose keyframe tweening.
const EditTween = "tween"

// Supported Blender easing curve families and directions.
const (
	EaseDirIn    = "in"
	EaseDirOut   = "out"
	EaseDirInOut = "in-out"
)

// ParseEase parses a Blender easing specification such as "linear", "step", "constant",
// "cubic" (defaults to "in-out"), "cubic-in", "back-out", "expo-out", or "quad-in-out".
// An empty string defaults to ("linear", "in-out").
func ParseEase(spec string) (curve, dir string, err error) {
	s := strings.ToLower(strings.TrimSpace(spec))
	if s == "" {
		return "linear", EaseDirInOut, nil
	}
	s = strings.ReplaceAll(s, "_", "-")

	dir = EaseDirInOut
	switch {
	case strings.HasSuffix(s, "-in-out"):
		dir = EaseDirInOut
		s = strings.TrimSuffix(s, "-in-out")
	case strings.HasSuffix(s, "-inout"):
		dir = EaseDirInOut
		s = strings.TrimSuffix(s, "-inout")
	case strings.HasSuffix(s, "-out"):
		dir = EaseDirOut
		s = strings.TrimSuffix(s, "-out")
	case strings.HasSuffix(s, "-in"):
		dir = EaseDirIn
		s = strings.TrimSuffix(s, "-in")
	}

	switch s {
	case "linear", "step", "constant",
		"sine", "quad", "cubic", "quart", "quint",
		"expo", "circ", "back", "bounce", "elastic":
		return s, dir, nil
	default:
		return "", "", fmt.Errorf("unknown easing curve %q (want linear, step, constant, sine, quad, cubic, quart, quint, expo, circ, back, bounce, elastic with optional -in, -out, -in-out)", spec)
	}
}

// EvalEase evaluates a named Blender easing curve at normalized time t in [0, 1].
func EvalEase(spec string, t float64) (float64, error) {
	curve, dir, err := ParseEase(spec)
	if err != nil {
		return 0, err
	}
	return EvalEaseCurve(curve, dir, t)
}

// EvalEaseCurve evaluates the given Blender easing curve family and direction at normalized time t.
func EvalEaseCurve(curve, dir string, t float64) (float64, error) {
	if math.IsNaN(t) || math.IsInf(t, 0) {
		return 0, fmt.Errorf("ease time must be finite, got %g", t)
	}
	if dir == "" {
		dir = EaseDirInOut
	}
	if dir != EaseDirIn && dir != EaseDirOut && dir != EaseDirInOut {
		return 0, fmt.Errorf("unknown easing direction %q (want in, out, or in-out)", dir)
	}

	switch curve {
	case "step", "constant":
		if t >= 1 {
			return 1, nil
		}
		return 0, nil
	case "linear":
		if t <= 0 {
			return 0, nil
		}
		if t >= 1 {
			return 1, nil
		}
		return t, nil
	}

	if t <= 0 {
		return 0, nil
	}
	if t >= 1 {
		return 1, nil
	}

	switch curve {
	case "sine":
		switch dir {
		case EaseDirIn:
			return 1 - math.Cos(t*math.Pi/2), nil
		case EaseDirOut:
			return math.Sin(t * math.Pi / 2), nil
		default:
			return 0.5 * (1 - math.Cos(math.Pi*t)), nil
		}
	case "quad":
		return evalPolyEase(t, 2, dir), nil
	case "cubic":
		return evalPolyEase(t, 3, dir), nil
	case "quart":
		return evalPolyEase(t, 4, dir), nil
	case "quint":
		return evalPolyEase(t, 5, dir), nil
	case "expo":
		switch dir {
		case EaseDirIn:
			return math.Pow(2, 10*(t-1)), nil
		case EaseDirOut:
			return 1 - math.Pow(2, -10*t), nil
		default:
			if t < 0.5 {
				return 0.5 * math.Pow(2, 20*t-10), nil
			}
			return 1 - 0.5*math.Pow(2, -20*t+10), nil
		}
	case "circ":
		switch dir {
		case EaseDirIn:
			return 1 - math.Sqrt(max(0, 1-t*t)), nil
		case EaseDirOut:
			u := t - 1
			return math.Sqrt(max(0, 1-u*u)), nil
		default:
			if t < 0.5 {
				return 0.5 * (1 - math.Sqrt(max(0, 1-4*t*t))), nil
			}
			u := 2*t - 2
			return 0.5 * (math.Sqrt(max(0, 1-u*u)) + 1), nil
		}
	case "back":
		const s = 1.70158
		switch dir {
		case EaseDirIn:
			return t * t * ((s+1)*t - s), nil
		case EaseDirOut:
			u := t - 1
			return u*u*((s+1)*u+s) + 1, nil
		default:
			const s2 = s * 1.525
			if t < 0.5 {
				u := 2 * t
				return 0.5 * (u * u * ((s2+1)*u - s2)), nil
			}
			u := 2*t - 2
			return 0.5 * (u*u*((s2+1)*u+s2) + 2), nil
		}
	case "bounce":
		switch dir {
		case EaseDirIn:
			return 1 - bounceOut(1-t), nil
		case EaseDirOut:
			return bounceOut(t), nil
		default:
			if t < 0.5 {
				return 0.5 * (1 - bounceOut(1-2*t)), nil
			}
			return 0.5 * (1 + bounceOut(2*t-1)), nil
		}
	case "elastic":
		switch dir {
		case EaseDirIn:
			const p = 0.3
			const s = p / 4
			u := t - 1
			return -(math.Pow(2, 10*u) * math.Sin((u-s)*(2*math.Pi)/p)), nil
		case EaseDirOut:
			const p = 0.3
			const s = p / 4
			return math.Pow(2, -10*t)*math.Sin((t-s)*(2*math.Pi)/p) + 1, nil
		default:
			const p = 0.45
			const s = p / 4
			u := 2*t - 1
			if u < 0 {
				return -0.5 * (math.Pow(2, 10*u) * math.Sin((u-s)*(2*math.Pi)/p)), nil
			}
			return 0.5*(math.Pow(2, -10*u)*math.Sin((u-s)*(2*math.Pi)/p)) + 1, nil
		}
	default:
		return 0, fmt.Errorf("unknown easing curve %q", curve)
	}
}

func evalPolyEase(t float64, power int, dir string) float64 {
	pow := func(x float64) float64 {
		r := 1.0
		for range power {
			r *= x
		}
		return r
	}
	switch dir {
	case EaseDirIn:
		return pow(t)
	case EaseDirOut:
		return 1 - pow(1-t)
	default:
		if t < 0.5 {
			return 0.5 * pow(2*t)
		}
		return 1 - 0.5*pow(2*(1-t))
	}
}

func bounceOut(t float64) float64 {
	const n1 = 7.5625
	const d1 = 2.75
	switch {
	case t < 1/d1:
		return n1 * t * t
	case t < 2/d1:
		u := t - 1.5/d1
		return n1*u*u + 0.75
	case t < 2.5/d1:
		u := t - 2.25/d1
		return n1*u*u + 0.9375
	default:
		u := t - 2.625/d1
		return n1*u*u + 0.984375
	}
}

// slerpUnclamped interpolates between unit quaternions qa and qb by factor u,
// supporting extrapolation when u < 0 or u > 1 (e.g. for back and elastic easing or envelope > 1).
func slerpUnclamped(qa, qb math3d.Quat, u float64) math3d.Quat {
	qa = qa.Norm()
	qb = qb.Norm()
	if qa.Dot(qb) < 0 {
		qb = math3d.Quat{X: -qb.X, Y: -qb.Y, Z: -qb.Z, W: -qb.W}
	}
	if u == 0 {
		return qa
	}
	if u == 1 {
		return qb
	}
	rel := qa.Inverse().Mul(qb).Norm()
	if rel.W < 0 {
		rel = math3d.Quat{X: -rel.X, Y: -rel.Y, Z: -rel.Z, W: -rel.W}
	}
	vlen := math.Sqrt(float64(rel.X)*float64(rel.X) + float64(rel.Y)*float64(rel.Y) + float64(rel.Z)*float64(rel.Z))
	if vlen < 1e-7 {
		return qa
	}
	angle := 2.0 * math.Atan2(vlen, float64(rel.W))
	axis := math3d.Vec3{
		X: float32(float64(rel.X) / vlen),
		Y: float32(float64(rel.Y) / vlen),
		Z: float32(float64(rel.Z) / vlen),
	}
	return qa.Mul(math3d.QuatFromAxisAngle(axis, float32(angle*u))).Norm()
}

// TweenSpec is the declarative YAML specification for pose-to-pose clip authoring.
type TweenSpec struct {
	Name string     `yaml:"name,omitempty" json:"name,omitempty"`
	FPS  int        `yaml:"fps,omitempty" json:"fps,omitempty"`
	Keys []TweenKey `yaml:"keys" json:"keys"`
}

// TweenKey defines one pose keyframe on the tween timeline.
type TweenKey struct {
	// T is the keyframe time in seconds (non-negative, non-decreasing).
	T float64 `yaml:"t" json:"t"`
	// Hold optionally holds this keyframe's pose for Hold seconds before transitioning to the next key.
	Hold float64 `yaml:"hold,omitempty" json:"hold,omitempty"`
	// Pose is an optional path to a *.pose.yaml file (resolved relative to BaseDir).
	Pose string `yaml:"pose,omitempty" json:"pose,omitempty"`
	// Bones supplies optional inline per-bone local transforms (same fields as *.pose.yaml).
	// When combined with Pose, inline Bones override the loaded pose for those bones.
	Bones map[string]scenelod.BonePose `yaml:"bones,omitempty" json:"bones,omitempty"`
	// Morph sets optional morph target weights (target name -> weight) at this keyframe.
	Morph map[string]float64 `yaml:"morph,omitempty" json:"morph,omitempty"`
	// Ease names the Blender easing curve for the transition from this key to the next key (default: linear).
	Ease string `yaml:"ease,omitempty" json:"ease,omitempty"`
	// Event is an optional named clip event emitted at time T.
	Event string `yaml:"event,omitempty" json:"event,omitempty"`
	// EventPayload is an optional payload string attached to Event.
	EventPayload string `yaml:"event_payload,omitempty" json:"eventPayload,omitempty"`
}

// TweenOptions configures BuildTweenClip.
type TweenOptions struct {
	Spec    *TweenSpec
	BaseDir string
	Map     *anim3d.BoneMap
	// FPS overrides Spec.FPS when > 0; if both are <= 0, defaults to 30.
	FPS int
}

// TweenReport describes what BuildTweenClip generated.
type TweenReport struct {
	Name        string               `json:"name,omitempty"`
	Keys        int                  `json:"keys"`
	Duration    float64              `json:"duration"`
	Frames      int                  `json:"frames"`
	FPS         int                  `json:"fps"`
	MorphTracks int                  `json:"morphTracks,omitempty"`
	Events      []animcore.GaitEvent `json:"events,omitempty"`
}

// ParseTweenSpec decodes a pose-to-pose tween YAML specification strictly.
func ParseTweenSpec(data []byte) (*TweenSpec, error) {
	var spec TweenSpec
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil {
		return nil, fmt.Errorf("parse tween spec: %w", err)
	}
	if err := validateTweenSpec(&spec); err != nil {
		return nil, err
	}
	return &spec, nil
}

func validateTweenSpec(spec *TweenSpec) error {
	if spec == nil || len(spec.Keys) == 0 {
		return errors.New("clip tween: spec must contain at least one keyframe")
	}
	if spec.FPS < 0 || spec.FPS > 240 {
		return fmt.Errorf("clip tween: fps must be 0..240, got %d", spec.FPS)
	}
	for i, k := range spec.Keys {
		if math.IsNaN(k.T) || math.IsInf(k.T, 0) || k.T < 0 {
			return fmt.Errorf("clip tween: key %d time t must be finite and >= 0, got %g", i, k.T)
		}
		if math.IsNaN(k.Hold) || math.IsInf(k.Hold, 0) || k.Hold < 0 {
			return fmt.Errorf("clip tween: key %d hold must be finite and >= 0, got %g", i, k.Hold)
		}
		if i > 0 {
			prev := spec.Keys[i-1]
			if k.T < prev.T {
				return fmt.Errorf("clip tween: key %d time %g is earlier than key %d time %g", i, k.T, i-1, prev.T)
			}
			if prev.T+prev.Hold > k.T+1e-9 {
				return fmt.Errorf("clip tween: key %d hold (%g + %g) extends past key %d time %g", i-1, prev.T, prev.Hold, i, k.T)
			}
		}
		if _, _, err := ParseEase(k.Ease); err != nil {
			return fmt.Errorf("clip tween: key %d: %w", i, err)
		}
		for bname, bp := range k.Bones {
			if err := validateTweenBonePose(i, bname, bp); err != nil {
				return err
			}
		}
		for mname, w := range k.Morph {
			if math.IsNaN(w) || math.IsInf(w, 0) {
				return fmt.Errorf("clip tween: key %d morph %q has non-finite weight", i, mname)
			}
		}
	}
	last := spec.Keys[len(spec.Keys)-1]
	dur := last.T + last.Hold
	if dur <= 0 {
		return errors.New("clip tween: total clip duration must be > 0 (add keyframes with t > 0 or hold > 0)")
	}
	return nil
}

func validateTweenBonePose(keyIdx int, bone string, bp scenelod.BonePose) error {
	if bp.Translation != nil {
		for _, v := range bp.Translation {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("clip tween: key %d bone %q has non-finite translation", keyIdx, bone)
			}
		}
	}
	if bp.Rotation != nil {
		for _, v := range bp.Rotation {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("clip tween: key %d bone %q has non-finite rotation", keyIdx, bone)
			}
		}
	}
	if bp.Quaternion != nil {
		var n2 float64
		for _, v := range bp.Quaternion {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("clip tween: key %d bone %q has non-finite quaternion", keyIdx, bone)
			}
			n2 += v * v
		}
		if n2 < 1e-12 {
			return fmt.Errorf("clip tween: key %d bone %q has zero-length quaternion", keyIdx, bone)
		}
	}
	if bp.Scale != nil {
		for _, v := range bp.Scale {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("clip tween: key %d bone %q has non-finite scale", keyIdx, bone)
			}
		}
	}
	return nil
}

// BuildTweenClip evaluates a declarative pose-to-pose TweenSpec on doc using Blender easing curves,
// optional hold durations, morph target keyframes and named clip events.
func BuildTweenClip(doc *gltf.Document, o TweenOptions) (scenecore4.GLBNodeAnimation, TweenReport, error) {
	var none scenecore4.GLBNodeAnimation
	var rep TweenReport
	if err := validateTweenSpec(o.Spec); err != nil {
		return none, rep, err
	}
	spec := o.Spec
	fps := o.FPS
	if fps <= 0 {
		fps = spec.FPS
	}
	if fps <= 0 {
		fps = 30
	}
	if fps > 240 {
		return none, rep, fmt.Errorf("clip tween: fps must be 1..240, got %d", fps)
	}

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip tween: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	bm := o.Map
	if bm == nil {
		bm = animcore.InferredBoneMap(doc, rig)
	}

	// Resolve each keyframe's full local skeleton pose and easing curve.
	type resolvedKey struct {
		t      float64
		hold   float64
		curve  string
		dir    string
		locals []math3d.Transform
		morphs map[int][]float32
	}

	// Collect all referenced morph target names and map them to (node, column).
	type morphTargetLoc struct {
		node int
		col  int
	}
	morphLocs := make(map[string][]morphTargetLoc)
	var morphNodes []int
	for _, k := range spec.Keys {
		for mname := range k.Morph {
			if _, seen := morphLocs[mname]; seen {
				continue
			}
			var locs []morphTargetLoc
			for node, n := range doc.Nodes {
				if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
					continue
				}
				col := slices.Index(doc.Meshes[n.Mesh].MorphTargetNames(), mname)
				if col < 0 {
					continue
				}
				rest := gltf.ResolveWeights(doc, node)
				if col >= len(rest) {
					return none, rep, fmt.Errorf("clip tween: node %d has no weights for morph target %q", node, mname)
				}
				locs = append(locs, morphTargetLoc{node: node, col: col})
				if !slices.Contains(morphNodes, node) {
					morphNodes = append(morphNodes, node)
				}
			}
			if len(locs) == 0 {
				return none, rep, fmt.Errorf("clip tween: rig has no morph target %q", mname)
			}
			morphLocs[mname] = locs
		}
	}
	slices.Sort(morphNodes)

	poseCache := make(map[string]*scenelod.PoseAsset)
	keys := make([]resolvedKey, len(spec.Keys))
	for i, k := range spec.Keys {
		curve, dir, err := ParseEase(k.Ease)
		if err != nil {
			return none, rep, fmt.Errorf("clip tween: key %d: %w", i, err)
		}
		locals := slices.Clone(rp.RestLocal)

		if k.Pose != "" {
			pPath := k.Pose
			if !filepath.IsAbs(pPath) && o.BaseDir != "" {
				pPath = filepath.Join(o.BaseDir, pPath)
			}
			pa, ok := poseCache[pPath]
			if !ok {
				raw, err := os.ReadFile(pPath)
				if err != nil {
					return none, rep, fmt.Errorf("clip tween: key %d pose %q: %w", i, k.Pose, err)
				}
				pa, err = scenelod.UnmarshalPoseYAML(raw)
				if err != nil {
					return none, rep, fmt.Errorf("clip tween: key %d pose %q: %w", i, k.Pose, err)
				}
				poseCache[pPath] = pa
			}
			for bname, bp := range pa.Bones {
				if j, ok := animcore.FindRigBone(rig, bm, bname); ok {
					locals[j] = applyBonePoseToRest(rp.RestLocal[j], bp)
				}
			}
		}

		// Inline bone overrides.
		if len(k.Bones) > 0 {
			boneNames := make([]string, 0, len(k.Bones))
			for bname := range k.Bones {
				boneNames = append(boneNames, bname)
			}
			slices.Sort(boneNames)
			for _, bname := range boneNames {
				j, ok := animcore.FindRigBone(rig, bm, bname)
				if !ok {
					return none, rep, fmt.Errorf("clip tween: key %d: unknown bone %q (available: %v)", i, bname, animcore.RigBones(rig))
				}
				locals[j] = applyBonePoseToRest(locals[j], k.Bones[bname])
			}
		}

		var kmorphs map[int][]float32
		if len(morphNodes) > 0 {
			kmorphs = make(map[int][]float32, len(morphNodes))
			for _, node := range morphNodes {
				kmorphs[node] = slices.Clone(gltf.ResolveWeights(doc, node))
			}
			for mname, w := range k.Morph {
				for _, loc := range morphLocs[mname] {
					kmorphs[loc.node][loc.col] = float32(w)
				}
			}
		}

		keys[i] = resolvedKey{
			t:      k.T,
			hold:   k.Hold,
			curve:  curve,
			dir:    dir,
			locals: locals,
			morphs: kmorphs,
		}
	}

	dur := keys[len(keys)-1].t + keys[len(keys)-1].hold
	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, fps)}
	c.Frames = make([][]math3d.Transform, len(c.Times))

	// segmentAt maps clip time t to the bracketing key indices (a, b) and eased factor u.
	segmentAt := func(t float64) (int, int, float64) {
		n := len(keys)
		if t <= keys[0].t {
			return 0, 0, 0
		}
		if t >= keys[n-1].t {
			return n - 1, n - 1, 0
		}
		// Find last key with keys[idx].t <= t.
		idx := 0
		for idx+1 < n && keys[idx+1].t <= t+1e-9 {
			idx++
		}
		if idx >= n-1 {
			return n - 1, n - 1, 0
		}
		startT := keys[idx].t + keys[idx].hold
		endT := keys[idx+1].t
		if t <= startT+1e-9 || endT <= startT+1e-9 {
			return idx, idx, 0
		}
		rawU := (t - startT) / (endT - startT)
		u, _ := EvalEaseCurve(keys[idx].curve, keys[idx].dir, rawU)
		return idx, idx + 1, u
	}

	for fIdx, t := range c.Times {
		a, b, u := segmentAt(t)
		if a == b || u == 0 {
			c.Frames[fIdx] = slices.Clone(keys[a].locals)
			continue
		}
		if u == 1 {
			c.Frames[fIdx] = slices.Clone(keys[b].locals)
			continue
		}
		ka := keys[a].locals
		kb := keys[b].locals
		row := make([]math3d.Transform, len(ka))
		uf := float32(u)
		for j := range ka {
			row[j] = math3d.Transform{
				Pos:   ka[j].Pos.Add(kb[j].Pos.Sub(ka[j].Pos).Scale(uf)),
				Rot:   slerpUnclamped(ka[j].Rot, kb[j].Rot, u),
				Scale: ka[j].Scale.Add(kb[j].Scale.Sub(ka[j].Scale).Scale(uf)),
			}
		}
		c.Frames[fIdx] = row
	}

	an := rp.Animation(spec.Name, c)

	// Emit morph weight channels if any morph keyframes were authored.
	for _, node := range morphNodes {
		width := len(keys[0].morphs[node])
		ch := scenecore2.GLBNodeChannel{
			Node:   node,
			Path:   "weights",
			Values: make([]float32, 0, width*len(c.Times)),
		}
		for _, t := range c.Times {
			a, b, u := segmentAt(t)
			wa := keys[a].morphs[node]
			if a == b || u == 0 {
				ch.Values = append(ch.Values, wa...)
				continue
			}
			wb := keys[b].morphs[node]
			if u == 1 {
				ch.Values = append(ch.Values, wb...)
				continue
			}
			uf := float32(u)
			for m := range width {
				ch.Values = append(ch.Values, wa[m]+(wb[m]-wa[m])*uf)
			}
		}
		an.Channels = append(an.Channels, ch)
	}

	// Emit named clip events.
	for _, k := range spec.Keys {
		if k.Event != "" {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(k.T)),
				Name:    k.Event,
				Payload: k.EventPayload,
			})
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scenecore2.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, animcore.GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}

	rep.Name = spec.Name
	rep.Keys = len(spec.Keys)
	rep.Duration = animcore.R6(dur)
	rep.Frames = len(c.Times)
	rep.FPS = fps
	rep.MorphTracks = len(morphLocs)
	return an, rep, nil
}

func applyBonePoseToRest(base math3d.Transform, bp scenelod.BonePose) math3d.Transform {
	out := base
	if bp.Translation != nil {
		out.Pos = math3d.Vec3{
			X: float32(bp.Translation[0]),
			Y: float32(bp.Translation[1]),
			Z: float32(bp.Translation[2]),
		}
	}
	if bp.Quaternion != nil {
		out.Rot = math3d.Quat{
			X: float32(bp.Quaternion[0]),
			Y: float32(bp.Quaternion[1]),
			Z: float32(bp.Quaternion[2]),
			W: float32(bp.Quaternion[3]),
		}.Norm()
	} else if bp.Rotation != nil {
		const deg2rad = math.Pi / 180.0
		out.Rot = math3d.QuatFromEulerXYZ(
			float32(bp.Rotation[0]*deg2rad),
			float32(bp.Rotation[1]*deg2rad),
			float32(bp.Rotation[2]*deg2rad),
		).Norm()
	}
	if bp.Scale != nil {
		out.Scale = math3d.Vec3{
			X: float32(bp.Scale[0]),
			Y: float32(bp.Scale[1]),
			Z: float32(bp.Scale[2]),
		}
	}
	return out
}
