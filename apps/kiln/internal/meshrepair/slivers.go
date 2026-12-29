package meshrepair

import (
	"math"
	"slices"
)

// Slivers is a triangle mesh whose triangles without area are to go while its surface stays closed. A point is one place, and the corners there may be different vertices of the caller's, as on the two sides of a hard edge or a UV seam.
type Slivers struct {
	// Pos is where each point is, Tris the points and Verts the caller's vertices at the corners of each triangle.
	Pos   [][3]float64
	Tris  [][3]int32
	Verts [][3]int32
	// MinArea is the area under which a triangle has none, and MinEdge, when above 0, the length of an edge under which it counts as having none whatever its area.
	MinArea, MinEdge float64
	// Border reports whether an edge that only one triangle here has goes on in a mesh the caller holds elsewhere: its points stay where they are, and no triangle at it is dropped for being open. nil is never.
	Border func(a, b int32) bool
	// Split makes a vertex of the caller's at point p, a share s of the way from vertex a to vertex b.
	Split func(a, b int32, s float64, p int32) int32
	// Flipped, when not nil, hears of an edge a-b that gave way to a-c and c-b, c lying on it.
	Flipped func(a, b, c int32)
	// Joined, when not nil, hears of point v moving onto its neighbour u.
	Joined func(v, u int32)
}

// SliverResult is what Dissolve made of the mesh.
type SliverResult struct {
	Tris  [][3]int32
	Verts [][3]int32
	// Src is, per triangle, the input triangle whose surface it lies on.
	Src []int32
	// Merged is, per point, the point it was moved onto, itself for one that stayed.
	Merged []int32
	// Removed counts the triangles without area that went, Kept those that could not go without opening the surface.
	Removed, Kept int
}

type sliverRun struct {
	*Slivers
	res   SliverResult
	alive []bool
	// ring lists the triangles at each point, with some that have left it.
	ring [][]int32
	// open marks the points of an edge that does not have two triangles, which stay in place.
	open []bool
}

// Dissolve removes the triangles without area. One with an edge about as short as the area's square root gives that edge up, its ends becoming one point; a longer one is a corner lying on the opposite edge, and it is folded into its neighbour across that edge, which splits there. Neither moves the surface by more than the triangle's own height or short edge. Only where the surface is open at a triangle is it dropped: at once when it hangs on by one edge or none, and otherwise when nothing else works.
func (s *Slivers) Dissolve() SliverResult {
	r := &sliverRun{Slivers: s, alive: make([]bool, len(s.Tris)), ring: make([][]int32, len(s.Pos)), open: make([]bool, len(s.Pos))}
	r.res = SliverResult{Tris: slices.Clone(s.Tris), Verts: slices.Clone(s.Verts), Src: make([]int32, len(s.Tris)), Merged: make([]int32, len(s.Pos))}
	for i := range r.res.Merged {
		r.res.Merged[i] = int32(i)
	}
	uses := map[[2]int32]int{}
	for t, p := range r.res.Tris {
		r.res.Src[t] = int32(t)
		if p[0] == p[1] || p[1] == p[2] || p[2] == p[0] {
			// Its other two edges are one, so the triangles across them meet without it.
			r.res.Removed++
			continue
		}
		r.alive[t] = true
		for k := range 3 {
			r.ring[p[k]] = append(r.ring[p[k]], int32(t))
			uses[edgeKey(p[k], p[(k+1)%3])]++
		}
	}
	for e, n := range uses {
		if n != 2 {
			r.open[e[0]], r.open[e[1]] = true, true
		}
	}
	// A pass that is strict keeps every triangle it touches well shaped; one that is not runs only once that gets no further.
	for strict, pass := true, 0; pass < 64; pass++ {
		changed := false
		for t := range r.alive {
			if !r.alive[t] || !r.thin(int32(t)) {
				continue
			}
			if r.openEdges(int32(t)) >= 2 {
				r.alive[t] = false
				r.res.Removed++
				changed = true
			} else if r.dissolve(int32(t), strict) {
				changed = true
			}
		}
		if changed {
			strict = true
			continue
		}
		if !strict {
			break
		}
		strict = false
	}
	n := 0
	for t, ok := range r.alive {
		if ok && r.thin(int32(t)) {
			if r.openEdges(int32(t)) > 0 {
				r.alive[t], ok = false, false
				r.res.Removed++
			} else {
				r.res.Kept++
			}
		}
		if ok {
			r.res.Tris[n], r.res.Verts[n], r.res.Src[n] = r.res.Tris[t], r.res.Verts[t], r.res.Src[t]
			n++
		}
	}
	r.res.Tris, r.res.Verts, r.res.Src = r.res.Tris[:n], r.res.Verts[:n], r.res.Src[:n]
	for i := range r.res.Merged {
		p := int32(i)
		for r.res.Merged[p] != p {
			p = r.res.Merged[p]
		}
		r.res.Merged[i] = p
	}
	return r.res
}

