package fantasymap

import (
	"math"
	"slices"
)

// riverThreshold is the flow a cell needs to carry a river: a share of the land, at least a few dozen cells.
func (m *Map) riverThreshold() float64 {
	land := 0
	for _, w := range m.Water {
		if !w {
			land++
		}
	}
	return math.Max(16, 0.0035*float64(land))
}

// stem is a river still to trace: start is its lowest land cell, end the water or parent river cell it drains into (-1 off the map's edge).
type stem struct {
	start, end, joins int
	mouth             string
}

// extractRivers traces every river cell, main stems first: from each mouth up the branch of greatest flow, each other branch above the threshold becoming a tributary that ends on the cell where it joins. Short tributaries without branches of their own are dropped.
func (m *Map) extractRivers() {
	n := len(m.Heights)
	t := m.riverThreshold()
	up := make([][]int, n)
	var queue []stem
	for i := range n {
		if m.Water[i] || m.Flow[i] < t {
			continue
		}
		d := int(m.Down[i])
		switch {
		case d < 0:
			queue = append(queue, stem{i, -1, -1, "edge"})
		case m.Water[d]:
			mouth := "lake"
			if m.Ocean[d] {
				mouth = "sea"
			}
			queue = append(queue, stem{i, d, -1, mouth})
		default:
			up[d] = append(up[d], i)
		}
	}
	// The biggest rivers come first, so river IDs rank them.
	slices.SortStableFunc(queue, func(a, b stem) int {
		switch {
		case m.Flow[a.start] > m.Flow[b.start]:
			return -1
		case m.Flow[a.start] < m.Flow[b.start]:
			return 1
		}
		return 0
	})
	for q := 0; q < len(queue); q++ {
		s := queue[q]
		id := len(m.Rivers)
		cells := []int{s.start}
		for cur := s.start; ; {
			best := -1
			for _, u := range up[cur] {
				if best < 0 || m.Flow[u] > m.Flow[best] || (m.Flow[u] == m.Flow[best] && u < best) {
					best = u
				}
			}
			if best < 0 {
				break
			}
			for _, u := range up[cur] {
				if u != best {
					queue = append(queue, stem{u, cur, id, "river"})
				}
			}
			cells = append(cells, best)
			cur = best
		}
		slices.Reverse(cells)
		if s.end >= 0 {
			cells = append(cells, s.end)
		}
		m.Rivers = append(m.Rivers, River{ID: id, Cells: cells, Mouth: s.mouth, Joins: s.joins})
	}
	m.pruneRivers(max(5, int(math.Round(float64(max(m.GridW, m.GridH))/40))))
}

// pruneRivers drops tributaries shorter than minLen cells that no kept river joins, then renumbers the rest.
func (m *Map) pruneRivers(minLen int) {
	children := make([]int, len(m.Rivers))
	for _, r := range m.Rivers {
		if r.Joins >= 0 {
			children[r.Joins]++
		}
	}
	keep := make([]bool, len(m.Rivers))
	// Tributaries always follow the river they join, so walking backwards settles children first.
	for i := len(m.Rivers) - 1; i >= 0; i-- {
		r := m.Rivers[i]
		keep[i] = children[i] > 0 || len(r.Cells) >= minLen || (r.Joins < 0 && len(r.Cells) >= 3)
		if !keep[i] && r.Joins >= 0 {
			children[r.Joins]--
		}
	}
	renum := make([]int, len(m.Rivers))
	out := m.Rivers[:0]
	for i, r := range m.Rivers {
		if !keep[i] {
			renum[i] = -1
			continue
		}
		renum[i] = len(out)
		r.ID = len(out)
		if r.Joins >= 0 {
			r.Joins = renum[r.Joins]
		}
		out = append(out, r)
	}
	m.Rivers = out
}

// riverFlow returns the flow at each cell of r, the terminal cell taking the flow of the one before it.
func (m *Map) riverFlow(r River) []float64 {
	f := make([]float64, len(r.Cells))
	for i, c := range r.Cells {
		f[i] = m.Flow[c]
		if i == len(r.Cells)-1 && r.Mouth != "edge" && i > 0 {
			f[i] = f[i-1]
		}
	}
	return f
}
