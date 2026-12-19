package spriteshatter

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
)

// minPieceArea drops clipped collider slivers of less than this many square pixels.
const minPieceArea = 0.05

// weldEps is how close, in pixels, two vertices are to count as one.
const weldEps = 1e-6

func cross(o, a, b Vec) float64 {
	return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
}

// polyArea is the shoelace area, positive for a loop clockwise on screen (y down).
func polyArea(p []Vec) float64 {
	s := 0.0
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		s += a[0]*b[1] - a[1]*b[0]
	}
	return s / 2
}

// clipBy keeps the part of the convex loop where f is at most 0, f being affine.
func clipBy(poly []Vec, f func(Vec) float64) []Vec {
	if len(poly) == 0 {
		return nil
	}
	out := make([]Vec, 0, len(poly)+1)
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		fa, fb := f(a), f(b)
		if fa <= 0 {
			out = append(out, a)
		}
		if (fa < 0 && fb > 0) || (fa > 0 && fb < 0) {
			t := fa / (fa - fb)
			out = append(out, Vec{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1])})
		}
	}
	return cleanLoop(out)
}

// cleanLoop drops repeated vertices and vertices on the straight line through their neighbours.
func cleanLoop(p []Vec) []Vec {
	for changed := true; changed && len(p) >= 3; {
		changed = false
		for i := 0; i < len(p) && len(p) >= 3; i++ {
			prev, cur, next := p[(i+len(p)-1)%len(p)], p[i], p[(i+1)%len(p)]
			l1, l2 := math.Hypot(cur[0]-prev[0], cur[1]-prev[1]), math.Hypot(next[0]-cur[0], next[1]-cur[1])
			if l1 <= weldEps || math.Abs(cross(prev, cur, next)) <= 1e-9*max(l1*l2, 1e-12) {
				p = slices.Delete(p, i, i+1)
				changed = true
				i--
			}
		}
	}
	if len(p) < 3 {
		return nil
	}
	return p
}

// voronoiCells clips the w x h rectangle by the bisector of every other seed, nearest first, giving each seed its convex cell; a cell is nil when the seed shares its point with an earlier one or lies where no part of the rectangle is nearest to it.
func voronoiCells(seeds []Vec, w, h float64) [][]Vec {
	cells := make([][]Vec, len(seeds))
	type nb struct {
		i int
		d float64
	}
	for i, a := range seeds {
		cell := []Vec{{0, 0}, {w, 0}, {w, h}, {0, h}}
		var others []nb
		for j, b := range seeds {
			if j != i {
				others = append(others, nb{j, math.Hypot(b[0]-a[0], b[1]-a[1])})
			}
		}
		slices.SortFunc(others, func(x, y nb) int { return cmp.Or(cmp.Compare(x.d, y.d), cmp.Compare(x.i, y.i)) })
		reach := farthest(cell, a)
		for _, o := range others {
			if o.d <= weldEps {
				if o.i < i {
					cell = nil
					break
				}
				continue
			}
			// The bisector lies o.d/2 from the seed: once that is past the cell's farthest vertex, no farther seed cuts it.
			if o.d/2 > reach+weldEps {
				break
			}
			b := seeds[o.i]
			nx, ny := b[0]-a[0], b[1]-a[1]
			c := (b[0]*b[0] + b[1]*b[1] - a[0]*a[0] - a[1]*a[1]) / 2
			cell = clipBy(cell, func(p Vec) float64 { return nx*p[0] + ny*p[1] - c })
			if cell == nil {
				break
			}
			reach = farthest(cell, a)
		}
		cells[i] = cell
	}
	return cells
}

func farthest(cell []Vec, a Vec) float64 {
	r := 0.0
	for _, p := range cell {
		r = max(r, math.Hypot(p[0]-a[0], p[1]-a[1]))
	}
	return r
}

