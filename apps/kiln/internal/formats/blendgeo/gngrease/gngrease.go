// Package gngrease evaluates the Grease Pencil nodes of Blender's geometry nodes on the Grease Pencil component: Curves to Grease Pencil, Grease Pencil to Curves, Merge Layers, Named Layer Selection and Set Grease Pencil Color, Depth and Softness.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_grease_fixtures.py, without reference to Blender's source code.
package gngrease

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeCurvesToGreasePencil":     {Exec: curvesToGreasePencil},
		"GeometryNodeGreasePencilToCurves":     {Exec: greasePencilToCurves},
		"GeometryNodeMergeLayers":              {Exec: mergeLayers},
		"GeometryNodeInputNamedLayerSelection": {Exec: namedLayerSelection},
		"GeometryNodeSetGreasePencilColor":     {Exec: setColor},
		"GeometryNodeSetGreasePencilDepth":     {Exec: setDepth},
		"GeometryNodeSetGreasePencilSoftness":  {Exec: setSoftness},
	}
}

// gather returns the elements of a at idx, in turn.
func gather(a *gn.Array, idx []int) *gn.Array {
	out := gn.NewArray(a.Type, len(idx))
	for j, i := range idx {
		out.Copy(j, a, i)
	}
	return out
}

// selected returns the indices sel holds true for, on domain d of comp.
func selected(comp gn.Component, d gn.Domain, sel *gn.Field) ([]int, error) {
	ctx := gn.NewContext(comp, d)
	s, err := ctx.Eval(sel)
	if err != nil {
		return nil, err
	}
	var out []int
	for i := range ctx.N {
		if s.Bool(i) {
			out = append(out, i)
		}
	}
	return out, nil
}
