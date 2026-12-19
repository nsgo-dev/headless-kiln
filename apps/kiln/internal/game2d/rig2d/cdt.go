package rig2d

import (
	"cmp"
	"errors"
	"math"
	"math/big"
	"slices"
)

// gridScale is the number of grid steps per pixel the triangulator snaps points to, so its orientation and in-circle tests run on integers and are exact.
const gridScale = 64

// maxCoord is the largest pixel coordinate the triangulator takes: with the super-triangle 32 times farther out, coordinates stay under 2^26 grid steps, so orientation products fit an int64 and the in-circle terms below 2^53 are exact in a float64.
const maxCoord = 16384

type ipt struct{ x, y int64 }

func orient(a, b, c ipt) int64 {
	return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
}

func sign(v int64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// inCircle is positive when d lies strictly inside the circle through the counter-clockwise (in a y-up frame; the sign is all that matters) triangle a, b, c, negative outside and zero on it. A float64 evaluation decides unless it falls within its error bound, and big integers decide then.
func inCircle(a, b, c, d ipt) int {
	adx, ady := float64(a.x-d.x), float64(a.y-d.y)
	bdx, bdy := float64(b.x-d.x), float64(b.y-d.y)
	cdx, cdy := float64(c.x-d.x), float64(c.y-d.y)
	bc := bdx*cdy - cdx*bdy
	ca := cdx*ady - adx*cdy
	ab := adx*bdy - bdx*ady
	al, bl, cl := adx*adx+ady*ady, bdx*bdx+bdy*bdy, cdx*cdx+cdy*cdy
	det := al*bc + bl*ca + cl*ab
	perm := al*(math.Abs(bdx*cdy)+math.Abs(cdx*bdy)) + bl*(math.Abs(cdx*ady)+math.Abs(adx*cdy)) + cl*(math.Abs(adx*bdy)+math.Abs(bdx*ady))
	if bound := 1e-12 * perm; det > bound {
		return 1
	} else if det < -bound {
		return -1
	}
	n := func(v int64) *big.Int { return big.NewInt(v) }
	mul := func(x, y *big.Int) *big.Int { return new(big.Int).Mul(x, y) }
	sub := func(x, y *big.Int) *big.Int { return new(big.Int).Sub(x, y) }
	add := func(x, y *big.Int) *big.Int { return new(big.Int).Add(x, y) }
	ax, ay, bx, by, cx, cy := n(a.x-d.x), n(a.y-d.y), n(b.x-d.x), n(b.y-d.y), n(c.x-d.x), n(c.y-d.y)
	lift := func(x, y *big.Int) *big.Int { return add(mul(x, x), mul(y, y)) }
	e := add(add(mul(lift(ax, ay), sub(mul(bx, cy), mul(cx, by))), mul(lift(bx, by), sub(mul(cx, ay), mul(ax, cy)))), mul(lift(cx, cy), sub(mul(ax, by), mul(bx, ay))))
	return e.Sign()
}

// edge is a directed edge between two point indices.
type edge struct{ a, b int }

func undirected(a, b int) edge {
	if a > b {
		a, b = b, a
	}
	return edge{a, b}
}

// cdt is a constrained Delaunay triangulation of points on the integer grid. Triangles run with positive orient; dead ones are skipped.
type cdt struct {
	pts   []ipt
	tris  [][3]int
	alive []bool
	// owner maps each directed edge of a live triangle to that triangle.
	owner map[edge]int
	fixed map[edge]bool
}

var errTriangulate = errors.New("rig2d: triangulation did not converge")

// triangulate returns the triangles of the constrained Delaunay triangulation of pts (distinct grid points) with every segment of cons present, as indices into pts, each with positive orient; triangles touching the bounding super-triangle are dropped, the rest kept whatever side of the constraints they lie on. Points lying on a constraint split it.
func triangulate(pts []ipt, cons []edge) ([][3]int, map[edge]bool, error) {
	n := len(pts)
	if n < 3 {
		return nil, nil, errTriangulate
	}
	x0, y0, x1, y1 := pts[0].x, pts[0].y, pts[0].x, pts[0].y
	for _, p := range pts {
		x0, y0, x1, y1 = min(x0, p.x), min(y0, p.y), max(x1, p.x), max(y1, p.y)
	}
	span := max(x1-x0, y1-y0, 1)
	cx, cy := (x0+x1)/2, (y0+y1)/2
	t := &cdt{pts: append(append([]ipt{}, pts...), ipt{cx - 32*span, cy - 32*span}, ipt{cx + 32*span, cy - 32*span}, ipt{cx, cy + 32*span}), owner: map[edge]int{}, fixed: map[edge]bool{}}
	t.add([3]int{n, n + 1, n + 2})
	for i := range n {
		t.insert(i)
	}
	for _, c := range cons {
		if err := t.constrain(c.a, c.b, 0); err != nil {
			return nil, nil, err
		}
	}
	if err := t.restoreDelaunay(); err != nil {
		return nil, nil, err
	}
	var out [][3]int
	for i, tr := range t.tris {
		if t.alive[i] && tr[0] < n && tr[1] < n && tr[2] < n {
			out = append(out, tr)
		}
	}
	return out, t.fixed, nil
}

func (t *cdt) add(tr [3]int) int {
	if orient(t.pts[tr[0]], t.pts[tr[1]], t.pts[tr[2]]) < 0 {
		tr[1], tr[2] = tr[2], tr[1]
	}
	i := len(t.tris)
	t.tris = append(t.tris, tr)
	t.alive = append(t.alive, true)
	for k := range 3 {
		t.owner[edge{tr[k], tr[(k+1)%3]}] = i
	}
	return i
}

func (t *cdt) kill(i int) {
	t.alive[i] = false
	tr := t.tris[i]
	for k := range 3 {
		e := edge{tr[k], tr[(k+1)%3]}
		if t.owner[e] == i {
			delete(t.owner, e)
		}
	}
}

// insert adds point p by Bowyer–Watson: it removes the triangles whose circumcircle strictly holds p and fans the cavity from p.
func (t *cdt) insert(p int) {
	var bad []int
	for i, tr := range t.tris {
		if t.alive[i] && inCircle(t.pts[tr[0]], t.pts[tr[1]], t.pts[tr[2]], t.pts[p]) > 0 {
			bad = append(bad, i)
		}
	}
	inBad := map[edge]bool{}
	for _, i := range bad {
		tr := t.tris[i]
		for k := range 3 {
			inBad[edge{tr[k], tr[(k+1)%3]}] = true
		}
	}
	var rim []edge
	for _, i := range bad {
		tr := t.tris[i]
		for k := range 3 {
			e := edge{tr[k], tr[(k+1)%3]}
			if !inBad[edge{e.b, e.a}] {
				rim = append(rim, e)
			}
		}
	}
	for _, i := range bad {
		t.kill(i)
	}
	for _, e := range rim {
		t.add([3]int{e.a, e.b, p})
	}
}

// opposite returns the triangle owning directed edge a->b and its third point.
func (t *cdt) opposite(a, b int) (tri, c int, ok bool) {
	i, ok := t.owner[edge{a, b}]
	if !ok {
		return 0, 0, false
	}
	tr := t.tris[i]
	for _, v := range tr {
		if v != a && v != b {
			return i, v, true
		}
	}
	return 0, 0, false
}

// flip replaces the triangles on either side of a-b with the two on the other diagonal, returning its ends.
func (t *cdt) flip(a, b int) (int, int) {
	t1, c, _ := t.opposite(a, b)
	t2, d, _ := t.opposite(b, a)
	t.kill(t1)
	t.kill(t2)
	t.add([3]int{c, a, d})
	t.add([3]int{d, b, c})
	return c, d
}

// convexQuad reports whether the quadrilateral around edge a-b with apexes c and d is strictly convex, so the edge may flip.
func (t *cdt) convexQuad(a, b, c, d int) bool {
	pa, pb, pc, pd := t.pts[a], t.pts[b], t.pts[c], t.pts[d]
	return sign(orient(pc, pd, pa))*sign(orient(pc, pd, pb)) < 0 && sign(orient(pa, pb, pc))*sign(orient(pa, pb, pd)) < 0
}

// crosses reports whether segments p-q and u-v cross at a point inside both.
func (t *cdt) crosses(p, q, u, v int) bool {
	pp, pq, pu, pv := t.pts[p], t.pts[q], t.pts[u], t.pts[v]
	return sign(orient(pu, pv, pp))*sign(orient(pu, pv, pq)) < 0 && sign(orient(pp, pq, pu))*sign(orient(pp, pq, pv)) < 0
}

// constrain makes segment u-v an edge of the triangulation by flipping the edges that cross it (Sloan 1993), splitting it at any point lying on it first.
func (t *cdt) constrain(u, v, depth int) error {
	if u == v {
		return nil
	}
	if depth > len(t.pts) {
		return errTriangulate
	}
	pu, pv := t.pts[u], t.pts[v]
	for i, p := range t.pts {
		if i == u || i == v || orient(pu, pv, p) != 0 {
			continue
		}
		if (p.x-pu.x)*(pv.x-p.x)+(p.y-pu.y)*(pv.y-p.y) > 0 {
			if err := t.constrain(u, i, depth+1); err != nil {
				return err
			}
			return t.constrain(i, v, depth+1)
		}
	}
	t.fixed[undirected(u, v)] = true
	if _, ok := t.owner[edge{u, v}]; ok {
		return nil
	}
	if _, ok := t.owner[edge{v, u}]; ok {
		return nil
	}
	var queue []edge
	seen := map[edge]bool{}
	for e := range t.owner {
		k := undirected(e.a, e.b)
		if !seen[k] && t.crosses(k.a, k.b, u, v) {
			seen[k] = true
			queue = append(queue, k)
		}
	}
	sortEdges(queue)
	for guard := 0; len(queue) > 0; guard++ {
		if guard > 64*len(t.pts)+1024 {
			return errTriangulate
		}
		e := queue[0]
		queue = queue[1:]
		_, c, ok1 := t.opposite(e.a, e.b)
		_, d, ok2 := t.opposite(e.b, e.a)
		if !ok1 || !ok2 {
			return errTriangulate
		}
		if !t.convexQuad(e.a, e.b, c, d) {
			queue = append(queue, e)
			continue
		}
		c, d = t.flip(e.a, e.b)
		if (c == u && d == v) || (c == v && d == u) {
			continue
		}
		if t.crosses(c, d, u, v) {
			queue = append(queue, undirected(c, d))
		}
	}
	return nil
}

// restoreDelaunay flips every unconstrained edge that fails the in-circle test until none does (Lawson), giving the constrained Delaunay triangulation.
func (t *cdt) restoreDelaunay() error {
	var queue []edge
	for e := range t.owner {
		if e.a < e.b {
			queue = append(queue, e)
		}
	}
	sortEdges(queue)
	limit := 64*len(t.tris) + 1024
	for guard := 0; len(queue) > 0; guard++ {
		if guard > limit {
			return errTriangulate
		}
		e := queue[0]
		queue = queue[1:]
		if t.fixed[e] {
			continue
		}
		t1, c, ok1 := t.opposite(e.a, e.b)
		_, d, ok2 := t.opposite(e.b, e.a)
		if !ok1 || !ok2 {
			continue
		}
		tr := t.tris[t1]
		if inCircle(t.pts[tr[0]], t.pts[tr[1]], t.pts[tr[2]], t.pts[d]) <= 0 || !t.convexQuad(e.a, e.b, c, d) {
			continue
		}
		t.flip(e.a, e.b)
		queue = append(queue, undirected(e.a, c), undirected(c, e.b), undirected(e.b, d), undirected(d, e.a))
	}
	return nil
}

// sortEdges orders edges gathered from a map, whose iteration order is random, so the flips run in the same order every time.
func sortEdges(es []edge) {
	slices.SortFunc(es, func(p, q edge) int {
		if c := cmp.Compare(p.a, q.a); c != 0 {
			return c
		}
		return cmp.Compare(p.b, q.b)
	})
}

// Triangulate is the constrained Delaunay triangulation of pts, in units of which at most maxCoord fit either side of the origin and which it snaps to 1/gridScale, with every segment of cons, pairs of indices into pts, an edge; it is the triangulator for callers outside the package, such as package sewing's pattern panels. Triangles run counter-clockwise in a y-up frame; those touching the bounding super-triangle are dropped and the rest kept whichever side of the constraints they lie on. Two points snapping to one grid step are an error.
func Triangulate(pts [][2]float64, cons [][2]int) ([][3]int, error) {
	ip := make([]ipt, len(pts))
	seen := make(map[ipt]bool, len(pts))
	for i, p := range pts {
		if !(math.Abs(p[0]) <= maxCoord && math.Abs(p[1]) <= maxCoord) {
			return nil, errors.New("rig2d: point outside the triangulator's range")
		}
		q := ipt{int64(math.Round(p[0] * gridScale)), int64(math.Round(p[1] * gridScale))}
		if seen[q] {
			return nil, errors.New("rig2d: two points snap to one grid step")
		}
		seen[q] = true
		ip[i] = q
	}
	es := make([]edge, len(cons))
	for i, c := range cons {
		if c[0] < 0 || c[1] < 0 || c[0] >= len(pts) || c[1] >= len(pts) || c[0] == c[1] {
			return nil, errors.New("rig2d: constraint names no segment")
		}
		es[i] = edge{c[0], c[1]}
	}
	tris, _, err := triangulate(ip, es)
	return tris, err
}
