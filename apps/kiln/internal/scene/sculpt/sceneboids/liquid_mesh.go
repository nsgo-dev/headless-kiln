package sceneboids

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// netSurface polygonises l, closed at the domain walls, with Surface Nets (Gibson, "Constrained Elastic Surface Nets", 1998): a vertex in every cell the surface crosses, where the surface crosses its edges on average, and a quad round every edge it crosses. The cells just outside the grid hold the vertices on the walls.
func netSurface(l *liquidLevel) render3d.Mesh {
	untangle(l)
	n := l.n
	// Cell x lies between grid points x-1 and x along each axis; those at 0 and n are on a wall.
	nc := [3]int{n[0] + 1, n[1] + 1, n[2] + 1}
	type layer struct {
		cells []int32
		verts []math3d.Vec3
	}
	layers := make([]layer, nc[2])
	parallelBlocks(nc[2], 1, func(_, k, _ int) {
		out := &layers[k]
		for j := range nc[1] {
			// The four rows of grid points round the cells of this row, when none lies beyond a wall.
			var rows [4][]float32
			inner := j > 0 && k > 0 && j < n[1] && k < n[2]
			if inner {
				for r := range rows {
					at := n[0] * (j - r&1 + n[1]*(k-r>>1))
					rows[r] = l.phi[at : at+n[0]]
				}
			}
			for i := range nc[0] {
				if inner && i > 0 && i < n[0] {
					in := 0
					for r := range rows {
						if rows[r][i-1] < 0 {
							in++
						}
						if rows[r][i] < 0 {
							in++
						}
					}
					if in == 0 || in == 8 {
						continue
					}
				}
				if p, ok := l.cellVertex(i, j, k); ok {
					out.cells = append(out.cells, int32(i+nc[0]*j))
					out.verts = append(out.verts, p)
				}
			}
		}
	})
	first := make([]int32, nc[2]+1)
	for k := range layers {
		first[k+1] = first[k] + int32(len(layers[k].cells))
	}
	m := render3d.Mesh{}
	if first[nc[2]] == 0 {
		return m
	}
	m.Positions = make([]math3d.Vec3, 0, first[nc[2]])
	for k := range layers {
		m.Positions = append(m.Positions, layers[k].verts...)
	}
	m.Normals = make([]math3d.Vec3, len(m.Positions))
	quads := make([][]uint32, nc[2])
	parallelSlabs(n[2], func(k0, k1 int) {
		// below and above number the vertices of the cells under and over grid layer k.
		below, above := make([]int32, nc[0]*nc[1]), make([]int32, nc[0]*nc[1])
		number := func(at []int32, k int) {
			for v, c := range layers[k].cells {
				at[c] = first[k] + int32(v)
			}
		}
		number(above, k0)
		for k := k0; k < k1; k++ {
			below, above = above, below
			number(above, k+1)
			var out []uint32
			quad := func(a, b, c, d int32, flip bool) {
				if flip {
					b, d = d, b
				}
				out = appendShortQuad(out, m.Positions, uint32(a), uint32(b), uint32(c), uint32(d))
			}
			for j := range n[1] {
				for i := range n[0] + 1 {
					// Along x, from grid point i-1 to i; the points beyond the walls are air.
					va, vb := l.inside(i-1, j, k), l.inside(i, j, k)
					if va != vb {
						lo, hi := i+nc[0]*j, i+nc[0]*(j+1)
						quad(below[lo], below[hi], above[hi], above[lo], vb)
					}
					if i == n[0] || !vb {
						// An edge along y or z between two points is found at the one inside, so each once.
						continue
					}
					c := i + nc[0]*j
					for _, up := range [2]bool{false, true} {
						to, row := j-1, c
						if up {
							to, row = j+1, c+nc[0]
						}
						if !l.inside(i, to, k) {
							quad(below[row], above[row], above[row+1], below[row+1], !up)
						}
					}
					if !l.inside(i, j, k-1) {
						quad(below[c], below[c+1], below[c+1+nc[0]], below[c+nc[0]], true)
					}
					if !l.inside(i, j, k+1) {
						quad(above[c], above[c+1], above[c+1+nc[0]], above[c+nc[0]], false)
					}
				}
			}
			quads[k] = out
		}
	})
	m.Indices = slices.Concat(quads...)
	return m
}

// inside reports whether grid point (i, j, k) is in the liquid; nothing outside the grid is.
func (l *liquidLevel) inside(i, j, k int) bool {
	return i >= 0 && j >= 0 && k >= 0 && i < l.n[0] && j < l.n[1] && k < l.n[2] && l.phi[i+l.n[0]*(j+l.n[1]*k)] < 0
}

