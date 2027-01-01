package authormeshislands

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// booleanOrigin is what a triangle of an input comes from: the texture mapping and the polygon it is part of, each numbered from 1, or 0 for one without.
type booleanOrigin struct{ chart, face int }

// booleanOrigins numbers what the triangles of both inputs come from, those of the base before those of the cutter, for the Origin of their faces. A face's Tag does not say which input it is of: a boolean that takes one part of an input out of another tags what it cuts as it tags the cutter's.
type booleanOrigins struct {
	charts []uvChart
	of     []booleanOrigin
	// base is how many of them are the base's.
	base int
	// polygons is set when an input kept its polygons.
	polygons bool
}

// number returns the Origin of each of an input's triangles, from its chart among charts, as uvCharts gives them, and its polygon, nil when the input keeps none.
func (o *booleanOrigins) number(charts []uvChart, chartOf, faces []int) []int {
	before := len(o.charts)
	o.charts = append(o.charts, charts...)
	o.polygons = o.polygons || faces != nil
	place := map[booleanOrigin]int{}
	out := make([]int, len(chartOf))
	for i := range out {
		var k booleanOrigin
		if chartOf[i] > 0 {
			k.chart = before + chartOf[i]
		}
		if faces != nil {
			k.face = faces[i]
		}
		at, ok := place[k]
		if !ok {
			o.of = append(o.of, k)
			at = len(o.of)
			place[k] = at
		}
		out[i] = at
	}
	return out
}

// cut reports whether f is a face of the cutter. Only one that closed a hole of its input has no Origin.
func (o *booleanOrigins) cut(f *cadcore.Face) bool {
	if f.Origin > 0 {
		return f.Origin > o.base
	}
	return isBooleanCutFaceTag(f.Tag)
}

// chart returns the texture mapping of a face with this Origin, or nil.
func (o *booleanOrigins) chart(origin int) *uvChart {
	if origin <= 0 || o.of[origin-1].chart == 0 {
		return nil
	}
	return &o.charts[o.of[origin-1].chart-1]
}

// polygon returns the polygon of its input a face with this Origin comes from, or 0.
func (o *booleanOrigins) polygon(origin int) int {
	if origin <= 0 {
		return 0
	}
	return o.of[origin-1].face
}

// joinedFace is what buildBooleanResultScene has to know of a face put together from several: the Origin at each corner, and the triangles of the pieces while they still make up the face, so that a bent polygon keeps the diagonal it had.
type joinedFace struct {
	origins []int
	tris    [][3]int
}

// joinPolygons makes the pieces a boolean leaves of one input polygon, as a bent or a concave one is taken apart, one face again where they meet edge to edge around a single outline. Vertices that then lie on a straight edge between two faces go. joined has an entry for every face, nil for one that was whole.
func joinPolygons(m *cadcore.PolyMesh, from *booleanOrigins, eps float64) (joined []*joinedFace) {
	type source struct {
		cut  bool
		face int
	}
	groups := map[source][]int{}
	var order []source
	for fi := range m.Faces {
		f := &m.Faces[fi]
		s := source{cut: from.cut(f), face: from.polygon(f.Origin)}
		if s.face == 0 {
			continue
		}
		if groups[s] == nil {
			order = append(order, s)
		}
		groups[s] = append(groups[s], fi)
	}
	joined = make([]*joinedFace, len(m.Faces))
	canon := make([]int, len(m.Verts))
	at := make(map[cadcore.Vec3]int, len(m.Verts))
	for i, v := range m.Verts {
		c, ok := at[v]
		if !ok {
			c = i
			at[v] = i
		}
		canon[i] = c
	}
	gone := make([]bool, len(m.Faces))
	for _, s := range order {
		if pieces := groups[s]; len(pieces) > 1 {
			joinPieces(m, pieces, canon, joined, gone)
		}
	}
	dropStraight(m, canon, joined, gone, eps)
	n := 0
	for fi, f := range m.Faces {
		if !gone[fi] {
			m.Faces[n], joined[n] = f, joined[fi]
			n++
		}
	}
	m.Faces = m.Faces[:n]
	return joined[:n]
}

