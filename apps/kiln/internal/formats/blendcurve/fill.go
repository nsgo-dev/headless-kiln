package blendcurve

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
)

// Crossing is a point FillLoops adds where outlines cross: T of the way along the outline edge from point A to point B.
type Crossing struct {
	A, B int
	T    float64
}

// FillLoops returns the faces filling closed outlines loops of points pts in their plane by the fill rule, Non-Zero, where the outlines wind round a point on balance, or else Even-Odd, where a point lies inside an odd number of them, as Blender's constrained Delaunay fill (a curve's CDT fill solver, the Fill Curve node) fills them: the constrained Delaunay triangles of each area, or with ngons each area's outline, an area with holes its triangles merged across their shortest edges first. Where outlines cross, or one passes through a point of another, they are split there, each crossing a point of its own after pts, which cross lists, and each area they bound filled by the rule at a point inside it; the faces index pts and then the crossings. The faces run counter-clockwise.
func FillLoops(pts [][2]float64, loops [][]int, nonZero, ngons bool) ([][]int, []Crossing, error) {
	a := arrange(pts, loops)
	if !a.split {
		faces, err := fillNested(pts, loops, nonZero, ngons)
		return faces, nil, err
	}
	all := slices.Clone(pts)
	for _, c := range a.cross {
		p, q := pts[c.A], pts[c.B]
		all = append(all, [2]float64{p[0] + (q[0]-p[0])*c.T, p[1] + (q[1]-p[1])*c.T})
	}
	faces, err := fillAreas(all, a.edges, loops, pts, nonZero, ngons)
	return faces, a.cross, err
}

// arrangement is the outlines of a fill split where they meet: its edges index the outlines' points and then its crossings; split says some outline was split.
type arrangement struct {
	cross []Crossing
	edges [][2]int
	split bool
}

// arrange splits the edges of outlines loops of points pts where they cross, where a point of one lies on an edge of another and where they run along one another, points closer than a billionth of the outlines' size taken as one.
func arrange(pts [][2]float64, loops [][]int) arrangement {
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, l := range loops {
		for _, p := range l {
			for k := range 2 {
				lo[k], hi[k] = min(lo[k], pts[p][k]), max(hi[k], pts[p][k])
			}
		}
	}
	eps := 1e-9 * max(1e-3, math.Hypot(hi[0]-lo[0], hi[1]-lo[1]))
	// same names one point for points at the same place.
	same := make([]int, len(pts))
	for i := range same {
		same[i] = i
	}
	var used []int
	for _, l := range loops {
		used = append(used, l...)
	}
	slices.Sort(used)
	used = slices.Compact(used)
	var a arrangement
	for i, p := range used {
		for _, q := range used[:i] {
			if same[q] == q && math.Hypot(pts[p][0]-pts[q][0], pts[p][1]-pts[q][1]) <= eps {
				same[p] = q
				a.split = true
				break
			}
		}
	}
	type seg struct{ a, b int }
	var segs []seg
	for _, l := range loops {
		for i, p := range l {
			s := seg{same[p], same[l[(i+1)%len(l)]]}
			if s.a != s.b {
				segs = append(segs, s)
			}
		}
	}
	// cuts holds the points each edge is split at, by how far along it they lie.
	type cut struct {
		t float64
		p int
	}
	cuts := make([][]cut, len(segs))
	at := func(p int) [2]float64 {
		if p < len(pts) {
			return pts[p]
		}
		c := a.cross[p-len(pts)]
		u, v := pts[c.A], pts[c.B]
		return [2]float64{u[0] + (v[0]-u[0])*c.T, u[1] + (v[1]-u[1])*c.T}
	}
	// onSeg returns how far along edge s point q lies, when it lies on it between its ends.
	onSeg := func(s seg, q [2]float64) (float64, bool) {
		u, v := pts[s.a], pts[s.b]
		dx, dy := v[0]-u[0], v[1]-u[1]
		l := math.Hypot(dx, dy)
		t := ((q[0]-u[0])*dx + (q[1]-u[1])*dy) / (l * l)
		if t*l <= eps || (1-t)*l <= eps {
			return 0, false
		}
		return t, math.Abs((q[0]-u[0])*dy-(q[1]-u[1])*dx)/l <= eps
	}
	for i, s := range segs {
		for j := range i {
			r := segs[j]
			// A point of one edge on the other splits it there.
			for _, e := range []struct{ k, p int }{{i, r.a}, {i, r.b}, {j, s.a}, {j, s.b}} {
				if t, ok := onSeg(segs[e.k], pts[e.p]); ok {
					cuts[e.k] = append(cuts[e.k], cut{t, e.p})
				}
			}
			if s.a == r.a || s.a == r.b || s.b == r.a || s.b == r.b {
				continue
			}
			u, v, w, x := pts[s.a], pts[s.b], pts[r.a], pts[r.b]
			d1, d2 := [2]float64{v[0] - u[0], v[1] - u[1]}, [2]float64{x[0] - w[0], x[1] - w[1]}
			den := d1[0]*d2[1] - d1[1]*d2[0]
			l1, l2 := math.Hypot(d1[0], d1[1]), math.Hypot(d2[0], d2[1])
			if math.Abs(den) <= 1e-12*l1*l2 {
				continue
			}
			t := ((w[0]-u[0])*d2[1] - (w[1]-u[1])*d2[0]) / den
			q := ((w[0]-u[0])*d1[1] - (w[1]-u[1])*d1[0]) / den
			if t*l1 <= eps || (1-t)*l1 <= eps || q*l2 <= eps || (1-q)*l2 <= eps {
				continue
			}
			c := [2]float64{u[0] + d1[0]*t, u[1] + d1[1]*t}
			p := -1
			for k := range a.cross {
				if o := at(len(pts) + k); math.Hypot(o[0]-c[0], o[1]-c[1]) <= eps {
					p = len(pts) + k
					break
				}
			}
			if p < 0 {
				p = len(pts) + len(a.cross)
				a.cross = append(a.cross, Crossing{A: s.a, B: s.b, T: t})
			}
			cuts[i] = append(cuts[i], cut{t, p})
			cuts[j] = append(cuts[j], cut{q, p})
		}
	}
	seen := map[[2]int]bool{}
	for i, s := range segs {
		if len(cuts[i]) > 0 {
			a.split = true
		}
		cs := cuts[i]
		slices.SortFunc(cs, func(x, y cut) int { return cmp.Compare(x.t, y.t) })
		prev := s.a
		for _, c := range append(cs, cut{1, s.b}) {
			if c.p == prev {
				continue
			}
			k := [2]int{min(prev, c.p), max(prev, c.p)}
			if seen[k] {
				// Outlines that run along one another share the edge.
				a.split = true
			} else {
				seen[k] = true
				a.edges = append(a.edges, k)
			}
			prev = c.p
		}
	}
	return a
}

