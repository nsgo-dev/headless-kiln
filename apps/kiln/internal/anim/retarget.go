package anim

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// RetargetOptions configures Retarget.
type RetargetOptions struct {
	// SourceMap and TargetMap map the humanoid roles to each rig's bone names; nil guesses one with anim3d.GuessBoneMap from the rig's joint names.
	SourceMap, TargetMap *anim3d.BoneMap
	// Clips names the source animations to carry over, every named one when empty.
	Clips []string
	// FPS is the rate the clips are resampled at.
	FPS int
}

// RetargetBone is one humanoid role both rigs map.
type RetargetBone struct {
	Role   string `json:"role"`
	Source string `json:"source"`
	Target string `json:"target"`
}

// RetargetClip is one animation Retarget wrote.
type RetargetClip struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
}

// RetargetReport says what Retarget mapped and wrote.
type RetargetReport struct {
	Bones []RetargetBone `json:"bones"`
	// SourceOnly and TargetOnly are the roles only one rig maps, whose motion is lost or which keep their rest pose.
	SourceOnly []string `json:"sourceOnly,omitempty"`
	TargetOnly []string `json:"targetOnly,omitempty"`
	// HipScale scales the hips' travel: the target's rest hip height over the source's.
	HipScale float64        `json:"hipScale"`
	Clips    []RetargetClip `json:"clips"`
}

// humanoidChain gives each humanoid role the roles its bone points toward, nearest first, which set the bone's rest direction, and the role whose rest correction a role without one borrows.
var humanoidChain = map[string]struct {
	toward []string
	parent string
}{
	"Hips":          {[]string{"Spine", "Chest", "Neck", "Head"}, ""},
	"Spine":         {[]string{"Chest", "Neck", "Head"}, "Hips"},
	"Chest":         {[]string{"Neck", "Head"}, "Spine"},
	"Neck":          {[]string{"Head"}, "Chest"},
	"Head":          {nil, "Neck"},
	"LeftUpperArm":  {[]string{"LeftLowerArm", "LeftHand"}, "Chest"},
	"LeftLowerArm":  {[]string{"LeftHand"}, "LeftUpperArm"},
	"LeftHand":      {nil, "LeftLowerArm"},
	"RightUpperArm": {[]string{"RightLowerArm", "RightHand"}, "Chest"},
	"RightLowerArm": {[]string{"RightHand"}, "RightUpperArm"},
	"RightHand":     {nil, "RightLowerArm"},
	"LeftUpperLeg":  {[]string{"LeftLowerLeg", "LeftFoot"}, "Hips"},
	"LeftLowerLeg":  {[]string{"LeftFoot"}, "LeftUpperLeg"},
	"LeftFoot":      {nil, "LeftLowerLeg"},
	"RightUpperLeg": {[]string{"RightLowerLeg", "RightFoot"}, "Hips"},
	"RightLowerLeg": {[]string{"RightFoot"}, "RightUpperLeg"},
	"RightFoot":     {nil, "RightLowerLeg"},
}

// rig is a glTF document's node hierarchy at rest.
type rig struct {
	doc    *gltf.Document
	order  []int // parents before children
	parent []int
	rest   []math3d.Transform
	world  []math3d.Mat4 // rest world matrices
	rot    []math3d.Quat // rest world rotations
	bones  map[string]int
}

