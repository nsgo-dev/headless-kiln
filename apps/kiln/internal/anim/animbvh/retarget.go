package animbvh

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Retarget carries the source document's clips onto the target rig, matching bones by humanoid role, with anim3d.Retarget sampling each clip through an anim3d.Player so STEP and CUBICSPLINE keys keep their exact values. Both rigs are built over every skin's joints. A target bone turns as its source bone turns in model space, after a rest correction that points it the way the source bone points at rest, so rigs in different rest poses (a T-pose and an A-pose) still match; when both rigs map Hips, the target's hips also travel as the source's do, scaled by the ratio of their rest hip heights. Bones only one rig maps are left out, and target bones without a role keep their rest pose. Both rigs are taken to stand on Y = 0 facing the same way. The result is one sampled LINEAR animation per clip, its channels naming the target's node indices.
func Retarget(src, dst *gltf.Document, o animcore.RetargetOptions) ([]scenecore4.GLBNodeAnimation, animcore.RetargetReport, error) {
	sr, err := anim3d.NewRigAllSkins(src)
	if err != nil {
		return nil, animcore.RetargetReport{}, fmt.Errorf("retarget: source: %w", err)
	}
	player, err := anim3d.NewPlayer(src)
	if err != nil {
		return nil, animcore.RetargetReport{}, fmt.Errorf("retarget: source: %w", err)
	}
	player.SetLoop(false)
	sample := anim3d.RetargetSamplerFunc(func(t time.Duration, local []math3d.Transform) {
		player.Seek(t)
		for i := range local {
			local[i] = player.LocalTransform(i)
		}
	})
	o.Clips = slices.Clone(o.Clips)
	for i, c := range o.Clips {
		o.Clips[i] = animcore.ClipSelectorName(src, c)
	}
	s := animcore.RetargetSource{Rig: sr, Doc: src}
	found := map[string]bool{}
	for ai, a := range src.Animations {
		if a.Name == "" || found[a.Name] {
			continue
		}
		found[a.Name] = true
		clip, err := anim3d.ClipFromGLTF(src, ai)
		s.Clips = append(s.Clips, animcore.RetargetSourceClip{Name: a.Name, Animation: &src.Animations[ai], Clip: clip, Err: err, Play: func() error { return player.Play(ai) }, Sampler: sample})
	}
	return retarget(s, dst, o)
}

// RetargetBVH carries a BVH file's motion onto the target rig as Retarget does, as one clip named name. The BVH skeleton rests in its unturned pose (usually a T-pose) with its lowest joint on Y = 0, and its root's travel and hip height are in the file's units, which the hip height ratio converts.
func RetargetBVH(b *BVH, name string, dst *gltf.Document, o animcore.RetargetOptions) ([]scenecore4.GLBNodeAnimation, animcore.RetargetReport, error) {
	sr, err := b.Rig()
	if err != nil {
		return nil, animcore.RetargetReport{}, fmt.Errorf("retarget: source: %w", err)
	}
	o.Clips = nil
	return retarget(animcore.RetargetSource{Rig: sr, Clips: []animcore.RetargetSourceClip{{Name: name, Clip: b.Clip(name, sr)}}}, dst, o)
}

