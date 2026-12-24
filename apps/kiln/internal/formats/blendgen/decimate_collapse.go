package blendgen

import (
	"cmp"
	"container/heap"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Collapse decimation by quadric error metrics, after Garland and Heckbert, "Surface Simplification Using Quadric Error Metrics" (SIGGRAPH 1997), with the stopping count, symmetry, vertex group and triangulation settings of the Blender manual (Modeling > Modifiers > Generate > Decimate). The quadrics are Blender 5.2's as its collapses show them, each triangle's plane unweighted and each boundary edge's collapseBoundaryWeight times, so a mesh of triangles without equal errors collapses as Blender's does; on quads, which Blender weighs some other way, and between equal errors, the fixtures hold the distance between its result and kiln's.

// collapseBoundaryWeight is how much a boundary edge's plane weighs against a triangle's: the weight under which Blender 5.2's single collapses on open meshes land at the quadric optimum, at every scale.
const collapseBoundaryWeight = 100

// quadric is a symmetric 4x4 matrix kept as its upper triangle: a2 ab ac ad b2 bc bd c2 cd d2.
type quadric [10]float64

func planeQuadric(n vec3, d, w float64) quadric {
	a, b, c := n[0], n[1], n[2]
	return quadric{w * a * a, w * a * b, w * a * c, w * a * d, w * b * b, w * b * c, w * b * d, w * c * c, w * c * d, w * d * d}
}

func (q quadric) add(o quadric) quadric {
	for i := range q {
		q[i] += o[i]
	}
	return q
}

// eval is the squared distance sum vᵀQv at p.
func (q quadric) eval(p vec3) float64 {
	x, y, z := p[0], p[1], p[2]
	return q[0]*x*x + 2*q[1]*x*y + 2*q[2]*x*z + 2*q[3]*x + q[4]*y*y + 2*q[5]*y*z + 2*q[6]*y + q[7]*z*z + 2*q[8]*z + q[9]
}

// optimum is the point minimizing q, when its 3x3 part is far enough from singular.
func (q quadric) optimum() (vec3, bool) {
	a := [3][3]float64{{q[0], q[1], q[2]}, {q[1], q[4], q[5]}, {q[2], q[5], q[7]}}
	r := vec3{-q[3], -q[6], -q[8]}
	det := a[0][0]*(a[1][1]*a[2][2]-a[1][2]*a[2][1]) - a[0][1]*(a[1][0]*a[2][2]-a[1][2]*a[2][0]) + a[0][2]*(a[1][0]*a[2][1]-a[1][1]*a[2][0])
	scale := math.Abs(a[0][0]) + math.Abs(a[1][1]) + math.Abs(a[2][2])
	if scale == 0 || math.Abs(det) < 1e-9*scale*scale*scale {
		return vec3{}, false
	}
	var out vec3
	for i := range 3 {
		m := a
		for k := range 3 {
			m[k][i] = r[k]
		}
		out[i] = (m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])) / det
	}
	return out, true
}

// collapseItem is a candidate edge collapse, stale once either vertex has changed since it was queued.
type collapseItem struct {
	a, b      int32
	cost      float64
	pos       vec3
	stampA    int32
	stampB    int32
	heapIndex int
}

type collapseHeap []*collapseItem

func (h collapseHeap) Len() int { return len(h) }

