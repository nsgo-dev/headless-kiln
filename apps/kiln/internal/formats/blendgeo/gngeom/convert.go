package gngeom

import (
	"errors"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// meshDomains are the mesh domains Mesh to Points' mode names, in its order: vertices, edges, faces and corners.
var meshDomains = []gn.Domain{gn.Point, gn.Edge, gn.Face, gn.Corner}

// evalAll evaluates fields fs on every element of context ctx.
func evalAll(ctx *gn.Context, fs ...*gn.Field) ([]*gn.Array, error) {
	out := make([]*gn.Array, len(fs))
	for k, f := range fs {
		a, err := ctx.EvalFull(f)
		if err != nil {
			return nil, err
		}
		out[k] = a
	}
	return out, nil
}

// chosen lists the elements where boolean array sel is true.
func chosen(sel *gn.Array, n int) []int {
	var out []int
	for i := range n {
		if sel.Bool(i) {
			out = append(out, i)
		}
	}
	return out
}

// meshToPoints makes a point of each selected vertex, edge, face or corner of every mesh, inside instances too, at Position with Radius and the element's attributes. Each geometry keeps only its instances besides the new points.
func meshToPoints(x *gn.Exec) error {
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	fs, err := x.Fields(gn.TBool, "Selection")
	if err != nil {
		return err
	}
	pos, err := x.Field("Position", gn.TVector)
	if err != nil {
		return err
	}
	radius, err := x.Field("Radius", gn.TFloat)
	if err != nil {
		return err
	}
	mode := int(x.Storage().Int("mode"))
	if mode < 0 || mode >= len(meshDomains) {
		return errors.New("unknown Mesh to Points mode")
	}
	d := meshDomains[mode]
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		out := &gn.Geometry{Instances: g.Instances, Name: g.Name}
		if g.Mesh == nil || g.Mesh.Size(d) == 0 {
			return out, nil
		}
		ctx := gn.NewContext(g.Mesh, d)
		vs, err := evalAll(ctx, fs[0], pos, radius)
		if err != nil {
			return nil, err
		}
		keep := chosen(vs[0], ctx.N)
		if len(keep) == 0 {
			return out, nil
		}
		p := &gn.PointCloud{}
		for _, a := range gather([]*gn.Attribute{{Name: "position", DataType: gn.DFloat3, Data: vs[1]}, {Name: "radius", DataType: gn.DFloat, Data: vs[2]}}, gn.Point, keep) {
			p.Set(a)
		}
		as, err := Propagated(g.Mesh, d)
		if err != nil {
			return nil, err
		}
		for _, a := range gather(as, gn.Point, keep) {
			if a.Name != "position" && a.Name != "radius" {
				p.Set(a)
			}
		}
		out.Points = p
		return out, nil
	})
	if err != nil {
		return err
	}
	x.Set("Points", gn.GeometryValue(out))
	return nil
}

// pointsToVertices makes a loose vertex of each selected point of every point cloud, inside instances too, with the point's attributes but its radius. Each geometry keeps only its instances besides the new mesh.
func pointsToVertices(x *gn.Exec) error {
	g, err := x.Geometry("Points")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		out := &gn.Geometry{Instances: g.Instances, Name: g.Name}
		if g.Points == nil || g.Points.Size(gn.Point) == 0 {
			return out, nil
		}
		ctx := gn.NewContext(g.Points, gn.Point)
		vs, err := evalAll(ctx, sel)
		if err != nil {
			return nil, err
		}
		keep := chosen(vs[0], ctx.N)
		if len(keep) == 0 {
			return out, nil
		}
		pos, _, err := gn.Read(g.Points, "position", gn.Point)
		if err != nil {
			return nil, err
		}
		as, err := Propagated(g.Points, gn.Point)
		if err != nil {
			return nil, err
		}
		m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
		for _, a := range gather(append([]*gn.Attribute{{Name: "position", DataType: gn.DFloat3, Data: pos}}, as...), gn.Point, keep) {
			m.Set(a)
		}
		out.Mesh = m
		return out, nil
	})
	if err != nil {
		return err
	}
	x.Set("Mesh", gn.GeometryValue(out))
	return nil
}