// areaNormal is the triangle's normal, as long as twice its area.
func (r *sliverRun) areaNormal(p [3]int32) [3]float64 {
	a := r.Pos[p[0]]
	return cross(sub(r.Pos[p[1]], a), sub(r.Pos[p[2]], a))
}

func (r *sliverRun) thinPoints(p [3]int32) bool {
	if length(r.areaNormal(p))/2 < r.MinArea {
		return true
	}
	for k := range 3 {
		if dist(r.Pos[p[k]], r.Pos[p[(k+1)%3]]) < r.MinEdge {
			return true
		}
	}
	return false
}

func (r *sliverRun) thin(t int32) bool { return r.thinPoints(r.res.Tris[t]) }

// at lists the live triangles at point p.
func (r *sliverRun) at(p int32) []int32 {
	r.ring[p] = slices.DeleteFunc(r.ring[p], func(t int32) bool { return !r.alive[t] || !slices.Contains(r.res.Tris[t][:], p) })
	return r.ring[p]
}

// onEdge lists the live triangles with the edge a-b.
func (r *sliverRun) onEdge(a, b int32) []int32 {
	var out []int32
	for _, t := range r.at(a) {
		if slices.Contains(r.res.Tris[t][:], b) {
			out = append(out, t)
		}
	}
	return out
}

// openEdges counts the edges of t the surface ends at, or meets more than one other triangle at.
func (r *sliverRun) openEdges(t int32) int {
	p, n := r.res.Tris[t], 0
	for k := range 3 {
		a, b := p[k], p[(k+1)%3]
		if len(r.onEdge(a, b)) != 2 && (r.Border == nil || !r.Border(a, b)) {
			n++
		}
	}
	return n
}

func (r *sliverRun) dissolve(t int32, strict bool) bool {
	p := r.res.Tris[t]
	order := [3]int{0, 1, 2}
	edge := func(k int) float64 { return dist(r.Pos[p[k]], r.Pos[p[(k+1)%3]]) }
	slices.SortStableFunc(order[:], func(x, y int) int {
		switch a, b := edge(x), edge(y); {
		case a < b:
			return -1
		case a > b:
			return 1
		}
		return 0
	})
	for i, k := range order {
		if (strict || i > 0) && edge(k) > r.shortEdge() {
			break
		}
		a, b := p[k], p[(k+1)%3]
		if r.collapse(b, a, strict) || r.collapse(a, b, strict) {
			return true
		}
	}
	return r.dropSpoke(p, strict) || r.flip(t, order[2], strict)
}

// dropSpoke moves a corner of p that only three triangles meet at onto one of the others, which leaves one triangle in place of the three. It lies in the plane of its neighbours, but for a sliver's height, so where it moves does not matter, and while it is there it keeps the edge across from it from giving way.
func (r *sliverRun) dropSpoke(p [3]int32, strict bool) bool {
	for i, c := range p {
		fan := r.at(c)
		if r.open[c] || len(fan) != 3 {
			continue
		}
		var round []int32
		for _, t := range fan {
			for _, q := range r.res.Tris[t] {
				if q != c && !slices.Contains(round, q) {
					round = append(round, q)
				}
			}
		}
		if len(round) != 3 {
			continue
		}
		n := r.areaNormal([3]int32(round))
		if l := length(n); l == 0 || math.Abs(dot(sub(r.Pos[c], r.Pos[round[0]]), n))/l > r.shortEdge() {
			continue
		}
		if r.collapse(c, p[(i+1)%3], strict) || r.collapse(c, p[(i+2)%3], strict) {
			return true
		}
	}
	return false
}

// shortEdge is the length up to which an edge is one of a sliver's short ones.
func (r *sliverRun) shortEdge() float64 { return max(r.MinEdge, 2*math.Sqrt(r.MinArea)) }

