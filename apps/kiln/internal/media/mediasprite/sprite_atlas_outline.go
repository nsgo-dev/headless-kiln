package mediasprite

import (
	"container/heap"
	"image"
	"math"
	"slices"
)

// Polygon outline limits for texatlas -polygon.
const (
	DefaultSpritePolygonVerts = 8
	MinSpritePolygonVerts     = 4
	MaxSpritePolygonVerts     = 64
)

// ipt is a point on the pixel-corner grid. Outlines live on it so that every vertex, UV and collision test is exact integer arithmetic, and so formats that read whole numbers (cocos2d's vertices lists) lose nothing.
type ipt [2]int

func icross(o, a, b ipt) int64 {
	return int64(a[0]-o[0])*int64(b[1]-o[1]) - int64(a[1]-o[1])*int64(b[0]-o[0])
}

// iwedge is a's shoelace term with b.
func iwedge(a, b ipt) int64 { return int64(a[0])*int64(b[1]) - int64(a[1])*int64(b[0]) }

// iarea2 is twice the signed shoelace area; outlines are wound so it is positive, which is clockwise on an image (y down), as cardfit and NSGo Game's shapes are.
func iarea2(p []ipt) int64 {
	s := int64(0)
	for i := range p {
		s += iwedge(p[i], p[(i+1)%len(p)])
	}
	return s
}

// spriteOutline fits the outline polygon of crop of src for polygon packing: the opaque pixels (alpha above threshold, as kiln cardfit counts them) grown by dilate whole pixels within crop, holes and diagonal pinches filled, traced along pixel edges and then simplified to at most verts vertices by moves that only ever add area, so the outline always contains every counted pixel. Concavities survive as long as the vertex budget allows; vertices lie on pixel corners inside the w x h crop. An empty crop, or a shape the simplifier cannot bring within budget, gets the crop rectangle.
func spriteOutline(src *image.NRGBA, crop SpriteRect, threshold float64, dilate, verts int) []ipt {
	w, h := crop.W, crop.H
	box := []ipt{{0, 0}, {w, 0}, {w, h}, {0, h}}
	m := make([]bool, w*h)
	cut := threshold * 255
	any := false
	for y := range h {
		row := src.Pix[src.PixOffset(crop.X, crop.Y+y):]
		for x := range w {
			if float64(row[x*4+3]) > cut {
				m[y*w+x] = true
				any = true
			}
		}
	}
	if !any {
		return box
	}
	if dilate > 0 {
		g, gw, _ := growMask(m, w, h, dilate)
		for y := range h {
			copy(m[y*w:(y+1)*w], g[(y+dilate)*gw+dilate:])
		}
	}
	fillOutlineMask(m, w, h)
	var poly []ipt
	if maskComponents(m, w, h) == 1 {
		poly = traceOutline(m, w, h)
	}
	if poly == nil {
		poly = maskHull(m, w, h)
	}
	poly = simplifyOutline(poly, verts, w, h)
	if poly == nil || !outlineCovers(poly, m, w, h) {
		return box
	}
	return poly
}

// growMask dilates a w x h mask by r pixels in every direction (a square brush) into a (w+2r) x (h+2r) mask whose pixel (x+r, y+r) is the input's (x, y).
func growMask(m []bool, w, h, r int) ([]bool, int, int) {
	if r <= 0 {
		return m, w, h
	}
	gw, gh := w+2*r, h+2*r
	tmp := make([]bool, gw*h)
	diff := make([]int, gw+1)
	for y := range h {
		clear(diff)
		for x := range w {
			if m[y*w+x] {
				diff[x]++
				diff[x+2*r+1]--
			}
		}
		s := 0
		for x := range gw {
			s += diff[x]
			tmp[y*gw+x] = s > 0
		}
	}
	out := make([]bool, gw*gh)
	col := make([]int, gh+1)
	for x := range gw {
		clear(col)
		for y := range h {
			if tmp[y*gw+x] {
				col[y]++
				col[y+2*r+1]--
			}
		}
		s := 0
		for y := range gh {
			s += col[y]
			out[y*gw+x] = s > 0
		}
	}
	return out, gw, gh
}

