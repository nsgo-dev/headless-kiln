package gngrease

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
)

// Merge Layers modes (NodeGeometryMergeLayers.mode).
const (
	mergeByName = iota
	mergeByID
)

// mergeLayers merges the selected layers that share a name, or a Group ID, into the first of them, in its place: its name, transform and opacity, the others' drawings moved into its space and joined after its own, and the mean of their layer attributes. Layers not selected stay as they are.
func mergeLayers(x *gn.Exec) error {
	g, err := x.Geometry("Grease Pencil")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	id, err := x.Field("Group ID", gn.TInt)
	if err != nil {
		return err
	}
	gp := g.GreasePencil
	if gp == nil || len(gp.Layers) == 0 {
		x.Set("Grease Pencil", gn.GeometryValue(g))
		return nil
	}
	ctx := gn.NewContext(gp, gn.Layer)
	s, err := ctx.Eval(sel)
	if err != nil {
		return err
	}
	ids, err := ctx.Eval(id)
	if err != nil {
		return err
	}
	var groups [][]int32
	byKey := map[any]int{}
	for i, l := range gp.Layers {
		if !s.Bool(i) {
			groups = append(groups, []int32{int32(i)})
			continue
		}
		var key any = l.Name
		if x.Storage().Int("mode") == mergeByID {
			key = ids.Int(i)
		}
		k, ok := byKey[key]
		if !ok {
			k = len(groups)
			byKey[key] = k
			groups = append(groups, nil)
		}
		groups[k] = append(groups[k], int32(i))
	}
	out := &gn.GreasePencil{Depth3D: gp.Depth3D, Materials: gp.Materials}
	for _, members := range groups {
		first := gp.Layers[members[0]]
		l := *first
		if len(members) > 1 {
			l.Drawing = mergeDrawings(gp, first, members)
		}
		out.Layers = append(out.Layers, &l)
	}
	for _, a := range gp.Attrs().List {
		out.Set(&gn.Attribute{Name: a.Name, Domain: gn.Layer, DataType: a.DataType, Data: gn.MixGroups(a.Data.Expand(len(gp.Layers)), groups, true)})
	}
	og := g.Copy()
	og.GreasePencil = out
	x.Set("Grease Pencil", gn.GeometryValue(og))
	return nil
}

// mergeDrawings joins the drawings of layers members of gp, each moved from its layer's space into first's.
func mergeDrawings(gp *gn.GreasePencil, first *gn.GPLayer, members []int32) *gn.Curves {
	inv, _ := first.Transform.Inverse()
	parts := make([]*gn.Geometry, len(members))
	for k, m := range members {
		l := gp.Layers[m]
		parts[k] = &gn.Geometry{Curves: gngeom.Transform(l.Drawing, inv.Mul(l.Transform)).(*gn.Curves)}
	}
	if c := gngeom.Join(parts...).Curves; c != nil {
		return c
	}
	return gn.EmptyDrawing()
}

// namedLayerSelection is true on the layers named Name: on a Grease Pencil's layer domain, and on all of a layer's drawing.
func namedLayerSelection(x *gn.Exec) error {
	name, err := x.Single("Name", gn.TString)
	if err != nil {
		return err
	}
	x.SetField("Selection", gn.FromInput(gn.TBool, layerNamed{name: name.S[0]}))
	return nil
}

type layerNamed struct{ name string }

func (in layerNamed) Eval(c *gn.Context) (*gn.Array, error) {
	out := gn.NewArray(gn.TBool, c.N)
	switch comp := c.Comp.(type) {
	case *gn.GreasePencil:
		if c.Domain == gn.Layer {
			for i, l := range comp.Layers {
				out.B[i] = l.Name == in.name
			}
		}
	case *gn.Curves:
		if comp.Layer != nil && comp.Layer.GP.Layers[comp.Layer.Index].Name == in.name {
			for i := range out.B {
				out.B[i] = true
			}
		}
	}
	return out, nil
}