// keepsShape reports whether a triangle that was old may become now: still turned the same way and, when strict, with area. One that had no area has no direction to keep, nor, unless strict, one with hardly more.
func (r *sliverRun) keepsShape(old, now [3]int32, strict bool) bool {
	a, b := r.areaNormal(old), r.areaNormal(now)
	if r.thinPoints(old) || !strict && length(a)/2 < 4*r.MinArea {
		return true
	}
	least := 0.5
	if strict {
		least = 0.95
	}
	return (!strict || !r.thinPoints(now)) && dot(a, b) > least*length(a)*length(b)
}

// collapse moves point v onto its neighbour u, dropping the two triangles between them.
func (r *sliverRun) collapse(v, u int32, strict bool) bool {
	if r.open[v] {
		return false
	}
	fan := r.at(v)
	uses := map[int32]int{}
	between := 0
	for _, t := range fan {
		p := r.res.Tris[t]
		if slices.Contains(p[:], u) {
			between++
		}
		for _, q := range p {
			uses[q]++
		}
	}
	if between != 2 || len(fan) < 3 {
		return false
	}
	// The triangles at v must close round it, and it and u may share no neighbour but the two they have a triangle with, or the collapse would pinch the surface.
	shared := map[int32]bool{}
	for q, n := range uses {
		if q != v && n != 2 {
			return false
		}
	}
	for _, t := range r.at(u) {
		for _, q := range r.res.Tris[t] {
			if q != u && q != v && uses[q] > 0 {
				shared[q] = true
			}
		}
	}
	if len(shared) != 2 {
		return false
	}
	for _, t := range fan {
		p := r.res.Tris[t]
		if slices.Contains(p[:], u) {
			continue
		}
		now := p
		now[slices.Index(p[:], v)] = u
		if !r.keepsShape(p, now, strict) {
			return false
		}
	}
	for _, t := range fan {
		p := &r.res.Tris[t]
		if slices.Contains(p[:], u) {
			r.alive[t] = false
			r.res.Removed++
			continue
		}
		p[slices.Index(p[:], v)] = u
		r.ring[u] = append(r.ring[u], t)
	}
	r.ring[v] = nil
	r.res.Merged[v] = u
	if r.Joined != nil {
		r.Joined(v, u)
	}
	return true
}

// flip folds triangle t into the one across its edge k, its longest, whose other end its third corner then joins.
func (r *sliverRun) flip(t int32, k int, strict bool) bool {
	p, vs := r.res.Tris[t], r.res.Verts[t]
	a, b, c := p[k], p[(k+1)%3], p[(k+2)%3]
	pair := r.onEdge(a, b)
	if len(pair) != 2 {
		return false
	}
	n := pair[0]
	if n == t {
		n = pair[1]
	}
	q, ws := r.res.Tris[n], r.res.Verts[n]
	j := slices.Index(q[:], b)
	if q[(j+1)%3] != a {
		return false
	}
	d := q[(j+2)%3]
	if d == c || len(r.onEdge(c, d)) != 0 {
		return false
	}
	one, two := [3]int32{b, c, d}, [3]int32{c, a, d}
	if !r.keepsShape(q, one, strict) || !r.keepsShape(q, two, strict) {
		return false
	}
	if !strict {
		// Without a well-shaped result the pair must at least come out better than it was.
		worst := func(x, y [3]int32) float64 { return min(length(r.areaNormal(x)), length(r.areaNormal(y))) }
		if worst(one, two) <= worst(p, q)*(1+1e-6) {
			return false
		}
	}
	va, vb, vc, wb, wa, wd := vs[k], vs[(k+1)%3], vs[(k+2)%3], ws[j], ws[(j+1)%3], ws[(j+2)%3]
	if wa != va || wb != vb {
		ab := sub(r.Pos[b], r.Pos[a])
		s := dot(sub(r.Pos[c], r.Pos[a]), ab) / dot(ab, ab)
		vc = r.Split(wa, wb, min(max(s, 0), 1), c)
	}
	r.res.Tris[n], r.res.Verts[n] = one, [3]int32{wb, vc, wd}
	r.res.Tris[t], r.res.Verts[t] = two, [3]int32{vc, wa, wd}
	r.res.Src[t] = r.res.Src[n]
	r.ring[c] = append(r.ring[c], n)
	r.ring[d] = append(r.ring[d], t)
	r.res.Removed++
	if r.Flipped != nil {
		r.Flipped(a, b, c)
	}
	return true
}