func newRig(doc *gltf.Document) (*rig, error) {
	if err := doc.ComputeWorldMatrices(); err != nil {
		return nil, err
	}
	n := len(doc.Nodes)
	r := &rig{doc: doc, parent: make([]int, n), rest: make([]math3d.Transform, n), world: make([]math3d.Mat4, n), rot: make([]math3d.Quat, n), bones: map[string]int{}}
	for i := range n {
		r.parent[i] = -1
	}
	for i, nd := range doc.Nodes {
		for _, c := range nd.Children {
			if c >= 0 && c < n {
				r.parent[c] = i
			}
		}
		r.rest[i] = math3d.Transform{Pos: nd.Translation, Rot: nd.Rotation, Scale: nd.Scale}
		r.world[i] = nd.WorldMatrix
	}
	seen := make([]bool, n)
	var visit func(i int)
	visit = func(i int) {
		if seen[i] {
			return
		}
		seen[i] = true
		if p := r.parent[i]; p >= 0 {
			visit(p)
		}
		r.order = append(r.order, i)
	}
	for i := range n {
		visit(i)
	}
	for _, i := range r.order {
		r.rot[i] = r.rest[i].Rot
		if p := r.parent[i]; p >= 0 {
			r.rot[i] = r.rot[p].Mul(r.rest[i].Rot).Norm()
		}
	}
	// A rig's bones are its skins' joints, or every named node of a document without a skin.
	add := func(i int) {
		if name := doc.Nodes[i].Name; name != "" {
			if _, dup := r.bones[name]; !dup {
				r.bones[name] = i
			}
		}
	}
	for _, sk := range doc.Skins {
		for _, j := range sk.Joints {
			if j >= 0 && j < n {
				add(j)
			}
		}
	}
	if len(r.bones) == 0 {
		for i := range n {
			add(i)
		}
	}
	return r, nil
}

// boneNames lists the rig's bone names in node order, the order GuessBoneMap prefers the first match in.
func (r *rig) boneNames() []string {
	idx := make([]int, 0, len(r.bones))
	for _, i := range r.bones {
		idx = append(idx, i)
	}
	slices.Sort(idx)
	names := make([]string, len(idx))
	for k, i := range idx {
		names[k] = r.doc.Nodes[i].Name
	}
	return names
}

// roles resolves m, or a guessed map when m is nil, to node indices by role. which names the rig in errors.
func (r *rig) roles(m *anim3d.BoneMap, which string) (map[string]int, error) {
	if m == nil {
		g, _ := anim3d.GuessBoneMap(r.boneNames())
		m = &g
	}
	out := map[string]int{}
	for role, bone := range m.Bones {
		if _, ok := humanoidChain[role]; !ok {
			return nil, fmt.Errorf("%s bone map: unknown role %q (want one of %v)", which, role, anim3d.HumanoidBones)
		}
		i, ok := r.bones[bone]
		if !ok {
			return nil, fmt.Errorf("%s bone map: role %s names bone %q, which the %s model does not have", which, role, bone, which)
		}
		out[role] = i
	}
	return out, nil
}

func (r *rig) pos(i int) math3d.Vec3 { return r.world[i].TransformPoint(math3d.Vec3{}) }

