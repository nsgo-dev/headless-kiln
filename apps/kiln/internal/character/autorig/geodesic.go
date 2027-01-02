package autorig

import (
	"math"
	"math/bits"
)

// seed is a voxel a geodesic search starts from, at distance d.
type seed struct {
	v int
	d float64
}

// geodesic runs a shortest-path search over the voxels of mask from seeds, each 26-neighbour step costing its length in metres times the mean of its two voxels' cost (1 where cost is nil). It returns every voxel's distance, +Inf where the search did not reach.
func (g *grid) geodesic(mask []bool, seeds []seed, cost []float64) []float64 {
	w := g.ways(mask)
	near := w.search(seeds, w.pick(cost), -1)
	dist := make([]float64, len(mask))
	for v, n := range w.num {
		dist[v] = math.Inf(1)
		if n > 0 {
			dist[v] = near[n-1]
		}
	}
	return dist
}

// ways are the voxels of a mask, numbered in the order of their indices, and the steps between them, for searches through the same mask to share. A figure fills a small share of its grid, so what a search knows of each is kept by number: on a wide figure a value for every voxel of the grid takes hundreds of megabytes, and bindWeights holds some for each bone at work.
type ways struct {
	g *grid
	// at is the voxel of each number, num one more than the number of each voxel, 0 outside the mask.
	at, num []int32
	// links marks the 26 neighbours of each voxel that are in the mask too, a bit each in the order of steps26.
	links []uint32
}

// ways numbers the voxels of mask and finds their links.
func (g *grid) ways(mask []bool) *ways {
	w := &ways{g: g, num: make([]int32, len(mask))}
	n := 0
	for _, on := range mask {
		if on {
			n++
		}
	}
	w.at, w.links = make([]int32, 0, n), make([]uint32, n)
	for v, on := range mask {
		if on {
			w.at = append(w.at, int32(v))
			w.num[v] = int32(len(w.at))
		}
	}
	off := g.offsets26()
	for i, v := range w.at {
		x, y, z := g.coords(int(v))
		inner := g.inner(x, y, z)
		var near uint32
		for n, o := range off {
			if (inner || g.holds(x, y, z, steps26[n].d)) && mask[int(v)+o] {
				near |= 1 << n
			}
		}
		w.links[i] = near
	}
	return w
}

// pick is what all, which has a value for every voxel of the grid, says of w's voxels, by number; nil stays nil.
func (w *ways) pick(all []float64) []float64 {
	if all == nil {
		return nil
	}
	out := make([]float64, len(w.at))
	for i, v := range w.at {
		out[i] = all[v]
	}
	return out
}

// wheelMost is the most buckets a step of the search spans.
const wheelMost = 1024

// search is geodesic through w, with cost and the distances it returns by the number of a voxel. With until, a number, at 0 or above it may stop once that voxel's distance is known, and the distances beyond it are then only upper bounds.
//
// The voxels wait in buckets of distance and not in a heap: a distance is the least over the ways to a voxel whatever order they are tried in, so within a bucket any order gives the same ones, to the last bit. A voxel whose distance falls again is queued again.
func (w *ways) search(seeds []seed, cost []float64, until int) []float64 {
	g := w.g
	dist := make([]float64, len(w.at))
	for v := range dist {
		dist[v] = math.Inf(1)
	}
	least, most := 1.0, 1.0
	if cost != nil {
		least, most = math.Inf(1), 0
		for _, c := range cost {
			least, most = min(least, c), max(most, c)
		}
	}
	from, to := math.Inf(1), math.Inf(-1)
	for _, s := range seeds {
		if w.num[s.v] > 0 {
			from, to = min(from, s.d), max(to, s.d)
		}
	}
	if from > to || !(most > 0) {
		return dist
	}
	longest := math.Sqrt(3) * g.h * most
	width := max(least*g.h, max(longest, to-from)/wheelMost)
	wheel := make([][]hitem, int(max(longest, to-from)/width)+3)
	at := func(d float64) int { return int((d - from) / width) }
	waiting := 0
	push := func(d float64, v int) {
		b := &wheel[at(d)%len(wheel)]
		*b = append(*b, hitem{d, int32(v)})
		waiting++
	}
	for _, s := range seeds {
		if v := int(w.num[s.v]) - 1; v >= 0 && s.d < dist[v] {
			dist[v] = s.d
			push(s.d, v)
		}
	}
	off := g.offsets26()
	var steps [26]float64
	for n := range steps {
		steps[n] = float64(steps26[n].len * g.h)
	}
	for turn := 0; waiting > 0; turn++ {
		slot := turn % len(wheel)
		for n := 0; n < len(wheel[slot]); n++ {
			it := wheel[slot][n]
			v := int(it.v)
			if it.d > dist[v] {
				continue
			}
			cv := 1.0
			if cost != nil {
				cv = cost[v]
			}
			here := int(w.at[v])
			for left := w.links[v]; left != 0; left &= left - 1 {
				n := bits.TrailingZeros32(left)
				u := int(w.num[here+off[n]]) - 1
				step := steps[n]
				if cost != nil {
					step = float64(step * float64((cv+cost[u])*0.5))
				}
				if nd := it.d + step; nd < dist[u] {
					dist[u] = nd
					push(nd, u)
				}
			}
		}
		waiting -= len(wheel[slot])
		wheel[slot] = wheel[slot][:0]
		if until >= 0 && at(dist[until]) <= turn && !math.IsInf(dist[until], 1) {
			break
		}
	}
	return dist
}

// cheapest returns the voxels of the cheapest way through mask from voxel from to voxel to, both with it, where a step costs as in geodesic; nil when there is none. Of the ways on that cost the same it takes the one whose next voxel is nearest to, and of those the lowest.
func (g *grid) cheapest(mask []bool, from, to int, cost []float64) []int {
	if !mask[from] || !mask[to] {
		return nil
	}
	w := g.ways(mask)
	cost = w.pick(cost)
	start, end := int(w.num[from])-1, int(w.num[to])-1
	dist := w.search([]seed{{to, 0}}, cost, start)
	if math.IsInf(dist[start], 1) {
		return nil
	}
	off := g.offsets26()
	out := []int{from}
	for v := start; v != end; {
		next := -1
		for left := w.links[v]; left != 0; left &= left - 1 {
			n := bits.TrailingZeros32(left)
			u := int(w.num[int(w.at[v])+off[n]]) - 1
			step := float64(steps26[n].len * g.h)
			if cost != nil {
				step = float64(step * float64((cost[u]+cost[v])*0.5))
			}
			if dist[u]+step == dist[v] && (next < 0 || dist[u] < dist[next] || dist[u] == dist[next] && u < next) {
				next = u
			}
		}
		if next < 0 {
			return nil
		}
		out = append(out, int(w.at[next]))
		v = next
	}
	return out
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
