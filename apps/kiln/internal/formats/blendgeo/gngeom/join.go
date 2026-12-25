package gngeom

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// joinGeometry joins its inputs, in link order, component by component: meshes, point clouds, curves and instances are each concatenated into one, and an attribute some of them lack is the default value there; their bundles are joined, keeping an item of a name from the first input that has it.
func joinGeometry(x *gn.Exec) error {
	ins, err := x.Ins("Geometry")
	if err != nil {
		return err
	}
	var gs []*gn.Geometry
	for _, v := range ins {
		if v.Geometry != nil {
			gs = append(gs, v.Geometry)
		}
	}
	x.Set("Geometry", gn.GeometryValue(Join(gs...)))
	return nil
}

// The For Each Geometry Element zone joins the geometry each element generates as Join Geometry does.
func init() { gn.JoinGeometry = Join }

// Join joins geometry sets gs as Join Geometry does.
func Join(gs ...*gn.Geometry) *gn.Geometry {
	out := &gn.Geometry{}
	var meshes []*gn.Mesh
	var points []*gn.PointCloud
	var curves []*gn.Curves
	var instances []*gn.Instances
	var greases []*gn.GreasePencil
	volumes := 0
	for _, g := range gs {
		if out.Name == "" {
			out.Name = g.Name
		}
		out.Bundle = mergeBundles(out.Bundle, g.Bundle)
		if g.Mesh != nil && g.Mesh.Verts() > 0 {
			meshes = append(meshes, g.Mesh)
		}
		if g.Points != nil && g.Points.Size(gn.Point) > 0 {
			points = append(points, g.Points)
		}
		if g.Curves != nil && g.Curves.Size(gn.Point) > 0 {
			curves = append(curves, g.Curves)
		}
		if g.Instances != nil && g.Instances.Size(gn.Instance) > 0 {
			instances = append(instances, g.Instances)
		}
		if g.Volume != nil {
			volumes++
			out.Volume = g.Volume
		}
		if g.GreasePencil != nil && len(g.GreasePencil.Layers) > 0 {
			greases = append(greases, g.GreasePencil)
		}
	}
	// Blender joins no volumes: more than one leaves none.
	if volumes > 1 {
		out.Volume = nil
	}
	out.Mesh = joinMeshes(meshes)
	out.Points = joinPoints(points)
	out.Curves = joinCurves(curves)
	out.Instances = joinInstances(instances)
	out.GreasePencil = joinGreasePencils(greases)
	return out
}

// joinGreasePencils joins Grease Pencil components: their layers in turn, with their layer attributes, and their materials, each first one kept, every drawing's material_index then indexing the joined list. Blender writes material_index on every drawing when it joins more than one.
func joinGreasePencils(gps []*gn.GreasePencil) *gn.GreasePencil {
	switch len(gps) {
	case 0:
		return nil
	case 1:
		return gps[0]
	}
	out := &gn.GreasePencil{Depth3D: gps[0].Depth3D}
	parts := make([]gn.Component, len(gps))
	offsets := make([]map[gn.Domain]int, len(gps))
	for i, gp := range gps {
		parts[i] = gp
		offsets[i] = map[gn.Domain]int{gn.Layer: len(out.Layers)}
		remap := addMaterials(&out.Materials, gp.Materials)
		for _, l := range gp.Layers {
			nl := *l
			nl.Drawing = remapMaterials(l.Drawing, remap)
			out.Layers = append(out.Layers, &nl)
		}
	}
	joinAttributes(out, parts, offsets, nil)
	return out
}

// addMaterials adds the materials of mats that list lacks to it, and returns where each of mats is in it.
func addMaterials(list *[]*blend.Material, mats []*blend.Material) []int32 {
	remap := make([]int32, len(mats))
	for k, mat := range mats {
		j := slices.Index(*list, mat)
		if j < 0 {
			j = len(*list)
			*list = append(*list, mat)
		}
		remap[k] = int32(j)
	}
	return remap
}

// remapMaterials returns drawing c with its material_index, zero where it has none, mapped through remap; an index past its end keeps its value.
func remapMaterials(c *gn.Curves, remap []int32) *gn.Curves {
	n := c.Size(gn.Curve)
	idx := gn.NewArray(gn.TInt, n)
	if a := c.Get("material_index"); a != nil && a.Domain == gn.Curve && a.Data.Type == gn.TInt {
		copy(idx.I, a.Data.Expand(n).I)
	}
	for i, k := range idx.I {
		if k >= 0 && int(k) < len(remap) {
			idx.I[i] = remap[k]
		}
	}
	out := c.Copy()
	out.Set(&gn.Attribute{Name: "material_index", Domain: gn.Curve, DataType: gn.DInt, Data: idx})
	return out
}

// mergeBundles returns the items of a and then those of b whose names a has not, as Join Geometry joins the bundles of its inputs; nil when neither has a bundle.
func mergeBundles(a, b *gn.Bundle) *gn.Bundle {
	if b == nil {
		return a
	}
	if a == nil {
		return b
	}
	out := &gn.Bundle{Items: slices.Clone(a.Items)}
	for _, it := range b.Items {
		if _, ok := out.Get(it.Name); !ok {
			out.Items = append(out.Items, it)
		}
	}
	return out
}