// assignPixels gives each opaque pixel the index of the seed nearest its centre, the lowest index on a tie, and -1 to transparent pixels. It visits each cell's pixels only, so the cost grows with the pixels rather than pixels times seeds.
func assignPixels(seeds []Vec, cells [][]Vec, opaque []bool, w, h int) []int {
	owner := make([]int, w*h)
	best := make([]float64, w*h)
	for i := range owner {
		owner[i] = -1
		best[i] = math.Inf(1)
	}
	claim := func(x, y, i int) {
		k := y*w + x
		s := seeds[i]
		d := (float64(x)+0.5-s[0])*(float64(x)+0.5-s[0]) + (float64(y)+0.5-s[1])*(float64(y)+0.5-s[1])
		if d < best[k] || (d == best[k] && i < owner[k]) {
			best[k], owner[k] = d, i
		}
	}
	for i, cell := range cells {
		if cell == nil {
			continue
		}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range cell {
			x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
		}
		for y := max(int(math.Floor(y0-0.5)), 0); y <= min(int(math.Ceil(y1)), h-1); y++ {
			for x := max(int(math.Floor(x0-0.5)), 0); x <= min(int(math.Ceil(x1)), w-1); x++ {
				if !opaque[y*w+x] {
					continue
				}
				p := Vec{float64(x) + 0.5, float64(y) + 0.5}
				in := true
				for j := range cell {
					a, b := cell[j], cell[(j+1)%len(cell)]
					if cross(a, b, p) < -1e-6*math.Hypot(b[0]-a[0], b[1]-a[1]) {
						in = false
						break
					}
				}
				if in {
					claim(x, y, i)
				}
			}
		}
	}
	// Floating point can leave a pixel centre a hair outside every cell; settle those by distance.
	for k, o := range opaque {
		if o && owner[k] < 0 {
			for i := range seeds {
				claim(k%w, k/w, i)
			}
		}
	}
	for k, o := range opaque {
		if !o {
			owner[k] = -1
		}
	}
	return owner
}

// clipConvex is the part of the convex loop p inside the convex loop c, both clockwise on screen.
func clipConvex(p, c []Vec) []Vec {
	out := slices.Clone(p)
	for i := range c {
		a, b := c[i], c[(i+1)%len(c)]
		out = clipBy(out, func(q Vec) float64 { return -cross(a, b, q) })
		if out == nil {
			return nil
		}
	}
	return out
}

func near(a, b Vec) bool { return math.Abs(a[0]-b[0]) <= weldEps && math.Abs(a[1]-b[1]) <= weldEps }

func convex(p []Vec) bool {
	for i := range p {
		if cross(p[i], p[(i+1)%len(p)], p[(i+2)%len(p)]) < -1e-9 {
			return false
		}
	}
	return true
}

// union joins two convex loops along an edge they share in full, when the join is convex and has at most spritephysics.MaxPieceVerts vertices.
func union(a, b []Vec) ([]Vec, bool) {
	for i := range a {
		for j := range b {
			if !near(a[i], b[(j+1)%len(b)]) || !near(a[(i+1)%len(a)], b[j]) {
				continue
			}
			out := make([]Vec, 0, len(a)+len(b)-2)
			for k := range len(a) {
				out = append(out, a[(i+1+k)%len(a)])
			}
			for k := 2; k < len(b); k++ {
				out = append(out, b[(j+k)%len(b)])
			}
			out = cleanLoop(out)
			if len(out) >= 3 && len(out) <= spritephysics.MaxPieceVerts && convex(out) {
				return out, true
			}
			return nil, false
		}
	}
	return nil, false
}

// mergePieces joins pieces that share a whole edge while the join stays convex and small enough, then splits any piece over spritephysics.MaxPieceVerts vertices into fans of at most that many.
func mergePieces(pieces [][]Vec) [][]Vec {
	var split [][]Vec
	for _, p := range pieces {
		for len(p) > spritephysics.MaxPieceVerts {
			split = append(split, slices.Clone(p[:spritephysics.MaxPieceVerts]))
			p = append([]Vec{p[0]}, p[spritephysics.MaxPieceVerts-1:]...)
		}
		split = append(split, p)
	}
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(split) && !merged; i++ {
			for j := i + 1; j < len(split); j++ {
				if u, ok := union(split[i], split[j]); ok {
					split[i] = u
					split = slices.Delete(split, j, j+1)
					merged = true
					break
				}
			}
		}
	}
	return split
}