func retarget(src animcore.RetargetSource, dst *gltf.Document, o animcore.RetargetOptions) ([]scenecore4.GLBNodeAnimation, animcore.RetargetReport, error) {
	var rep animcore.RetargetReport
	if o.FPS <= 0 {
		return nil, rep, errors.New("retarget: fps must be positive")
	}
	sr := src.Rig
	tr, err := anim3d.NewRigAllSkins(dst)
	if err != nil {
		return nil, rep, fmt.Errorf("retarget: target: %w", err)
	}
	if o.BoneMap != nil {
		if o.SourceMap != nil || o.TargetMap != nil {
			return nil, rep, errors.New("retarget: a direct bone map replaces the humanoid source and target maps")
		}
		return retargetDirect(src, dst, tr, o)
	}
	// The maps share the profile an explicit map names, the humanoid when neither is given, and the other is guessed for it.
	profile, _ := anim3d.BuiltinBoneProfile(anim3d.ProfileHumanoid)
	for _, m := range []*anim3d.BoneMap{o.SourceMap, o.TargetMap} {
		if m != nil {
			if profile, err = m.ResolveProfile(); err != nil {
				return nil, rep, fmt.Errorf("retarget: %w", err)
			}
			break
		}
	}
	sMap, err := animcore.ProfileBoneMap(src.Doc, sr, o.SourceMap, profile, "source")
	if err != nil {
		return nil, rep, err
	}
	tMap, err := animcore.ProfileBoneMap(dst, tr, o.TargetMap, profile, "target")
	if err != nil {
		return nil, rep, err
	}
	for _, r := range profile.Roles {
		role := r.Name
		s, a := sMap.Bones[role]
		t, b := tMap.Bones[role]
		switch {
		case a && b:
			rep.Bones = append(rep.Bones, animcore.RetargetBone{Role: role, Source: s, Target: t})
		case a:
			rep.SourceOnly = append(rep.SourceOnly, role)
		case b:
			rep.TargetOnly = append(rep.TargetOnly, role)
		}
	}
	for _, c := range slices.Sorted(maps.Keys(sMap.Chains)) {
		if t, ok := tMap.Chains[c]; ok {
			rep.Chains = append(rep.Chains, animcore.RetargetChain{Source: sMap.Chains[c], Target: t})
		}
	}
	if len(rep.Bones) == 0 {
		return nil, rep, fmt.Errorf("retarget: no %s role maps to a bone on both models; pass -map and -from-map bone maps", profile.Name)
	}
	driven := map[string]string{}
	for _, b := range rep.Bones {
		if prev, dup := driven[b.Target]; dup {
			return nil, rep, fmt.Errorf("retarget: target bone %q maps to both %s and %s", b.Target, prev, b.Role)
		}
		driven[b.Target] = b.Role
	}
	hips := -1
	if h, ok := tMap.Bones[profile.Roles[0].Name]; ok {
		hips, _ = tr.BoneIndex(h)
	}
	if (o.IK.Feet || o.IK.Hands) && profile.Name != anim3d.ProfileHumanoid {
		return nil, rep, fmt.Errorf("retarget: -ik needs humanoid bone maps, not %s ones", profile.Name)
	}
	ik, err := retargetIKFor(o.IK, sr, tr, sMap, tMap)
	if err != nil {
		return nil, rep, err
	}
	anims, moved, err := retargetClips(src, dst, tr, sMap, tMap, o, ik, &rep, func(*animcore.RetargetSourceClip) int { return hips })
	if err != nil {
		return nil, rep, err
	}
	inChain := map[string]bool{}
	for _, c := range rep.Chains {
		for _, b := range c.Source {
			inChain[b] = true
		}
	}
	for _, d := range animcore.DroppedBones(sr, sMap, rep.Bones, moved) {
		if !inChain[d.Bone] {
			rep.Dropped = append(rep.Dropped, d)
		}
	}
	return anims, rep, nil
}

// retargetDirect retargets through a direct bone map. The root role carries root motion only in a clip that moves none of the source root's ancestors, since its world travel would otherwise detach the target root from a parent that stays at rest.
func retargetDirect(src animcore.RetargetSource, dst *gltf.Document, tr *anim3d.Rig, o animcore.RetargetOptions) ([]scenecore4.GLBNodeAnimation, animcore.RetargetReport, error) {
	var rep animcore.RetargetReport
	sr := src.Rig
	sMap, tMap, bones, chains, err := animcore.DirectBoneMaps(sr, tr, o.BoneMap)
	if err != nil {
		return nil, rep, err
	}
	rep.Bones, rep.Chains = bones, chains
	srcRoot, dstRoot := -1, -1
	if len(sMap.Roles) > 0 {
		srcRoot, _ = sr.BoneIndex(sMap.Bones[sMap.Roles[0].Name])
		dstRoot, _ = tr.BoneIndex(tMap.Bones[sMap.Roles[0].Name])
	}
	var ik *retargetIKRigs
	if o.IK.Feet || o.IK.Hands {
		sHum, err := animcore.BoneMap(src.Doc, sr, nil, "source")
		if err != nil {
			return nil, rep, err
		}
		tHum, err := animcore.BoneMap(dst, tr, nil, "target")
		if err != nil {
			return nil, rep, err
		}
		if ik, err = retargetIKFor(o.IK, sr, tr, sHum, tHum); err != nil {
			return nil, rep, err
		}
	}
	anims, moved, err := retargetClips(src, dst, tr, sMap, tMap, o, ik, &rep, func(sc *animcore.RetargetSourceClip) int {
		if srcRoot < 0 {
			return -1
		}
		clipMoved := make([]bool, sr.JointCount())
		animcore.MarkMoved(sc.Clip, sr, clipMoved)
		if animcore.AncestorMoved(sr, srcRoot, clipMoved) {
			return -1
		}
		return dstRoot
	})
	if err != nil {
		return nil, rep, err
	}
	mapped := map[string]bool{}
	for s := range o.BoneMap.Bones {
		mapped[s] = true
	}
	for _, c := range chains {
		for _, b := range c.Source {
			mapped[b] = true
		}
	}
	for _, name := range animcore.RigBones(sr) {
		if j, _ := sr.BoneIndex(name); moved[j] && !mapped[name] {
			rep.Dropped = append(rep.Dropped, animcore.RetargetDropped{Bone: name})
		}
	}
	return anims, rep, nil
}