// Less orders the collapses by error, and equal errors, as on symmetric meshes, by their vertices, so the collapse taken never depends on the order the candidates were queued in.
func (h collapseHeap) Less(i, j int) bool {
	if h[i].cost != h[j].cost {
		return h[i].cost < h[j].cost
	}
	if h[i].a != h[j].a {
		return h[i].a < h[j].a
	}
	return h[i].b < h[j].b
}
func (h collapseHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].heapIndex, h[j].heapIndex = i, j
}
func (h *collapseHeap) Push(x any) { *h = append(*h, x.(*collapseItem)) }
func (h *collapseHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// collapser holds the triangles of a mesh being collapsed.
type collapser struct {
	pos      []vec3
	q        []quadric
	tris     [][3]int32 // vertices
	corners  [][3]int32 // source corners
	triFace  []int32
	alive    []bool
	vertTris [][]int32
	stamp    []int32
	mirror   []int32 // the vertex mirroring each across the symmetry plane, -1 for none
	locked   []bool  // vertices a vertex group keeps in place
	axis     int
	h        collapseHeap
}

// decimateCollapseMesh collapses the edges of m's triangles, least quadric error first, placing each merged vertex where its error is least, until at most ratio of the triangles are left; with symmetry each collapse is mirrored across the plane of axis, and with a vertex group and a factor above zero only edges between vertices it weighs collapse, as in Blender, even when that leaves more than the ratio. Unless the triangulate flag is set, the triangles left that were cut from one face are paired into quads again (pairQuads).
func decimateCollapseMesh(m *blend.Mesh, ratio float64, flag int64, axis int, weights []float64, factor float64) (*blend.Mesh, error) {
	c := &collapser{axis: axis}
	nv := len(m.Positions)
	c.pos = make([]vec3, nv)
	for v, p := range m.Positions {
		c.pos[v] = f64(p)
	}
	for f := range m.Faces() {
		for _, t := range m.Triangles(f) {
			c.corners = append(c.corners, t)
			c.tris = append(c.tris, [3]int32{m.CornerVerts[t[0]], m.CornerVerts[t[1]], m.CornerVerts[t[2]]})
			c.triFace = append(c.triFace, int32(f))
		}
	}
	nt := len(c.tris)
	target := int(math.Floor(ratio * float64(nt)))
	if target >= nt {
		return m, nil
	}
	c.alive = make([]bool, nt)
	c.vertTris = make([][]int32, nv)
	c.stamp = make([]int32, nv)
	c.q = make([]quadric, nv)
	edgeTris := map[[2]int32][]int32{}
	// edges lists the edges in the order the triangles first reach them, so the boundary planes add up and the collapses queue in the same order on every run.
	var edges [][2]int32
	for t, tr := range c.tris {
		c.alive[t] = true
		// Each triangle's plane counts once, whatever its area, as in the collapses Blender 5.2 makes.
		n := cross3(sub3(c.pos[tr[1]], c.pos[tr[0]]), sub3(c.pos[tr[2]], c.pos[tr[0]]))
		if len3(n) > 0 {
			n = norm3(n)
			kp := planeQuadric(n, -dot3(n, c.pos[tr[0]]), 1)
			for _, v := range tr {
				c.q[v] = c.q[v].add(kp)
			}
		}
		for i, v := range tr {
			c.vertTris[v] = append(c.vertTris[v], int32(t))
			k := blend.EdgeKey(v, tr[(i+1)%3])
			if edgeTris[k] == nil {
				edges = append(edges, k)
			}
			edgeTris[k] = append(edgeTris[k], int32(t))
		}
	}
	// A boundary edge holds its vertices to the plane through it square to its triangle, collapseBoundaryWeight times as hard as a triangle's plane.
	for _, k := range edges {
		ts := edgeTris[k]
		if len(ts) != 1 {
			continue
		}
		tr := c.tris[ts[0]]
		n := cross3(sub3(c.pos[tr[1]], c.pos[tr[0]]), sub3(c.pos[tr[2]], c.pos[tr[0]]))
		e := sub3(c.pos[k[1]], c.pos[k[0]])
		side := cross3(e, n)
		if len3(side) == 0 {
			continue
		}
		side = norm3(side)
		kp := planeQuadric(side, -dot3(side, c.pos[k[0]]), collapseBoundaryWeight)
		c.q[k[0]] = c.q[k[0]].add(kp)
		c.q[k[1]] = c.q[k[1]].add(kp)
	}
	c.locked = make([]bool, nv)
	if weights != nil && factor > 0 {
		for v, w := range weights {
			c.locked[v] = w <= 0
		}
	}
	if flag&decimateSymmetry != 0 {
		c.mirror = mirrorVerts(c.pos, axis)
	}
	for _, k := range edges {
		c.queue(k[0], k[1])
	}
	left := nt
	for left > target && c.h.Len() > 0 {
		it := heap.Pop(&c.h).(*collapseItem)
		if it.stampA != c.stamp[it.a] || it.stampB != c.stamp[it.b] || !c.linked(it.a, it.b) {
			continue
		}
		removed, ok := c.collapse(it.a, it.b, it.pos)
		if !ok {
			continue
		}
		left -= removed
		if c.mirror != nil && left > target {
			ma, mb := c.mirror[it.a], c.mirror[it.b]
			if ma >= 0 && mb >= 0 && blend.EdgeKey(ma, mb) != blend.EdgeKey(it.a, it.b) && c.stamp[ma] >= 0 && c.stamp[mb] >= 0 && c.linked(ma, mb) {
				p := it.pos
				p[axis] = -p[axis]
				if r, ok := c.collapse(ma, mb, p); ok {
					left -= r
				}
			}
		}
	}
	return c.mesh(m, flag&decimateTriangulate == 0), nil
}

// mirrorVerts pairs each vertex with the one at its reflection across the plane of axis.
func mirrorVerts(pos []vec3, axis int) []int32 {
	type cell [3]int64
	const q = 1e4
	key := func(p vec3) cell {
		return cell{int64(math.Round(p[0] * q)), int64(math.Round(p[1] * q)), int64(math.Round(p[2] * q))}
	}
	at := map[cell]int32{}
	for v, p := range pos {
		at[key(p)] = int32(v)
	}
	out := make([]int32, len(pos))
	for v, p := range pos {
		r := p
		r[axis] = -r[axis]
		out[v] = -1
		if w, ok := at[key(r)]; ok {
			out[v] = w
		}
	}
	return out
}

// queue adds the collapse of edge a-b at its least error.
func (c *collapser) queue(a, b int32) {
	// An edge with a vertex the vertex group keeps is not collapsed.
	if c.locked[a] || c.locked[b] {
		return
	}
	q := c.q[a].add(c.q[b])
	p, ok := q.optimum()
	cost := math.Inf(1)
	if ok {
		cost = q.eval(p)
	}
	for _, cand := range [3]vec3{c.pos[a], c.pos[b], scale3(add3(c.pos[a], c.pos[b]), 0.5)} {
		if e := q.eval(cand); !ok && e < cost {
			cost, p = e, cand
		}
	}
	if c.mirror != nil {
		// A vertex on the plane stays on it, and so does an edge across it.
		ma, mb := c.mirror[a], c.mirror[b]
		if ma == a || mb == b || ma == b {
			p[c.axis] = 0
			cost = q.eval(p)
		}
	}
	heap.Push(&c.h, &collapseItem{a: a, b: b, cost: max(cost, 0), pos: p, stampA: c.stamp[a], stampB: c.stamp[b]})
}

// linked says a and b still share an edge and only the vertices opposite it are their common neighbours, so collapsing it keeps the surface a manifold.
func (c *collapser) linked(a, b int32) bool {
	if c.stamp[a] < 0 || c.stamp[b] < 0 {
		return false
	}
	nbA := map[int32]bool{}
	edge := 0
	opposite := map[int32]bool{}
	for _, t := range c.vertTris[a] {
		tr := c.tris[t]
		hasB := tr[0] == b || tr[1] == b || tr[2] == b
		for _, v := range tr {
			if v != a {
				nbA[v] = true
			}
			if hasB && v != a && v != b {
				opposite[v] = true
			}
		}
		if hasB {
			edge++
		}
	}
	if edge == 0 {
		return false
	}
	for _, t := range c.vertTris[b] {
		for _, v := range c.tris[t] {
			if v != a && v != b && nbA[v] && !opposite[v] {
				return false
			}
		}
	}
	return true
}

// collapse merges b into a at p, unless a triangle around them would flip, and returns how many triangles it removed.
func (c *collapser) collapse(a, b int32, p vec3) (int, bool) {
	for _, v := range [2]int32{a, b} {
		for _, t := range c.vertTris[v] {
			tr := c.tris[t]
			if (tr[0] == a || tr[1] == a || tr[2] == a) && (tr[0] == b || tr[1] == b || tr[2] == b) {
				continue
			}
			before := cross3(sub3(c.pos[tr[1]], c.pos[tr[0]]), sub3(c.pos[tr[2]], c.pos[tr[0]]))
			moved := [3]vec3{c.pos[tr[0]], c.pos[tr[1]], c.pos[tr[2]]}
			for i := range 3 {
				if tr[i] == v {
					moved[i] = p
				}
			}
			after := cross3(sub3(moved[1], moved[0]), sub3(moved[2], moved[0]))
			if dot3(before, after) <= 0 {
				return 0, false
			}
		}
	}
	removed := 0
	var keep []int32
	for _, t := range c.vertTris[a] {
		tr := c.tris[t]
		if tr[0] == b || tr[1] == b || tr[2] == b {
			c.alive[t] = false
			removed++
			for _, v := range tr {
				if v != a && v != b {
					c.vertTris[v] = dropInt32(c.vertTris[v], t)
				}
			}
			continue
		}
		keep = append(keep, t)
	}
	for _, t := range c.vertTris[b] {
		if !c.alive[t] {
			continue
		}
		for i := range 3 {
			if c.tris[t][i] == b {
				c.tris[t][i] = a
			}
		}
		keep = append(keep, t)
	}
	c.vertTris[a], c.vertTris[b] = keep, nil
	c.pos[a] = p
	c.q[a] = c.q[a].add(c.q[b])
	c.stamp[a]++
	c.stamp[b] = -1
	nb := map[int32]bool{}
	var nbs []int32
	for _, t := range keep {
		for _, v := range c.tris[t] {
			if v != a && !nb[v] {
				nb[v] = true
				nbs = append(nbs, v)
				c.stamp[v]++
				c.queue(a, v)
			}
		}
	}
	// The neighbours' other edges keep their errors, but their stamps moved; queue them again.
	for _, v := range nbs {
		seen := map[int32]bool{a: true}
		for _, t := range c.vertTris[v] {
			for _, w := range c.tris[t] {
				if w != v && !seen[w] {
					seen[w] = true
					c.queue(v, w)
				}
			}
		}
	}
	return removed, true
}

func dropInt32(s []int32, x int32) []int32 {
	out := s[:0]
	for _, y := range s {
		if y != x {
			out = append(out, y)
		}
	}
	return out
}

// mesh is the collapsed mesh: the vertices left in their order, and the triangles left, paired into quads when join is set.
func (c *collapser) mesh(m *blend.Mesh, join bool) *blend.Mesh {
	remap := make([]int32, len(c.pos))
	var verts []int32
	var pos [][3]float32
	for v := range c.pos {
		remap[v] = -1
		if c.stamp[v] >= 0 && len(c.vertTris[v]) > 0 {
			remap[v] = int32(len(verts))
			verts = append(verts, int32(v))
			pos = append(pos, [3]float32{float32(c.pos[v][0]), float32(c.pos[v][1]), float32(c.pos[v][2])})
		}
	}
	origEdges := map[[2]int32]int32{}
	for i, e := range meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges) {
		origEdges[blend.EdgeKey(e[0], e[1])] = int32(i)
	}
	out := blend.Derived{Verts: verts, Positions: pos, FaceOffsets: []int32{0}}
	emit := func(vs, cs []int32, src int32) {
		for i, v := range vs {
			out.CornerVerts = append(out.CornerVerts, remap[v])
			out.CornerSource = append(out.CornerSource, cs[i])
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.FaceSource = append(out.FaceSource, src)
	}
	partner := make([]int32, len(c.tris))
	for t := range partner {
		partner[t] = -1
	}
	if join {
		c.pairQuads(origEdges, partner)
	}
	for t, tr := range c.tris {
		if !c.alive[t] {
			continue
		}
		u := partner[t]
		if u < 0 {
			emit(tr[:], c.corners[t][:], c.triFace[t])
			continue
		}
		if u < int32(t) {
			continue
		}
		quad, cs := c.quadOf(int32(t), u)
		emit(quad[:], cs[:], c.triFace[t])
	}
	seen := map[[2]int32]bool{}
	for f := range len(out.FaceOffsets) - 1 {
		a, b := out.FaceOffsets[f], out.FaceOffsets[f+1]
		for x := a; x < b; x++ {
			u, w := verts[out.CornerVerts[x]], verts[out.CornerVerts[a+(x-a+1)%(b-a)]]
			k := blend.EdgeKey(u, w)
			if seen[k] {
				continue
			}
			seen[k] = true
			src, ok := origEdges[k]
			if !ok {
				src = -1
			}
			out.Edges = append(out.Edges, [2]int32{remap[u], remap[w]})
			out.EdgeSource = append(out.EdgeSource, src)
		}
	}
	return m.Derive(out)
}

// quadJoinLimit is the most two triangles may bend apart, in radians, to be joined into a quad again: the 40 degrees of Blender's Triangles to Quads.
const quadJoinLimit = 40 * math.Pi / 180

// pairQuads pairs the triangles left into quads, the flattest pair first: two triangles cut from one face, sharing an edge that face does not have and no other triangle has, bent less than quadJoinLimit and making a convex quad.
func (c *collapser) pairQuads(origEdges map[[2]int32]int32, partner []int32) {
	edgeTris := map[[2]int32][]int32{}
	var order [][2]int32
	for t, tr := range c.tris {
		if !c.alive[t] {
			continue
		}
		for i := range 3 {
			k := blend.EdgeKey(tr[i], tr[(i+1)%3])
			if edgeTris[k] == nil {
				order = append(order, k)
			}
			edgeTris[k] = append(edgeTris[k], int32(t))
		}
	}
	type pair struct {
		t, u  int32
		angle float64
	}
	var pairs []pair
	for _, k := range order {
		ts := edgeTris[k]
		if len(ts) != 2 {
			continue
		}
		t, u := ts[0], ts[1]
		if _, orig := origEdges[k]; orig || c.triFace[t] != c.triFace[u] {
			continue
		}
		quad, _ := c.quadOf(t, u)
		if !convexQuad(c.pos, quad) {
			continue
		}
		a := angleBetween(c.triNormal(t), c.triNormal(u))
		if a < quadJoinLimit {
			pairs = append(pairs, pair{t, u, a})
		}
	}
	slices.SortStableFunc(pairs, func(x, y pair) int { return cmp.Compare(x.angle, y.angle) })
	for _, p := range pairs {
		if partner[p.t] < 0 && partner[p.u] < 0 {
			partner[p.t], partner[p.u] = p.u, p.t
		}
	}
}

func (c *collapser) triNormal(t int32) vec3 {
	tr := c.tris[t]
	return norm3(cross3(sub3(c.pos[tr[1]], c.pos[tr[0]]), sub3(c.pos[tr[2]], c.pos[tr[0]])))
}

// quadOf is the quad of triangles t and u, which share an edge: t's corners from the edge's far end, then u's corner across it.
func (c *collapser) quadOf(t, u int32) ([4]int32, [4]int32) {
	tr, o := c.tris[t], c.tris[u]
	for i := range 3 {
		if slices.Contains(o[:], tr[i]) && slices.Contains(o[:], tr[(i+1)%3]) {
			j := 0
			for o[j] == tr[i] || o[j] == tr[(i+1)%3] {
				j++
			}
			return [4]int32{tr[(i+1)%3], tr[(i+2)%3], tr[i], o[j]}, [4]int32{c.corners[t][(i+1)%3], c.corners[t][(i+2)%3], c.corners[t][i], c.corners[u][j]}
		}
	}
	return [4]int32{}, [4]int32{}
}

// convexQuad says the quad turns the same way at each corner.
func convexQuad(pos []vec3, q [4]int32) bool {
	var n vec3
	var turns [4]vec3
	for i := range 4 {
		a, b, d := pos[q[(i+3)%4]], pos[q[i]], pos[q[(i+1)%4]]
		turns[i] = cross3(sub3(b, a), sub3(d, b))
		n = add3(n, turns[i])
	}
	for _, t := range turns {
		if dot3(t, n) <= 0 {
			return false
		}
	}
	return true
}
