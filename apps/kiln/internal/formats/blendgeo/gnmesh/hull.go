package gnmesh

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// hullTol is the distance, relative to the points' bounding-box diagonal, within which a point counts as on the hull, and a hull triangle's far corner as on its neighbour's plane, so that the two make one face. Blender keeps points off the hull by no more than float rounding, so it is kept just above double precision's; where points come within float rounding of a face or edge, as the corners of a curved grid can, Blender's own arithmetic decides which it keeps, and kiln's may decide otherwise.
const hullTol = 1e-14

// convexHull replaces each geometry, inside instances too, by the convex hull of its mesh's, point cloud's and curves' points, the curves' as they are evaluated.
func convexHull(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		var pts []cadcore.Vec3
		add := func(a *gn.Array) {
			for i := range a.Len() {
				v := a.Vec(i)
				pts = append(pts, cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)})
			}
		}
		if g.Mesh != nil {
			add(g.Mesh.Positions())
		}
		if g.Points != nil {
			if p := g.Points.Get("position"); p != nil {
				add(p.Data)
			}
		}
		if g.Curves != nil && g.Curves.Size(gn.Point) > 0 && gn.CurvePositions != nil {
			add(gn.CurvePositions(g.Curves))
		}
		c := g.Copy()
		c.Mesh, c.Points, c.Curves = nil, nil, nil
		if len(pts) > 0 {
			m, err := hull(g.Mesh, pts)
			if err != nil {
				return nil, err
			}
			c.Mesh = m
		}
		return c, nil
	})
	if err != nil {
		return err
	}
	x.Set("Convex Hull", gn.GeometryValue(out))
	return nil
}

// hull is the convex hull of pts as Blender 5.2's Convex Hull makes it: the corners of the hull, each face a convex polygon wound counterclockwise seen from outside, triangles on one plane merged; points on a face or edge are left out. Points exactly on one plane make one polygon on each side, points on one line an edge between its ends, and one point a vertex. The hull keeps the attributes of src, the input's mesh, zeroed, and its faces are flat. The order of the vertices and faces is not Blender's.
func hull(src *gn.Mesh, pts []cadcore.Vec3) (*gn.Mesh, error) {
	var verts []int
	var faces [][]int
	tris, err := cadcore.QuickHullTol(pts, hullTol)
	switch {
	case err == nil:
		faces = mergeCoplanar(pts, tris)
	case errors.Is(err, cadcore.ErrFlatHull):
		verts, faces = flatHull(pts)
	default:
		return nil, err
	}
	// Number the corners in the order their points come.
	index := map[int]int32{}
	for _, f := range faces {
		for _, v := range f {
			index[v] = 0
		}
	}
	for _, v := range verts {
		index[v] = 0
	}
	used := make([]int, 0, len(index))
	for v := range index {
		used = append(used, v)
	}
	slices.Sort(used)
	for i, v := range used {
		index[v] = int32(i)
	}
	var edges [][2]int32
	edgeOf := map[[2]int32]int32{}
	edge := func(a, b int32) int32 {
		key := [2]int32{min(a, b), max(a, b)}
		e, ok := edgeOf[key]
		if !ok {
			e = int32(len(edges))
			edgeOf[key] = e
			edges = append(edges, [2]int32{a, b})
		}
		return e
	}
	offsets := []int32{0}
	var cverts, cedges []int32
	for _, f := range faces {
		for i, v := range f {
			a, b := index[v], index[f[(i+1)%len(f)]]
			cverts = append(cverts, a)
			cedges = append(cedges, edge(a, b))
		}
		offsets = append(offsets, int32(len(cverts)))
	}
	if len(faces) == 0 && len(verts) == 2 {
		edge(index[verts[0]], index[verts[1]])
	}
	out := &gn.Mesh{Edges: edges, FaceOffsets: offsets, CornerVerts: cverts, CornerEdges: cedges}
	pos := gn.NewArray(gn.TVector, len(used))
	for i, v := range used {
		p := pts[v]
		pos.SetVec(i, gn.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	if src != nil {
		out.Src = src.Src
		for _, a := range src.List {
			if a.Name == "position" || a.Name == "sharp_face" {
				continue
			}
			out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: gn.NewArray(a.Data.Type, out.Size(a.Domain))})
		}
	}
	sharp := gn.NewArray(gn.TBool, len(faces))
	for f := range faces {
		sharp.SetBool(f, true)
	}
	out.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sharp})
	return out, nil
}