// duplicateElements gives Amount copies of each selected element of its domain, numbered by Duplicate Index, as new geometry of those copies alone. Duplicating points copies the points of meshes and point clouds, and duplicating edges or faces copies them with their own vertices; these reach into instances. Duplicating edges keeps a geometry's point cloud, duplicating faces does not, as in Blender 5.2. Duplicating instances copies the top-level instances and keeps nothing else.
func duplicateElements(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	amount, err := x.Field("Amount", gn.TInt)
	if err != nil {
		return err
	}
	d := gn.Domain(x.Storage().Int("domain"))
	name := gn.NewAnonymous("Duplicate Index")
	// copies evaluates the fields on domain d of c and lists, for each copy, the element it copies and its duplicate index.
	copies := func(c gn.Component, d gn.Domain) ([]int, *gn.Array, error) {
		ctx := gn.NewContext(c, d)
		vs, err := evalAll(ctx, sel, amount)
		if err != nil {
			return nil, nil, err
		}
		var src []int
		var dup []int32
		for i := range ctx.N {
			if !vs[0].Bool(i) {
				continue
			}
			if err := blend.CheckSize("copies", len(src)+int(max(vs[1].Int(i), 0))); err != nil {
				return nil, nil, err
			}
			for k := range max(vs[1].Int(i), 0) {
				src = append(src, i)
				dup = append(dup, k)
			}
		}
		a := gn.NewArray(gn.TInt, len(dup))
		copy(a.I, dup)
		return src, a, nil
	}
	var out *gn.Geometry
	switch d {
	case gn.Instance:
		out = &gn.Geometry{Name: g.Name}
		if in := g.Instances; in != nil && len(in.Refs) > 0 {
			src, dup, err := copies(in, gn.Instance)
			if err != nil {
				return err
			}
			ni := &gn.Instances{References: in.References, Refs: make([]int32, len(src))}
			for i, k := range src {
				ni.Refs[i] = in.Refs[k]
			}
			gatherAttrs(&ni.Attributes, in.Attributes, map[gn.Domain][]int{gn.Instance: src})
			ni.Set(&gn.Attribute{Name: name, Domain: gn.Instance, DataType: gn.DInt, Data: dup})
			out.Instances = ni
		}
	case gn.Point, gn.Edge, gn.Face:
		out, err = gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
			out := g.Copy()
			if g.Curves != nil && d == gn.Point {
				return nil, errors.New("duplicating curve points is not evaluated yet")
			}
			if d == gn.Face {
				out.Points = nil
			}
			if g.Mesh != nil {
				src, dup, err := copies(g.Mesh, d)
				if err != nil {
					return nil, err
				}
				out.Mesh = duplicateMesh(g.Mesh, d, src, dup, name)
			}
			if g.Points != nil && d == gn.Point && g.Points.Size(gn.Point) > 0 {
				src, dup, err := copies(g.Points, gn.Point)
				if err != nil {
					return nil, err
				}
				p := &gn.PointCloud{}
				gatherAttrs(&p.Attributes, g.Points.Attributes, map[gn.Domain][]int{gn.Point: src})
				p.Set(&gn.Attribute{Name: name, Domain: gn.Point, DataType: gn.DInt, Data: dup})
				out.Points = p
			}
			return out, nil
		})
		if err != nil {
			return err
		}
	default:
		return errors.New("duplicating curves and layers is not evaluated yet")
	}
	x.Set("Geometry", gn.GeometryValue(out))
	x.SetField("Duplicate Index", gn.FromInput(gn.TInt, gn.NamedInput{Name: name, Type: gn.TInt}))
	return nil
}

