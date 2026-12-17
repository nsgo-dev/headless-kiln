package anim

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// RetargetBoneMap pairs source bones with target bones by name, for rigs that share no humanoid roles: quadrupeds, creatures, tails and wings.
type RetargetBoneMap struct {
	// Bones maps a source bone to the target bone that turns as it does.
	Bones map[string]string
	// Chains pair a source chain with a target chain of any length, each named by its base and tip.
	Chains []RetargetChainPair
}

// RetargetChainPair is a source chain and the target chain it drives, each from base to tip.
type RetargetChainPair struct {
	Source, Target [2]string
}

// RetargetChain is a chain Retarget transferred, every bone from base to tip.
type RetargetChain struct {
	Source []string `json:"source"`
	Target []string `json:"target"`
}

// ParseRetargetBoneMap reads an inline map: comma-separated source=target pairs, where base..tip on both sides pairs two chains.
func ParseRetargetBoneMap(spec string) (RetargetBoneMap, error) {
	pairs := map[string]string{}
	var order []string
	for item := range strings.SplitSeq(spec, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		src, dst, ok := strings.Cut(item, "=")
		if !ok {
			return RetargetBoneMap{}, fmt.Errorf("bone map: %q is not source=target", item)
		}
		src, dst = strings.TrimSpace(src), strings.TrimSpace(dst)
		if _, dup := pairs[src]; dup {
			return RetargetBoneMap{}, fmt.Errorf("bone map: source %q is mapped twice", src)
		}
		pairs[src] = dst
		order = append(order, src)
	}
	return retargetBoneMapFromPairs(pairs, order)
}

// DecodeRetargetBoneMap reads a YAML or JSON map of source bones to target bones, with base..tip keys and values pairing chains; a document whose boneMap field holds the map, as kiln retargetmap -target writes, is read from that field.
func DecodeRetargetBoneMap(data []byte) (RetargetBoneMap, error) {
	var doc map[string]any
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		return RetargetBoneMap{}, fmt.Errorf("bone map: %w", err)
	}
	if inner, ok := doc["boneMap"].(map[string]any); ok {
		doc = inner
	}
	pairs := make(map[string]string, len(doc))
	for k, v := range doc {
		s, ok := v.(string)
		if !ok {
			return RetargetBoneMap{}, fmt.Errorf("bone map: source %q maps to %v, not a bone name", k, v)
		}
		pairs[k] = s
	}
	return retargetBoneMapFromPairs(pairs, slices.Sorted(maps.Keys(pairs)))
}

func retargetBoneMapFromPairs(pairs map[string]string, order []string) (RetargetBoneMap, error) {
	m := RetargetBoneMap{Bones: map[string]string{}}
	for _, src := range order {
		dst := pairs[src]
		sb, st, sChain := strings.Cut(src, "..")
		db, dt, dChain := strings.Cut(dst, "..")
		switch {
		case sChain != dChain:
			return m, fmt.Errorf("bone map: %s=%s pairs a chain with a single bone; write base..tip on both sides", src, dst)
		case sChain:
			c := RetargetChainPair{Source: [2]string{strings.TrimSpace(sb), strings.TrimSpace(st)}, Target: [2]string{strings.TrimSpace(db), strings.TrimSpace(dt)}}
			if slices.Contains(c.Source[:], "") || slices.Contains(c.Target[:], "") {
				return m, fmt.Errorf("bone map: chain %s=%s names no base or tip", src, dst)
			}
			m.Chains = append(m.Chains, c)
		case src == "" || dst == "":
			return m, fmt.Errorf("bone map: %s=%s names no bone", src, dst)
		default:
			m.Bones[src] = dst
		}
	}
	if len(m.Bones) == 0 && len(m.Chains) == 0 {
		return m, errors.New("bone map: no bone pairs")
	}
	return m, nil
}

// directProfile is the custom anim3d profile a RetargetBoneMap builds.
const directProfile = "kiln-bone-map"

