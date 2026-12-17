package anim

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Clip NLA layering operations, blend modes and additive reference poses.
const (
	EditLayer = "layer"
	EditMix   = "mix"

	NLAModeReplace = "replace"
	NLAModeAdd     = "add"

	NLAAddRefFirst = "first"
	NLAAddRefRest  = "rest"
)

// NLAOptions configures LayerClips.
type NLAOptions struct {
	// Base names the base animation clip in the document.
	Base string
	// Overlay names the animation clip layered onto Base.
	Overlay string
	// Mode is one of NLAModes; empty means NLAModeReplace.
	Mode string
	// AddRef selects the reference pose the add, subtract and combine modes measure the overlay against: NLAAddRefFirst or NLAAddRefRest. Empty means rest for combine, as Blender measures from the rest pose, and first otherwise.
	AddRef string
	// Mask restricts the layer to a preset (upper_body, lower_body, arms, head, spine, all) or comma-separated bone names. Empty masks all bones.
	Mask string
	// MaskChildren expands explicit bone names in Mask to their hierarchy descendants.
	MaskChildren bool
	// Map maps humanoid roles to rig bone names for mask presets; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// FPS is the output sample rate in frames per second.
	FPS int
	// Offset is the start time of Overlay in seconds.
	Offset float64
	// Weight is the layer influence in [0, 1].
	Weight float64
	// EaseIn and EaseOut are smoothstep ramp durations at the start and end of the overlay span in seconds.
	EaseIn  float64
	EaseOut float64
	// Influence, when set, animates the layer influence over the output timeline in place of Weight, EaseIn and EaseOut, like Blender's animated strip influence.
	Influence []NLAInfluenceKey
	// Repeat is how many times Overlay repeats consecutively (>= 1).
	Repeat int
}

// NLAReport describes what LayerClips produced.
type NLAReport struct {
	Base        string            `json:"base"`
	Overlay     string            `json:"overlay"`
	Mode        string            `json:"mode"`
	AddRef      string            `json:"addRef,omitempty"`
	Mask        string            `json:"mask,omitempty"`
	MaskedBones []string          `json:"maskedBones,omitempty"`
	Duration    float64           `json:"duration"`
	Frames      int               `json:"frames"`
	Offset      float64           `json:"offset,omitempty"`
	Weight      float64           `json:"weight"`
	EaseIn      float64           `json:"easeIn,omitempty"`
	EaseOut     float64           `json:"easeOut,omitempty"`
	Repeat      int               `json:"repeat"`
	Influence   []NLAInfluenceKey `json:"influence,omitempty"`
	Events      []GaitEvent       `json:"events,omitempty"`
}

