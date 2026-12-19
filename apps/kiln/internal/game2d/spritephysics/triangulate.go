package spritephysics

import (
	"cmp"
	"slices"
)

// bridgeHoles joins each hole into the outer loop with a two-way bridge edge, so ear clipping can run on one loop. outer is positively oriented and the holes negatively, as traceLoops gives them, and none of them meet. Holes go in order of their rightmost vertex, rightmost first, and each joins from that vertex M to the nearest vertex of the loop built so far that lies to M's right and that M sees, which always exists (Eberly, "Triangulation by Ear Clipping"). The result repeats M and that vertex once each.
func bridgeHoles(outer []Vec, holes [][]Vec) []Vec {
	poly := slices.Clone(outer)
	type hole struct {
		pts []Vec
		m   int
	}
	hs := make([]hole, 0, len(holes))
	for _, h := range holes {
		m := 0
		for i, p := range h {
			if p[0] > h[m][0] || p[0] == h[m][0] && p[1] < h[m][1] {
				m = i
			}
		}
		hs = append(hs, hole{h, m})
	}
	slices.SortStableFunc(hs, func(a, b hole) int { return cmp.Compare(b.pts[b.m][0], a.pts[a.m][0]) })
	for _, h := range hs {
		m := h.pts[h.m]
		cand := make([]int, 0, len(poly))
		for i, p := range poly {
			if p[0] > m[0] {
				cand = append(cand, i)
			}
		}
		dist := func(i int) float64 { dx, dy := poly[i][0]-m[0], poly[i][1]-m[1]; return dx*dx + dy*dy }
		slices.SortStableFunc(cand, func(a, b int) int { return cmp.Compare(dist(a), dist(b)) })
		best := -1
		for _, v := range cand {
			if visible(poly, v, m) {
				best = v
				break
			}
		}
		if best < 0 {
			// Unreachable for loops that do not meet; keep the hole out rather than build a broken loop.
			continue
		}
		n := len(h.pts)
		joined := make([]Vec, 0, len(poly)+n+2)
		joined = append(joined, poly[:best+1]...)
		for k := range n + 1 {
			joined = append(joined, h.pts[(h.m+k)%n])
		}
		joined = append(joined, poly[best:]...)
		poly = joined
	}
	return poly
}

// visible reports whether the segment from poly[v] to m runs inside the loop: it meets no edge except at poly[v] (edges with an end at that point, which a bridge may repeat, touch it only there), and it leaves poly[v] into the loop's interior, which picks the right copy of a repeated vertex.
func visible(poly []Vec, v int, m Vec) bool {
	n := len(poly)
	p := poly[v]
	for i := range n {
		a, b := poly[i], poly[(i+1)%n]
		if a == p || b == p {
			o := b
			if b == p {
				o = a
			}
			if orient(p, m, o) == 0 && onSegment(p, m, o) {
				return false
			}
			continue
		}
		if segmentsMeet(p, m, a, b) {
			return false
		}
	}
	return locallyInside(poly[(v+n-1)%n], p, poly[(v+1)%n], m)
}

// locallyInside reports whether q lies inside the corner a-b-c of a positively oriented loop, near b.
func locallyInside(a, b, c, q Vec) bool {
	if cross(a, b, c) > 0 {
		return cross(a, b, q) > 0 && cross(b, c, q) > 0
	}
	return cross(a, b, q) > 0 || cross(b, c, q) > 0
}

// pointInTriangle reports whether p lies in the closed triangle a, b, c of either orientation.
func pointInTriangle(a, b, c, p Vec) bool {
	d1, d2, d3 := cross(a, b, p), cross(b, c, p), cross(c, a, p)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

// earClip triangulates a positively oriented loop that may repeat vertices along bridges, returning index triples into it, each positively oriented. Vertices on a straight line through their neighbours are dropped without a triangle.
func earClip(poly []Vec) [][3]int {
	n := len(poly)
	if n < 3 {
		return nil
	}
	prev, next := make([]int, n), make([]int, n)
	for i := range n {
		prev[i], next[i] = (i+n-1)%n, (i+1)%n
	}
	remove := func(i int) {
		next[prev[i]], prev[next[i]] = next[i], prev[i]
	}
	isEar := func(i int) bool {
		a, b, c := poly[prev[i]], poly[i], poly[next[i]]
		if cross(a, b, c) <= 0 {
			return false
		}
		for j := next[next[i]]; j != prev[i]; j = next[j] {
			p := poly[j]
			if p == a || p == b || p == c {
				continue
			}
			if cross(poly[prev[j]], p, poly[next[j]]) > 0 {
				continue // a convex vertex cannot be the only one inside an ear
			}
			if pointInTriangle(a, b, c, p) {
				return false
			}
		}
		return true
	}
	var tris [][3]int
	left, cur, stall := n, 0, 0
	for left > 3 {
		a, c := prev[cur], next[cur]
		switch {
		case cross(poly[a], poly[cur], poly[c]) == 0:
			// A straight or folded-back vertex adds no area.
			remove(cur)
			left--
			cur, stall = c, 0
		case isEar(cur):
			tris = append(tris, [3]int{a, cur, c})
			remove(cur)
			left--
			cur, stall = c, 0
		default:
			cur = c
			stall++
		}
		if stall > left {
			// No ear left by the strict test, which only rounding of a near-degenerate loop causes: clip the most convex corner.
			best, bestCross := -1, 0.0
			j := cur
			for range left {
				if cr := cross(poly[prev[j]], poly[j], poly[next[j]]); cr > bestCross {
					best, bestCross = j, cr
				}
				j = next[j]
			}
			if best < 0 {
				return tris
			}
			tris = append(tris, [3]int{prev[best], best, next[best]})
			remove(best)
			left--
			cur, stall = next[best], 0
		}
	}
	a, c := prev[cur], next[cur]
	if cross(poly[a], poly[cur], poly[c]) > 0 {
		tris = append(tris, [3]int{a, cur, c})
	}
	return tris
}

// Triangulate cuts an island, as a Polygon gives its Outer and Holes, into positively oriented triangles (clockwise on screen, y down) that cover it exactly, using only the loops' own vertices. Ear clipping drops a vertex that lies on the straight line through its neighbours without a triangle, so a caller that needs every loop vertex on a triangle edge, such as a closed mesh built from the outline, splits the triangle whose edge it lies on.
func Triangulate(outer [][2]float64, holes [][][2]float64) [][3][2]float64 {
	toVec := func(loop [][2]float64) []Vec {
		out := make([]Vec, len(loop))
		for i, p := range loop {
			out[i] = Vec(p)
		}
		return out
	}
	hs := make([][]Vec, len(holes))
	for i, h := range holes {
		hs[i] = toVec(h)
	}
	poly := bridgeHoles(toVec(outer), hs)
	tris := earClip(poly)
	out := make([][3][2]float64, len(tris))
	for i, t := range tris {
		out[i] = [3][2]float64{poly[t[0]], poly[t[1]], poly[t[2]]}
	}
	return out
}