// directBoneMaps turns m into two anim3d bone maps of one custom profile, its roles named after the source bones and parented as in the source rig, each after its nearest mapped ancestor, so the shallowest mapped source bone is the root role that carries root motion. Chains become anim3d chains, which spread the source chain's rotation along a target chain of any length. A map of chains alone uses the humanoid profile with no roles, since a custom profile needs one.
func directBoneMaps(sr, tr *anim3d.Rig, m *RetargetBoneMap) (src, dst *anim3d.BoneMap, bones []RetargetBone, chains []RetargetChain, err error) {
	depth := func(j int) int {
		d := 0
		for p := sr.Parent(j); p >= 0; p = sr.Parent(p) {
			d++
		}
		return d
	}
	joint := map[string]int{}
	var names []string
	used := map[string]string{}
	claim := func(dstBone, by string) error {
		if prev, dup := used[dstBone]; dup {
			return fmt.Errorf("retarget: bone map: target bone %q is driven by both %s and %s", dstBone, prev, by)
		}
		used[dstBone] = by
		return nil
	}
	for _, s := range slices.Sorted(maps.Keys(m.Bones)) {
		j, ok := sr.BoneIndex(s)
		if !ok {
			return nil, nil, nil, nil, fmt.Errorf("retarget: bone map: the source model has no bone %q", s)
		}
		if _, ok := tr.BoneIndex(m.Bones[s]); !ok {
			return nil, nil, nil, nil, fmt.Errorf("retarget: bone map: the target model has no bone %q", m.Bones[s])
		}
		if err := claim(m.Bones[s], s); err != nil {
			return nil, nil, nil, nil, err
		}
		joint[s] = j
		names = append(names, s)
	}
	slices.SortFunc(names, func(a, b string) int {
		if da, db := depth(joint[a]), depth(joint[b]); da != db {
			return da - db
		}
		return joint[a] - joint[b]
	})
	src = &anim3d.BoneMap{Type: "boneMap", Version: 1, Profile: directProfile, Bones: map[string]string{}, Chains: map[string][]string{}}
	dst = &anim3d.BoneMap{Type: "boneMap", Version: 1, Profile: directProfile, Bones: map[string]string{}, Chains: map[string][]string{}}
	roleOf := make(map[int]string, len(names))
	for _, s := range names {
		parent := ""
		for p := sr.Parent(joint[s]); p >= 0 && parent == ""; p = sr.Parent(p) {
			parent = roleOf[p]
		}
		roleOf[joint[s]] = s
		r := anim3d.BoneRole{Name: s, Parent: parent}
		src.Roles, dst.Roles = append(src.Roles, r), append(dst.Roles, r)
		src.Bones[s], dst.Bones[s] = s, m.Bones[s]
		bones = append(bones, RetargetBone{Source: s, Target: m.Bones[s]})
	}
	if len(names) == 0 {
		src.Profile, dst.Profile = anim3d.ProfileHumanoid, anim3d.ProfileHumanoid
	}
	chainBones := func(rig *anim3d.Rig, c [2]string, which string) ([]string, error) {
		js, ok := rig.Chain(c[0], c[1])
		if !ok {
			return nil, fmt.Errorf("retarget: bone map: the %s model has no chain from %q down to %q", which, c[0], c[1])
		}
		out := make([]string, len(js))
		for i, j := range js {
			out[i] = rig.BoneName(j)
		}
		return out, nil
	}
	for _, c := range m.Chains {
		sc, err := chainBones(sr, c.Source, "source")
		if err != nil {
			return nil, nil, nil, nil, err
		}
		dc, err := chainBones(tr, c.Target, "target")
		if err != nil {
			return nil, nil, nil, nil, err
		}
		name := c.Source[0] + ".." + c.Source[1]
		if _, dup := src.Chains[name]; dup {
			return nil, nil, nil, nil, fmt.Errorf("retarget: bone map: chain %s is mapped twice", name)
		}
		for _, b := range dc {
			if err := claim(b, "chain "+name); err != nil {
				return nil, nil, nil, nil, err
			}
		}
		src.Chains[name], dst.Chains[name] = sc, dc
		chains = append(chains, RetargetChain{Source: sc, Target: dc})
	}
	for _, bm := range []*anim3d.BoneMap{src, dst} {
		if err := bm.Validate(); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("retarget: bone map: %w", err)
		}
	}
	slices.SortFunc(chains, func(a, b RetargetChain) int {
		return strings.Compare(a.Source[0]+".."+a.Source[len(a.Source)-1], b.Source[0]+".."+b.Source[len(b.Source)-1])
	})
	return src, dst, bones, chains, nil
}

// ancestorMoved reports whether a clip moves any source ancestor of joint j, whose world travel the root's translation would then copy onto a target bone that should stay attached to its parent.
func ancestorMoved(rig *anim3d.Rig, j int, moved []bool) bool {
	for p := rig.Parent(j); p >= 0; p = rig.Parent(p) {
		if moved[p] {
			return true
		}
	}
	return false
}

// unscaleRootTravel undoes the rest-height scale anim3d puts on the root joint's travel: each translation key is turned back into model space, its offset from the root's rest position divided by scale, and turned back into the root's parent's space.
func unscaleRootTravel(an *scene.GLBNodeAnimation, rig *anim3d.Rig, root int, scale float32) error {
	if root < 0 || scale == 1 || scale == 0 {
		return nil
	}
	rp := newRigPose(rig)
	frames, err := clipFrames(rp, *an)
	if err != nil {
		return err
	}
	rest := rp.restG[root].Pos
	for ci := range an.Channels {
		ch := &an.Channels[ci]
		if ch.Node != root || ch.Path != "translation" {
			continue
		}
		for k, f := range frames {
			parent := rp.parentG(rp.globals(f), root)
			world := parent.TransformPoint(f[root].Pos)
			p := parent.Inverse().TransformPoint(rest.Add(world.Sub(rest).Scale(1 / scale)))
			ch.Values[3*k], ch.Values[3*k+1], ch.Values[3*k+2] = p.X, p.Y, p.Z
		}
	}
	return nil
}