// domainRank orders the domains a joined attribute takes: of the domains its parts have it on, the one ranked highest, the corner first, then the point, edge and face, and of curves the point before the curve.
var domainRank = map[gn.Domain]int{gn.Corner: 4, gn.Point: 3, gn.Edge: 2, gn.Face: 1, gn.Curve: 0, gn.Instance: 0}

// typeRank orders the data types a joined attribute takes: of those its parts have, the one that holds the most.
var typeRank = []gn.DataType{gn.DBool, gn.DInt8, gn.DInt, gn.DInt16x2, gn.DInt2, gn.DFloat, gn.DFloat2, gn.DFloat3, gn.DByteColor, gn.DQuat, gn.DFloatCol, gn.DFloat4, gn.DFloat4x4}

// joinAttributes sets on out, which has sizes for each domain, every attribute of parts, each part's values adapted to the attribute's joined domain and type and placed at its offset on that domain; offsets gives each part's offset per domain. Parts without the attribute get the default value.
func joinAttributes(out gn.Component, parts []gn.Component, offsets []map[gn.Domain]int, skip func(string) bool) {
	var names []string
	for _, p := range parts {
		for _, a := range p.Attrs().List {
			if !slices.Contains(names, a.Name) && !skip(a.Name) {
				names = append(names, a.Name)
			}
		}
	}
	for _, name := range names {
		var d gn.Domain
		var dt gn.DataType
		first := true
		for _, p := range parts {
			a := p.Attrs().Get(name)
			if a == nil {
				continue
			}
			if first || domainRank[a.Domain] > domainRank[d] {
				d = a.Domain
			}
			if first || slices.Index(typeRank, a.DataType) > slices.Index(typeRank, dt) {
				dt = a.DataType
			}
			first = false
		}
		if b, ok := gn.Builtin(out, name); ok {
			d, dt = b.Domain, b.DataType
		}
		t := dt.Type()
		data := DefaultFor(out, name, t, out.Size(d))
		if _, ok := out.(*gn.Curves); ok && name == "radius" && t == gn.TFloat {
			// Joined curves that lack a radius take 1, where writing a radius to some points leaves the others at 0.
			for i := range data.F {
				data.F[i] = 1
			}
		}
		for k, p := range parts {
			a := p.Attrs().Get(name)
			if a == nil {
				continue
			}
			vals := a.Data
			if a.Domain != d {
				adapted, err := p.Adapt(vals, a.Domain, d)
				if err != nil {
					continue
				}
				vals = adapted
			}
			vals = Quantize(dt, gn.ConvertArray(vals, t))
			off := offsets[k][d]
			for i := range p.Size(d) {
				data.Copy(off+i, vals, i)
			}
		}
		out.Attrs().Set(&gn.Attribute{Name: name, Domain: d, DataType: dt, Data: data})
	}
}

// joinMeshes concatenates meshes' points, edges, faces and corners. Their material lists are joined into one, each material once in the order met, a mesh without materials counting as one empty slot, and the material indices point into it: an index past a mesh's materials points to the first. It has the vertex groups of all of them, by name.
func joinMeshes(meshes []*gn.Mesh) *gn.Mesh {
	switch len(meshes) {
	case 0:
		return nil
	case 1:
		return meshes[0]
	}
	out := &gn.Mesh{}
	var mats []*blend.Material
	slots := make([][]int32, len(meshes))
	offsets := make([]map[gn.Domain]int, len(meshes))
	parts := make([]gn.Component, len(meshes))
	var verts, corners int32
	for k, m := range meshes {
		offsets[k] = map[gn.Domain]int{gn.Point: int(verts), gn.Edge: len(out.Edges), gn.Face: out.Faces(), gn.Corner: int(corners)}
		parts[k] = m
		for _, e := range m.Edges {
			out.Edges = append(out.Edges, [2]int32{e[0] + verts, e[1] + verts})
		}
		if len(out.FaceOffsets) > 0 {
			out.FaceOffsets = out.FaceOffsets[:len(out.FaceOffsets)-1]
		}
		for _, o := range m.FaceOffsets {
			out.FaceOffsets = append(out.FaceOffsets, o+corners)
		}
		for _, v := range m.CornerVerts {
			out.CornerVerts = append(out.CornerVerts, v+verts)
		}
		own := []*blend.Material{nil}
		if m.Src != nil && len(m.Src.Materials) > 0 {
			own = m.Src.Materials
		}
		for _, mat := range own {
			i := slices.Index(mats, mat)
			if i < 0 {
				i = len(mats)
				mats = append(mats, mat)
			}
			slots[k] = append(slots[k], int32(i))
		}
		verts += int32(m.Verts())
		corners += int32(len(m.CornerVerts))
	}
	pos := gn.NewArray(gn.TVector, int(verts))
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	joinAttributes(out, parts, offsets, func(name string) bool { return name == "material_index" })
	if len(mats) > 1 {
		idx := gn.NewArray(gn.TInt, out.Faces())
		for k, m := range meshes {
			src := gn.NewArray(gn.TInt, 1)
			if a := m.Get("material_index"); a != nil && a.Domain == gn.Face {
				src = gn.ConvertArray(a.Data, gn.TInt)
			}
			for f := range m.Faces() {
				i := src.Int(f)
				switch {
				case len(slots[k]) == 1 && (m.Src == nil || len(m.Src.Materials) == 0):
					i = slots[k][0]
				case i < 0 || int(i) >= len(slots[k]):
					i = 0
				default:
					i = slots[k][i]
				}
				idx.SetInt(offsets[k][gn.Face]+f, i)
			}
		}
		out.Set(&gn.Attribute{Name: "material_index", Domain: gn.Face, DataType: gn.DInt, Data: idx})
	}
	src := &blend.Mesh{}
	if s := meshes[0].Src; s != nil {
		c := *s
		src = &c
	}
	src.Materials = mats
	src.VertexGroups = slices.Clone(src.VertexGroups)
	for _, m := range meshes[1:] {
		if m.Src == nil {
			continue
		}
		for _, g := range m.Src.VertexGroups {
			if !slices.Contains(src.VertexGroups, g) {
				src.VertexGroups = append(src.VertexGroups, g)
			}
		}
	}
	out.Src = src
	return out
}

