package gngeom

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The Delete Geometry modes, as NodeGeometryDeleteGeometry's mode holds them.
const (
	deleteAll      = 0
	deleteEdgeFace = 1
	deleteOnlyFace = 2
)

// selectionDomain is the domain the storage of Delete and Separate Geometry names: its domain field holds the attribute domain.
func selectionDomain(x *gn.Exec) gn.Domain { return gn.Domain(x.Storage().Int("domain")) }

// deleteGeometry removes the selected elements of the setting's domain from every component that has it, with what they leave behind as its mode says.
func deleteGeometry(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	d, mode := selectionDomain(x), int(x.Storage().Int("mode"))
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	out, err := deleteFrom(g, sel, d, mode, false)
	if err != nil {
		return err
	}
	x.Set("Geometry", gn.GeometryValue(out))
	return nil
}

// separateGeometry gives the selected elements of the setting's domain at Selection and the rest at Inverted, each as Delete Geometry leaves them when it deletes the others.
func separateGeometry(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	d := selectionDomain(x)
	for key, inverted := range map[string]bool{"Selection": true, "Inverted": false} {
		out, err := deleteFrom(g, sel, d, deleteAll, inverted)
		if err != nil {
			return err
		}
		x.Set(key, gn.GeometryValue(out))
	}
	return nil
}

// deleteFrom returns g without the elements of domain d sel selects, or does not select when inverted.
func deleteFrom(g *gn.Geometry, sel *gn.Field, d gn.Domain, mode int, inverted bool) (*gn.Geometry, error) {
	out := g.Copy()
	for _, c := range g.Components() {
		if c.Size(d) == 0 {
			continue
		}
		s, err := gn.NewContext(c, d).Eval(sel)
		if err != nil {
			return nil, err
		}
		del := make([]bool, c.Size(d))
		for i := range del {
			del[i] = s.Bool(i) != inverted
		}
		switch c := c.(type) {
		case *gn.Mesh:
			out.Mesh = deleteMesh(c, d, mode, del)
		case *gn.PointCloud:
			out.Points = nil
			if keep := kept(del); len(keep) > 0 {
				p := &gn.PointCloud{}
				gatherAttrs(&p.Attributes, c.Attributes, map[gn.Domain][]int{gn.Point: keep})
				out.Points = p
			}
		case *gn.Instances:
			keep := kept(del)
			in := &gn.Instances{References: c.References, Refs: make([]int32, len(keep))}
			for i, k := range keep {
				in.Refs[i] = c.Refs[k]
			}
			gatherAttrs(&in.Attributes, c.Attributes, map[gn.Domain][]int{gn.Instance: keep})
			out.Instances = in
		case *gn.Curves:
			out.Curves = deleteCurves(c, d, del)
		default:
			return nil, errors.New("deleting elements of a volume is not evaluated")
		}
	}
	return out, nil
}

// deleteCurves removes the curves or points del marks on domain d of c: a curve keeps its other points, and goes once it has none. A component left with no curves is gone.
func deleteCurves(c *gn.Curves, d gn.Domain, del []bool) *gn.Curves {
	var points, curves []int
	offsets := []int32{0}
	for k := range c.Size(gn.Curve) {
		if d == gn.Curve && del[k] {
			continue
		}
		n := 0
		for i := c.CurveOffsets[k]; i < c.CurveOffsets[k+1]; i++ {
			if d == gn.Point && del[i] {
				continue
			}
			points = append(points, int(i))
			n++
		}
		if n == 0 {
			continue
		}
		curves = append(curves, k)
		offsets = append(offsets, int32(len(points)))
	}
	if len(curves) == 0 {
		return nil
	}
	out := &gn.Curves{CurveOffsets: offsets}
	gatherAttrs(&out.Attributes, c.Attributes, map[gn.Domain][]int{gn.Point: points, gn.Curve: curves})
	// The attributes of curve types no curve left has go: handles without Bezier curves, NURBS orders, weights and knots without NURBS curves, resolutions when all are poly and types when all are Catmull-Rom.
	var count [4]int
	types := out.Get("curve_type")
	for k := range curves {
		t := 0
		if types != nil {
			t = int(gn.ConvertArray(types.Data, gn.TInt).I[k])
		}
		if t >= 0 && t < 4 {
			count[t]++
		}
	}
	remove := func(when bool, names ...string) {
		if when {
			for _, name := range names {
				out.Remove(name)
			}
		}
	}
	remove(count[2] == 0, "handle_left", "handle_right", "handle_type_left", "handle_type_right")
	remove(count[3] == 0, "nurbs_order", "nurbs_weight", "knots_mode")
	remove(count[1] == len(curves), "resolution")
	remove(count[0] == len(curves), "curve_type")
	return out
}