// ResolveBoneMask parses a mask specification (empty/"all", a humanoid preset, or comma-separated bone names) into a per-joint boolean mask and the sorted list of matched bone names in rig order.
func ResolveBoneMask(doc *gltf.Document, rig *anim3d.Rig, m *anim3d.BoneMap, mask string, includeChildren bool) ([]bool, []string, error) {
	n := rig.JointCount()
	out := make([]bool, n)
	trimmed := strings.TrimSpace(mask)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		for j := range out {
			out[j] = true
		}
		return out, rigBones(rig), nil
	}
	if m == nil {
		m = inferredBoneMap(doc, rig)
	}
	markWithChildren := func(j int) {
		out[j] = true
		if !includeChildren {
			return
		}
		for k := range n {
			if rig.IsDescendant(j, k) {
				out[k] = true
			}
		}
	}
	markRole := func(role string, expand bool) bool {
		name, ok := m.Bones[role]
		if !ok || name == "" {
			return false
		}
		j, ok := rig.BoneIndex(name)
		if !ok {
			return false
		}
		if expand {
			markWithChildren(j)
		} else {
			out[j] = true
		}
		return true
	}

	tokens := strings.Split(trimmed, ",")
	for _, raw := range tokens {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		switch strings.ToLower(tok) {
		case "all":
			for j := range out {
				out[j] = true
			}
		case "upper_body":
			var matched bool
			for _, role := range []string{"Spine", "Chest", "Neck", "Head", "LeftUpperArm", "LeftLowerArm", "LeftHand", "RightUpperArm", "RightLowerArm", "RightHand"} {
				if markRole(role, true) {
					matched = true
				}
			}
			if !matched {
				return nil, nil, errors.New("bone mask: preset \"upper_body\" matched no humanoid bones (supply -map or explicit bone names)")
			}
		case "lower_body":
			// Hips is the parent of Spine, so mark Hips itself without expanding into the upper body, and expand descendants only from the upper legs.
			matched := markRole("Hips", false)
			for _, role := range []string{"LeftUpperLeg", "RightUpperLeg"} {
				if markRole(role, true) {
					matched = true
				}
			}
			for _, role := range []string{"LeftLowerLeg", "LeftFoot", "RightLowerLeg", "RightFoot"} {
				if markRole(role, false) {
					matched = true
				}
			}
			if !matched {
				return nil, nil, errors.New("bone mask: preset \"lower_body\" matched no humanoid bones (supply -map or explicit bone names)")
			}
		case "arms":
			var matched bool
			for _, role := range []string{"LeftUpperArm", "LeftLowerArm", "LeftHand", "RightUpperArm", "RightLowerArm", "RightHand"} {
				if markRole(role, true) {
					matched = true
				}
			}
			if !matched {
				return nil, nil, errors.New("bone mask: preset \"arms\" matched no humanoid bones (supply -map or explicit bone names)")
			}
		case "head":
			var matched bool
			for _, role := range []string{"Neck", "Head"} {
				if markRole(role, true) {
					matched = true
				}
			}
			if !matched {
				return nil, nil, errors.New("bone mask: preset \"head\" matched no humanoid bones (supply -map or explicit bone names)")
			}
		case "spine":
			// Mark Spine and Chest (and any intermediate chain joints between them) without expanding into arms or head.
			matched := markRole("Spine", false)
			if markRole("Chest", false) {
				matched = true
			}
			if sName, ok1 := m.Bones["Spine"]; ok1 {
				if cName, ok2 := m.Bones["Chest"]; ok2 {
					if chain, ok := rig.Chain(sName, cName); ok {
						for _, j := range chain {
							out[j] = true
						}
					}
				}
			}
			if !matched {
				return nil, nil, errors.New("bone mask: preset \"spine\" matched no humanoid bones (supply -map or explicit bone names)")
			}
		default:
			j, ok := findRigBone(rig, m, tok)
			if !ok {
				return nil, nil, fmt.Errorf("bone mask: unknown bone or preset %q (available: %v)", tok, rigBones(rig))
			}
			markWithChildren(j)
		}
	}
	var names []string
	for j := range n {
		if out[j] {
			if name := rig.BoneName(j); name != "" {
				names = append(names, name)
			}
		}
	}
	return out, names, nil
}

func findRigBone(rig *anim3d.Rig, m *anim3d.BoneMap, name string) (int, bool) {
	if j, ok := rig.BoneIndex(name); ok {
		return j, true
	}
	for j := range rig.JointCount() {
		if strings.EqualFold(rig.BoneName(j), name) {
			return j, true
		}
	}
	if m != nil {
		for role, bone := range m.Bones {
			if strings.EqualFold(role, name) {
				if j, ok := rig.BoneIndex(bone); ok {
					return j, true
				}
			}
		}
	}
	return -1, false
}