// fillOutlineMask fills the mask's holes and the pixel beside every diagonal-only contact, until neither is left, so the region's boundary is one simple loop of pixel edges.
func fillOutlineMask(m []bool, w, h int) {
	for changed := true; changed; {
		changed = false
		for y := 0; y+1 < h; y++ {
			for x := 0; x+1 < w; x++ {
				i := y*w + x
				a, b, c, d := m[i], m[i+1], m[i+w], m[i+w+1]
				if a && d && !b && !c {
					m[i+1] = true
					changed = true
				} else if b && c && !a && !d {
					m[i] = true
					changed = true
				}
			}
		}
		if fillMaskHoles(m, w, h) {
			changed = true
		}
	}
}

// fillMaskHoles sets every background pixel that no 4-connected path of background joins to the border, and reports whether there was one.
func fillMaskHoles(m []bool, w, h int) bool {
	seen := make([]bool, w*h)
	var stack []int
	push := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		i := y*w + x
		if m[i] || seen[i] {
			return
		}
		seen[i] = true
		stack = append(stack, i)
	}
	for x := range w {
		push(x, 0)
		push(x, h-1)
	}
	for y := range h {
		push(0, y)
		push(w-1, y)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := i%w, i/w
		push(x-1, y)
		push(x+1, y)
		push(x, y-1)
		push(x, y+1)
	}
	filled := false
	for i := range m {
		if !m[i] && !seen[i] {
			m[i] = true
			filled = true
		}
	}
	return filled
}

// maskComponents counts the mask's 4-connected regions.
func maskComponents(m []bool, w, h int) int {
	seen := make([]bool, w*h)
	n := 0
	var stack []int
	for start := range m {
		if !m[start] || seen[start] {
			continue
		}
		n++
		seen[start] = true
		stack = append(stack[:0], start)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := i%w, i/w
			for _, nb := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
				if nb[0] < 0 || nb[1] < 0 || nb[0] >= w || nb[1] >= h {
					continue
				}
				j := nb[1]*w + nb[0]
				if m[j] && !seen[j] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
	}
	return n
}

// traceOutline walks the pixel-edge boundary of a single hole-free, pinch-free region, wound with positive area, collinear corners dropped; nil when the boundary is not one loop.
func traceOutline(m []bool, w, h int) []ipt {
	at := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < h && m[y*w+x] }
	vw := w + 1
	next := make([]int32, vw*(h+1))
	for i := range next {
		next[i] = -1
	}
	edges := 0
	ok := true
	link := func(x0, y0, x1, y1 int) {
		i := y0*vw + x0
		if next[i] >= 0 {
			ok = false
		}
		next[i] = int32(y1*vw + x1)
		edges++
	}
	start := -1
	for y := range h {
		for x := range w {
			if !m[y*w+x] {
				continue
			}
			if start < 0 {
				start = y*vw + x
			}
			if !at(x, y-1) {
				link(x, y, x+1, y)
			}
			if !at(x+1, y) {
				link(x+1, y, x+1, y+1)
			}
			if !at(x, y+1) {
				link(x+1, y+1, x, y+1)
			}
			if !at(x-1, y) {
				link(x, y+1, x, y)
			}
		}
	}
	if !ok || start < 0 {
		return nil
	}
	var poly []ipt
	for v, steps := start, 0; ; steps++ {
		if steps > edges || next[v] < 0 {
			return nil
		}
		poly = append(poly, ipt{v % vw, v / vw})
		v = int(next[v])
		if v == start {
			if steps+1 != edges {
				return nil
			}
			break
		}
	}
	return dropCollinear(poly)
}

// dropCollinear removes vertices that lie on the straight line through their neighbours.
func dropCollinear(p []ipt) []ipt {
	for changed := true; changed && len(p) > 3; {
		changed = false
		for i := 0; i < len(p) && len(p) > 3; i++ {
			a, b, c := p[(i+len(p)-1)%len(p)], p[i], p[(i+1)%len(p)]
			if icross(a, b, c) == 0 {
				p = slices.Delete(p, i, i+1)
				i--
				changed = true
			}
		}
	}
	return p
}

