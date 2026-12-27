package animcore

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Clip NLA layering operations, blend modes and additive reference poses.
const (
	EditLayer = "layer"

	NLAModeReplace = "replace"
	NLAModeAdd     = "add"

	NLAAddRefFirst = "first"
	NLAAddRefRest  = "rest"
	// NLAAddRefDelta takes the overlay as a delta already, as kiln animadd extracts one: nothing is subtracted from it, its scales are factors and what it does not key adds nothing.
	NLAAddRefDelta = "delta"

	// NLAMaxWeight is the highest influence of an additive layer, which may exaggerate its overlay.
	NLAMaxWeight = 2.0
)

// NLAOptions configures LayerClips.
type NLAOptions struct {
	// Base names the base animation clip in the document.
	Base string
	// Overlay names the animation clip layered onto Base.
	Overlay string
	// Mode is one of NLAModes; empty means NLAModeReplace.
	Mode string
	// AddRef selects the reference pose the add, subtract and combine modes measure the overlay against: NLAAddRefFirst, NLAAddRefRest or, for add, NLAAddRefDelta. Empty means rest for combine, as Blender measures from the rest pose, and first otherwise.
	AddRef string
	// Mask restricts the layer to a preset (upper_body, lower_body, arms, head, spine, all) or comma-separated bone names or globs of node names. Empty masks all bones.
	Mask string
	// MaskChildren expands explicit bone names in Mask, but no glob, to their hierarchy descendants.
	MaskChildren bool
	// Map maps humanoid roles to rig bone names for mask presets; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// FPS is the output sample rate in frames per second.
	FPS int
	// Offset is the start time of Overlay in seconds.
	Offset float64
	// Weight is the layer influence in [0, 1], or up to NLAMaxWeight for the add mode.
	Weight float64
	// EaseIn and EaseOut are smoothstep ramp durations at the start and end of the overlay span in seconds.
	EaseIn  float64
	EaseOut float64
	// Influence, when set, animates the layer influence over the output timeline in place of Weight, EaseIn and EaseOut, like Blender's animated strip influence.
	Influence []NLAInfluenceKey
	// Repeat is how many times Overlay repeats consecutively (>= 1).
	Repeat int
	// Loop repeats Overlay, in place of Repeat, until Base ends, cutting its last cycle there.
	Loop bool
	// Hold keeps the overlay's last pose in force from its end to Base's, instead of handing back to Base.
	Hold bool
	// BaseEventsOnly leaves the overlay's clip events out of the result.
	BaseEventsOnly bool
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
	Loop        bool              `json:"loop,omitempty"`
	Hold        bool              `json:"hold,omitempty"`
	Influence   []NLAInfluenceKey `json:"influence,omitempty"`
	Events      []GaitEvent       `json:"events,omitempty"`
}

// MaskGlobs returns the node globs of a mask, its entries with * or ?.
func MaskGlobs(mask string) []string {
	return slices.DeleteFunc(SplitJoints(mask), func(p string) bool { return !strings.ContainsAny(p, "*?") })
}

