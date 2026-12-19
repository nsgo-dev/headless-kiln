package scenemesh

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AddMorphShape adds to b a morph target named name that moves every visible vertex to where shape, a deformed copy of b with the same visible drawables, parts and vertices in the same order, holds it at rest. The offsets are measured in world space at rest and carried into each part's own space, its node's for a rigid part and its skin's bind space for a skinned one, so the target adds to the base before skinning as glTF applies it. A drawable none of whose vertices move gets no target. Moves within a millionth of the model's size count as none, so the rounding of a re-exported copy does not make every vertex a mover.
func AddMorphShape(b, shape *scenemodel.Built, name string) (scenecore3.AddedShape, error) {
	rep := scenecore3.AddedShape{Name: name}
	base, deformed := scenecore5.VisibleDrawableParts(b), scenecore5.VisibleDrawableParts(shape)
	if len(base) != len(deformed) {
		return rep, fmt.Errorf("the shape has %d visible mesh parts, the model %d; it must be the model deformed, with the same meshes in the same order", len(deformed), len(base))
	}
	for i, bp := range base {
		sp := deformed[i]
		if nb, ns := len(bp.D.Parts[bp.Pi].Mesh.Positions), len(sp.D.Parts[sp.Pi].Mesh.Positions); nb != ns {
			return rep, fmt.Errorf("part %d of %s has %d vertices, but the shape's part %d of %s has %d; the shape must keep the model's vertices", bp.Pi, bp.D.Object, nb, sp.Pi, sp.D.Object, ns)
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
		p, q := &bp.D.Parts[bp.Pi], &sp.D.Parts[sp.Pi]
		mb, ms := scenecore5.RestVertexMatrices(bp.D, p, jms), scenecore5.RestVertexMatrices(sp.D, q, jms)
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
					return rep, fmt.Errorf("part %d of %s: vertex %d has a singular rest transform", bp.Pi, bp.D.Object, v)
				}
				t.Positions[v] = inv.MulVec3(dw)
				rep.Vertices++
				rep.MaxMove = max(rep.MaxMove, l)
			}
			if withNormals {
				// A normal goes to world space by the inverse transpose and comes back by the transpose.
				nb := p.Mesh.Normals[v].Norm()
				nw, ok := scenecore3.NormalToWorld(ms(v), q.Mesh.Normals[v])
				if ok {
					nl := mb(v).Mat3().Transpose().MulVec3(nw).Norm()
					if d := nl.Sub(nb); float64(d.Len()) > 1e-6 {
						t.Normals[v] = d
					}
				}
			}
		}
		if _, seen := byDrawable[bp.D]; !seen {
			order = append(order, bp.D)
		}
		byDrawable[bp.D] = append(byDrawable[bp.D], partTarget{bp.Pi, t})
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
		if err := AppendMorphTargets(d, targets); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// appendMorphTargets adds to every part of d the targets of added at that index, every part the same names in the same order, after the targets d already has, at weight 0.
func AppendMorphTargets(d *scenemodel.Drawable, added [][]scenemodel.MorphTarget) error {
	existingNames := d.MorphTargetNames()
	if len(added) > 0 {
		for _, t := range added[0] {
			if slices.Contains(existingNames, t.Name) {
				return fmt.Errorf("%s already has a morph target named %q", d.Object, t.Name)
			}
		}
	}
	var existing *MorphCapture
	if len(existingNames) > 0 {
		if existing = CaptureMorphs(d); existing == nil {
			return fmt.Errorf("%s has morph targets that no longer fit its vertices", d.Object)
		}
	}
	var weights []float32
	if existing != nil {
		weights = existing.Weights
	}
	if len(added) > 0 {
		weights = append(weights, make([]float32, len(added[0]))...)
	}
	for pi := range d.Parts {
		var all []scenemodel.MorphTarget
		if existing != nil {
			all = append(all, existing.Parts[pi].Targets...)
		}
		if err := d.SetMorphTargets(pi, append(all, added[pi]...)); err != nil {
			return err
		}
	}
	return d.SetMorphWeights(weights)
}