// LayerClips composites Overlay onto Base with a Blender NLA blend mode (NLAModes), bone masking, offset, repeat and either ease-in/ease-out envelopes or an animated influence curve.
func LayerClips(doc *gltf.Document, o NLAOptions) (scene.GLBNodeAnimation, NLAReport, error) {
	mode := o.Mode
	if mode == "" {
		mode = NLAModeReplace
	}
	addRef := o.AddRef
	if addRef == "" {
		addRef = NLAAddRefFirst
		if mode == NLAModeCombine {
			addRef = NLAAddRefRest
		}
	}
	repeat := o.Repeat
	if repeat == 0 {
		repeat = 1
	}
	rep := NLAReport{
		Base:    o.Base,
		Overlay: o.Overlay,
		Mode:    mode,
		Mask:    o.Mask,
		Offset:  r6(o.Offset),
		Weight:  r6(o.Weight),
		EaseIn:  r6(o.EaseIn),
		EaseOut: r6(o.EaseOut),
		Repeat:  repeat,
	}
	if nlaUsesRef(mode) {
		rep.AddRef = addRef
	}
	if len(o.Influence) > 0 {
		rep.Influence = o.Influence
		rep.Weight = r6(nlaPeakInfluence(o.Influence))
	}
	var none scene.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip layer: fps must be positive")
	}
	if !slices.Contains(NLAModes, mode) {
		return none, rep, fmt.Errorf("clip layer: unknown mode %q (want %s)", mode, strings.Join(NLAModes, ", "))
	}
	if addRef != NLAAddRefFirst && addRef != NLAAddRefRest {
		return none, rep, fmt.Errorf("clip layer: unknown add-ref %q (want first or rest)", addRef)
	}
	if o.Weight < 0 || o.Weight > 1 || math.IsNaN(o.Weight) || math.IsInf(o.Weight, 0) {
		return none, rep, fmt.Errorf("clip layer: weight must be in [0, 1], got %g", o.Weight)
	}
	if o.Offset < 0 || math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) {
		return none, rep, fmt.Errorf("clip layer: offset must be finite and nonnegative, got %g", o.Offset)
	}
	if o.EaseIn < 0 || math.IsNaN(o.EaseIn) || math.IsInf(o.EaseIn, 0) {
		return none, rep, fmt.Errorf("clip layer: ease-in must be finite and nonnegative, got %g", o.EaseIn)
	}
	if o.EaseOut < 0 || math.IsNaN(o.EaseOut) || math.IsInf(o.EaseOut, 0) {
		return none, rep, fmt.Errorf("clip layer: ease-out must be finite and nonnegative, got %g", o.EaseOut)
	}
	if repeat < 1 {
		return none, rep, fmt.Errorf("clip layer: repeat must be at least 1, got %d", repeat)
	}
	if len(o.Influence) > 0 && (o.EaseIn > 0 || o.EaseOut > 0) {
		return none, rep, errors.New("clip layer: an influence curve replaces ease-in and ease-out")
	}
	weight := o.Weight
	if len(o.Influence) > 0 {
		weight = nlaPeakInfluence(o.Influence)
	}

	baseIdx := findAnimationIndex(doc, o.Base)
	if baseIdx < 0 {
		return none, rep, fmt.Errorf("clip layer: the model has no base clip %q (it has %v)", o.Base, availableClipNames(doc))
	}
	overIdx := findAnimationIndex(doc, o.Overlay)
	if overIdx < 0 {
		return none, rep, fmt.Errorf("clip layer: the model has no overlay clip %q (it has %v)", o.Overlay, availableClipNames(doc))
	}

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: %w", err)
	}
	rp := newRigPose(rig)
	masked, maskedNames, err := ResolveBoneMask(doc, rig, o.Map, o.Mask, o.MaskChildren)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: %w", err)
	}
	if o.Mask != "" {
		rep.MaskedBones = maskedNames
	}

	basePlayer, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = basePlayer.Play(baseIdx)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: base %q: %w", o.Base, err)
	}
	basePlayer.SetLoop(false)

	overPlayer, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = overPlayer.Play(overIdx)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: overlay %q: %w", o.Overlay, err)
	}
	overPlayer.SetLoop(false)

	baseClip, err := anim3d.ClipFromGLTF(doc, baseIdx)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: base %q: %w", o.Base, err)
	}
	overClip, err := anim3d.ClipFromGLTF(doc, overIdx)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: overlay %q: %w", o.Overlay, err)
	}

	baseDur := basePlayer.Duration().Seconds()
	overDur := overPlayer.Duration().Seconds()
	span := overDur * float64(repeat)
	dur := max(baseDur, o.Offset+span)
	if dur <= 0 {
		return none, rep, fmt.Errorf("clip layer: clips %q and %q have no length", o.Base, o.Overlay)
	}

	sampleBase := func(t float64) []math3d.Transform {
		basePlayer.Seek(time.Duration(math.Round(min(baseDur, max(0, t)) * float64(time.Second))))
		return slices.Clone(basePlayer.LocalTransforms())
	}
	sampleOver := func(t float64) []math3d.Transform {
		overPlayer.Seek(time.Duration(math.Round(min(overDur, max(0, t)) * float64(time.Second))))
		return slices.Clone(overPlayer.LocalTransforms())
	}

	var addRefPose []math3d.Transform
	if nlaUsesRef(mode) {
		if addRef == NLAAddRefRest {
			addRefPose = rp.restLocal
		} else {
			addRefPose = sampleOver(0)
		}
	}

	// overlayAt returns the overlay's local sample time and effective influence weight at output time t.
	overlayAt := func(t float64) (float64, float32) {
		if weight <= 0 {
			return 0, 0
		}
		u := t - o.Offset
		if u < -1e-9 || u > span+1e-9 {
			return 0, 0
		}
		u = min(span, max(0, u))
		env := 1.0
		w := o.Weight
		if len(o.Influence) > 0 {
			w = sampleNLAInfluence(o.Influence, t)
		}
		if o.EaseIn > 0 && u < o.EaseIn {
			env *= smoothstep(0, o.EaseIn, u)
		}
		if o.EaseOut > 0 && span-u < o.EaseOut {
			env *= smoothstep(0, o.EaseOut, span-u)
		}
		var overT float64
		if overDur > 0 {
			if u >= span-1e-9 {
				overT = overDur
			} else {
				overT = math.Mod(u, overDur)
			}
		}
		return overT, float32(w * env)
	}

	c := sampledClip{times: frameTimes(dur, o.FPS)}
	c.frames = make([][]math3d.Transform, len(c.times))
	for k, t := range c.times {
		basePose := sampleBase(t)
		overT, w := overlayAt(t)
		if w <= 0 {
			c.frames[k] = basePose
			continue
		}
		overPose := sampleOver(overT)
		out := slices.Clone(basePose)
		for j := range out {
			if !masked[j] {
				continue
			}
			b := basePose[j]
			ov := overPose[j]
			if mode == NLAModeAdd {
				ref := addRefPose[j]
				out[j].Pos = b.Pos.Add(ov.Pos.Sub(ref.Pos).Scale(w))
				out[j].Scale = b.Scale.Add(ov.Scale.Sub(ref.Scale).Scale(w))
				delta := ov.Rot.Norm().Mul(ref.Rot.Norm().Inverse()).Norm()
				if delta.W < 0 {
					delta = math3d.Quat{X: -delta.X, Y: -delta.Y, Z: -delta.Z, W: -delta.W}
				}
				out[j].Rot = math3d.QuatIdentity().Slerp(delta, w).Norm().Mul(b.Rot.Norm()).Norm()
			} else if mode != NLAModeReplace {
				var ref math3d.Transform
				if addRefPose != nil {
					ref = addRefPose[j]
				}
				out[j] = blendNLAExtra(mode, b, ov, ref, w)
			} else {
				out[j].Pos = b.Pos.Lerp(ov.Pos, w)
				out[j].Scale = b.Scale.Lerp(ov.Scale, w)
				bq := b.Rot.Norm()
				oq := ov.Rot.Norm()
				if bq.Dot(oq) < 0 {
					oq = math3d.Quat{X: -oq.X, Y: -oq.Y, Z: -oq.Z, W: -oq.W}
				}
				out[j].Rot = bq.Slerp(oq, w).Norm()
			}
		}
		c.frames[k] = out
	}

	an := rp.animation("", c)
	layerMorphs(&an, doc, baseIdx, overIdx, mode, addRef, c.times, baseDur, overlayAt)

	for _, ev := range baseClip.Events {
		t := float64(ev.Time)
		if t >= -1e-6 && t <= dur+1e-6 {
			an.Events = append(an.Events, scene.GLBClipEvent{
				Time:    float32(r6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	if weight > 0 {
		for r := range repeat {
			shift := o.Offset + float64(r)*overDur
			for _, ev := range overClip.Events {
				t := shift + float64(ev.Time)
				if t >= -1e-6 && t <= dur+1e-6 {
					an.Events = append(an.Events, scene.GLBClipEvent{
						Time:    float32(r6(min(dur, max(0, t)))),
						Name:    ev.Name,
						Payload: ev.Payload,
						Data:    ev.Data,
					})
				}
			}
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scene.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	rep.Duration, rep.Frames = r6(dur), len(c.times)
	return an, rep, nil
}

func layerMorphs(out *scene.GLBNodeAnimation, doc *gltf.Document, baseIdx, overIdx int, mode, addRef string, times []float64, baseDur float64, overlayAt func(float64) (float64, float32)) {
	baseAnim := &doc.Animations[baseIdx]
	overAnim := &doc.Animations[overIdx]
	var nodes []int
	for _, a := range []*gltf.Animation{baseAnim, overAnim} {
		for _, ch := range a.Channels {
			if ch.Path == gltf.PathWeights && !slices.Contains(nodes, ch.TargetNode) {
				nodes = append(nodes, ch.TargetNode)
			}
		}
	}
	for _, node := range nodes {
		rest := gltf.ResolveWeights(doc, node)
		width := len(rest)
		if width == 0 {
			continue
		}
		var ref []float32
		if nlaUsesRef(mode) {
			if addRef == NLAAddRefRest {
				ref = slices.Clone(rest)
			} else {
				var ok bool
				ref, ok = gltf.SampleMorphWeights(*overAnim, node, 0, ref)
				if !ok {
					ref = slices.Clone(rest)
				}
			}
		}
		ch := scene.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, width*len(times))}
		var a, b []float32
		for _, t := range times {
			var ok bool
			a, ok = gltf.SampleMorphWeights(*baseAnim, node, float32(min(baseDur, t)), a)
			if !ok {
				a = append(a[:0], rest...)
			}
			overT, w := overlayAt(t)
			if w > 0 {
				b, ok = gltf.SampleMorphWeights(*overAnim, node, float32(overT), b)
				if !ok {
					b = append(b[:0], rest...)
				}
				for i := range a {
					if mode == NLAModeAdd {
						a[i] += (b[i] - ref[i]) * w
					} else if mode != NLAModeReplace {
						var r float32
						if ref != nil {
							r = ref[i]
						}
						a[i] = blendNLAMorphExtra(mode, a[i], b[i], r, w)
					} else {
						a[i] = math3d.Lerp(a[i], b[i], w)
					}
				}
			}
			ch.Values = append(ch.Values, a...)
		}
		out.Channels = append(out.Channels, ch)
	}
}

func findAnimationIndex(doc *gltf.Document, name string) int {
	return slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == name })
}

func availableClipNames(doc *gltf.Document) []string {
	var have []string
	for _, a := range doc.Animations {
		if a.Name != "" && !slices.Contains(have, a.Name) {
			have = append(have, a.Name)
		}
	}
	return have
}