// maskHull is the convex hull of the mask's pixel squares, wound with positive area.
func maskHull(m []bool, w, h int) []ipt {
	var pts []ipt
	for y := range h {
		lo, hi := -1, -1
		for x := range w {
			if m[y*w+x] {
				if lo < 0 {
					lo = x
				}
				hi = x
			}
		}
		if lo >= 0 {
			pts = append(pts, ipt{lo, y}, ipt{lo, y + 1}, ipt{hi + 1, y}, ipt{hi + 1, y + 1})
		}
	}
	slices.SortFunc(pts, func(a, b ipt) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}
		return a[1] - b[1]
	})
	pts = slices.Compact(pts)
	var lower, upper []ipt
	for _, q := range pts {
		for len(lower) >= 2 && icross(lower[len(lower)-2], lower[len(lower)-1], q) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, q)
	}
	for i := len(pts) - 1; i >= 0; i-- {
		q := pts[i]
		for len(upper) >= 2 && icross(upper[len(upper)-2], upper[len(upper)-1], q) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, q)
	}
	return append(lower[:len(lower)-1], upper[:len(upper)-1]...)
}

// outlineCovers reports whether every set pixel of the mask has its centre inside or on poly: a last check that the simplifier kept its promise.
func outlineCovers(poly []ipt, m []bool, w, h int) bool {
	cover, x0, y0, cw, ch := rasterPolygonCentres(poly)
	for y := range h {
		for x := range w {
			if !m[y*w+x] {
				continue
			}
			cx, cy := x-x0, y-y0
			if cx < 0 || cy < 0 || cx >= cw || cy >= ch || !cover[cy*cw+cx] {
				return false
			}
		}
	}
	return true
}

// --- outward simplification ---

// outlineMove replaces vertex b (kind 0) or the edge b-c with one new vertex q (kind 1) between a and d; cost is the area it adds, doubled.
type outlineMove struct {
	cost       int64
	kind       int
	a, b, c, d int
	q          ipt
}

type outlineHeap []outlineMove

