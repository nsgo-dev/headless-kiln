package sceneplume

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/raytree"
)

// MeshBody is the body that the closed surface tris bounds, for crystals to grow on.
func MeshBody(tris [][3]Vec) DruseBody {
	b := DruseBody{Lo: Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Hi: Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	ids, out := make([]int, len(tris)), make([]Vec, len(tris))
	for i, t := range tris {
		ids[i], out[i] = i, unit(cross(sub(t[1], t[0]), sub(t[2], t[0])), Vec{})
		for _, p := range t {
			for a := range 3 {
				b.Lo[a], b.Hi[a] = min(b.Lo[a], p[a]), max(b.Hi[a], p[a])
			}
		}
	}
	tree := raytree.Build(ids, func(i int) (_, _, _ [3]float64) { return tris[i][0], tris[i][1], tris[i][2] })
	b.Solid = func(p Vec) float64 {
		best, side := math.Inf(1), 0.0
		tree.Nearest(p, func(i int) float64 {
			at, _ := closest(p, tris[i][0], tris[i][1], tris[i][2])
			d := sub(p, at)
			d2, h := dot(d, d), dot(d, out[i])
			// At an edge several triangles are as near, and the one that looks most towards p tells the side it is on.
			if near := 1e-9*best + 1e-18; d2 < best-near || d2 <= best+near && math.Abs(h) > math.Abs(side) {
				side = h
			}
			best = min(best, d2)
			return best + 1e-9*best + 1e-18
		})
		if side < 0 {
			return -math.Sqrt(best)
		}
		return math.Sqrt(best)
	}
	return b
}

// Pieces are the crystals one by one, each as the triangles of a closed body whose corners meet exactly.
func (p *Plumage) Pieces() [][][3]Vec {
	all := make([][][3]Vec, len(p.crystals))
	for i, g := range p.crystals {
		all[i] = slices.Concat(g.faces()...)
	}
	return all
}
