package pointcache

import (
	"math"
)

// eliminate keeps n of cands in blue noise by Yuksel's weighted sample elimination: every candidate weighs how crowded its neighbours within 2·rmax make it, and the most crowded is removed, lowering its neighbours' weights, until n remain. The survivors keep their order in cands, and ties go to the lower index, so the result depends only on cands.
func eliminate(cands []candidate, n int, rmax float64) []candidate {
	if n >= len(cands) || !(rmax > 0) {
		return cands
	}
	const alpha, beta, gamma = 8.0, 0.65, 1.5
	reach := 2 * rmax
	// rmin keeps very close pairs from dominating the weights (Yuksel's weight limiting).
	rmin := rmax * (1 - math.Pow(float64(n)/float64(len(cands)), gamma)) * beta
	weight := func(d float64) float64 {
		d = max(d, 2*rmin)
		return math.Pow(1-d/reach, alpha)
	}

	g := newGrid(cands, reach)
	w := make([]float64, len(cands))
	for i := range cands {
		g.each(cands[i].pos, func(j int32, d float64) {
			if int(j) != i {
				w[i] += weight(d)
			}
		})
	}
	h := newHeap(w)
	alive := make([]bool, len(cands))
	for i := range alive {
		alive[i] = true
	}
	for left := len(cands); left > n; left-- {
		i := h.pop()
		alive[i] = false
		g.each(cands[i].pos, func(j int32, d float64) {
			if alive[j] {
				h.lower(j, weight(d))
			}
		})
	}
	out := make([]candidate, 0, n)
	for i, c := range cands {
		if alive[i] {
			out = append(out, c)
		}
	}
	return out
}

// grid buckets candidates into cubes of side cell for neighbour queries within that distance.
type grid struct {
	cell  float64
	pos   [][3]float64
	cells map[[3]int32][]int32
}

func newGrid(cands []candidate, cell float64) *grid {
	g := &grid{cell: cell, pos: make([][3]float64, len(cands)), cells: map[[3]int32][]int32{}}
	for i, c := range cands {
		g.pos[i] = c.pos
		k := g.key(c.pos)
		g.cells[k] = append(g.cells[k], int32(i))
	}
	return g
}

func (g *grid) key(p [3]float64) [3]int32 {
	return [3]int32{int32(math.Floor(p[0] / g.cell)), int32(math.Floor(p[1] / g.cell)), int32(math.Floor(p[2] / g.cell))}
}

// each calls f with every candidate nearer than cell to p and its distance, in a fixed order.
func (g *grid) each(p [3]float64, f func(j int32, d float64)) {
	k := g.key(p)
	for dz := int32(-1); dz <= 1; dz++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for dx := int32(-1); dx <= 1; dx++ {
				for _, j := range g.cells[[3]int32{k[0] + dx, k[1] + dy, k[2] + dz}] {
					if d := norm(sub(g.pos[j], p)); d < g.cell {
						f(j, d)
					}
				}
			}
		}
	}
}

// heap is a max-heap of candidate indices by weight, ties to the lower index, that can lower one candidate's weight in place.
type heap struct {
	w    []float64
	tree []int32
	at   []int32
}

func newHeap(w []float64) *heap {
	h := &heap{w: w, tree: make([]int32, len(w)), at: make([]int32, len(w))}
	for i := range w {
		h.tree[i], h.at[i] = int32(i), int32(i)
	}
	for i := len(w)/2 - 1; i >= 0; i-- {
		h.down(i)
	}
	return h
}

func (h *heap) above(a, b int32) bool {
	if h.w[a] != h.w[b] {
		return h.w[a] > h.w[b]
	}
	return a < b
}

func (h *heap) swap(i, j int) {
	h.tree[i], h.tree[j] = h.tree[j], h.tree[i]
	h.at[h.tree[i]], h.at[h.tree[j]] = int32(i), int32(j)
}

func (h *heap) down(i int) {
	for {
		l, r, top := 2*i+1, 2*i+2, i
		if l < len(h.tree) && h.above(h.tree[l], h.tree[top]) {
			top = l
		}
		if r < len(h.tree) && h.above(h.tree[r], h.tree[top]) {
			top = r
		}
		if top == i {
			return
		}
		h.swap(i, top)
		i = top
	}
}

func (h *heap) pop() int32 {
	top := h.tree[0]
	last := len(h.tree) - 1
	h.swap(0, last)
	h.tree = h.tree[:last]
	h.at[top] = -1
	if last > 0 {
		h.down(0)
	}
	return top
}

// lower subtracts by from candidate j's weight.
func (h *heap) lower(j int32, by float64) {
	h.w[j] -= by
	if i := h.at[j]; i >= 0 {
		h.down(int(i))
	}
}
