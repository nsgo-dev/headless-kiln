package scenesubway

import (
	"context"
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneinspect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SkinSculpt binds sc, a sculpt wrapped by WrapSculptAsScene and painted by PaintSculpt (so its parts are final), to the bones of f, with toWorld the transform the mesh modifiers applied from sculpt space (MeshProcessReport.Transform). It adds one joint node per bone under the root node, in the bones' hierarchy, each at toWorld applied to its head with unit scale (so IK, which needs uniform scale, can turn it) and a rest rotation that is the identity, or boneRestRotation for a bone with orient: bone, builds a glTF-style skin whose inverse bind matrices invert the joints' rest world matrices (the mesh stays in the root's identity space, so every joint matrix is the identity at rest), and gives every part one set of four influences per vertex, evaluated at the vertex's sculpt-space position (see SculptField.boneWeights).
func SkinSculpt(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4) (scenesculpt.SculptSkin, error) {
	return SkinSculptCtx(context.Background(), sc, f, toWorld)
}

// SkinSculptJoints builds the skeleton joint hierarchy of f under sc's root
// without computing per-vertex skin weights. Used by draft builds so assembly
// parts with attachTo can bind to joints without paying full skin-weight cost.
func SkinSculptJoints(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4) error {
	if !f.HasBones() {
		return errors.New("sculpt skin: the sculpt declares no bones")
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || sc.Built.Layers[scenesculpt.SculptRootName] == nil {
		return errors.New("sculpt skin: expected a sculpt wrapped by WrapSculptAsScene")
	}
	_, err := attachSculptJoints(sc, f, toWorld)
	return err
}

func attachSculptJoints(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4) (*scenemodel.Skin, error) {
	b := sc.Built
	d := b.Drawables[0]
	root := b.Layers[scenesculpt.SculptRootName]

	joints := make([]*scene3d.Node, len(f.Bones))
	world := make([]math3d.Vec3, len(f.Bones))
	rest := make([]math3d.Quat, len(f.Bones))
	for i, bn := range f.Bones {
		world[i] = toWorld.TransformPoint(scenesculpt.Vec3f(bn.Head))
		rest[i] = math3d.QuatIdentity()
		if bn.AlongBone {
			rest[i] = scenesculpt.BoneRestRotation(toWorld.TransformPoint(scenesculpt.Vec3f(bn.Tail)).Sub(world[i]))
		}
		n := scene3d.NewNode(bn.Name)
		parent, local, rot := root, world[i], rest[i]
		if bn.Parent >= 0 {
			inv := rest[bn.Parent].Conj()
			parent, local, rot = joints[bn.Parent], inv.RotateVec3(world[i].Sub(world[bn.Parent])), inv.Mul(rest[i]).Norm()
		}
		n.SetPosition(local)
		n.SetRotation(rot)
		if err := parent.AddChild(n); err != nil {
			return nil, err
		}
		joints[i] = n
	}
	ibm := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		m, ok := j.WorldMatrix().Inverse()
		if !ok {
			return nil, errors.New("sculpt skin: a joint's rest matrix is not invertible")
		}
		ibm[i] = m
	}
	skin := &scenemodel.Skin{Name: d.Object, Joints: joints, InverseBind: ibm}
	d.Skin = skin
	b.Skins = append(b.Skins, skin)
	return skin, nil
}

// SkinSculptCtx is SkinSculpt that stops promptly when ctx is cancelled.
func SkinSculptCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4) (scenesculpt.SculptSkin, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return scenesculpt.SculptSkin{}, err
	}
	var out scenesculpt.SculptSkin
	if !f.HasBones() {
		return out, errors.New("sculpt skin: the sculpt declares no bones")
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || sc.Built.Layers[scenesculpt.SculptRootName] == nil {
		return out, errors.New("sculpt skin: expected a sculpt wrapped by WrapSculptAsScene")
	}
	if f.HasShells() && sc.SculptShellTags == nil {
		return out, errors.New("sculpt skin: a sculpt with separate shells must be painted by PaintSculpt first")
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return out, errors.New("sculpt skin: the mesh transform is not invertible")
	}
	if _, err := attachSculptJoints(sc, f, toWorld); err != nil {
		return out, err
	}
	d := sc.Built.Drawables[0]

	out.Bones = make([]scenesculpt.SculptBoneInfo, len(f.Bones))
	for i, bn := range f.Bones {
		out.Bones[i].Name = bn.Name
		if bn.Parent >= 0 {
			out.Bones[i].Parent = f.Bones[bn.Parent].Name
		}
	}
	keeps := f.NewKeeps(scenesculpt.BlendBones, f.SkinBlend)
	for pi := range d.Parts {
		p := &d.Parts[pi]
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, len(p.Mesh.Positions)), Weights: make([]math3d.Vec4, len(p.Mesh.Positions))}
		if err := scenesculpt.ParallelChunksCtx(ctx, len(p.Mesh.Positions), func(lo, hi int) {
			ws := NewSculptWeightScratch(f)
			near := keeps.Cursor()
			for v := lo; v < hi; v++ {
				if (v&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(p.Mesh.Positions[v])
				// A vertex takes its weights from the surface it came from: the main solid, or its separate shell.
				x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
				sf, keep := near.At(sc.ShellTag(pi, v), x, y, z)
				ps.Joints[v], ps.Weights[v] = sf.BoneWeightsOf(keep, x, y, z, ws)
			}
		}); err != nil {
			return out, err
		}
		p.Skin = ps
	}
	partSculptLimbs(d, f)
	for pi := range d.Parts {
		ps := d.Parts[pi].Skin
		for v, js := range ps.Joints {
			w := ps.Weights[v]
			infl := 0
			for k, wk := range [4]float32{w.X, w.Y, w.Z, w.W} {
				if wk > 0 {
					infl++
					out.Bones[js[k]].InfluencedVertices++
				}
			}
			out.MaxInfluences = max(out.MaxInfluences, infl)
		}
	}
	return out, nil
}