// kept lists the elements del does not delete.
func kept(del []bool) []int {
	var out []int
	for i, d := range del {
		if !d {
			out = append(out, i)
		}
	}
	return out
}

// gatherAttrs sets dst to the attributes of src, each with the elements keep lists for its domain, in turn.
func gatherAttrs(dst *gn.Attributes, src gn.Attributes, keep map[gn.Domain][]int) {
	for _, a := range src.List {
		idx := keep[a.Domain]
		data := gn.NewArray(a.Data.Type, len(idx))
		for i, k := range idx {
			data.Copy(i, a.Data, k)
		}
		dst.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
	}
}

// deleteMesh removes the elements del marks on domain d of m. Deleting points takes the edges and faces using them, deleting edges the faces using them; with mode deleteAll what no longer uses a point or edge goes too: deleting edges keeps only the points the kept edges use, and deleting faces only the edges and points the kept faces use. deleteEdgeFace keeps the points, and deleteOnlyFace the points and edges, deleting only faces. A mesh left with nothing keeps only its materials.
func deleteMesh(m *gn.Mesh, d gn.Domain, mode int, del []bool) *gn.Mesh {
	nv, ne, nf := m.Verts(), len(m.Edges), m.Faces()
	keepV, keepE, keepF := filled(nv, true), filled(ne, true), filled(nf, true)
	cornerEdges := gn.MeshCornerEdges(m)
	faceUses := func(f int, bad []bool, of []int32) bool {
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			if bad[of[c]] {
				return true
			}
		}
		return false
	}
	switch d {
	case gn.Point:
		for f := range nf {
			keepF[f] = !faceUses(f, del, m.CornerVerts)
		}
		if mode != deleteOnlyFace {
			for e, ev := range m.Edges {
				keepE[e] = !del[ev[0]] && !del[ev[1]]
			}
		}
		if mode == deleteAll {
			for v := range nv {
				keepV[v] = !del[v]
			}
		}
	case gn.Edge:
		for f := range nf {
			keepF[f] = !faceUses(f, del, cornerEdges)
		}
		if mode != deleteOnlyFace {
			for e := range ne {
				keepE[e] = !del[e]
			}
		}
		if mode == deleteAll {
			keepV = filled(nv, false)
			for e, ev := range m.Edges {
				if keepE[e] {
					keepV[ev[0]], keepV[ev[1]] = true, true
				}
			}
		}
	case gn.Face:
		for f := range nf {
			keepF[f] = !del[f]
		}
		if mode != deleteOnlyFace {
			keepE = filled(ne, false)
			for f := range nf {
				for c := m.FaceOffsets[f]; keepF[f] && c < m.FaceOffsets[f+1]; c++ {
					keepE[cornerEdges[c]] = true
				}
			}
		}
		if mode == deleteAll {
			keepV = filled(nv, false)
			for f := range nf {
				for c := m.FaceOffsets[f]; keepF[f] && c < m.FaceOffsets[f+1]; c++ {
					keepV[m.CornerVerts[c]] = true
				}
			}
		}
	default:
		return m
	}
	vmap, vs := remap(keepV)
	emap, es := remap(keepE)
	out := &gn.Mesh{Src: m.Src, FaceOffsets: []int32{0}, Edges: make([][2]int32, 0, len(es))}
	for _, e := range es {
		out.Edges = append(out.Edges, [2]int32{vmap[m.Edges[e][0]], vmap[m.Edges[e][1]]})
	}
	var fs, cs []int
	for f := range nf {
		if !keepF[f] {
			continue
		}
		fs = append(fs, f)
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			cs = append(cs, int(c))
			out.CornerVerts = append(out.CornerVerts, vmap[m.CornerVerts[c]])
			out.CornerEdges = append(out.CornerEdges, emap[cornerEdges[c]])
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	if len(vs) == 0 && len(es) == 0 && len(fs) == 0 {
		empty := &gn.Mesh{Src: m.Src, FaceOffsets: []int32{0}, Edges: [][2]int32{}}
		empty.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: gn.NewArray(gn.TVector, 0)})
		return empty
	}
	gatherAttrs(&out.Attributes, m.Attributes, map[gn.Domain][]int{gn.Point: vs, gn.Edge: es, gn.Face: fs, gn.Corner: cs})
	return out
}

func filled(n int, v bool) []bool {
	out := make([]bool, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// remap numbers the kept elements: the new index of each old one, and the old index of each new one.
func remap(keep []bool) ([]int32, []int) {
	idx := make([]int32, len(keep))
	var olds []int
	for i, k := range keep {
		idx[i] = -1
		if k {
			idx[i] = int32(len(olds))
			olds = append(olds, i)
		}
	}
	return idx, olds
}
