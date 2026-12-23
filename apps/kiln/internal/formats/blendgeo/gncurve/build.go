package gncurve

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
)

// polyCurves returns poly curves whose points take, in turn, the elements of attributes as that points lists, a curve to each run that offsets bounds, cyclic where cyclic says; curveAttrs give the curves the elements curves lists.
func polyCurves(as []*gn.Attribute, points []int, offsets []int32, cyclic []bool, curveAttrs []*gn.Attribute, curves []int) *gn.Curves {
	c := &gn.Curves{CurveOffsets: offsets}
	n := len(offsets) - 1
	for _, a := range as {
		data := gn.NewArray(a.Data.Type, len(points))
		for i, j := range points {
			data.Copy(i, a.Data, j)
		}
		c.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: data})
	}
	for _, a := range curveAttrs {
		data := gn.NewArray(a.Data.Type, n)
		for i, j := range curves {
			data.Copy(i, a.Data, j)
		}
		c.Set(&gn.Attribute{Name: a.Name, Domain: gn.Curve, DataType: a.DataType, Data: data})
	}
	types := gn.NewArray(gn.TInt, n)
	for k := range types.I {
		types.I[k] = poly
	}
	c.Set(&gn.Attribute{Name: "curve_type", Domain: gn.Curve, DataType: gn.DInt8, Data: types})
	for _, cy := range cyclic {
		if cy {
			c.Set(&gn.Attribute{Name: "cyclic", Domain: gn.Curve, DataType: gn.DBool, Data: &gn.Array{Type: gn.TBool, B: cyclic}})
			break
		}
	}
	return c
}

// pointsToCurves makes a poly curve of the points of each Curve Group ID, the groups in the order they first appear, each curve's points sorted stably by Weight, lowest first, with all the points' attributes.
func pointsToCurves(x *gn.Exec) error {
	g, err := x.Geometry("Points")
	if err != nil {
		return err
	}
	group, err := x.Field("Curve Group ID", gn.TInt)
	if err != nil {
		return err
	}
	weight, err := x.Field("Weight", gn.TFloat)
	if err != nil {
		return err
	}
	out := &gn.Geometry{Name: g.Name}
	if p := g.Points; p != nil && p.Size(gn.Point) > 0 {
		ctx := gn.NewContext(p, gn.Point)
		ids, err := ctx.EvalFull(group)
		if err != nil {
			return err
		}
		ws, err := ctx.EvalFull(weight)
		if err != nil {
			return err
		}
		var order []int32
		members := map[int32][]int{}
		for i := range ctx.N {
			id := ids.Int(i)
			if _, ok := members[id]; !ok {
				order = append(order, id)
			}
			members[id] = append(members[id], i)
		}
		var points []int
		offsets := []int32{0}
		for _, id := range order {
			m := members[id]
			slices.SortStableFunc(m, func(a, b int) int { return cmp.Compare(ws.Float(a), ws.Float(b)) })
			points = append(points, m...)
			offsets = append(offsets, int32(len(points)))
		}
		out.Curves = polyCurves(p.List, points, offsets, make([]bool, len(order)), nil, nil)
	}
	x.Set("Curves", gn.GeometryValue(out))
	return nil
}

// The modes of Mesh to Curve, as its mode setting numbers them.
const (
	meshToCurveEdges = 0
	meshToCurveFaces = 1
)

// meshToCurve makes poly curves of the mesh's selected edges or faces. Each face becomes a cyclic curve of its corners, which take the corner attributes and the others as the vertices have them, the face's attributes the curve's. The edges become curves between the vertices where they do not simply pass on, those of other than two selected edges, starting from each such vertex in index order along its edges in order, and then cyclic curves of the loops left, each from its lowest vertex; their points take the vertices' attributes, the edges' and faces' interpolated to the vertices.
func meshToCurve(x *gn.Exec) error {
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	// The node keeps its mode in custom1 rather than in a storage struct.
	mode := int(x.Prop("custom1"))
	out := &gn.Geometry{Name: g.Name}
	if m := g.Mesh; m != nil && m.Verts() > 0 {
		var c *gn.Curves
		if mode == meshToCurveFaces {
			if c, err = facesToCurves(m, sel); err != nil {
				return err
			}
		} else if c, err = edgesToCurves(m, sel); err != nil {
			return err
		}
		out.Curves = c
	}
	x.Set("Curve", gn.GeometryValue(out))
	return nil
}

// withPosition returns the mesh's attributes carried to domain d, its positions first.
func withPosition(m *gn.Mesh, d gn.Domain) ([]*gn.Attribute, error) {
	pos, _, err := gn.Read(m, "position", d)
	if err != nil {
		return nil, err
	}
	as, err := gngeom.Propagated(m, d)
	if err != nil {
		return nil, err
	}
	return append([]*gn.Attribute{{Name: "position", DataType: gn.DFloat3, Data: pos}}, as...), nil
}