// fillAreas fills the areas edges of points pts bound, each by the rule at a point inside it, its winding number about outlines loops of the first len(src) points.
func fillAreas(pts [][2]float64, edges [][2]int, loops [][]int, src [][2]float64, nonZero, ngons bool) ([][]int, error) {
	adj := map[int][]int{}
	for _, e := range edges {
		adj[e[0]] = append(adj[e[0]], e[1])
		adj[e[1]] = append(adj[e[1]], e[0])
	}
	angle := func(p, q int) float64 { return math.Atan2(pts[q][1]-pts[p][1], pts[q][0]-pts[p][0]) }
	verts := slices.Sorted(func(yield func(int) bool) {
		for v := range adj {
			if !yield(v) {
				return
			}
		}
	})
	for _, v := range verts {
		slices.SortFunc(adj[v], func(p, q int) int { return cmp.Compare(angle(v, p), angle(v, q)) })
	}
	// Components of the edges, so a hole is only looked for inside the areas of others.
	comp := map[int]int{}
	var find func(v int) int
	find = func(v int) int {
		if p, ok := comp[v]; ok && p != v {
			r := find(p)
			comp[v] = r
			return r
		}
		comp[v] = v
		return v
	}
	for _, e := range edges {
		if a, b := find(e[0]), find(e[1]); a != b {
			comp[max(a, b)] = min(a, b)
		}
	}
	// Each cycle keeps the area on its left: from edge u-v it goes on to the next point round v clockwise from u.
	type half struct{ u, v int }
	visited := map[half]bool{}
	var outers, inners [][]int
	for _, v := range verts {
		for _, w := range adj[v] {
			if visited[half{v, w}] {
				continue
			}
			var cycle []int
			for h := (half{v, w}); !visited[h]; {
				visited[h] = true
				cycle = append(cycle, h.u)
				ns := adj[h.v]
				k := slices.Index(ns, h.u)
				h = half{h.v, ns[(k+len(ns)-1)%len(ns)]}
				if len(cycle) > 2*len(edges)+2 {
					return nil, errors.Join(ErrFill, errors.New("its outlines do not close"))
				}
			}
			if loopArea(pts, cycle) > 0 {
				outers = append(outers, cycle)
			} else {
				inners = append(inners, cycle)
			}
		}
	}
	holes := make([][][]int, len(outers))
	for _, h := range inners {
		best, bestArea := -1, math.Inf(1)
		for i, o := range outers {
			if find(o[0]) == find(h[0]) || !pointInLoop(pts, o, pts[h[0]]) {
				continue
			}
			if ar := loopArea(pts, o); ar < bestArea {
				best, bestArea = i, ar
			}
		}
		if best >= 0 {
			holes[best] = append(holes[best], h)
		}
	}
	var faces [][]int
	for i, o := range outers {
		tris, err := constrainedDelaunay(pts, o, holes[i])
		if err != nil {
			return nil, err
		}
		if len(tris) == 0 {
			continue
		}
		w := 0
		q := triangleInside(pts, tris)
		for _, l := range loops {
			w += windingNumber(src, l, q)
		}
		if (nonZero && w == 0) || (!nonZero && w%2 == 0) {
			continue
		}
		switch {
		case ngons && len(holes[i]) == 0:
			faces = append(faces, o)
		case ngons:
			faces = append(faces, mergeFaces(pts, tris, o, holes[i])...)
		default:
			for _, t := range tris {
				faces = append(faces, t[:])
			}
		}
	}
	return faces, nil
}