func joinPoints(ps []*gn.PointCloud) *gn.PointCloud {
	switch len(ps) {
	case 0:
		return nil
	case 1:
		return ps[0]
	}
	out := &gn.PointCloud{}
	parts := make([]gn.Component, len(ps))
	offsets := make([]map[gn.Domain]int, len(ps))
	n := 0
	for k, p := range ps {
		parts[k], offsets[k] = p, map[gn.Domain]int{gn.Point: n}
		n += p.Size(gn.Point)
	}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: gn.NewArray(gn.TVector, n)})
	joinAttributes(out, parts, offsets, func(string) bool { return false })
	return out
}

func joinCurves(cs []*gn.Curves) *gn.Curves {
	switch len(cs) {
	case 0:
		return nil
	case 1:
		return cs[0]
	}
	out := &gn.Curves{CurveOffsets: []int32{0}}
	parts := make([]gn.Component, len(cs))
	offsets := make([]map[gn.Domain]int, len(cs))
	var pts int32
	if !slices.ContainsFunc(cs, func(c *gn.Curves) bool { return c.Get("material_index") != nil }) {
		// Curves that name no material of theirs keep the first ones' list, as Blender keeps it.
		out.Materials = cs[0].Materials
	} else if slices.ContainsFunc(cs, func(c *gn.Curves) bool { return len(c.Materials) > 0 }) {
		// Curves with materials, as Grease Pencil to Curves makes them, join their lists as Grease Pencils do.
		cs = slices.Clone(cs)
		for k, c := range cs {
			cs[k] = remapMaterials(c, addMaterials(&out.Materials, c.Materials))
		}
	}
	for k, c := range cs {
		parts[k], offsets[k] = c, map[gn.Domain]int{gn.Point: int(pts), gn.Curve: len(out.CurveOffsets) - 1}
		for _, o := range c.CurveOffsets[1:] {
			out.CurveOffsets = append(out.CurveOffsets, o+pts)
		}
		pts += int32(c.Size(gn.Point))
	}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: gn.NewArray(gn.TVector, int(pts))})
	joinAttributes(out, parts, offsets, func(string) bool { return false })
	return out
}

func joinInstances(ins []*gn.Instances) *gn.Instances {
	switch len(ins) {
	case 0:
		return nil
	case 1:
		return ins[0]
	}
	out := &gn.Instances{}
	parts := make([]gn.Component, len(ins))
	offsets := make([]map[gn.Domain]int, len(ins))
	for k, in := range ins {
		parts[k], offsets[k] = in, map[gn.Domain]int{gn.Instance: len(out.Refs)}
		base := int32(len(out.References))
		out.References = append(out.References, in.References...)
		for _, r := range in.Refs {
			out.Refs = append(out.Refs, r+base)
		}
	}
	tr := gn.NewArray(gn.TMatrix, len(out.Refs))
	for k, in := range ins {
		for i := range in.Refs {
			tr.SetMat(offsets[k][gn.Instance]+i, in.Transform(i))
		}
	}
	out.Set(&gn.Attribute{Name: "instance_transform", Domain: gn.Instance, DataType: gn.DFloat4x4, Data: tr})
	joinAttributes(out, parts, offsets, func(name string) bool { return name == "instance_transform" })
	return out
}

// separateComponents gives each component of its input as a geometry set of its own.
func separateComponents(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: g.Mesh}))
	x.Set("Curve", gn.GeometryValue(&gn.Geometry{Curves: g.Curves}))
	x.Set("Point Cloud", gn.GeometryValue(&gn.Geometry{Points: g.Points}))
	x.Set("Volume", gn.GeometryValue(&gn.Geometry{Volume: g.Volume}))
	x.Set("Instances", gn.GeometryValue(&gn.Geometry{Instances: g.Instances}))
	x.Set("Grease Pencil", gn.GeometryValue(&gn.Geometry{}))
	return nil
}