// joinPieces joins the faces of pieces that share edges into the first of each such group and marks the others gone.
func joinPieces(m *cadcore.PolyMesh, pieces, canon []int, joined []*joinedFace, gone []bool) {
	along := map[[2]int]int{}
	each := func(fi int, fn func(k, a, b int)) {
		vs := m.Faces[fi].Verts
		for k, v := range vs {
			fn(k, canon[v], canon[vs[(k+1)%len(vs)]])
		}
	}
	for _, fi := range pieces {
		each(fi, func(_, a, b int) { along[[2]int{a, b}] = fi })
	}
	left := map[int]bool{}
	for _, fi := range pieces {
		left[fi] = true
	}
	for _, seed := range pieces {
		if !left[seed] {
			continue
		}
		group := []int{seed}
		delete(left, seed)
		for q := 0; q < len(group); q++ {
			each(group[q], func(_, a, b int) {
				if g, ok := along[[2]int{b, a}]; ok && left[g] {
					delete(left, g)
					group = append(group, g)
				}
			})
		}
		if len(group) == 1 {
			continue
		}
		slices.Sort(group)
		if f, verts := joinOutline(m, group, canon, along, each); f != nil {
			m.Faces[group[0]].Verts = verts
			joined[group[0]] = f
			for _, fi := range group[1:] {
				gone[fi] = true
			}
		}
	}
}

// joinOutline returns the one outline around the faces of group, or nil when they leave a hole or meet at a point.
func joinOutline(m *cadcore.PolyMesh, group, canon []int, along map[[2]int]int, each func(int, func(k, a, b int))) (*joinedFace, []int) {
	type corner struct{ vert, origin, next int }
	from := map[int]corner{}
	start, edges, triangles, pinched := -1, 0, 0, false
	for _, fi := range group {
		f := &m.Faces[fi]
		triangles += len(f.Verts) - 2
		each(fi, func(k, a, b int) {
			if _, inside := along[[2]int{b, a}]; inside {
				return
			}
			if _, twice := from[a]; twice {
				pinched = true
			}
			from[a] = corner{f.Verts[k], f.Origin, b}
			edges++
			if start < 0 {
				start = a
			}
		})
	}
	if start < 0 || pinched {
		return nil, nil
	}
	out := &joinedFace{}
	var verts []int
	for a := start; ; {
		c, ok := from[a]
		if !ok || len(verts) == edges {
			return nil, nil
		}
		verts, out.origins = append(verts, c.vert), append(out.origins, c.origin)
		if a = c.next; a == start {
			break
		}
	}
	if len(verts) != edges {
		return nil, nil
	}
	if triangles == edges-2 {
		for _, fi := range group {
			for _, t := range splitPolyFace(m, m.Faces[fi].Verts) {
				// Pieces that are not welded each have a vertex of their own at a corner they share; the face has one of them.
				for k, v := range t {
					t[k] = from[canon[v]].vert
				}
				out.tris = append(out.tris, t)
			}
		}
	}
	return out, verts
}