// triangleInside returns the centre of the largest of triangles tris, a point inside the area they cover away from its edges.
func triangleInside(pts [][2]float64, tris [][3]int) [2]float64 {
	best, bestArea := tris[0], -1.0
	for _, t := range tris {
		a, b, c := pts[t[0]], pts[t[1]], pts[t[2]]
		if ar := math.Abs((b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])); ar > bestArea {
			best, bestArea = t, ar
		}
	}
	a, b, c := pts[best[0]], pts[best[1]], pts[best[2]]
	return [2]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3}
}

// windingNumber is how many times outline l of points pts winds counter-clockwise round q.
func windingNumber(pts [][2]float64, l []int, q [2]float64) int {
	w := 0
	for i, p := range l {
		a, b := pts[p], pts[l[(i+1)%len(l)]]
		side := (b[0]-a[0])*(q[1]-a[1]) - (q[0]-a[0])*(b[1]-a[1])
		switch {
		case a[1] <= q[1] && b[1] > q[1] && side > 0:
			w++
		case a[1] > q[1] && b[1] <= q[1] && side < 0:
			w--
		}
	}
	return w
}

// fillNested returns the faces filling closed outlines loops of points pts that do not cross by the fill rule, Non-Zero or else Even-Odd: each outline's area less the outlines directly inside it, where the rule fills it.
func fillNested(pts [][2]float64, loops [][]int, nonZero, ngons bool) ([][]int, error) {
	n := len(loops)
	area := make([]float64, n)
	for i, l := range loops {
		area[i] = loopArea(pts, l)
	}
	inside := func(a, b int) bool { return pointInLoop(pts, loops[a], pts[loops[b][0]]) }
	depth, parent := make([]int, n), make([]int, n)
	for i := range n {
		parent[i] = -1
		for j := range n {
			if i != j && inside(j, i) {
				depth[i]++
			}
		}
	}
	for i := range n {
		for j := range n {
			if i != j && depth[j] == depth[i]-1 && inside(j, i) {
				parent[i] = j
			}
		}
	}
	wind := make([]int, n)
	for i := range n {
		for j := i; j >= 0; j = parent[j] {
			if area[j] > 0 {
				wind[i]++
			} else {
				wind[i]--
			}
		}
	}
	var faces [][]int
	for i := range n {
		if (nonZero && wind[i] == 0) || (!nonZero && depth[i]%2 == 1) {
			continue
		}
		outer := ccw(pts, loops[i], true)
		var holes [][]int
		for j := range n {
			if parent[j] == i {
				holes = append(holes, ccw(pts, loops[j], false))
			}
		}
		if ngons && len(holes) == 0 {
			faces = append(faces, outer)
			continue
		}
		tris, err := constrainedDelaunay(pts, outer, holes)
		if err != nil {
			return nil, err
		}
		if ngons {
			faces = append(faces, mergeFaces(pts, tris, outer, holes)...)
			continue
		}
		for _, t := range tris {
			faces = append(faces, t[:])
		}
	}
	return faces, nil
}

