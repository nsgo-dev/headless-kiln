package gngrease

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
)

// curvesToGreasePencil makes a Grease Pencil of the selected curves, as one layer named as the geometry, or with Instances as Layers of the selected instances, a layer each.
func curvesToGreasePencil(x *gn.Exec) error {
	g, err := x.Geometry("Curves")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	layers, err := x.Single("Instances as Layers", gn.TBool)
	if err != nil {
		return err
	}
	var gp *gn.GreasePencil
	if layers.B[0] {
		gp, err = instancesToLayers(x.Env, g.Instances, sel)
	} else {
		gp, err = curvesToLayer(g, sel)
	}
	if err != nil {
		return err
	}
	x.Set("Grease Pencil", gn.GeometryValue(&gn.Geometry{GreasePencil: gp, Name: g.Name}))
	return nil
}

// curvesToLayer is the Grease Pencil of one layer, named as g, whose drawing is g's selected curves; nil when there are none.
func curvesToLayer(g *gn.Geometry, sel *gn.Field) (*gn.GreasePencil, error) {
	c := g.Curves
	if c == nil || c.Size(gn.Curve) == 0 {
		return nil, nil
	}
	keep, err := selected(c, gn.Curve, sel)
	if err != nil {
		return nil, err
	}
	del := make([]bool, c.Size(gn.Curve))
	for i := range del {
		del[i] = true
	}
	for _, i := range keep {
		del[i] = false
	}
	if c = gngeom.DeleteCurves(c, gn.Curve, del); c == nil {
		return nil, nil
	}
	mats := c.Materials
	c = c.Copy()
	c.Materials = nil
	return &gn.GreasePencil{Layers: []*gn.GPLayer{{Name: g.Name, Transform: gn.Identity, Opacity: 1, Drawing: c}}, Materials: mats}, nil
}

// instancesToLayers is the Grease Pencil of a layer per selected instance of in: named as the geometry it places, moved by its transform, drawing that geometry's curves with a material_index, or nothing where it has no curves, with the instance's opacity and its other attributes on the layer; nil when there are no instances.
func instancesToLayers(env *gn.Env, in *gn.Instances, sel *gn.Field) (*gn.GreasePencil, error) {
	if in == nil || len(in.Refs) == 0 {
		return nil, nil
	}
	keep, err := selected(in, gn.Instance, sel)
	if err != nil {
		return nil, err
	}
	gp := &gn.GreasePencil{}
	for _, i := range keep {
		rg := gngeom.ReferenceGeometry(env, in.References[in.Refs[i]])
		d := gn.EmptyDrawing()
		if rg.Curves != nil {
			d = gngeom.RemapMaterials(rg.Curves, gngeom.AddMaterials(&gp.Materials, rg.Curves.Materials))
			d.Materials = nil
		}
		gp.Layers = append(gp.Layers, &gn.GPLayer{Name: rg.Name, Transform: in.Transform(i), Opacity: 1, Drawing: d})
	}
	for _, a := range in.Attrs().List {
		if a.Name == "opacity" && a.DataType == gn.DFloat {
			// An opacity, as Grease Pencil to Curves gives its instances, is the layers' own.
			for k, i := range keep {
				gp.Layers[k].Opacity = a.Data.Expand(len(in.Refs)).F[i]
			}
			continue
		}
		if a.Name == "instance_transform" {
			continue
		}
		gp.Set(&gn.Attribute{Name: a.Name, Domain: gn.Layer, DataType: a.DataType, Data: gather(a.Data.Expand(len(in.Refs)), keep)})
	}
	return gp, nil
}

// greasePencilToCurves makes curves of the selected layers' drawings, each moved by its layer's transform and joined, or with Layers as Instances an instance of each drawing placed by its layer's transform.
//
// Blender 5.2 gives the k-th selected layer the attributes of the k-th layer rather than its own, which shows only when the selection skips a layer; kiln does the same, so the output matches.
func greasePencilToCurves(x *gn.Exec) error {
	g, err := x.Geometry("Grease Pencil")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	asInstances, err := x.Single("Layers as Instances", gn.TBool)
	if err != nil {
		return err
	}
	gp := g.GreasePencil
	if gp == nil || len(gp.Layers) == 0 {
		x.Set("Curves", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	picked, err := selected(gp, gn.Layer, sel)
	if err != nil {
		return err
	}
	firsts := make([]int, len(picked))
	for k := range firsts {
		firsts[k] = k
	}
	if asInstances.B[0] {
		refs := make([]*gn.Reference, len(picked))
		idx := make([]int32, len(picked))
		xf := make([]gn.Mat4, len(picked))
		opacity := gn.NewArray(gn.TFloat, len(picked))
		for k, li := range picked {
			l := gp.Layers[li]
			d := l.Drawing.Copy()
			d.Materials = gp.Materials
			refs[k] = &gn.Reference{Geometry: &gn.Geometry{Curves: d, Name: l.Name}}
			idx[k], xf[k] = int32(k), l.Transform
			opacity.F[k] = l.Opacity
		}
		in := gngeom.NewInstances(refs, idx, xf)
		for _, a := range gp.Attrs().List {
			in.Set(&gn.Attribute{Name: a.Name, Domain: gn.Instance, DataType: a.DataType, Data: gather(a.Data.Expand(len(gp.Layers)), firsts)})
		}
		in.Set(&gn.Attribute{Name: "opacity", Domain: gn.Instance, DataType: gn.DFloat, Data: opacity})
		x.Set("Curves", gn.GeometryValue(&gn.Geometry{Instances: in, Name: g.Name}))
		return nil
	}
	var parts []*gn.Geometry
	for k, li := range picked {
		l := gp.Layers[li]
		n := l.Drawing.Size(gn.Point)
		if l.Drawing.Size(gn.Curve) == 0 {
			continue
		}
		c := gngeom.Transform(l.Drawing, l.Transform).(*gn.Curves)
		if c.Get("opacity") == nil {
			ones := gn.NewArray(gn.TFloat, n)
			for i := range ones.F {
				ones.F[i] = 1
			}
			c.Set(&gn.Attribute{Name: "opacity", Domain: gn.Point, DataType: gn.DFloat, Data: ones})
		}
		for _, a := range gp.Attrs().List {
			if c.Get(a.Name) != nil {
				continue
			}
			c.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: gather(a.Data.Expand(len(gp.Layers)), repeat(k, n))})
		}
		parts = append(parts, &gn.Geometry{Curves: c})
	}
	out := gngeom.Join(parts...)
	out.Name = ""
	if out.Curves != nil {
		out.Curves = out.Curves.Copy()
		out.Curves.Materials = gp.Materials
	}
	x.Set("Curves", gn.GeometryValue(out))
	return nil
}

// repeat returns n copies of i.
func repeat(i, n int) []int {
	out := make([]int, n)
	for k := range out {
		out[k] = i
	}
	return out
}
