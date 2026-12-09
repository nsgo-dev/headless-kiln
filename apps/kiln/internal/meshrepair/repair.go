// Package meshrepair closes and orients imported triangle meshes so they can be exported, printed or used in CAD booleans. It works on plain indexed triangles in double precision and imports only the standard library, so both the scene mesh modifiers and the CAD compiler use it.
package meshrepair

import (
	"math"
	"slices"
)

// Tolerance is the weld distance in metres for a mesh whose bounds have a diagonal of diag metres: 0.01 mm, the grid kiln's solid exporters weld on, so vertices one weld apart become one point in every output, or a millionth of the diagonal for a mesh large enough that float32 coordinates cannot hold 0.01 mm apart.
func Tolerance(diag float64) float64 { return max(1e-5, 1e-6*diag) }

// Report counts what Repair changed and what it left open.
type Report struct {
	// WeldedVertices are input vertices moved onto another vertex within the tolerance.
	WeldedVertices      int `json:"weldedVertices"`
	DegenerateTriangles int `json:"degenerateTriangles"`
	DuplicateTriangles  int `json:"duplicateTriangles"`
	FlippedTriangles    int `json:"flippedTriangles"`
	HolesFilled         int `json:"holesFilled"`
	FillTriangles       int `json:"fillTriangles"`
	// BoundaryEdges and NonManifoldEdges are what is still open or shared by more than two triangles after the repair.
	BoundaryEdges    int `json:"boundaryEdges"`
	NonManifoldEdges int `json:"nonManifoldEdges"`
}

// Closed reports whether the repaired mesh is a closed two-manifold.
func (r Report) Closed() bool { return r.BoundaryEdges == 0 && r.NonManifoldEdges == 0 }

// Changed reports whether Repair changed anything.
func (r Report) Changed() bool {
	return r.WeldedVertices+r.DegenerateTriangles+r.DuplicateTriangles+r.FlippedTriangles+r.FillTriangles > 0
}

// Tri is one triangle of a repaired mesh.
type Tri struct {
	V [3]int32
	// Src is the input triangle this one keeps, or for a fill triangle an input triangle bordering its hole.
	Src  int32
	Fill bool
}

// Result is a repaired mesh.
type Result struct {
	// Verts are the welded input vertices, then a centre vertex for every hole filled as a fan.
	Verts [][3]float64
	// Map takes each input vertex to its index in Verts.
	Map  []int32
	Tris []Tri
	Report
}

// Repair welds vertices within tol of each other, drops triangles that lose a corner to the weld and triangles that repeat another's corners, orients every connected piece consistently, fills each boundary loop (ear clipping when it is planar, otherwise a fan around its centre), and turns every closed piece whose signed volume is negative inside out. Loops of a flat open sheet are left open, since closing one would give a solid of no volume. A tol of zero welds only identical positions.
func Repair(verts [][3]float64, tris [][3]int32, tol float64) Result {
	res := Result{}
	res.Map, res.Verts, res.WeldedVertices = weld(verts, tol)

	// Drop degenerate and duplicate triangles.
	seen := make(map[[3]int32]bool, len(tris))
	for ti, t := range tris {
		ok := true
		var w [3]int32
		for k, v := range t {
			if v < 0 || int(v) >= len(verts) {
				ok = false
				break
			}
			w[k] = res.Map[v]
		}
		if !ok || w[0] == w[1] || w[1] == w[2] || w[2] == w[0] {
			res.DegenerateTriangles++
			continue
		}
		key := w
		slices.Sort(key[:])
		if seen[key] {
			res.DuplicateTriangles++
			continue
		}
		seen[key] = true
		res.Tris = append(res.Tris, Tri{V: w, Src: int32(ti)})
	}

	comp := orient(res.Tris)
	res.fillHoles(comp, tol)
	res.outward()

	for _, t := range res.Tris {
		if !t.Fill && !sameWinding(t.V, tris[t.Src], res.Map) {
			res.FlippedTriangles++
		}
	}
	res.BoundaryEdges, res.NonManifoldEdges = edgeCounts(res.Tris)
	return res
}

