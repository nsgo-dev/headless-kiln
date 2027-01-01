package autorig

import "math"

// seed is a voxel a geodesic search starts from, at distance d.
type seed struct {
	v int
	d float64
}

// geodesic runs Dijkstra's algorithm over the voxels of mask from seeds, each 26-neighbour step costing its length in metres times the mean of its two voxels' cost (1 where cost is nil). It returns every voxel's distance, +Inf where the search did not reach, and fills pred, when given, with each voxel's predecessor (-1 for a seed or an unreached voxel). Ties settle the lower voxel index first, so the result is deterministic.
func (g *grid) geodesic(mask []bool, seeds []seed, cost []float64, pred []int32) []float64 {
	dist := make([]float64, len(mask))
	for v := range dist {
		dist[v] = math.Inf(1)
	}
	if pred != nil {
		for v := range pred {
			pred[v] = -1
		}
	}
	var h minHeap
	for _, s := range seeds {
		if !mask[s.v] || !(s.d < dist[s.v]) {
			continue
		}
		dist[s.v] = s.d
		h.push(hitem{s.d, int32(s.v)})
	}
	off := g.offsets26()
	var steps [26]float64
	for n := range steps {
		steps[n] = float64(steps26[n].len * g.h)
	}
	for len(h) > 0 {
		it := h.pop()
		v := int(it.v)
		// A voxel is pushed again only with a shorter distance, so each is settled once.
		if it.d > dist[v] {
			continue
		}
		cv := 1.0
		if cost != nil {
			cv = cost[v]
		}
		i, j, k := g.coords(v)
		inner := g.inner(i, j, k)
		for n, o := range off {
			if !inner && !g.holds(i, j, k, steps26[n].d) {
				continue
			}
			u := v + o
			if !mask[u] {
				continue
			}
			step := steps[n]
			if cost != nil {
				step = float64(step * float64((cv+cost[u])*0.5))
			}
			nd := it.d + step
			if nd < dist[u] {
				dist[u] = nd
				if pred != nil {
					pred[u] = int32(v)
				}
				h.push(hitem{nd, int32(u)})
			}
		}
	}
	return dist
}

type hitem struct {
	d float64
	v int32
}

func (a hitem) less(b hitem) bool { return a.d < b.d || (a.d == b.d && a.v < b.v) }

// minHeap is a heap of hitem ordered by distance, then voxel index, each with up to four below it.
type minHeap []hitem

func (h *minHeap) push(it hitem) {
	*h = append(*h, it)
	s := *h
	i := len(s) - 1
	for i > 0 {
		p := (i - 1) / 4
		if !it.less(s[p]) {
			break
		}
		s[i] = s[p]
		i = p
	}
	s[i] = it
}

func (h *minHeap) pop() hitem {
	s := *h
	top, it := s[0], s[len(s)-1]
	s = s[:len(s)-1]
	*h = s
	i := 0
	for first := 1; first < len(s); first = 4*i + 1 {
		m := first
		for c := first + 1; c < min(first+4, len(s)); c++ {
			if s[c].less(s[m]) {
				m = c
			}
		}
		if !s[m].less(it) {
			break
		}
		s[i] = s[m]
		i = m
	}
	if len(s) > 0 {
		s[i] = it
	}
	return top
}

// geodesicWithin returns the voxels of mask within distance r in metres of voxel from through mask, from in ascending distance, ties by voxel index.
func (g *grid) geodesicWithin(mask []bool, from int, r float64) []int {
	dist := map[int]float64{from: 0}
	done := map[int]bool{}
	var h minHeap
	h.push(hitem{0, int32(from)})
	var out []int
	for len(h) > 0 {
		it := h.pop()
		v := int(it.v)
		if done[v] || it.d > dist[v] {
			continue
		}
		done[v] = true
		out = append(out, v)
		g.neighbours26(v, func(u int, l float64) {
			if !mask[u] || done[u] {
				return
			}
			nd := it.d + l*g.h
			if d, ok := dist[u]; nd <= r && (!ok || nd < d) {
				dist[u] = nd
				h.push(hitem{nd, int32(u)})
			}
		})
	}
	return out
}