// duplicateMesh makes a mesh of the elements src lists on domain d of m, each with dup, under attribute name, as its duplicate index: points as loose vertices, edges with two vertices each and faces with a vertex and an edge per corner, every element with the attributes of what it copies.
func duplicateMesh(m *gn.Mesh, d gn.Domain, src []int, dup *gn.Array, name string) *gn.Mesh {
	out := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	if d == gn.Face {
		// Only copied faces keep the material slots their indices point into.
		out.Src = m.Src
	}
	var vs, es, cs []int
	switch d {
	case gn.Point:
		vs = src
	case gn.Edge:
		for _, e := range src {
			n := int32(len(vs))
			vs = append(vs, int(m.Edges[e][0]), int(m.Edges[e][1]))
			out.Edges = append(out.Edges, [2]int32{n, n + 1})
		}
		es = src
	case gn.Face:
		ce := gn.MeshCornerEdges(m)
		for _, f := range src {
			s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
			n := int32(len(vs))
			for c := s; c < e; c++ {
				k := n + c - s
				next := k + 1
				if c == e-1 {
					next = n
				}
				vs = append(vs, int(m.CornerVerts[c]))
				es = append(es, int(ce[c]))
				cs = append(cs, int(c))
				out.Edges = append(out.Edges, [2]int32{k, next})
				out.CornerVerts = append(out.CornerVerts, k)
				out.CornerEdges = append(out.CornerEdges, int32(len(out.Edges)-1))
			}
			out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		}
	}
	keep := map[gn.Domain][]int{gn.Point: vs, gn.Edge: es, gn.Face: nil, gn.Corner: cs}
	if d == gn.Face {
		keep[gn.Face] = src
	}
	for _, a := range m.List {
		if _, ok := keep[a.Domain]; !ok || (d == gn.Point && a.Domain != gn.Point) || (d == gn.Edge && a.Domain != gn.Point && a.Domain != gn.Edge) {
			continue
		}
		data := gn.NewArray(a.Data.Type, len(keep[a.Domain]))
		full := a.Data.Expand(m.Size(a.Domain))
		for i, k := range keep[a.Domain] {
			data.Copy(i, full, k)
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
	}
	out.Set(&gn.Attribute{Name: name, Domain: d, DataType: gn.DInt, Data: dup})
	return out
}

// splitToInstances groups the selected elements of its domain by Group ID and makes an instance of each group, in ascending order of the IDs, whose geometry holds that group's elements as Separate Geometry keeps them, of meshes and point clouds alike, or of the instances. Group ID gives each instance its group's ID. Nothing else of the geometry is kept.
func splitToInstances(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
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
	d := gn.Domain(x.Prop("custom1"))
	var comps []gn.Component
	switch d {
	case gn.Instance:
		if g.Instances != nil {
			comps = append(comps, g.Instances)
		}
	case gn.Point, gn.Edge, gn.Face:
		if g.Curves != nil && d == gn.Point {
			return errors.New("splitting curve points into instances is not evaluated yet")
		}
		if g.Mesh != nil {
			comps = append(comps, g.Mesh)
		}
		if g.Points != nil && d == gn.Point {
			comps = append(comps, g.Points)
		}
	default:
		return errors.New("splitting curves and layers into instances is not evaluated yet")
	}
	// groupOf holds, per component, each element's group ID, or nothing for an unselected element.
	groupOf := make([]map[int]int32, len(comps))
	var ids []int32
	for k, c := range comps {
		ctx := gn.NewContext(c, d)
		vs, err := evalAll(ctx, sel, id)
		if err != nil {
			return err
		}
		groupOf[k] = map[int]int32{}
		for i := range ctx.N {
			if vs[0].Bool(i) {
				groupOf[k][i] = vs[1].Int(i)
				ids = append(ids, vs[1].Int(i))
			}
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	refs := make([]*gn.Reference, len(ids))
	idx := make([]int32, len(ids))
	xf := make([]gn.Mat4, len(ids))
	for n, gid := range ids {
		part := &gn.Geometry{}
		for k, c := range comps {
			del := make([]bool, c.Size(d))
			some := false
			for i := range del {
				v, ok := groupOf[k][i]
				del[i] = !ok || v != gid
				some = some || !del[i]
			}
			if !some {
				continue
			}
			switch c := c.(type) {
			case *gn.Mesh:
				part.Mesh = deleteMesh(c, d, deleteAll, del)
			case *gn.PointCloud:
				p := &gn.PointCloud{}
				gatherAttrs(&p.Attributes, c.Attributes, map[gn.Domain][]int{gn.Point: kept(del)})
				part.Points = p
			case *gn.Instances:
				keep := kept(del)
				in := &gn.Instances{References: c.References, Refs: make([]int32, len(keep))}
				for i, j := range keep {
					in.Refs[i] = c.Refs[j]
				}
				gatherAttrs(&in.Attributes, c.Attributes, map[gn.Domain][]int{gn.Instance: keep})
				part.Instances = in
			}
		}
		refs[n], idx[n], xf[n] = &gn.Reference{Geometry: part}, int32(n), gn.Identity
	}
	in := newInstances(refs, idx, xf)
	name := gn.NewAnonymous("Group ID")
	a := gn.NewArray(gn.TInt, len(ids))
	copy(a.I, ids)
	in.Set(&gn.Attribute{Name: name, Domain: gn.Instance, DataType: gn.DInt, Data: a})
	x.Set("Instances", gn.GeometryValue(&gn.Geometry{Instances: in}))
	x.SetField("Group ID", gn.FromInput(gn.TInt, gn.NamedInput{Name: name, Type: gn.TInt}))
	return nil
}