// sameWinding reports whether the welded triangle w runs the same way round as input triangle in.
func sameWinding(w [3]int32, in [3]int32, m []int32) bool {
	a, b := m[in[0]], m[in[1]]
	for k := range 3 {
		if w[k] == a {
			return w[(k+1)%3] == b
		}
	}
	return true
}

// weld maps every vertex to the lowest-indexed earlier vertex within tol of it, or to itself.
func weld(verts [][3]float64, tol float64) ([]int32, [][3]float64, int) {
	mapping := make([]int32, len(verts))
	var out [][3]float64
	moved := 0
	cell := func(p [3]float64) [3]int64 {
		if tol <= 0 {
			return [3]int64{int64(math.Float64bits(p[0])), int64(math.Float64bits(p[1])), int64(math.Float64bits(p[2]))}
		}
		return [3]int64{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
	}
	grid := map[[3]int64][]int32{}
	for i, p := range verts {
		c := cell(p)
		best := int32(-1)
		if tol <= 0 {
			if l := grid[c]; len(l) > 0 {
				best = l[0]
			}
		} else {
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						for _, j := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
							if (best < 0 || j < best) && dist(out[j], p) <= tol {
								best = j
							}
						}
					}
				}
			}
		}
		if best >= 0 {
			mapping[i] = best
			if out[best] != p {
				moved++
			}
			continue
		}
		mapping[i] = int32(len(out))
		grid[c] = append(grid[c], int32(len(out)))
		out = append(out, p)
	}
	return mapping, out, moved
}

func edgeKey(a, b int32) [2]int32 {
	if a < b {
		return [2]int32{a, b}
	}
	return [2]int32{b, a}
}

// edgeTris maps every undirected edge to the triangles using it.
func edgeTris(tris []Tri) map[[2]int32][]int32 {
	m := make(map[[2]int32][]int32, len(tris)*3/2)
	for ti, t := range tris {
		for k := range 3 {
			e := edgeKey(t.V[k], t.V[(k+1)%3])
			m[e] = append(m[e], int32(ti))
		}
	}
	return m
}

func edgeCounts(tris []Tri) (boundary, nonManifold int) {
	for _, ts := range edgeTris(tris) {
		switch {
		case len(ts) == 1:
			boundary++
		case len(ts) > 2:
			nonManifold++
		}
	}
	return boundary, nonManifold
}

// hasDirected reports whether t runs from a to b.
func hasDirected(t [3]int32, a, b int32) bool {
	for k := range 3 {
		if t[k] == a && t[(k+1)%3] == b {
			return true
		}
	}
	return false
}

func flip(t *Tri) { t.V[1], t.V[2] = t.V[2], t.V[1] }

// orient makes every triangle agree in winding with its neighbours across manifold edges, keeping the lowest-indexed triangle of each connected piece as it is, and returns the piece of every triangle.
func orient(tris []Tri) []int {
	edges := edgeTris(tris)
	comp := make([]int, len(tris))
	for i := range comp {
		comp[i] = -1
	}
	n := 0
	for seed := range tris {
		if comp[seed] >= 0 {
			continue
		}
		comp[seed] = n
		queue := []int{seed}
		for len(queue) > 0 {
			t := queue[0]
			queue = queue[1:]
			for k := range 3 {
				a, b := tris[t].V[k], tris[t].V[(k+1)%3]
				ns := edges[edgeKey(a, b)]
				if len(ns) != 2 {
					continue
				}
				for _, o := range ns {
					if int(o) == t || comp[o] >= 0 {
						continue
					}
					if hasDirected(tris[o].V, a, b) {
						flip(&tris[o])
					}
					comp[o] = n
					queue = append(queue, int(o))
				}
			}
		}
		n++
	}
	return comp
}