// Retarget carries the source document's clips onto the target rig, matching bones by humanoid role. A target bone turns as its source bone turns in world space, after a rest correction that points it the way the source bone points at rest, so rigs in different rest poses (a T-pose and an A-pose) still match; the target's hips also travel as the source's do, scaled by the ratio of their rest heights. Bones only one rig maps are left out, and target bones without a role keep their rest pose. Both rigs are taken to stand on Y = 0 facing the same way. The result is one sampled LINEAR animation per clip, its channels naming the target's node indices.
func Retarget(src, dst *gltf.Document, o RetargetOptions) ([]scene.GLBNodeAnimation, RetargetReport, error) {
	var rep RetargetReport
	if o.FPS <= 0 {
		return nil, rep, errors.New("retarget: fps must be positive")
	}
	sr, err := newRig(src)
	if err != nil {
		return nil, rep, fmt.Errorf("retarget: source: %w", err)
	}
	tr, err := newRig(dst)
	if err != nil {
		return nil, rep, fmt.Errorf("retarget: target: %w", err)
	}
	sRoles, err := sr.roles(o.SourceMap, "source")
	if err != nil {
		return nil, rep, err
	}
	tRoles, err := tr.roles(o.TargetMap, "target")
	if err != nil {
		return nil, rep, err
	}
	both := func(role string) bool {
		_, a := sRoles[role]
		_, b := tRoles[role]
		return a && b
	}
	for _, role := range anim3d.HumanoidBones {
		_, a := sRoles[role]
		_, b := tRoles[role]
		switch {
		case a && b:
			rep.Bones = append(rep.Bones, RetargetBone{Role: role, Source: src.Nodes[sRoles[role]].Name, Target: dst.Nodes[tRoles[role]].Name})
		case a:
			rep.SourceOnly = append(rep.SourceOnly, role)
		case b:
			rep.TargetOnly = append(rep.TargetOnly, role)
		}
	}
	if len(rep.Bones) == 0 {
		return nil, rep, errors.New("retarget: no humanoid role maps to a bone on both models; pass -map and -from-map bone maps")
	}
	// A target node a role drives, and its role.
	driven := map[int]string{}
	for _, b := range rep.Bones {
		if prev, dup := driven[tRoles[b.Role]]; dup {
			return nil, rep, fmt.Errorf("retarget: target bone %q maps to both %s and %s", b.Target, prev, b.Role)
		}
		driven[tRoles[b.Role]] = b.Role
	}

	// Rest correction per role: the rotation turning the target bone's rest direction onto the source bone's, taken from the first role toward which both rigs' bones point; a role without one borrows its parent role's.
	corr := map[string]math3d.Quat{}
	var correction func(role string) math3d.Quat
	correction = func(role string) math3d.Quat {
		if q, ok := corr[role]; ok {
			return q
		}
		q := math3d.QuatIdentity()
		found := false
		for _, next := range humanoidChain[role].toward {
			if !both(next) {
				continue
			}
			ds := sr.pos(sRoles[next]).Sub(sr.pos(sRoles[role]))
			dt := tr.pos(tRoles[next]).Sub(tr.pos(tRoles[role]))
			if ds.Len() > 1e-6 && dt.Len() > 1e-6 {
				q, found = fromToRotation(dt.Norm(), ds.Norm()), true
			}
			break
		}
		if !found {
			if p := humanoidChain[role].parent; p != "" {
				q = correction(p)
			}
		}
		corr[role] = q
		return q
	}

	// The hips carry the root motion, scaled by rest hip height.
	rep.HipScale = 1
	hips := -1
	if both("Hips") {
		hips = tRoles["Hips"]
		if hs, ht := sr.pos(sRoles["Hips"]).Y, tr.pos(hips).Y; hs > 1e-6 && ht > 1e-6 {
			rep.HipScale = float64(ht / hs)
		}
	}

	wantClip := map[string]bool{}
	for _, c := range o.Clips {
		wantClip[c] = true
	}
	var anims []scene.GLBNodeAnimation
	found := map[string]bool{}
	for ai, a := range src.Animations {
		if a.Name == "" || found[a.Name] || (len(wantClip) > 0 && !wantClip[a.Name]) {
			continue
		}
		found[a.Name] = true
		an, rc, err := retargetClip(sr, tr, sRoles, driven, correction, hips, rep.HipScale, ai, o.FPS)
		if err != nil {
			return nil, rep, fmt.Errorf("retarget: clip %q: %w", a.Name, err)
		}
		an.Name, rc.Name = a.Name, a.Name
		anims = append(anims, an)
		rep.Clips = append(rep.Clips, rc)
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
		for _, a := range src.Animations {
			if a.Name != "" && !slices.Contains(have, a.Name) {
				have = append(have, a.Name)
			}
		}
		return nil, rep, fmt.Errorf("retarget: the source has no clip %v (it has %v)", missing, have)
	}
	if len(anims) == 0 {
		return nil, rep, errors.New("retarget: the source has no named animation")
	}
	return anims, rep, nil
}