func facesToCurves(m *gn.Mesh, sel *gn.Field) (*gn.Curves, error) {
	s, err := gn.NewContext(m, gn.Face).EvalFull(sel)
	if err != nil {
		return nil, err
	}
	var points, faces []int
	offsets := []int32{0}
	for f := range m.Faces() {
		if !s.Bool(f) {
			continue
		}
		for cn := m.FaceOffsets[f]; cn < m.FaceOffsets[f+1]; cn++ {
			points = append(points, int(cn))
		}
		faces = append(faces, f)
		offsets = append(offsets, int32(len(points)))
	}
	if len(faces) == 0 {
		return nil, nil
	}
	// The corners take the corner attributes, and the others as the vertices have them; face attributes belong to the curves.
	corners, err := withPosition(m, gn.Corner)
	if err != nil {
		return nil, err
	}
	verts, err := withPosition(m, gn.Point)
	if err != nil {
		return nil, err
	}
	var pointAttrs, curveAttrs []*gn.Attribute
	for k, a := range verts {
		src := m.Get(a.Name)
		switch {
		case src != nil && src.Domain == gn.Face:
			curveAttrs = append(curveAttrs, src)
		case src != nil && src.Domain == gn.Corner:
			pointAttrs = append(pointAttrs, corners[k])
		default:
			data := gn.NewArray(a.Data.Type, len(m.CornerVerts))
			for cn, v := range m.CornerVerts {
				data.Copy(cn, a.Data, int(v))
			}
			pointAttrs = append(pointAttrs, &gn.Attribute{Name: a.Name, DataType: a.DataType, Data: data})
		}
	}
	cyclic := make([]bool, len(faces))
	for k := range cyclic {
		cyclic[k] = true
	}
	return polyCurves(pointAttrs, points, offsets, cyclic, curveAttrs, faces), nil
}

func edgesToCurves(m *gn.Mesh, sel *gn.Field) (*gn.Curves, error) {
	s, err := gn.NewContext(m, gn.Edge).EvalFull(sel)
	if err != nil {
		return nil, err
	}
	type link struct{ to, edge int }
	adj := make([][]link, m.Verts())
	for e, ev := range m.Edges {
		if !s.Bool(e) {
			continue
		}
		a, b := int(ev[0]), int(ev[1])
		adj[a] = append(adj[a], link{b, e})
		adj[b] = append(adj[b], link{a, e})
	}
	used := make([]bool, len(m.Edges))
	var points []int
	offsets := []int32{0}
	var cyclic []bool
	// walk follows the chain from v along l until a vertex that does not simply pass on, or back to start.
	walk := func(v int, l link, loop bool) {
		points = append(points, v)
		for {
			used[l.edge] = true
			v = l.to
			if loop && v == points[int(offsets[len(offsets)-1])] {
				break
			}
			points = append(points, v)
			if len(adj[v]) != 2 {
				break
			}
			next := -1
			for _, n := range adj[v] {
				if !used[n.edge] {
					next = n.edge
					l = n
					break
				}
			}
			if next < 0 {
				break
			}
		}
		offsets = append(offsets, int32(len(points)))
		cyclic = append(cyclic, loop)
	}
	for v := range adj {
		if len(adj[v]) == 2 || len(adj[v]) == 0 {
			continue
		}
		for _, l := range adj[v] {
			if !used[l.edge] {
				walk(v, l, false)
			}
		}
	}
	for v := range adj {
		for _, l := range adj[v] {
			if !used[l.edge] {
				walk(v, l, true)
			}
		}
	}
	if len(cyclic) == 0 {
		return nil, nil
	}
	as, err := withPosition(m, gn.Point)
	if err != nil {
		return nil, err
	}
	return polyCurves(as, points, offsets, cyclic, nil, nil), nil
}

// edgePathsToCurves makes a poly curve from each of the mesh's Start Vertices, in index order, following Next Vertex Index from vertex to vertex until it leaves the mesh, stays put or comes back to a vertex the path has passed, a path of one vertex making none; the points take the vertices' attributes, the edges' and faces' interpolated to the vertices.
func edgePathsToCurves(x *gn.Exec) error {
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	start, err := x.Field("Start Vertices", gn.TBool)
	if err != nil {
		return err
	}
	next, err := x.Field("Next Vertex Index", gn.TInt)
	if err != nil {
		return err
	}
	out := &gn.Geometry{Name: g.Name}
	if m := g.Mesh; m != nil && m.Verts() > 0 {
		ctx := gn.NewContext(m, gn.Point)
		s, err := ctx.EvalFull(start)
		if err != nil {
			return err
		}
		nx, err := ctx.EvalFull(next)
		if err != nil {
			return err
		}
		var points []int
		offsets := []int32{0}
		seen := make([]int, ctx.N)
		for v := range ctx.N {
			if !s.Bool(v) {
				continue
			}
			path := len(offsets)
			for u := v; ; {
				points = append(points, u)
				seen[u] = path
				w := int(nx.Int(u))
				if w < 0 || w >= ctx.N || w == u || seen[w] == path {
					break
				}
				u = w
			}
			// A path that goes nowhere makes no curve.
			if len(points)-int(offsets[len(offsets)-1]) < 2 {
				points = points[:offsets[len(offsets)-1]]
				continue
			}
			offsets = append(offsets, int32(len(points)))
		}
		if len(offsets) > 1 {
			as, err := withPosition(m, gn.Point)
			if err != nil {
				return err
			}
			out.Curves = polyCurves(as, points, offsets, make([]bool, len(offsets)-1), nil, nil)
		}
	}
	x.Set("Curves", gn.GeometryValue(out))
	return nil
}