// outward turns every closed piece with negative signed volume inside out.
func (r *Result) outward() {
	edges := edgeTris(r.Tris)
	comp := make([]int, len(r.Tris))
	for i := range comp {
		comp[i] = -1
	}
	var pieces [][]int
	for seed := range r.Tris {
		if comp[seed] >= 0 {
			continue
		}
		id := len(pieces)
		comp[seed] = id
		piece := []int{seed}
		for q := 0; q < len(piece); q++ {
			t := r.Tris[piece[q]]
			for k := range 3 {
				for _, o := range edges[edgeKey(t.V[k], t.V[(k+1)%3])] {
					if comp[o] < 0 {
						comp[o] = id
						piece = append(piece, int(o))
					}
				}
			}
		}
		pieces = append(pieces, piece)
	}
	for _, piece := range pieces {
		closed := true
		vol := 0.0
		for _, ti := range piece {
			t := r.Tris[ti].V
			for k := range 3 {
				if len(edges[edgeKey(t[k], t[(k+1)%3])]) != 2 {
					closed = false
				}
			}
			vol += signedVolume(r.Verts[t[0]], r.Verts[t[1]], r.Verts[t[2]])
		}
		if closed && vol < 0 {
			for _, ti := range piece {
				flip(&r.Tris[ti])
			}
		}
	}
}

func signedVolume(a, b, c [3]float64) float64 {
	return (a[0]*(b[1]*c[2]-b[2]*c[1]) + a[1]*(b[2]*c[0]-b[0]*c[2]) + a[2]*(b[0]*c[1]-b[1]*c[0])) / 6
}

// fillHoles closes every boundary loop it can; comp is the piece of every triangle from orient.
func (r *Result) fillHoles(comp []int, tol float64) {
	edges := edgeTris(r.Tris)
	// A boundary edge a->b of a triangle is the hole edge b->a; out lists the hole edges leaving each vertex.
	type holeEdge struct {
		to  int32
		tri int32
	}
	out := map[int32][]holeEdge{}
	var starts []int32
	for ti, t := range r.Tris {
		for k := range 3 {
			a, b := t.V[k], t.V[(k+1)%3]
			if len(edges[edgeKey(a, b)]) == 1 {
				out[b] = append(out[b], holeEdge{to: a, tri: int32(ti)})
				starts = append(starts, b)
			}
		}
	}
	slices.Sort(starts)
	starts = slices.Compact(starts)
	for _, l := range out {
		slices.SortFunc(l, func(x, y holeEdge) int { return int(x.to) - int(y.to) })
	}
	used := map[[2]int32]bool{}
	take := func(v int32) (holeEdge, bool) {
		for _, h := range out[v] {
			if !used[[2]int32{v, h.to}] {
				used[[2]int32{v, h.to}] = true
				return h, true
			}
		}
		return holeEdge{}, false
	}
	for _, s := range starts {
		for {
			h, ok := take(s)
			if !ok {
				break
			}
			path := []int32{s}
			border := h.tri
			at := map[int32]int{s: 0}
			cur := h.to
			for {
				if i, seen := at[cur]; seen {
					// A loop closes here; a vertex the boundary passes twice splits off the inner loop.
					r.fillLoop(path[i:], border, comp, tol)
					for _, v := range path[i+1:] {
						delete(at, v)
					}
					path = path[:i+1]
					if i == 0 {
						break
					}
				} else {
					at[cur] = len(path)
					path = append(path, cur)
				}
				next, ok := take(cur)
				if !ok {
					// A boundary that ends without closing is left open.
					break
				}
				cur = next.to
			}
		}
	}
}