func retargetClip(sr, tr *rig, sRoles map[string]int, driven map[int]string, correction func(string) math3d.Quat, hips int, hipScale float64, ai, fps int) (scene.GLBNodeAnimation, RetargetClip, error) {
	var an scene.GLBNodeAnimation
	var rc RetargetClip
	p, err := anim3d.NewPlayer(sr.doc)
	if err != nil {
		return an, rc, err
	}
	p.SetLoop(false)
	if err := p.Play(ai); err != nil {
		return an, rc, err
	}
	dur := p.Duration()
	frames := int(math.Ceil(dur.Seconds()*float64(fps)-1e-4)) + 1
	frames = max(frames, 1)
	rc.Duration = dur.Seconds()

	// Target channels in node order: a rotation for every driven bone, and the hips' translation.
	var nodes []int
	for n := range driven {
		nodes = append(nodes, n)
	}
	slices.Sort(nodes)
	rotCh := make(map[int]int, len(nodes))
	for _, n := range nodes {
		rotCh[n] = len(an.Channels)
		an.Channels = append(an.Channels, scene.GLBNodeChannel{Node: n, Path: "rotation"})
	}
	posCh := -1
	if hips >= 0 {
		posCh = len(an.Channels)
		an.Channels = append(an.Channels, scene.GLBNodeChannel{Node: hips, Path: "translation"})
	}

	nt := len(tr.doc.Nodes)
	srcRot := make([]math3d.Quat, len(sr.doc.Nodes))
	gRot := make([]math3d.Quat, nt)
	gMat := make([]math3d.Mat4, nt)
	prev := make([]math3d.Quat, nt)
	for f := range frames {
		t := min(time.Duration(math.Round(float64(f)*float64(time.Second)/float64(fps))), dur)
		if f == frames-1 {
			t = dur
		}
		// glTF needs strictly increasing times, which a last frame within float32 rounding of the one before would break.
		if n := len(an.Times); n > 0 && float32(t.Seconds()) <= an.Times[n-1] {
			continue
		}
		an.Times = append(an.Times, float32(t.Seconds()))
		p.Seek(t)
		for _, i := range sr.order {
			srcRot[i] = p.LocalTransform(i).Rot
			if pa := sr.parent[i]; pa >= 0 {
				srcRot[i] = srcRot[pa].Mul(srcRot[i]).Norm()
			}
		}
		for _, i := range tr.order {
			local := tr.rest[i]
			pa := tr.parent[i]
			parentRot, parentMat := math3d.QuatIdentity(), math3d.Mat4Identity()
			if pa >= 0 {
				parentRot, parentMat = gRot[pa], gMat[pa]
			}
			if role, ok := driven[i]; ok {
				s := sRoles[role]
				// The source bone's turn from its rest, in world space, applied to the target bone pointed the source bone's way at rest.
				g := srcRot[s].Mul(sr.rot[s].Conj()).Mul(correction(role)).Mul(tr.rot[i]).Norm()
				local.Rot = parentRot.Conj().Mul(g).Norm()
				if prev[i].Dot(local.Rot) < 0 {
					local.Rot = math3d.Quat{X: -local.Rot.X, Y: -local.Rot.Y, Z: -local.Rot.Z, W: -local.Rot.W}
				}
				prev[i] = local.Rot
				q := local.Rot
				an.Channels[rotCh[i]].Values = append(an.Channels[rotCh[i]].Values, q.X, q.Y, q.Z, q.W)
				if i == hips {
					sp := p.WorldTransform(s).TransformPoint(math3d.Vec3{})
					w := tr.pos(i).Add(sp.Sub(sr.pos(s)).Scale(float32(hipScale)))
					inv, ok := parentMat.Inverse()
					if !ok {
						return an, rc, fmt.Errorf("the hips' parent %q has a singular transform", tr.doc.Nodes[pa].Name)
					}
					local.Pos = inv.TransformPoint(w)
					an.Channels[posCh].Values = append(an.Channels[posCh].Values, local.Pos.X, local.Pos.Y, local.Pos.Z)
				}
			}
			gRot[i] = parentRot.Mul(local.Rot).Norm()
			gMat[i] = parentMat.Mul(math3d.TRS(local.Pos, local.Rot, local.Scale))
		}
	}
	rc.Frames = len(an.Times)
	return an, rc, nil
}

// fromToRotation is the shortest rotation turning unit vector a onto unit vector b, a half turn about an axis perpendicular to a when they are opposite.
func fromToRotation(a, b math3d.Vec3) math3d.Quat {
	d := a.Dot(b)
	if d < -0.999999 {
		axis := math3d.Vec3{X: 1}.Cross(a)
		if axis.Len() < 1e-6 {
			axis = math3d.Vec3{Y: 1}.Cross(a)
		}
		return math3d.QuatFromAxisAngle(axis.Norm(), math.Pi)
	}
	c := a.Cross(b)
	return math3d.Quat{X: c.X, Y: c.Y, Z: c.Z, W: 1 + d}.Norm()
}