// dropStraight takes the vertices out that lie on a straight edge between two faces one of which was joined: a cut made them where it crossed an edge between two pieces.
func dropStraight(m *cadcore.PolyMesh, canon []int, joined []*joinedFace, gone []bool, eps float64) {
	count := make([]int32, len(m.Verts))
	at := make([][2]int32, len(m.Verts))
	for fi, f := range m.Faces {
		if gone[fi] {
			continue
		}
		for _, v := range f.Verts {
			c := canon[v]
			if count[c] < 2 {
				at[c][count[c]] = int32(fi)
			}
			count[c]++
		}
	}
	for c := range m.Verts {
		if count[c] != 2 || at[c][0] == at[c][1] {
			continue
		}
		p, q := int(at[c][0]), int(at[c][1])
		if joined[p] == nil && joined[q] == nil {
			continue
		}
		pv, qv := m.Faces[p].Verts, m.Faces[q].Verts
		if len(pv) < 4 || len(qv) < 4 {
			continue
		}
		is := func(v int) bool { return canon[v] == c }
		i, j := slices.IndexFunc(pv, is), slices.IndexFunc(qv, is)
		u, w := pv[(i+len(pv)-1)%len(pv)], pv[(i+1)%len(pv)]
		if canon[qv[(j+1)%len(qv)]] != canon[u] || canon[qv[(j+len(qv)-1)%len(qv)]] != canon[w] {
			continue
		}
		pu, uw := m.Verts[u], m.Verts[w].Sub(m.Verts[u])
		t := m.Verts[c].Sub(pu).Dot(uw) / uw.LenSq()
		if !(t > 0 && t < 1) || pu.Add(uw.Scale(t)).Sub(m.Verts[c]).LenSq() > eps*eps {
			continue
		}
		for _, e := range [2][2]int{{p, i}, {q, j}} {
			fi, k := e[0], e[1]
			m.Faces[fi].Verts = slices.Delete(slices.Clone(m.Faces[fi].Verts), k, k+1)
			if joined[fi] != nil {
				joined[fi] = &joinedFace{origins: slices.Delete(slices.Clone(joined[fi].origins), k, k+1)}
			}
		}
	}
}

// splitPolyFace is triangulatePolyFace without the flat triangle that one gives a polygon with a corner on a straight edge.
func splitPolyFace(m *cadcore.PolyMesh, verts []int) [][3]int {
	pts := make([][3]float64, len(verts))
	for i, v := range verts {
		p := m.Verts[v]
		pts[i] = [3]float64{p.X, p.Y, p.Z}
	}
	out := meshfaces.Split(pts)
	for i, t := range out {
		out[i] = [3]int{verts[t[0]], verts[t[1]], verts[t[2]]}
	}
	return out
}

// booleanColors are the vertex colours of an input, looked up at a point of its surface.
type booleanColors struct {
	tris    [][3][3]float64
	colors  [][3]math3d.Vec4
	normals []cadcore.Vec3
	bvh     *scenecore7.SurfaceBVH
}

var booleanWhite = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}

func newBooleanColors(verts [][3]float64, tris [][3]int32, colors [][3]math3d.Vec4, place cadcore.Mat4) *booleanColors {
	c := &booleanColors{colors: colors, tris: make([][3][3]float64, len(tris)), normals: make([]cadcore.Vec3, len(tris))}
	for i, t := range tris {
		var p [3]cadcore.Vec3
		for k, v := range t {
			p[k] = place.TransformPoint(cadcore.Vec3{X: verts[v][0], Y: verts[v][1], Z: verts[v][2]})
			c.tris[i][k] = [3]float64{p[k].X, p[k].Y, p[k].Z}
		}
		c.normals[i] = p[1].Sub(p[0]).Cross(p[2].Sub(p[0])).Norm()
	}
	c.bvh = scenecore8.NewSurfaceBVH(c.tris)
	return c
}

// at returns the colour at corner k of the result's triangle t, whose face has normal n. It is that of the input under the inside of t, so a corner on a hard edge between two colours takes the one of its own side.
func (c *booleanColors) at(t [3]cadcore.Vec3, k int, n cadcore.Vec3) math3d.Vec4 {
	mid := t[0].Add(t[1]).Add(t[2]).Scale(1.0 / 3)
	in := t[k].Add(mid.Sub(t[k]).Scale(1e-3))
	q := [3]float64{in.X, in.Y, in.Z}
	ti, _ := c.bvh.Closest(q, func(i int32) bool { return math.Abs(c.normals[i].Dot(n)) > 0.9 })
	if ti < 0 {
		if ti, _ = c.bvh.Closest(q, nil); ti < 0 {
			return booleanWhite
		}
	}
	tri := c.tris[ti]
	_, v, w := scenecore4.ClosestPointOnTri([3]float64{t[k].X, t[k].Y, t[k].Z}, tri[0], tri[1], tri[2])
	var out math3d.Vec4
	for i, f := range [3]float64{1 - v - w, v, w} {
		out = out.Add(c.colors[ti][i].Scale(float32(f)))
	}
	return out
}