func (h outlineHeap) Len() int { return len(h) }
func (h outlineHeap) Less(i, j int) bool {
	x, y := h[i], h[j]
	if x.cost != y.cost {
		return x.cost < y.cost
	}
	if x.kind != y.kind {
		return x.kind < y.kind
	}
	if x.b != y.b {
		return x.b < y.b
	}
	if x.q[1] != y.q[1] {
		return x.q[1] < y.q[1]
	}
	return x.q[0] < y.q[0]
}
func (h outlineHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *outlineHeap) Push(x any)   { *h = append(*h, x.(outlineMove)) }
func (h *outlineHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// outlineList is a polygon as a doubly linked ring, so moves stay local and vertex ids stay stable for deterministic tie-breaks.
type outlineList struct {
	pt         []ipt
	prev, next []int
	alive      []bool
	n          int
	w, h       int
}

func (l *outlineList) add(p ipt) int {
	l.pt = append(l.pt, p)
	l.prev = append(l.prev, -1)
	l.next = append(l.next, -1)
	l.alive = append(l.alive, true)
	return len(l.pt) - 1
}

func (l *outlineList) any() int {
	for i, ok := range l.alive {
		if ok {
			return i
		}
	}
	return -1
}

// simplifyOutline greedily applies the cheapest valid move (least added area, then a fixed order) until poly has at most verts vertices: removing a reflex or straight vertex, or replacing an edge by the whole-pixel point near where its neighbouring edges' lines meet. Every move keeps the polygon simple and only adds area, so it still contains the original. It returns nil when it runs out of moves above the budget.
func simplifyOutline(poly []ipt, verts, w, h int) []ipt {
	if len(poly) < 3 {
		return nil
	}
	l := &outlineList{w: w, h: h, n: len(poly)}
	for _, p := range poly {
		l.add(p)
	}
	for i := range poly {
		l.next[i] = (i + 1) % len(poly)
		l.prev[i] = (i + len(poly) - 1) % len(poly)
	}
	hp := &outlineHeap{}
	for i := range poly {
		l.candidates(hp, i)
	}
	heap.Init(hp)
	for l.n > verts {
		if hp.Len() == 0 {
			return nil
		}
		mv := heap.Pop(hp).(outlineMove)
		if !l.current(mv) || !l.valid(mv) {
			continue
		}
		touched := l.apply(mv)
		// Regenerate the moves of every vertex whose neighbourhood of four the move changed.
		for _, v := range l.around(touched, 3) {
			l.candidates(hp, v)
		}
	}
	out := make([]ipt, 0, l.n)
	start := l.any()
	for v := start; ; {
		out = append(out, l.pt[v])
		v = l.next[v]
		if v == start {
			break
		}
	}
	return out
}

// current reports whether the move's vertices are still alive and consecutive.
func (l *outlineList) current(mv outlineMove) bool {
	if !l.alive[mv.a] || !l.alive[mv.b] || l.next[mv.a] != mv.b {
		return false
	}
	if mv.kind == 0 {
		return l.next[mv.b] == mv.c
	}
	return l.alive[mv.c] && l.alive[mv.d] && l.next[mv.b] == mv.c && l.next[mv.c] == mv.d && l.n >= 4
}

// candidates pushes vertex b's moves: removing b, and replacing edge b-c.
func (l *outlineList) candidates(hp *outlineHeap, b int) {
	if !l.alive[b] || l.n <= 3 {
		return
	}
	a, c := l.prev[b], l.next[b]
	A, B, C := l.pt[a], l.pt[b], l.pt[c]
	if cost := iwedge(A, C) - iwedge(A, B) - iwedge(B, C); cost >= 0 {
		heap.Push(hp, outlineMove{cost: cost, kind: 0, a: a, b: b, c: c})
	}
	if l.n < 4 {
		return
	}
	d := l.next[c]
	D := l.pt[d]
	// Where the line through a and b meets the line through c and d, beyond b and before c.
	da := [2]float64{float64(B[0] - A[0]), float64(B[1] - A[1])}
	dd := [2]float64{float64(D[0] - C[0]), float64(D[1] - C[1])}
	den := da[0]*dd[1] - da[1]*dd[0]
	if den <= 0 {
		return
	}
	ca := [2]float64{float64(C[0] - A[0]), float64(C[1] - A[1])}
	t := (ca[0]*dd[1] - ca[1]*dd[0]) / den
	u := (ca[0]*da[1] - ca[1]*da[0]) / den
	if t < 1 || u > 0 {
		return
	}
	mx, my := float64(A[0])+t*da[0], float64(A[1])+t*da[1]
	fx, fy := int(math.Floor(mx)), int(math.Floor(my))
	base := iwedge(A, B) + iwedge(B, C) + iwedge(C, D)
	for _, q := range [4]ipt{{fx, fy}, {fx + 1, fy}, {fx, fy + 1}, {fx + 1, fy + 1}} {
		if q[0] < 0 || q[1] < 0 || q[0] > l.w || q[1] > l.h || q == A || q == D {
			continue
		}
		if cost := iwedge(A, q) + iwedge(q, D) - base; cost >= 0 {
			heap.Push(hp, outlineMove{cost: cost, kind: 1, a: a, b: b, c: c, d: d, q: q})
		}
	}
}

// valid checks that the move keeps the polygon simple and contains every vertex it removes, which with simplicity means the old polygon lies inside the new one.
func (l *outlineList) valid(mv outlineMove) bool {
	A := l.pt[mv.a]
	var removed []int
	var chain []ipt // the new boundary from a to the far end
	var far int
	if mv.kind == 0 {
		removed = []int{mv.b}
		far = mv.c
		chain = []ipt{A, l.pt[mv.c]}
	} else {
		removed = []int{mv.b, mv.c}
		far = mv.d
		chain = []ipt{A, mv.q, l.pt[mv.d]}
	}
	if l.n-len(removed)+len(chain)-2 < 3 {
		return false
	}
	nf := l.next[far]
	// New edges against every unchanged edge: only the two neighbours at a and at the far end may touch them, and only at that shared vertex without folding back.
	for u := far; u != mv.a; u = l.next[u] {
		w := l.next[u]
		U, W := l.pt[u], l.pt[w]
		for k := 0; k+1 < len(chain); k++ {
			s, e := chain[k], chain[k+1]
			switch {
			case w == mv.a && k == 0:
				if onSegment(s, e, U) || onSegment(U, W, e) {
					return false
				}
			case u == far && k == len(chain)-2:
				if onSegment(s, e, W) || onSegment(U, W, s) {
					return false
				}
			default:
				if segmentsTouch(s, e, U, W) {
					return false
				}
			}
		}
	}
	if len(chain) == 3 && (onSegment(chain[0], chain[1], chain[2]) || onSegment(chain[1], chain[2], chain[0])) {
		return false
	}
	// The removed vertices lie in the new polygon, and the old boundary between a and the far end does not cross the new one.
	newPoly := make([]ipt, 0, l.n)
	newPoly = append(newPoly, chain...)
	for v := nf; v != mv.a; v = l.next[v] {
		newPoly = append(newPoly, l.pt[v])
	}
	if iarea2(newPoly) <= 0 {
		return false
	}
	for _, r := range removed {
		if !pointInPolygonClosed(newPoly, l.pt[r]) {
			return false
		}
	}
	old := []ipt{A}
	for _, r := range removed {
		old = append(old, l.pt[r])
	}
	old = append(old, l.pt[far])
	for i := 0; i+1 < len(old); i++ {
		for k := 0; k+1 < len(chain); k++ {
			if segmentsCross(old[i], old[i+1], chain[k], chain[k+1]) {
				return false
			}
		}
	}
	return true
}

// apply performs the move, drops any vertex it left straight, and returns a live vertex next to the change.
func (l *outlineList) apply(mv outlineMove) int {
	if mv.kind == 0 {
		l.alive[mv.b] = false
		l.next[mv.a], l.prev[mv.c] = mv.c, mv.a
		l.n--
	} else {
		q := l.add(mv.q)
		l.alive[mv.b], l.alive[mv.c] = false, false
		l.next[mv.a], l.prev[q] = q, mv.a
		l.next[q], l.prev[mv.d] = mv.d, q
		l.n--
	}
	anchor := mv.a
	for changed := true; changed && l.n > 3; {
		changed = false
		for _, v := range l.around(anchor, 2) {
			a, c := l.prev[v], l.next[v]
			if icross(l.pt[a], l.pt[v], l.pt[c]) == 0 {
				l.alive[v] = false
				l.next[a], l.prev[c] = c, a
				l.n--
				anchor, changed = a, true
				break
			}
		}
	}
	return anchor
}

// around lists the live vertices within r steps of v either way.
func (l *outlineList) around(v, r int) []int {
	start := v
	for range r {
		start = l.prev[start]
	}
	out := []int{start}
	for u := l.next[start]; len(out) < 2*r+1 && u != start; u = l.next[u] {
		out = append(out, u)
	}
	return out
}

// onSegment reports whether p lies on the closed segment a-b.
func onSegment(a, b, p ipt) bool {
	return icross(a, b, p) == 0 && min(a[0], b[0]) <= p[0] && p[0] <= max(a[0], b[0]) && min(a[1], b[1]) <= p[1] && p[1] <= max(a[1], b[1])
}

func sign64(v int64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// segmentsTouch reports whether the closed segments a-b and c-d share any point.
func segmentsTouch(a, b, c, d ipt) bool {
	d1, d2 := sign64(icross(a, b, c)), sign64(icross(a, b, d))
	d3, d4 := sign64(icross(c, d, a)), sign64(icross(c, d, b))
	if d1*d2 < 0 && d3*d4 < 0 {
		return true
	}
	return onSegment(a, b, c) || onSegment(a, b, d) || onSegment(c, d, a) || onSegment(c, d, b)
}

// segmentsCross reports whether a-b and c-d cross at a point inside both.
func segmentsCross(a, b, c, d ipt) bool {
	d1, d2 := sign64(icross(a, b, c)), sign64(icross(a, b, d))
	d3, d4 := sign64(icross(c, d, a)), sign64(icross(c, d, b))
	return d1*d2 < 0 && d3*d4 < 0
}

// pointInPolygonClosed reports whether p lies inside poly or on its boundary.
func pointInPolygonClosed(poly []ipt, p ipt) bool {
	in := false
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		if onSegment(a, b, p) {
			return true
		}
		if (a[1] > p[1]) != (b[1] > p[1]) {
			// p is left of the edge's crossing of its row when the cross product has the edge's direction's sign.
			c := icross(a, b, p)
			if (b[1] > a[1]) == (c > 0) {
				in = !in
			}
		}
	}
	return in
}

// pointInTriangleClosed reports whether p lies in the positively wound triangle a, b, c or on its edges.
func pointInTriangleClosed(p, a, b, c ipt) bool {
	return icross(a, b, p) >= 0 && icross(b, c, p) >= 0 && icross(c, a, p) >= 0
}

// triangulateOutline ear-clips a simple, positively wound polygon into triangles indexing its vertices, each wound like the polygon; straight vertices are dropped without a triangle.
func triangulateOutline(p []ipt) [][3]int {
	idx := make([]int, len(p))
	for i := range idx {
		idx[i] = i
	}
	var tris [][3]int
	for len(idx) > 3 {
		m := len(idx)
		clipped := false
		for k := range m {
			i0, i1, i2 := idx[(k+m-1)%m], idx[k], idx[(k+1)%m]
			c := icross(p[i0], p[i1], p[i2])
			if c < 0 {
				continue
			}
			if c > 0 {
				ear := true
				for _, j := range idx {
					if j != i0 && j != i1 && j != i2 && pointInTriangleClosed(p[j], p[i0], p[i1], p[i2]) {
						ear = false
						break
					}
				}
				if !ear {
					continue
				}
				tris = append(tris, [3]int{i0, i1, i2})
			}
			idx = slices.Delete(idx, k, k+1)
			clipped = true
			break
		}
		if !clipped {
			return nil
		}
	}
	if len(idx) == 3 && icross(p[idx[0]], p[idx[1]], p[idx[2]]) > 0 {
		tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	}
	return tris
}

// --- rasterization ---

// rasterPolygonCentres marks the pixels whose centres lie inside or on poly, over poly's bounding box from (x0, y0), w x h.
func rasterPolygonCentres(poly []ipt) (m []bool, x0, y0, w, h int) {
	x0, y0, x1, y1 := polygonBounds(poly)
	w, h = x1-x0, y1-y0
	m = make([]bool, w*h)
	var xs []float64
	for y := y0; y < y1; y++ {
		yc := float64(y) + 0.5
		xs = xs[:0]
		for i := range poly {
			a, b := poly[i], poly[(i+1)%len(poly)]
			if (float64(a[1]) <= yc) == (float64(b[1]) <= yc) {
				continue
			}
			xs = append(xs, float64(a[0])+(yc-float64(a[1]))*float64(b[0]-a[0])/float64(b[1]-a[1]))
		}
		slices.Sort(xs)
		for k := 0; k+1 < len(xs); k += 2 {
			lo := max(int(math.Ceil(xs[k]-0.5)), x0)
			hi := min(int(math.Floor(xs[k+1]-0.5)), x1-1)
			for x := lo; x <= hi; x++ {
				m[(y-y0)*w+x-x0] = true
			}
		}
	}
	return m, x0, y0, w, h
}

// rasterPolygonConservative marks every pixel whose square overlaps poly's interior: those whose centre is inside, and those a sloped edge passes through. Vertices sit on pixel corners, so no vertex lies inside a square and these are all of them.
func rasterPolygonConservative(poly []ipt) (m []bool, x0, y0, w, h int) {
	m, x0, y0, w, h = rasterPolygonCentres(poly)
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		if a[0] == b[0] || a[1] == b[1] {
			continue
		}
		if a[0] > b[0] {
			a, b = b, a
		}
		dx, dy := int64(b[0]-a[0]), int64(b[1]-a[1])
		// y at column x is a.y + (x-a.x)*dy/dx; num/dx exactly.
		yNum := func(x int) int64 { return int64(a[1])*dx + int64(x-a[0])*dy }
		for cx := a[0]; cx < b[0]; cx++ {
			n0, n1 := yNum(cx), yNum(cx+1)
			lo, hi := min(n0, n1), max(n0, n1)
			r0 := floorDiv64(lo, dx)
			r1 := ceilDiv64(hi, dx) - 1
			for r := r0; r <= r1; r++ {
				if int(r) >= y0 && int(r) < y0+h {
					m[(int(r)-y0)*w+cx-x0] = true
				}
			}
		}
	}
	return m, x0, y0, w, h
}

func floorDiv64(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func ceilDiv64(a, b int64) int64 { return -floorDiv64(-a, b) }

func polygonBounds(poly []ipt) (x0, y0, x1, y1 int) {
	x0, y0, x1, y1 = math.MaxInt, math.MaxInt, math.MinInt, math.MinInt
	for _, p := range poly {
		x0, x1 = min(x0, p[0]), max(x1, p[0])
		y0, y1 = min(y0, p[1]), max(y1, p[1])
	}
	return x0, y0, x1, y1
}