// mergeCoplanar joins the hull triangles tris that share an edge and a plane into polygons, each traced along the triangles' outer sides.
func mergeCoplanar(pts []cadcore.Vec3, tris [][3]int) [][]int {
	lo, hi := pts[0], pts[0]
	for _, p := range pts {
		lo = cadcore.Vec3{X: math.Min(lo.X, p.X), Y: math.Min(lo.Y, p.Y), Z: math.Min(lo.Z, p.Z)}
		hi = cadcore.Vec3{X: math.Max(hi.X, p.X), Y: math.Max(hi.Y, p.Y), Z: math.Max(hi.Z, p.Z)}
	}
	tol := hullTol * hi.Sub(lo).Len()
	normal := make([]cadcore.Vec3, len(tris))
	for i, t := range tris {
		normal[i] = pts[t[1]].Sub(pts[t[0]]).Cross(pts[t[2]].Sub(pts[t[0]])).Norm()
	}
	half := map[[2]int]int{}
	for i, t := range tris {
		for k := range 3 {
			half[[2]int{t[k], t[(k+1)%3]}] = i
		}
	}
	group := make([]int, len(tris))
	for i := range group {
		group[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for group[i] != i {
			group[i] = group[group[i]]
			i = group[i]
		}
		return i
	}
	for i, t := range tris {
		for k := range 3 {
			j, ok := half[[2]int{t[(k+1)%3], t[k]}]
			if !ok || j <= i || normal[i].Dot(normal[j]) <= 0 {
				continue
			}
			far := tris[j][0] + tris[j][1] + tris[j][2] - t[k] - t[(k+1)%3]
			if math.Abs(normal[i].Dot(pts[far].Sub(pts[t[0]]))) <= tol {
				group[find(j)] = find(i)
			}
		}
	}
	var order []int
	members := map[int][]int{}
	for i := range tris {
		r := find(i)
		if _, ok := members[r]; !ok {
			order = append(order, r)
		}
		members[r] = append(members[r], i)
	}
	var faces [][]int
	for _, r := range order {
		in := map[int]bool{}
		for _, i := range members[r] {
			in[i] = true
		}
		next := map[int]int{}
		start := -1
		for _, i := range members[r] {
			t := tris[i]
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				if j, ok := half[[2]int{b, a}]; ok && in[j] {
					continue
				}
				next[a] = b
				if start < 0 {
					start = a
				}
			}
		}
		f := []int{start}
		for v := next[start]; v != start && len(f) <= len(next); v = next[v] {
			f = append(f, v)
		}
		faces = append(faces, f)
	}
	return faces
}

// flatHull is the hull of points that bound no volume: those on one plane make one polygon, counterclockwise about the plane's normal, and its reverse; those on one line its two ends; and those on one point that point.
func flatHull(pts []cadcore.Vec3) ([]int, [][]int) {
	// a and b are the farthest apart of the points' extremes along each axis, c the point farthest from their line.
	a, b := 0, 0
	for axis := range 3 {
		l, h := 0, 0
		for i, p := range pts {
			if p.Axis(axis) < pts[l].Axis(axis) {
				l = i
			}
			if p.Axis(axis) > pts[h].Axis(axis) {
				h = i
			}
		}
		if pts[h].Sub(pts[l]).LenSq() > pts[b].Sub(pts[a]).LenSq() {
			a, b = l, h
		}
	}
	span := pts[b].Sub(pts[a])
	if span.LenSq() == 0 {
		return []int{a}, nil
	}
	tol := hullTol * span.Len()
	c, best := -1, tol
	for i, p := range pts {
		if d := span.Cross(p.Sub(pts[a])).Len() / span.Len(); d > best {
			c, best = i, d
		}
	}
	if c < 0 {
		return []int{a, b}, nil
	}
	n := span.Cross(pts[c].Sub(pts[a])).Norm()
	u := span.Norm()
	w := n.Cross(u)
	type p2 struct {
		x, y float64
		i    int
	}
	seen := map[[2]float64]bool{}
	var ps []p2
	for i, p := range pts {
		d := p.Sub(pts[a])
		q := p2{d.Dot(u), d.Dot(w), i}
		if !seen[[2]float64{q.x, q.y}] {
			seen[[2]float64{q.x, q.y}] = true
			ps = append(ps, q)
		}
	}
	slices.SortFunc(ps, func(p, q p2) int {
		if p.x != q.x {
			return cmp.Compare(p.x, q.x)
		}
		return cmp.Compare(p.y, q.y)
	})
	cross := func(o, p, q p2) float64 { return (p.x-o.x)*(q.y-o.y) - (p.y-o.y)*(q.x-o.x) }
	// Andrew's monotone chain, leaving out points on the hull's sides.
	var ring []p2
	for pass := range 2 {
		base := len(ring)
		for k := range ps {
			q := ps[k]
			if pass == 1 {
				q = ps[len(ps)-1-k]
			}
			for len(ring) >= base+2 && cross(ring[len(ring)-2], ring[len(ring)-1], q) <= tol*span.Len() {
				ring = ring[:len(ring)-1]
			}
			ring = append(ring, q)
		}
		ring = ring[:len(ring)-1]
	}
	f := make([]int, len(ring))
	for k, q := range ring {
		f[k] = q.i
	}
	r := slices.Clone(f)
	slices.Reverse(r)
	return nil, [][]int{f, r}
}