// loopArea is the signed area of outline l, positive counter-clockwise.
func loopArea(pts [][2]float64, l []int) float64 {
	s := 0.0
	for i, a := range l {
		b := l[(i+1)%len(l)]
		s += pts[a][0]*pts[b][1] - pts[b][0]*pts[a][1]
	}
	return s / 2
}

// pointInLoop reports whether q lies inside outline l, by crossings.
func pointInLoop(pts [][2]float64, l []int, q [2]float64) bool {
	in := false
	for i, j := 0, len(l)-1; i < len(l); j, i = i, i+1 {
		a, b := pts[l[i]], pts[l[j]]
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < (b[0]-a[0])*(q[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// ccw returns outline l wound counter-clockwise, or clockwise.
func ccw(pts [][2]float64, l []int, counter bool) []int {
	if (loopArea(pts, l) > 0) == counter {
		return l
	}
	r := slices.Clone(l)
	slices.Reverse(r)
	return r
}

// constrainedDelaunay triangulates outline outer, counter-clockwise, less holes, clockwise, with every outline edge kept: ear clipping, then flipping each other edge whose quad's far point lies inside the circle through a triangle, until none does. The triangles run counter-clockwise.
func constrainedDelaunay(pts [][2]float64, outer []int, holes [][]int) ([][3]int, error) {
	vec := func(l []int) []math2d.Vec2 {
		out := make([]math2d.Vec2, len(l))
		for i, p := range l {
			out[i] = math2d.Vec2{X: float32(pts[p][0]), Y: float32(pts[p][1])}
		}
		return out
	}
	lookup := map[math2d.Vec2]int{}
	fixed := map[[2]int]bool{}
	for _, l := range append([][]int{outer}, holes...) {
		for i, p := range l {
			v := math2d.Vec2{X: float32(pts[p][0]), Y: float32(pts[p][1])}
			if _, ok := lookup[v]; !ok {
				lookup[v] = p
			}
			q := l[(i+1)%len(l)]
			fixed[[2]int{min(p, q), max(p, q)}] = true
		}
	}
	var hv [][]math2d.Vec2
	for _, h := range holes {
		hv = append(hv, vec(h))
	}
	verts, tris, err := math2d.TriangulatePolygon(vec(outer), hv)
	if err != nil {
		return nil, err
	}
	out := make([][3]int, len(tris))
	for i, t := range tris {
		for c := range 3 {
			p, ok := lookup[verts[t[c]]]
			if !ok {
				return nil, errors.New("the triangulator moved a point")
			}
			out[i][c] = p
		}
	}
	incircle := func(a, b, c, d int) bool {
		ax, ay := pts[a][0]-pts[d][0], pts[a][1]-pts[d][1]
		bx, by := pts[b][0]-pts[d][0], pts[b][1]-pts[d][1]
		cx, cy := pts[c][0]-pts[d][0], pts[c][1]-pts[d][1]
		det := (ax*ax+ay*ay)*(bx*cy-cx*by) - (bx*bx+by*by)*(ax*cy-cx*ay) + (cx*cx+cy*cy)*(ax*by-bx*ay)
		return det > 1e-12
	}
	orient := func(a, b, c int) float64 {
		return (pts[b][0]-pts[a][0])*(pts[c][1]-pts[a][1]) - (pts[b][1]-pts[a][1])*(pts[c][0]-pts[a][0])
	}
	// Lawson's flips: each edge not fixed is checked once queued, and the four outer edges of a flipped quad are queued again.
	type side struct{ tri, at int }
	edgeOf := map[[2]int][]side{}
	key := func(a, b int) [2]int { return [2]int{min(a, b), max(a, b)} }
	for ti, t := range out {
		for c := range 3 {
			k := key(t[c], t[(c+1)%3])
			edgeOf[k] = append(edgeOf[k], side{ti, c})
		}
	}
	queue := make([][2]int, 0, len(edgeOf))
	queued := map[[2]int]bool{}
	for k := range edgeOf {
		if !fixed[k] {
			queue = append(queue, k)
			queued[k] = true
		}
	}
	slices.SortFunc(queue, func(p, q [2]int) int {
		if p[0] != q[0] {
			return p[0] - q[0]
		}
		return p[1] - q[1]
	})
	replace := func(k [2]int, from, to side) {
		for i, s := range edgeOf[k] {
			if s == from {
				edgeOf[k][i] = to
			}
		}
	}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 64*len(out)*len(out)+64 {
			return nil, errors.New("its triangulation did not settle")
		}
		k := queue[0]
		queue = queue[1:]
		queued[k] = false
		sides := edgeOf[k]
		if len(sides) != 2 {
			continue
		}
		ti, c := sides[0].tri, sides[0].at
		t := out[ti]
		a, b, d := t[c], t[(c+1)%3], t[(c+2)%3]
		u := out[sides[1].tri]
		e := u[(sides[1].at+2)%3]
		if !incircle(a, b, d, e) || orient(e, d, a) <= 0 || orient(d, e, b) <= 0 {
			continue
		}
		to := sides[1].tri
		// Before: ti = (a, b, d), to = (b, a, e). After: ti = (d, a, e), to = (e, b, d).
		delete(edgeOf, k)
		replace(key(d, a), side{ti, (c + 2) % 3}, side{ti, 0})
		replace(key(a, e), side{to, (sides[1].at + 1) % 3}, side{ti, 1})
		replace(key(e, b), side{to, (sides[1].at + 2) % 3}, side{to, 0})
		replace(key(b, d), side{ti, (c + 1) % 3}, side{to, 1})
		out[ti], out[to] = [3]int{d, a, e}, [3]int{e, b, d}
		edgeOf[key(e, d)] = []side{{ti, 2}, {to, 2}}
		for _, q := range [][2]int{key(d, a), key(a, e), key(e, b), key(b, d)} {
			if !fixed[q] && !queued[q] {
				queue = append(queue, q)
				queued[q] = true
			}
		}
	}
	return out, nil
}

// mergeFaces merges triangles tris of an area with outline outer and holes across their edges inside it, shortest edge first, as Blender does, each merge kept while the merged face's outline passes no point twice.
func mergeFaces(pts [][2]float64, tris [][3]int, outer []int, holes [][]int) [][]int {
	fixed := map[[2]int]bool{}
	for _, l := range append([][]int{outer}, holes...) {
		for i, p := range l {
			q := l[(i+1)%len(l)]
			fixed[[2]int{min(p, q), max(p, q)}] = true
		}
	}
	faces := make([][]int, len(tris))
	var edges [][2]int
	seen := map[[2]int]bool{}
	for i, t := range tris {
		faces[i] = t[:]
		for k, p := range t {
			e := [2]int{min(p, t[(k+1)%3]), max(p, t[(k+1)%3])}
			if !fixed[e] && !seen[e] {
				seen[e] = true
				edges = append(edges, e)
			}
		}
	}
	length := func(e [2]int) float64 { return math.Hypot(pts[e[0]][0]-pts[e[1]][0], pts[e[0]][1]-pts[e[1]][1]) }
	slices.SortStableFunc(edges, func(a, b [2]int) int { return cmp.Compare(length(a), length(b)) })
	for _, e := range edges {
		ia, ib := -1, -1
		for i, f := range faces {
			if j := slices.Index(f, e[0]); j >= 0 && f[(j+1)%len(f)] == e[1] {
				ia = i
			} else if j >= 0 && f[(j+len(f)-1)%len(f)] == e[1] {
				ib = i
			}
		}
		if ia < 0 || ib < 0 || ia == ib {
			continue
		}
		if f, ok := joinFaces(faces[ia], faces[ib], e[0], e[1]); ok {
			faces[ia] = f
			faces = slices.Delete(faces, ib, ib+1)
		}
	}
	return faces
}

// joinFaces joins face a, which runs from p to q, and face b, which runs from q to p, across that edge, when the joined outline passes no point twice.
func joinFaces(a, b []int, p, q int) ([]int, bool) {
	i, j := slices.Index(a, p), slices.Index(b, q)
	// The joined face runs from q round a to p, then on round b from p to q.
	var out []int
	for k := range len(a) {
		out = append(out, a[(i+1+k)%len(a)])
	}
	for k := 2; k < len(b); k++ {
		out = append(out, b[(j+k)%len(b)])
	}
	seen := map[int]bool{}
	for _, v := range out {
		if seen[v] {
			return nil, false
		}
		seen[v] = true
	}
	return out, true
}