// retargetIKFor resolves the contact pass's joints, or returns nil when o turns it off.
func retargetIKFor(o animcore.RetargetIK, sr, tr *anim3d.Rig, sMap, tMap *anim3d.BoneMap) (*retargetIKRigs, error) {
	if !o.Feet && !o.Hands {
		return nil, nil
	}
	return newRetargetIK(o, sr, tr, sMap, tMap)
}

// retargetClips retargets every wanted source clip through sMap and tMap, adding them to rep, and runs ik's contact pass on each when ik is set; rootOf names the target joint whose translation a clip writes when it carries root motion, or -1. It also returns the source joints any written clip moves.
func retargetClips(src animcore.RetargetSource, dst *gltf.Document, tr *anim3d.Rig, sMap, tMap *anim3d.BoneMap, o animcore.RetargetOptions, ik *retargetIKRigs, rep *animcore.RetargetReport, rootOf func(*animcore.RetargetSourceClip) int) ([]scenecore4.GLBNodeAnimation, []bool, error) {
	sr := src.Rig
	wantClip := map[string]bool{}
	for _, c := range o.Clips {
		wantClip[c] = true
	}
	var anims []scenecore4.GLBNodeAnimation
	found := map[string]bool{}
	moved := make([]bool, sr.JointCount())
	for i := range src.Clips {
		sc := &src.Clips[i]
		if len(wantClip) > 0 && !wantClip[sc.Name] {
			continue
		}
		found[sc.Name] = true
		if sc.Err != nil {
			return nil, nil, fmt.Errorf("retarget: clip %q: %w", sc.Name, sc.Err)
		}
		if sc.Play != nil {
			if err := sc.Play(); err != nil {
				return nil, nil, fmt.Errorf("retarget: clip %q: %w", sc.Name, err)
			}
		}
		animcore.MarkMoved(sc.Clip, sr, moved)
		out, urep, err := anim3d.RetargetWithReport(sc.Clip, sr, tr, sMap, tMap, anim3d.RetargetOptions{FrameRate: float32(o.FPS), Sampler: sc.Sampler})
		if err != nil {
			return nil, nil, fmt.Errorf("retarget: clip %q: %w", sc.Name, err)
		}
		rep.HipScale = float64(urep.RootScale)
		root := -1
		if urep.RootMotion {
			root = rootOf(sc)
		}
		an := animcore.GlbAnimation(out, root)
		an.Name = sc.Name
		if o.NoRootScale {
			if err := unscaleRootTravel(&an, tr, root, urep.RootScale); err != nil {
				return nil, nil, fmt.Errorf("retarget: clip %q: %w", sc.Name, err)
			}
			rep.HipScale = 1
		}
		var morphs int
		if sc.Animation != nil {
			morphs, err = animcore.RetargetMorphs(&an, src.Doc, dst, sc.Animation)
			if err != nil {
				return nil, nil, fmt.Errorf("retarget: clip %q: %w", sc.Name, err)
			}
		}
		var feet *animcore.RetargetFeetIK
		var hands *animcore.RetargetHandsIK
		if ik != nil {
			feet, hands = ik.Apply(&an, sc.SampleLocal, rep.HipScale)
		}
		anims = append(anims, an)
		rep.Clips = append(rep.Clips, animcore.RetargetClip{Name: sc.Name, Duration: sc.Clip.Duration.Seconds(), Frames: len(an.Times), Events: len(an.Events), MorphTargets: morphs, FeetIK: feet, HandsIK: hands})
	}
	var missing []string
	for c := range wantClip {
		if !found[c] {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		var have []string
		for _, c := range src.Clips {
			have = append(have, c.Name)
		}
		return nil, nil, diag.Usagef("retarget: the source has no clip %v (it has %v)", missing, have)
	}
	if len(anims) == 0 {
		return nil, nil, errors.New("retarget: the source has no named animation")
	}
	return anims, moved, nil
}
