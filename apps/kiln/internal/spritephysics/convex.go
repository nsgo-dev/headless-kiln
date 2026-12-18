package spritephysics

import (
	"cmp"
	"math"
	"slices"
)

// MaxPieceVerts is the most vertices a convex piece has: Box2D's b2_maxPolygonVertices.
const MaxPieceVerts = 8

// convexPieces merges a triangulation of a polygon into convex pieces of at most maxVerts vertices (Hertel–Mehlhorn): it removes the diagonals between triangles, longest first, wherever the two pieces they part make one convex piece small enough. Vertices are matched by position, so a hole's bridge, which repeats two vertices, is a diagonal like any other. Pieces are positively oriented, without straight-angle vertices.
func convexPieces(poly []Vec, tris [][3]int, maxVerts int) [][]Vec {
	ids := map[Vec]int{}
	var pts []Vec
	id := func(p Vec) int {
		if i, ok := ids[p]; ok {
			return i
		}
		ids[p] = len(pts)
		pts = append(pts, p)
		return len(pts) - 1
	}
	var pieces [][]int
	owner := map[[2]int]int{}
	for _, t := range tris {
		p := []int{id(poly[t[0]]), id(poly[t[1]]), id(poly[t[2]])}
		if p[0] == p[1] || p[1] == p[2] || p[0] == p[2] {
			continue
		}
		for k := range 3 {
			owner[[2]int{p[k], p[(k+1)%3]}] = len(pieces)
		}
		pieces = append(pieces, p)
	}
	type diag struct {
		u, v int
		l    float64
	}
	var diags []diag
	for e := range owner {
		if e[0] < e[1] {
			if _, ok := owner[[2]int{e[1], e[0]}]; ok {
				a, b := pts[e[0]], pts[e[1]]
				diags = append(diags, diag{e[0], e[1], math.Hypot(b[0]-a[0], b[1]-a[1])})
			}
		}
	}
	slices.SortFunc(diags, func(a, b diag) int {
		if c := cmp.Compare(b.l, a.l); c != 0 {
			return c
		}
		if c := cmp.Compare(a.u, b.u); c != 0 {
			return c
		}
		return cmp.Compare(a.v, b.v)
	})
	alive := make([]bool, len(pieces))
	for i := range alive {
		alive[i] = true
	}
	for _, d := range diags {
		pi, ok1 := owner[[2]int{d.u, d.v}]
		qi, ok2 := owner[[2]int{d.v, d.u}]
		if !ok1 || !ok2 || pi == qi || !alive[pi] || !alive[qi] {
			continue
		}
		merged := mergeAlong(pieces[pi], pieces[qi], d.u, d.v)
		if merged == nil || !convexPiece(pts, merged) || len(cleanPiece(pts, merged)) > maxVerts {
			continue
		}
		delete(owner, [2]int{d.u, d.v})
		delete(owner, [2]int{d.v, d.u})
		for k := range merged {
			owner[[2]int{merged[k], merged[(k+1)%len(merged)]}] = pi
		}
		pieces[pi] = merged
		alive[qi] = false
	}
	var out [][]Vec
	for i, p := range pieces {
		if !alive[i] {
			continue
		}
		c := cleanPiece(pts, p)
		if len(c) < 3 {
			continue
		}
		poly := make([]Vec, len(c))
		for k, v := range c {
			poly[k] = pts[v]
		}
		out = append(out, poly)
	}
	return out
}

// mergeAlong joins piece p, which has the edge u -> v, and piece q, which has v -> u, into one loop without that edge, or returns nil when the result would repeat a vertex.
func mergeAlong(p, q []int, u, v int) []int {
	pu, qv := slices.Index(p, u), slices.Index(q, v)
	if pu < 0 || qv < 0 || p[(pu+1)%len(p)] != v || q[(qv+1)%len(q)] != u {
		return nil
	}
	out := make([]int, 0, len(p)+len(q)-2)
	// p from v round to u, then q from after u round to before v.
	for k := 1; k <= len(p); k++ {
		out = append(out, p[(pu+k)%len(p)])
	}
	for k := 2; k < len(q); k++ {
		out = append(out, q[(qv+k)%len(q)])
	}
	seen := map[int]bool{}
	for _, x := range out {
		if seen[x] {
			return nil
		}
		seen[x] = true
	}
	return out
}

// convexPiece reports whether no corner of the loop turns the wrong way; straight corners are allowed.
func convexPiece(pts []Vec, p []int) bool {
	n := len(p)
	for k := range n {
		if cross(pts[p[(k+n-1)%n]], pts[p[k]], pts[p[(k+1)%n]]) < 0 {
			return false
		}
	}
	return true
}

// cleanPiece drops a convex loop's straight-angle vertices.
func cleanPiece(pts []Vec, p []int) []int {
	n := len(p)
	out := make([]int, 0, n)
	for k := range n {
		if cross(pts[p[(k+n-1)%n]], pts[p[k]], pts[p[(k+1)%n]]) != 0 {
			out = append(out, p[k])
		}
	}
	return out
}
