package animcore

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// RetargetOptions configures Retarget.
type RetargetOptions struct {
	// SourceMap and TargetMap map the humanoid roles to each rig's bone names; nil uses VRM 1.0 roles with name inference for missing joints.
	SourceMap, TargetMap *anim3d.BoneMap
	// Clips names the source animations to carry over, every named one when empty.
	Clips []string
	// FPS is the rate the clips are resampled at.
	FPS int
	// BoneMap, when set, pairs source and target bones directly instead of by humanoid role, and SourceMap and TargetMap must be nil.
	BoneMap *RetargetBoneMap
	// NoRootScale moves the root as far as the source's does instead of scaling its travel by the ratio of rest root heights.
	NoRootScale bool
	// IK runs the contact pass on every written clip; a direct bone map's rigs are matched to humanoid roles for it by inference.
	IK RetargetIK
}

// RetargetBone is one humanoid role both rigs map, or with no Role one pair of a direct bone map.
type RetargetBone struct {
	Role   string `json:"role,omitempty"`
	Source string `json:"source"`
	Target string `json:"target"`
}

// RetargetClip is one animation Retarget wrote.
type RetargetClip struct {
	Name         string  `json:"name"`
	Duration     float64 `json:"duration"`
	Frames       int     `json:"frames"`
	Events       int     `json:"events,omitempty"`
	MorphTargets int     `json:"morphTargets,omitempty"`
	// FeetIK and HandsIK are what the contact pass did, present when it ran.
	FeetIK  *RetargetFeetIK  `json:"feetIK,omitempty"`
	HandsIK *RetargetHandsIK `json:"handsIK,omitempty"`
}

// RetargetDropped is a source bone whose motion Retarget could not carry over: Role is empty when the bone maps to no humanoid role, and otherwise names a role the target does not map.
type RetargetDropped struct {
	Bone string `json:"bone"`
	Role string `json:"role,omitempty"`
}

// RetargetReport says what Retarget mapped and wrote.
type RetargetReport struct {
	Bones []RetargetBone `json:"bones"`
	// Chains are the direct bone map's chains, each spread over its target chain.
	Chains []RetargetChain `json:"chains,omitempty"`
	// SourceOnly and TargetOnly are the roles only one rig maps, whose motion is lost or which keep their rest pose.
	SourceOnly []string `json:"sourceOnly,omitempty"`
	TargetOnly []string `json:"targetOnly,omitempty"`
	// Dropped lists, in source rig order, the source bones a written clip moves away from their rest pose that map to no humanoid role or to one the target does not map, whose motion is therefore lost.
	Dropped []RetargetDropped `json:"dropped,omitempty"`
	// HipScale scales the hips' travel: the target's rest hip height over the source's, or 1 when either rig maps no Hips or the scale is turned off. A direct bone map's root, its shallowest mapped source bone, stands in for the hips.
	HipScale float64        `json:"hipScale"`
	Clips    []RetargetClip `json:"clips"`
}

// rigBones lists rig's bone names in node order, the order GuessBoneMap prefers the first match in.
func RigBones(rig *anim3d.Rig) []string {
	var names []string
	for i := range rig.JointCount() {
		if j, ok := rig.BoneIndex(rig.BoneName(i)); ok && j == i {
			names = append(names, rig.BoneName(i))
		}
	}
	return names
}

// inferredBoneMap trusts indexed VRM 1.0 roles over naming conventions. BVH sources have no document.
func InferredBoneMap(doc *gltf.Document, rig *anim3d.Rig) *anim3d.BoneMap {
	g, _ := anim3d.GuessBoneMap(RigBones(rig))
	if doc == nil || doc.Extensions["VRMC_vrm"] == nil {
		return &g
	}
	var ext struct {
		Humanoid struct {
			HumanBones map[string]struct{ Node *int }
		}
	}
	if json.Unmarshal(doc.Extensions["VRMC_vrm"], &ext) != nil {
		return &g
	}
	for _, role := range anim3d.HumanoidBones {
		node := ext.Humanoid.HumanBones[strings.ToLower(role[:1])+role[1:]].Node
		if node == nil {
			continue
		}
		name := rig.BoneName(*node)
		if j, ok := rig.BoneIndex(name); !ok || j != *node {
			continue
		}
		// Discard any conflicting name guess, e.g. swapped left/right labels.
		for other, guessed := range g.Bones {
			if guessed == name {
				delete(g.Bones, other)
			}
		}
		g.Bones[role] = name
	}
	return &g
}

// boneMap validates explicit maps and infers missing maps from the document and joint names.
func BoneMap(doc *gltf.Document, rig *anim3d.Rig, m *anim3d.BoneMap, which string) (*anim3d.BoneMap, error) {
	if m == nil {
		m = InferredBoneMap(doc, rig)
	}
	for _, role := range slices.Sorted(maps.Keys(m.Bones)) {
		if !slices.Contains(anim3d.HumanoidBones, role) {
			return nil, fmt.Errorf("%s bone map: unknown role %q (want one of %v)", which, role, anim3d.HumanoidBones)
		}
		if _, ok := rig.BoneIndex(m.Bones[role]); !ok {
			return nil, fmt.Errorf("%s bone map: role %s names bone %q, which the %s model does not have", which, role, m.Bones[role], which)
		}
	}
	return m, nil
}