// ResolveBoneMask parses a mask specification (empty/"all", a humanoid preset, or comma-separated bone names, which includeChildren expands to their descendants, or MatchJoint globs, which take the nodes they match alone) into a per-joint boolean mask and the sorted list of matched bone names in rig order.
func ResolveBoneMask(doc *gltf.Document, rig *anim3d.Rig, m *anim3d.BoneMap, mask string, includeChildren bool) ([]bool, []string, error) {
	n := rig.JointCount()
	out := make([]bool, n)
	trimmed := strings.TrimSpace(mask)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		for j := range out {
			out[j] = true
		}
		return out, RigBones(rig), nil
	}
	if m == nil {
		m = InferredBoneMap(doc, rig)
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
		if strings.ContainsAny(tok, "*?") {
			matched := false
			for j := range out {
				if name := rig.BoneName(j); name != "" && MatchJoint(tok, name) {
					out[j], matched = true, true
				}
			}
			if !matched {
				return nil, nil, fmt.Errorf("bone mask: no node matches %q (available: %v)", tok, RigBones(rig))
			}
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
			j, ok := FindRigBone(rig, m, tok)
			if !ok {
				return nil, nil, fmt.Errorf("bone mask: unknown bone or preset %q (available: %v)", tok, RigBones(rig))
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

func FindRigBone(rig *anim3d.Rig, m *anim3d.BoneMap, name string) (int, bool) {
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

func LayerMorphs(out *scenecore4.GLBNodeAnimation, doc *gltf.Document, baseIdx, overIdx int, mode, addRef string, globs []string, times []float64, baseDur float64, overlayAt func(float64) (float64, float32)) {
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
		// A mask of globs names mesh nodes too; presets and bone names say nothing of them, so their weights always layer.
		layered := len(globs) == 0 || MatchAnyJoint(globs, doc.Nodes[node].Name)
		var ref []float32
		if NlaUsesRef(mode) {
			if addRef == NLAAddRefDelta {
				ref = make([]float32, width)
			} else if addRef == NLAAddRefRest {
				ref = slices.Clone(rest)
			} else {
				var ok bool
				ref, ok = gltf.SampleMorphWeights(*overAnim, node, 0, ref)
				if !ok {
					ref = slices.Clone(rest)
				}
			}
		}
		ch := scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, width*len(times))}
		var a, b []float32
		for _, t := range times {
			var ok bool
			a, ok = gltf.SampleMorphWeights(*baseAnim, node, float32(min(baseDur, t)), a)
			if !ok {
				a = append(a[:0], rest...)
			}
			overT, w := overlayAt(t)
			if w > 0 && layered {
				b, ok = gltf.SampleMorphWeights(*overAnim, node, float32(overT), b)
				if !ok && addRef == NLAAddRefDelta {
					b = append(b[:0], ref...)
				} else if !ok {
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

func FindAnimationIndex(doc *gltf.Document, name string) int {
	return slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == name })
}

// FindClipIndex returns the index of the clip selector names: a clip of that exact name, or else a 0-based clip index; -1 when it names neither.
func FindClipIndex(doc *gltf.Document, selector string) int {
	if idx := FindAnimationIndex(doc, selector); idx >= 0 {
		return idx
	}
	if idx, err := strconv.Atoi(selector); err == nil && idx >= 0 && idx < len(doc.Animations) {
		return idx
	}
	return -1
}

// ClipSelectorName returns the name of the clip selector picks in doc (FindClipIndex), for code that goes on by name; selector itself when it picks none or the name is empty or another clip's too.
func ClipSelectorName(doc *gltf.Document, selector string) string {
	if ai := FindClipIndex(doc, selector); ai >= 0 {
		if name := doc.Animations[ai].Name; name != "" && FindAnimationIndex(doc, name) == ai && !slices.ContainsFunc(doc.Animations[ai+1:], func(a gltf.Animation) bool { return a.Name == name }) {
			return name
		}
	}
	return selector
}

// ClipNames returns the names of doc's clips in file order, empty for an unnamed one, for animclipsel.
func ClipNames(doc *gltf.Document) []string {
	names := make([]string, len(doc.Animations))
	for i, a := range doc.Animations {
		names[i] = a.Name
	}
	return names
}

// OneClip returns the index of the clip selector names in doc, by name or 0-based index, or of its only clip when selector is empty, for a command that acts on one clip (animclipsel.One); -1 and no error when doc has no clips.
func OneClip(doc *gltf.Document, selector string) (int, error) {
	return animclipsel.One(ClipNames(doc), selector)
}

func AvailableClipNames(doc *gltf.Document) []string {
	var have []string
	for _, a := range doc.Animations {
		if a.Name != "" && !slices.Contains(have, a.Name) {
			have = append(have, a.Name)
		}
	}
	return have
}
