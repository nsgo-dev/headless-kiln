package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// AddedShape is a morph target AddMorphShape added: the vertices it moves and the farthest it moves one, in metres at rest.
type AddedShape struct {
	Name     string  `json:"name"`
	Vertices int     `json:"vertices"`
	MaxMove  float64 `json:"maxMove"`
}

// AddMorphShape adds to b a morph target named name that moves every visible vertex to where shape, a deformed copy of b with the same visible drawables, parts and vertices in the same order, holds it at rest. The offsets are measured in world space at rest and carried into each part's own space, its node's for a rigid part and its skin's bind space for a skinned one, so the target adds to the base before skinning as glTF applies it. A drawable none of whose vertices move gets no target. Moves within a millionth of the model's size count as none, so the rounding of a re-exported copy does not make every vertex a mover.
func AddMorphShape(b, shape *scenemodel.Built, name string) (AddedShape, error) {
	rep := AddedShape{Name: name}
	base, deformed := visibleDrawableParts(b), visibleDrawableParts(shape)
	if len(base) != len(deformed) {
		return rep, fmt.Errorf("the shape has %d visible mesh parts, the model %d; it must be the model deformed, with the same meshes in the same order", len(deformed), len(base))
	}
	for i, bp := range base {
		sp := deformed[i]
		if nb, ns := len(bp.d.Parts[bp.pi].Mesh.Positions), len(sp.d.Parts[sp.pi].Mesh.Positions); nb != ns {
			return rep, fmt.Errorf("part %d of %s has %d vertices, but the shape's part %d of %s has %d; the shape must keep the model's vertices", bp.pi, bp.d.Object, nb, sp.pi, sp.d.Object, ns)
		}
	}
	box, ok := RestWorldBounds(b)
	if !ok {
		return rep, fmt.Errorf("the model has no visible vertices")
	}
	eps := 1e-6 * float64(box.Size().Len())
	jms := map[*scenemodel.Skin][]math3d.Mat4{}

	type partTarget struct {
		pi int
		t  scenemodel.MorphTarget
	}
	byDrawable := map[*scenemodel.Drawable][]partTarget{}
	var order []*scenemodel.Drawable
	for i, bp := range base {
		sp := deformed[i]
		p, q := &bp.d.Parts[bp.pi], &sp.d.Parts[sp.pi]
		mb, ms := restVertexMatrices(bp.d, p, jms), restVertexMatrices(sp.d, q, jms)
		n := len(p.Mesh.Positions)
		t := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)}
		withNormals := len(p.Mesh.Normals) == n && len(q.Mesh.Normals) == n
		if withNormals {
			t.Normals = make([]math3d.Vec3, n)
		}
		for v := range n {
			wb, ws := mb(v).TransformPoint(p.Mesh.Positions[v]), ms(v).TransformPoint(q.Mesh.Positions[v])
			dw := ws.Sub(wb)
			if l := float64(dw.Len()); l > eps {
				inv, ok := mb(v).Mat3().Inverse()
				if !ok {
					return rep, fmt.Errorf("part %d of %s: vertex %d has a singular rest transform", bp.pi, bp.d.Object, v)
				}
				t.Positions[v] = inv.MulVec3(dw)
				rep.Vertices++
				rep.MaxMove = max(rep.MaxMove, l)
			}
			if withNormals {
				// A normal goes to world space by the inverse transpose and comes back by the transpose.
				nb := p.Mesh.Normals[v].Norm()
				nw, ok := normalToWorld(ms(v), q.Mesh.Normals[v])
				if ok {
					nl := mb(v).Mat3().Transpose().MulVec3(nw).Norm()
					if d := nl.Sub(nb); float64(d.Len()) > 1e-6 {
						t.Normals[v] = d
					}
				}
			}
		}
		if _, seen := byDrawable[bp.d]; !seen {
			order = append(order, bp.d)
		}
		byDrawable[bp.d] = append(byDrawable[bp.d], partTarget{bp.pi, t})
	}
	if rep.Vertices == 0 {
		return rep, fmt.Errorf("the shape moves no vertex; it must be the model deformed")
	}
	rep.MaxMove = math.Round(rep.MaxMove*1e6) / 1e6
	for _, d := range order {
		pts := byDrawable[d]
		moved := false
		for _, pt := range pts {
			moved = moved || slices.ContainsFunc(pt.t.Positions, func(v math3d.Vec3) bool { return v != (math3d.Vec3{}) })
		}
		if !moved {
			continue
		}
		// pts holds every part of a visible drawable.
		targets := make([][]scenemodel.MorphTarget, len(d.Parts))
		for _, pt := range pts {
			targets[pt.pi] = []scenemodel.MorphTarget{pt.t}
		}
		if err := appendMorphTargets(d, targets); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// appendMorphTargets adds to every part of d the targets of added at that index, every part the same names in the same order, after the targets d already has, at weight 0.
func appendMorphTargets(d *scenemodel.Drawable, added [][]scenemodel.MorphTarget) error {
	existingNames := d.MorphTargetNames()
	if len(added) > 0 {
		for _, t := range added[0] {
			if slices.Contains(existingNames, t.Name) {
				return fmt.Errorf("%s already has a morph target named %q", d.Object, t.Name)
			}
		}
	}
	var existing *morphCapture
	if len(existingNames) > 0 {
		if existing = captureMorphs(d); existing == nil {
			return fmt.Errorf("%s has morph targets that no longer fit its vertices", d.Object)
		}
	}
	var weights []float32
	if existing != nil {
		weights = existing.weights
	}
	if len(added) > 0 {
		weights = append(weights, make([]float32, len(added[0]))...)
	}
	for pi := range d.Parts {
		var all []scenemodel.MorphTarget
		if existing != nil {
			all = append(all, existing.parts[pi].targets...)
		}
		if err := d.SetMorphTargets(pi, append(all, added[pi]...)); err != nil {
			return err
		}
	}
	return d.SetMorphWeights(weights)
}

type drawablePart struct {
	d  *scenemodel.Drawable
	pi int
}

// visibleDrawableParts lists the parts of b's visible drawables in drawable order.
func visibleDrawableParts(b *scenemodel.Built) []drawablePart {
	var out []drawablePart
	if b == nil {
		return nil
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			out = append(out, drawablePart{d, pi})
		}
	}
	return out
}

// restVertexMatrices returns, for part p of d, the function giving the matrix that takes vertex v to its rest world position: its node's world matrix for a rigid part, its blended joint matrices for a skinned one, and the identity for a WorldSpace skin.
func restVertexMatrices(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) func(v int) math3d.Mat4 {
	if !partSkinned(d, p) || !skinLengthsMatch(p) {
		wm := d.Node.WorldMatrix()
		return func(int) math3d.Mat4 { return wm }
	}
	if d.Skin.WorldSpace {
		return func(int) math3d.Mat4 { return math3d.Mat4Identity() }
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = skinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	return func(v int) math3d.Mat4 { return blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm) }
}

// normalToWorld returns the unit world normal of the local normal n under m.
func normalToWorld(m math3d.Mat4, n math3d.Vec3) (math3d.Vec3, bool) {
	inv, ok := m.Mat3().Inverse()
	if !ok {
		return math3d.Vec3{}, false
	}
	w := inv.Transpose().MulVec3(n)
	if w.Len() == 0 {
		return math3d.Vec3{}, false
	}
	return w.Norm(), true
}