// fillLoop fills the hole bounded by loop, whose consecutive vertices are hole edges, unless it is the rim of a flat open sheet.
func (r *Result) fillLoop(loop []int32, border int32, comp []int, tol float64) {
	if len(loop) < 3 {
		return
	}
	pts := make([][3]float64, len(loop))
	var c [3]float64
	for i, v := range loop {
		pts[i] = r.Verts[v]
		c = add(c, pts[i])
	}
	c = scale(c, 1/float64(len(loop)))
	var nrm [3]float64
	for i := range pts {
		p, q := pts[i], pts[(i+1)%len(pts)]
		nrm[0] += (p[1] - q[1]) * (p[2] + q[2])
		nrm[1] += (p[2] - q[2]) * (p[0] + q[0])
		nrm[2] += (p[0] - q[0]) * (p[1] + q[1])
	}
	size := 0.0
	for _, p := range pts {
		size = max(size, dist(p, c))
	}
	nl := length(nrm)
	planar := false
	if nl > 1e-12*size*size {
		nrm = scale(nrm, 1/nl)
		eps := max(tol, 1e-3*size)
		planar = true
		for _, p := range pts {
			if math.Abs(dot(sub(p, c), nrm)) > eps {
				planar = false
				break
			}
		}
		if planar && r.flatSheet(comp[border], comp, c, nrm, eps) {
			return
		}
	}
	var fill [][3]int32
	if planar {
		u := perpendicular(nrm)
		v := cross(nrm, u)
		p2 := make([][2]float64, len(pts))
		for i, p := range pts {
			d := sub(p, c)
			p2[i] = [2]float64{dot(d, u), dot(d, v)}
		}
		for _, t := range earClip(p2) {
			fill = append(fill, [3]int32{loop[t[0]], loop[t[1]], loop[t[2]]})
		}
	}
	if fill == nil {
		ci := int32(len(r.Verts))
		r.Verts = append(r.Verts, c)
		for i := range loop {
			fill = append(fill, [3]int32{loop[i], loop[(i+1)%len(loop)], ci})
		}
	}
	for _, t := range fill {
		r.Tris = append(r.Tris, Tri{V: t, Src: r.Tris[border].Src, Fill: true})
	}
	r.HolesFilled++
	r.FillTriangles += len(fill)
}

// flatSheet reports whether every vertex of piece lies within eps of the plane through c with normal n.
func (r *Result) flatSheet(piece int, comp []int, c, n [3]float64, eps float64) bool {
	for ti, p := range comp {
		if p != piece {
			continue
		}
		for _, v := range r.Tris[ti].V {
			if math.Abs(dot(sub(r.Verts[v], c), n)) > eps {
				return false
			}
		}
	}
	return true
}

// earClip triangulates the simple polygon pts, wound counter-clockwise, keeping its winding; it returns nil when it finds no ear.
func earClip(pts [][2]float64) [][3]int {
	idx := make([]int, len(pts))
	for i := range idx {
		idx[i] = i
	}
	area := 0.0
	for i := range pts {
		p, q := pts[i], pts[(i+1)%len(pts)]
		area += p[0]*q[1] - q[0]*p[1]
	}
	if area <= 0 {
		return nil
	}
	eps := 1e-12 * area
	var out [][3]int
	for len(idx) > 3 {
		m := len(idx)
		found := false
		for i := range m {
			a, b, c := idx[(i+m-1)%m], idx[i], idx[(i+1)%m]
			if cross2(pts[a], pts[b], pts[c]) <= eps {
				continue
			}
			ear := true
			for _, j := range idx {
				if j == a || j == b || j == c || pts[j] == pts[a] || pts[j] == pts[b] || pts[j] == pts[c] {
					continue
				}
				if inTri2(pts[j], pts[a], pts[b], pts[c]) {
					ear = false
					break
				}
			}
			if !ear {
				continue
			}
			out = append(out, [3]int{a, b, c})
			idx = append(idx[:i], idx[i+1:]...)
			found = true
			break
		}
		if !found {
			return nil
		}
	}
	return append(out, [3]int{idx[0], idx[1], idx[2]})
}

func cross2(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func inTri2(p, a, b, c [2]float64) bool {
	return cross2(a, b, p) >= 0 && cross2(b, c, p) >= 0 && cross2(c, a, p) >= 0
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a [3]float64) float64  { return math.Sqrt(dot(a, a)) }
func dist(a, b [3]float64) float64 { return length(sub(a, b)) }

// perpendicular returns a unit vector perpendicular to the unit vector n.
func perpendicular(n [3]float64) [3]float64 {
	a := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		a = [3]float64{0, 1, 0}
	}
	p := cross(n, a)
	return scale(p, 1/length(p))
}