// partSculptLimbs takes away what a limb's bones hold of another limb that only lies close to it: a skin blend wider than the gap between two thighs reaches across it, and one leg would drag the other along. Where limbs grow together, as at the crotch, their blend stays (see autorig.PartLimbs).
func partSculptLimbs(d *scenemodel.Drawable, f *sceneclothedit2.SculptField) {
	bones := make([]autorig.Bone, len(f.Bones))
	for i, bn := range f.Bones {
		bones[i] = autorig.Bone{Name: bn.Name, Parent: bn.Parent, Head: bn.Head, Tail: bn.Tail}
	}
	var m autorig.Mesh
	var infl []autorig.Influence
	for pi := range d.Parts {
		p := &d.Parts[pi]
		at, n := int32(len(m.Positions)), len(p.Mesh.Positions)
		for v, q := range p.Mesh.Positions {
			w := p.Skin.Weights[v]
			m.Positions = append(m.Positions, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)})
			infl = append(infl, autorig.Influence{Joints: p.Skin.Joints[v], Weights: [4]float32{w.X, w.Y, w.Z, w.W}})
		}
		for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
			m.Triangles = append(m.Triangles, [3]int32{at + int32(p.Mesh.Indices[t]), at + int32(p.Mesh.Indices[t+1]), at + int32(p.Mesh.Indices[t+2])})
		}
		if len(p.Mesh.Indices) == 0 {
			for t := 0; t+2 < n; t += 3 {
				m.Triangles = append(m.Triangles, [3]int32{at + int32(t), at + int32(t) + 1, at + int32(t) + 2})
			}
		}
	}
	if autorig.PartLimbs(m, bones, infl) == 0 {
		return
	}
	at := 0
	for pi := range d.Parts {
		ps := d.Parts[pi].Skin
		for v := range ps.Joints {
			in := infl[at+v]
			ps.Joints[v], ps.Weights[v] = in.Joints, math3d.Vec4{X: in.Weights[0], Y: in.Weights[1], Z: in.Weights[2], W: in.Weights[3]}
		}
		at += len(ps.Joints)
	}
}

func NewSculptWeightScratch(f *sceneclothedit2.SculptField) *scenesculpt.SculptWeightScratch {
	return &scenesculpt.SculptWeightScratch{Prim: make([]float64, len(f.Prims)), Mirrored: make([]bool, len(f.Prims)), Bone: make([]float64, len(f.Bones)), Env: make([]float64, len(f.Bones)), Dists: make([]float64, len(f.Bones))}
}

// SkinCheckDiagnostics runs kiln inspect's skin checks (skin-weights-invalid, skin-vertex-unweighted, skin-influences-dropped, skin-joint-unweighted, skin-weight-bleed, skin-joint-outside) on the skins of s, a scene built without a scene file such as a skinned sculpt.
func SkinCheckDiagnostics(s *sceneclothedit1.Scene) []diag.Diagnostic {
	if s == nil || s.Built == nil {
		return nil
	}
	in := &sceneinspect.Inspector{S: s, ByID: map[string]*scenescatter.ObjInfo{}}
	in.SkinChecks()
	diag.Sort(in.Ds)
	return in.Ds
}
