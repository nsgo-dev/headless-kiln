package spritephysics

import (
	"cmp"
	"container/heap"
	"math"
	"slices"
)

// loopSimplifier keeps a subset of a closed raw loop's vertices, as Douglas–Peucker does: a kept vertex splits the span between its kept neighbours at the raw vertex farthest from their chord.
type loopSimplifier struct {
	raw  []Vec
	kept []bool
}

// span is the run of raw vertices strictly between kept vertices i and j (cyclic), with the one farthest from the chord i-j: k, at distance d, or k = -1 when the run is empty.
type span struct {
	i, j, k int
	d       float64
}

type spanHeap []span

func (h spanHeap) Len() int { return len(h) }
func (h spanHeap) Less(a, b int) bool {
	if h[a].d != h[b].d {
		return h[a].d > h[b].d
	}
	return h[a].i < h[b].i
}
func (h spanHeap) Swap(a, b int) { h[a], h[b] = h[b], h[a] }
func (h *spanHeap) Push(x any)   { *h = append(*h, x.(span)) }
func (h *spanHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// segDist is the distance from p to the segment a-b.
func segDist(p, a, b Vec) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = min(max(((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l2, 0), 1)
	}
	return math.Hypot(p[0]-a[0]-t*dx, p[1]-a[1]-t*dy)
}

func (s *loopSimplifier) farthest(i, j int) span {
	n := len(s.raw)
	sp := span{i: i, j: j, k: -1}
	for k := (i + 1) % n; k != j; k = (k + 1) % n {
		if d := segDist(s.raw[k], s.raw[i], s.raw[j]); sp.k < 0 || d > sp.d {
			sp.k, sp.d = k, d
		}
	}
	return sp
}

// simplifyLoop keeps the fewest vertices of raw, splitting the span that strays farthest first, until every raw vertex lies within tol of the kept outline or budget (when above 0) vertices are kept; at least three always are.
func simplifyLoop(raw []Vec, tol float64, budget int) *loopSimplifier {
	n := len(raw)
	s := &loopSimplifier{raw: raw, kept: make([]bool, n)}
	if n <= 3 {
		for i := range s.kept {
			s.kept[i] = true
		}
		return s
	}
	if budget > 0 {
		budget = max(budget, 3)
	}
	a0 := 0
	for i, p := range raw {
		if p[1] < raw[a0][1] || p[1] == raw[a0][1] && p[0] < raw[a0][0] {
			a0 = i
		}
	}
	a1, far := -1, -1.0
	for i, p := range raw {
		if d := math.Hypot(p[0]-raw[a0][0], p[1]-raw[a0][1]); i != a0 && d > far {
			a1, far = i, d
		}
	}
	s.kept[a0], s.kept[a1] = true, true
	count := 2
	h := &spanHeap{s.farthest(a0, a1), s.farthest(a1, a0)}
	heap.Init(h)
	for h.Len() > 0 {
		top := (*h)[0]
		if top.k < 0 {
			heap.Pop(h)
			continue
		}
		if count >= 3 && (top.d <= tol || budget > 0 && count >= budget) {
			break
		}
		heap.Pop(h)
		s.kept[top.k] = true
		count++
		heap.Push(h, s.farthest(top.i, top.k))
		heap.Push(h, s.farthest(top.k, top.j))
	}
	return s
}

// keptIdx lists the kept vertices' indices in loop order.
func (s *loopSimplifier) keptIdx() []int {
	var out []int
	for i, k := range s.kept {
		if k {
			out = append(out, i)
		}
	}
	return out
}

// points lists the kept vertices in loop order, from the topmost (leftmost of those).
func (s *loopSimplifier) points() []Vec {
	idx := s.keptIdx()
	first := 0
	for m, i := range idx {
		p, q := s.raw[i], s.raw[idx[first]]
		if p[1] < q[1] || p[1] == q[1] && p[0] < q[0] {
			first = m
		}
	}
	out := make([]Vec, len(idx))
	for m := range idx {
		out[m] = s.raw[idx[(first+m)%len(idx)]]
	}
	return out
}

// maxError is the farthest any raw vertex lies from the kept outline.
func (s *loopSimplifier) maxError() float64 {
	idx := s.keptIdx()
	e := 0.0
	for m, i := range idx {
		if sp := s.farthest(i, idx[(m+1)%len(idx)]); sp.k >= 0 {
			e = max(e, sp.d)
		}
	}
	return e
}

func orient(a, b, c Vec) int {
	v := cross(a, b, c)
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// onSegment reports whether p, collinear with a-b, lies on the segment.
func onSegment(a, b, p Vec) bool {
	return min(a[0], b[0]) <= p[0] && p[0] <= max(a[0], b[0]) && min(a[1], b[1]) <= p[1] && p[1] <= max(a[1], b[1])
}

// segmentsMeet reports whether the closed segments p1-p2 and q1-q2 share a point.
func segmentsMeet(p1, p2, q1, q2 Vec) bool {
	d1, d2 := orient(q1, q2, p1), orient(q1, q2, p2)
	d3, d4 := orient(p1, p2, q1), orient(p1, p2, q2)
	if d1*d2 < 0 && d3*d4 < 0 {
		return true
	}
	return d1 == 0 && onSegment(q1, q2, p1) || d2 == 0 && onSegment(q1, q2, p2) ||
		d3 == 0 && onSegment(p1, p2, q1) || d4 == 0 && onSegment(p1, p2, q2)
}

// loopRef places a simplified loop in its frame: the island it belongs to, and whether it is that island's outer loop.
type loopRef struct {
	s      *loopSimplifier
	island int
	outer  bool
}

// repairLoops restores raw vertices until the simplified loops of a frame are simple, meet no other loop and keep their orientation, and every hole stays inside its island's outer loop. The raw loops have all of these properties, so restoring vertices always ends.
func repairLoops(loops []loopRef) {
	type edge struct {
		loop, m, i, j  int
		x0, x1, y0, y1 float64
	}
	for {
		var edges []edge
		for li, l := range loops {
			idx := l.s.keptIdx()
			for m, i := range idx {
				j := idx[(m+1)%len(idx)]
				a, b := l.s.raw[i], l.s.raw[j]
				edges = append(edges, edge{li, m, i, j, min(a[0], b[0]), max(a[0], b[0]), min(a[1], b[1]), max(a[1], b[1])})
			}
		}
		slices.SortStableFunc(edges, func(a, b edge) int { return cmp.Compare(a.x0, b.x0) })
		split := map[[2]int]bool{}
		mark := func(e edge) { split[[2]int{e.loop, e.i}] = true }
		for ai, a := range edges {
			pa, pb := loops[a.loop].s.raw[a.i], loops[a.loop].s.raw[a.j]
			for _, b := range edges[ai+1:] {
				if b.x0 > a.x1 {
					break
				}
				if b.y0 > a.y1 || a.y0 > b.y1 {
					continue
				}
				qa, qb := loops[b.loop].s.raw[b.i], loops[b.loop].s.raw[b.j]
				meet := false
				if a.loop == b.loop && (a.j == b.i || b.j == a.i) {
					// Neighbouring edges share a vertex; they only fail when they fold back over each other.
					shared, x, y := pb, pa, qb
					if b.j == a.i {
						shared, x, y = pa, pb, qa
					}
					meet = orient(x, shared, y) == 0 && (y[0]-shared[0])*(x[0]-shared[0])+(y[1]-shared[1])*(x[1]-shared[1]) > 0
					if a.j == b.i && b.j == a.i {
						meet = true // a two-vertex loop
					}
				} else {
					meet = segmentsMeet(pa, pb, qa, qb)
				}
				if meet {
					mark(a)
					mark(b)
				}
			}
		}
		markLoop := func(li int) {
			for _, e := range edges {
				if e.loop == li {
					mark(e)
				}
			}
		}
		for li, l := range loops {
			pts := l.s.points()
			if signedArea(pts)*signedArea(l.s.raw) <= 0 {
				markLoop(li)
				continue
			}
			if l.outer {
				continue
			}
			for oi, o := range loops {
				if o.outer && o.island == l.island && !insideLoop(o.s.points(), pts[0]) {
					markLoop(oi)
				}
			}
		}
		changed := false
		for _, e := range edges {
			if !split[[2]int{e.loop, e.i}] {
				continue
			}
			if sp := loops[e.loop].s.farthest(e.i, e.j); sp.k >= 0 {
				loops[e.loop].s.kept[sp.k] = true
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}