// ProfileBoneMap is BoneMap for the bone profile p, the humanoid, the quadruped or a custom one: m checked against p's roles and its bones against the rig, or, when m is nil, the map anim3d.GuessProfileBoneMap guesses for p from the rig's bone names (InferredBoneMap's for the humanoid profile).
func ProfileBoneMap(doc *gltf.Document, rig *anim3d.Rig, m *anim3d.BoneMap, p anim3d.BoneProfile, which string) (*anim3d.BoneMap, error) {
	if m == nil {
		if p.Name == anim3d.ProfileHumanoid {
			m = InferredBoneMap(doc, rig)
		} else {
			g, _ := anim3d.GuessProfileBoneMap(p, RigBones(rig))
			m = &g
		}
	}
	if m.Profile != p.Name {
		return nil, fmt.Errorf("%s bone map: profile %q, where the other map's is %q; both maps need one profile", which, m.Profile, p.Name)
	}
	roles := make([]string, len(p.Roles))
	for i, r := range p.Roles {
		roles[i] = r.Name
	}
	for _, role := range slices.Sorted(maps.Keys(m.Bones)) {
		if !slices.Contains(roles, role) {
			return nil, fmt.Errorf("%s bone map: unknown %s role %q (want one of %v)", which, p.Name, role, roles)
		}
		if _, ok := rig.BoneIndex(m.Bones[role]); !ok {
			return nil, fmt.Errorf("%s bone map: role %s names bone %q, which the %s model does not have", which, role, m.Bones[role], which)
		}
	}
	for _, chain := range slices.Sorted(maps.Keys(m.Chains)) {
		for _, b := range m.Chains[chain] {
			if _, ok := rig.BoneIndex(b); !ok {
				return nil, fmt.Errorf("%s bone map: chain %s names bone %q, which the %s model does not have", which, chain, b, which)
			}
		}
	}
	return m, nil
}

// retargetSource is the rig and clips Retarget reads: a glTF document's, or a BVH file's one motion.
type RetargetSource struct {
	Doc   *gltf.Document `json:"-" yaml:"-" xml:"-"`
	Rig   *anim3d.Rig
	Clips []RetargetSourceClip
}

// retargetSourceClip is one source clip, or err when it cannot be read, which fails only a retarget that wants it; play, when set, makes sampler pose it, and a nil sampler samples the clip's tracks.
type RetargetSourceClip struct {
	Name      string `json:"-" yaml:"-" xml:"-"`
	Clip      *anim3d.Clip
	Animation *gltf.Animation
	Err       error        `json:"-" yaml:"-" xml:"-"`
	Play      func() error `json:"-" yaml:"-" xml:"-"`
	Sampler   anim3d.RetargetSampler
}

// sampleLocal poses the source clip at t over local, which holds the rest pose: through its sampler when it has one, else from the clip's tracks, keeping the rest value of each part a track does not key.
func (sc *RetargetSourceClip) SampleLocal(t time.Duration, local []math3d.Transform) {
	if sc.Sampler != nil {
		sc.Sampler.SampleLocal(t, local)
		return
	}
	for _, track := range sc.Clip.Tracks {
		j := track.JointIndex
		if j < 0 || j >= len(local) {
			continue
		}
		v := sc.Clip.SampleJoint(j, t)
		if len(track.Translations) > 0 {
			local[j].Pos = v.Pos
		}
		if len(track.Rotations) > 0 {
			local[j].Rot = v.Rot
		}
		if len(track.Scales) > 0 {
			local[j].Scale = v.Scale
		}
	}
}

// markMoved sets moved[j] for every source joint a key of clip turns, moves or scales away from its rest transform. A track that only holds the rest pose, as exporters write for every bone, loses nothing when it is not carried over.
func MarkMoved(clip *anim3d.Clip, rig *anim3d.Rig, moved []bool) {
	const eps = 1e-4
	for _, tr := range clip.Tracks {
		j := tr.JointIndex
		if j < 0 || j >= len(moved) || moved[j] {
			continue
		}
		rest := rig.RestTransform(j)
		for _, k := range tr.Rotations {
			moved[j] = moved[j] || !k.Value.ApproxEqual(rest.Rot, eps)
		}
		for _, k := range tr.Translations {
			moved[j] = moved[j] || !k.Value.ApproxEqual(rest.Pos, eps)
		}
		for _, k := range tr.Scales {
			moved[j] = moved[j] || !k.Value.ApproxEqual(rest.Scale, eps)
		}
	}
}