// cellVertex is the vertex of the cell between grid points (i-1, j-1, k-1) and (i, j, k), false when the surface does not cross it.
func (l *liquidLevel) cellVertex(i, j, k int) (math3d.Vec3, bool) {
	var in [8]bool
	some, all := false, true
	for c := range 8 {
		in[c] = l.inside(i-1+c&1, j-1+c>>1&1, k-1+c>>2)
		some = some || in[c]
		all = all && in[c]
	}
	if !some || all {
		return math3d.Vec3{}, false
	}
	x := [3]int{i, j, k}
	// Within a wall only the edges that lie in it count; a cell the liquid covers there keeps the middle.
	var sum [3]float64
	count := 0.0
	beyond := func(axis, side int) bool { return (x[axis] == 0 && side == 0) || (x[axis] == l.n[axis] && side == 1) }
	value := func(c int) float64 {
		return float64(l.phi[i-1+c&1+l.n[0]*(j-1+c>>1&1+l.n[1]*(k-1+c>>2))])
	}
	for axis := range 3 {
		for c := range 8 {
			if c>>axis&1 == 1 {
				continue
			}
			d := c | 1<<axis
			if in[c] == in[d] || beyond(0, c&1) || beyond(1, c>>1&1) || beyond(2, c>>2) || beyond(axis, 1) {
				continue
			}
			a, b := value(c), value(d)
			at := [3]float64{float64(c & 1), float64(c >> 1 & 1), float64(c >> 2)}
			at[axis] = a / (a - b)
			for e := range 3 {
				sum[e] += at[e]
			}
			count++
		}
	}
	var p [3]float64
	for e := range 3 {
		f := 0.5
		if count > 0 {
			f = sum[e] / count
		}
		switch x[e] {
		case 0:
			p[e] = l.lo[e]
		case l.n[e]:
			p[e] = l.lo[e] + float64(l.n[e]-1)*l.hf
		default:
			p[e] = l.lo[e] + (float64(x[e]-1)+f)*l.hf
		}
	}
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}, true
}

// appendShortQuad splits the quad along its shorter diagonal.
func appendShortQuad(out []uint32, pos []math3d.Vec3, a, b, c, d uint32) []uint32 {
	if pos[a].Sub(pos[c]).LenSq() <= pos[b].Sub(pos[d]).LenSq() {
		return append(out, a, b, c, a, c, d)
	}
	return append(out, b, c, d, b, d, a)
}

// untangle moves grid points out of the liquid until no square of four has only two opposite ones in it, where two sheets of the surface would share an edge. The one of the two nearest the surface goes, so each pass leaves fewer points inside.
func untangle(l *liquidLevel) {
	n := l.n
	step := [3]int{1, n[0], n[0] * n[1]}
	// tangled is the point to move of the square with lowest corner at along axes u and v, -1 for none.
	tangled := func(at, u, v int) int {
		a, b, c, d := at, at+step[u], at+step[v], at+step[u]+step[v]
		ia, ib, ic, id := l.phi[a] < 0, l.phi[b] < 0, l.phi[c] < 0, l.phi[d] < 0
		if ia != id || ib != ic || ia == ib {
			return -1
		}
		if !ia {
			a, d = b, c
		}
		if l.phi[a] >= l.phi[d] {
			return a
		}
		return d
	}
	for {
		found := make([][]int32, n[2])
		parallelBlocks(n[2], 1, func(_, k, _ int) {
			for j := range n[1] {
				for i := range n[0] {
					at := i + n[0]*(j+n[1]*k)
					x := [3]int{i, j, k}
					for axis := range 3 {
						u, v := (axis+1)%3, (axis+2)%3
						if x[u]+1 < n[u] && x[v]+1 < n[v] && tangled(at, u, v) >= 0 {
							found[k] = append(found[k], int32(at))
							break
						}
					}
				}
			}
		})
		moved := false
		for _, points := range found {
			for _, p := range points {
				at := int(p)
				x := [3]int{at % n[0], at / n[0] % n[1], at / (n[0] * n[1])}
				for axis := range 3 {
					u, v := (axis+1)%3, (axis+2)%3
					if x[u]+1 >= n[u] || x[v]+1 >= n[v] {
						continue
					}
					if t := tangled(at, u, v); t >= 0 {
						l.phi[t] = float32(math.Max(1e-3*l.hf, 1e-30))
						moved = true
					}
				}
			}
		}
		if !moved {
			return
		}
	}
}