// droppedBones lists the moved source bones whose role is not among the transferred ones, in source rig order.
func DroppedBones(rig *anim3d.Rig, m *anim3d.BoneMap, carried []RetargetBone, moved []bool) []RetargetDropped {
	roleOf := make(map[string]string, len(m.Bones))
	for role, bone := range m.Bones {
		roleOf[bone] = role
	}
	var out []RetargetDropped
	for _, name := range RigBones(rig) {
		j, _ := rig.BoneIndex(name)
		if !moved[j] {
			continue
		}
		role := roleOf[name]
		if role != "" && slices.ContainsFunc(carried, func(b RetargetBone) bool { return b.Role == role }) {
			continue
		}
		out = append(out, RetargetDropped{Bone: name, Role: role})
	}
	return out
}

// glbAnimation writes a clip anim3d.Retarget returned as a LINEAR glTF animation: a rotation channel per track, and a translation channel for joint hips, the only one whose translation moves (the others hold the single rest key anim3d.Retarget gives every track, as do all scales). Every rotation track is keyed at the same times; a key within float32 rounding of the one before is dropped, since glTF needs strictly increasing times.
func GlbAnimation(clip *anim3d.Clip, hips int) scenecore4.GLBNodeAnimation {
	var an scenecore4.GLBNodeAnimation
	for _, event := range clip.Events {
		an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: event.Time, Name: event.Name, Payload: event.Payload, Data: event.Data})
	}
	if len(clip.Tracks) == 0 {
		return an
	}
	var keep []int
	for k, key := range clip.Tracks[0].Rotations {
		t := float32(key.Time.Seconds())
		if n := len(an.Times); n > 0 && t <= an.Times[n-1] {
			continue
		}
		an.Times = append(an.Times, t)
		keep = append(keep, k)
	}
	var pos *scenecore2.GLBNodeChannel
	for _, tr := range clip.Tracks {
		ch := scenecore2.GLBNodeChannel{Node: tr.JointIndex, Path: "rotation"}
		for _, k := range keep {
			q := tr.Rotations[k].Value
			ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
		}
		an.Channels = append(an.Channels, ch)
		if tr.JointIndex == hips {
			pos = &scenecore2.GLBNodeChannel{Node: hips, Path: "translation"}
			for _, k := range keep {
				p := tr.Translations[k].Value
				pos.Values = append(pos.Values, p.X, p.Y, p.Z)
			}
		}
	}
	if pos != nil {
		an.Channels = append(an.Channels, *pos)
	}
	return an
}

// retargetMorphs pairs shapes by exact name. A matching node name can resolve a shape animated on several source meshes.
func RetargetMorphs(out *scenecore4.GLBNodeAnimation, src, dst *gltf.Document, clip *gltf.Animation) (int, error) {
	type column struct{ node, index int }
	sources := map[string][]column{}
	for _, ch := range clip.Channels {
		if ch.Path != gltf.PathWeights {
			continue
		}
		if ch.TargetNode < 0 || ch.TargetNode >= len(src.Nodes) {
			return 0, errors.New("invalid morph node")
		}
		mesh := src.Nodes[ch.TargetNode].Mesh
		if mesh < 0 || mesh >= len(src.Meshes) {
			continue
		}
		for i, name := range src.Meshes[mesh].MorphTargetNames() {
			if name != "" {
				sources[name] = append(sources[name], column{ch.TargetNode, i})
			}
		}
	}
	if len(sources) == 0 || len(out.Times) == 0 {
		return 0, nil
	}
	type binding struct {
		from column
		to   int
	}
	count := 0
	for node, n := range dst.Nodes {
		if n.Mesh < 0 || n.Mesh >= len(dst.Meshes) {
			continue
		}
		names := dst.Meshes[n.Mesh].MorphTargetNames()
		occurrences := map[string]int{}
		for _, name := range names {
			occurrences[name]++
		}
		var bindings []binding
		for i, name := range names {
			if occurrences[name] != 1 {
				continue
			}
			candidates := sources[name]
			var from column
			matches := 0
			for _, candidate := range candidates {
				if len(candidates) == 1 || n.Name != "" && src.Nodes[candidate.node].Name == n.Name {
					from = candidate
					matches++
				}
			}
			if matches == 1 {
				bindings = append(bindings, binding{from, i})
			}
		}
		if len(bindings) == 0 {
			continue
		}
		rest := gltf.ResolveWeights(dst, node)
		if len(rest) > math.MaxUint32/4/len(out.Times) {
			return 0, errors.New("morph track exceeds the GLB buffer limit")
		}
		ch := scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, len(rest)*len(out.Times))}
		samples := map[int][]float32{}
		for _, b := range bindings {
			samples[b.from.node] = nil
		}
		nodes := slices.Sorted(maps.Keys(samples))
		for _, t := range out.Times {
			for _, j := range nodes {
				weights, ok := gltf.SampleMorphWeights(*clip, j, t, samples[j])
				if !ok || len(weights) != len(src.Meshes[src.Nodes[j].Mesh].Primitives[0].Targets) {
					return 0, fmt.Errorf("invalid morph weights on node %d", j)
				}
				samples[j] = weights
			}
			start := len(ch.Values)
			ch.Values = append(ch.Values, rest...)
			for _, b := range bindings {
				ch.Values[start+b.to] = samples[b.from.node][b.from.index]
			}
		}
		out.Channels = append(out.Channels, ch)
		count += len(bindings)
	}
	return count, nil
}
