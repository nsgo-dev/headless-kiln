package fantasymap

import (
	"container/heap"
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// kingdomColors are the kingdoms' colours in the atlas style and the region layer's legend.
var kingdomColors = [][3]uint8{
	{214, 160, 120}, {150, 186, 120}, {200, 170, 210}, {230, 206, 120}, {130, 176, 200}, {216, 140, 150},
	{170, 200, 170}, {200, 190, 150}, {160, 150, 200}, {226, 180, 160}, {140, 196, 186}, {196, 210, 130},
}

// biomeHabitability is how readily people settle each biome.
var biomeHabitability = [biomeCount]float64{
	BiomeGrassland: 1, BiomeForest: 0.8, BiomeSavanna: 0.7, BiomeTaiga: 0.5, BiomeRainforest: 0.45,
	BiomeSwamp: 0.3, BiomeTundra: 0.22, BiomeDesert: 0.18, BiomeAlpine: 0.08,
}

// sites holds what settling needs to know about cells.
type sites struct {
	river, coastal []bool
	landmass       []int // size of each land cell's landmass
	land           int
}

func (m *Map) sites() sites {
	n := len(m.Heights)
	s := sites{river: make([]bool, n), coastal: make([]bool, n), landmass: make([]int, n)}
	for _, r := range m.Rivers {
		for _, c := range r.Cells {
			if !m.Water[c] {
				s.river[c] = true
			}
		}
	}
	label := make([]int, n)
	var sizes []int
	for i := range n {
		if m.Water[i] {
			continue
		}
		s.land++
		m.each(i, func(nb int, _ float64) {
			if m.Ocean[nb] {
				s.coastal[i] = true
			}
		})
		if label[i] != 0 {
			continue
		}
		id := len(sizes) + 1
		sizes = append(sizes, 0)
		label[i] = id
		stack := []int{i}
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			sizes[id-1]++
			m.each(c, func(nb int, _ float64) {
				if !m.Water[nb] && label[nb] == 0 {
					label[nb] = id
					stack = append(stack, nb)
				}
			})
		}
	}
	for i, l := range label {
		if l > 0 {
			s.landmass[i] = sizes[l-1]
		}
	}
	return s
}

// habitability scores cell i for a settlement: its biome, better beside a river or the sea and in the lowlands.
func (m *Map) habitability(s sites, i int) float64 {
	h := biomeHabitability[m.Biome[i]]
	nearRiver := s.river[i]
	m.each(i, func(nb int, _ float64) { nearRiver = nearRiver || s.river[nb] })
	if nearRiver {
		h *= 1.9
	}
	if s.coastal[i] {
		h *= 1.5
	}
	return h * (1 - 0.6*m.elevation(i))
}

// inMargin reports whether cell i lies far enough inside the map for its icon and label.
func (m *Map) inMargin(i int) bool {
	mx := max(2, m.GridW/30)
	my := max(2, m.GridH/30)
	x, y := i%m.GridW, i/m.GridW
	return x >= mx && y >= my && x < m.GridW-mx && y < m.GridH-my
}

type regionItem struct {
	cost float64
	cell int
	k    int
}

type regionHeap []regionItem

func (h regionHeap) Len() int { return len(h) }
func (h regionHeap) Less(a, b int) bool {
	if h[a].cost != h[b].cost {
		return h[a].cost < h[b].cost
	}
	return h[a].cell < h[b].cell
}
func (h regionHeap) Swap(a, b int) { h[a], h[b] = h[b], h[a] }
func (h *regionHeap) Push(x any)   { *h = append(*h, x.(regionItem)) }
func (h *regionHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// growKingdoms picks spaced capitals on habitable land of large landmasses and grows each kingdom outward from its capital by least cost, as Azgaar's generator expands states: slopes, mountains and rivers slow it and the sea slows it most, so borders follow ranges and rivers and every land cell, islands included, joins a kingdom.
func (m *Map) growKingdoms(rng *random.Stream, names *namer) error {
	s := m.sites()
	if s.land == 0 {
		return errors.New("the map has no land; lower -sea")
	}
	type cand struct {
		cell  int
		score float64
	}
	share := float64(s.land) / float64(m.Options.Kingdoms)
	var cands []cand
	for i := range m.Heights {
		if m.Water[i] || !m.inMargin(i) {
			continue
		}
		sc := m.habitability(s, i) * math.Min(1, float64(s.landmass[i])/share) * (0.75 + 0.5*rng.Float64())
		if sc > 0 {
			cands = append(cands, cand{i, sc})
		}
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	var caps []int
	spacing := 0.9 * math.Sqrt(share)
	for try := 0; try < 6 && len(caps) < m.Options.Kingdoms; try++ {
		for _, c := range cands {
			if len(caps) == m.Options.Kingdoms {
				break
			}
			ok := true
			for _, o := range caps {
				if o == c.cell || m.cellDist(o, c.cell) < spacing {
					ok = false
					break
				}
			}
			if ok {
				caps = append(caps, c.cell)
			}
		}
		spacing *= 0.7
	}
	if len(caps) == 0 {
		return errors.New("no land is habitable enough for a capital; lower -sea")
	}

	m.capitals = caps
	order := rng.Fork("colors")
	colors := slices.Clone(kingdomColors)
	random.Shuffle(order, colors)
	for k, c := range caps {
		cu := m.cultureFor(c, rng)
		formal, short := names.kingdom(cu)
		m.Kingdoms = append(m.Kingdoms, Kingdom{ID: k, Name: formal, Short: short, Capital: k, Color: colors[k%len(colors)], culture: cu})
	}

	n := len(m.Heights)
	cost := make([]float64, n)
	for i := range cost {
		cost[i] = math.Inf(1)
	}
	m.Region = make([]int16, n)
	owner := make([]int16, n)
	for i := range owner {
		owner[i] = -1
	}
	expand := make([]float64, len(caps))
	for k := range caps {
		expand[k] = 0.8 + 0.4*rng.Float64()
	}
	// Rough country, noise standing in for what the heights do not show, bends borders that would run straight across flat land.
	rough := make([]float64, n)
	nz := random.NewNoise(rng.Uint64())
	scale := 1 / float64(max(m.GridW, m.GridH))
	for i := range n {
		rough[i] = 0.5 + 1.2*(0.5+0.5*nz.FBM2D(float64(i%m.GridW)*scale, float64(i/m.GridW)*scale, random.FractalConfig{Octaves: 3, Frequency: 9}))
	}
	pq := &regionHeap{}
	for k, c := range caps {
		cost[c] = 0
		heap.Push(pq, regionItem{0, c, k})
	}
	for pq.Len() > 0 {
		it := heap.Pop(pq).(regionItem)
		if it.cost > cost[it.cell] || owner[it.cell] >= 0 {
			continue
		}
		owner[it.cell] = int16(it.k)
		m.each(it.cell, func(nb int, dist float64) {
			if owner[nb] >= 0 {
				return
			}
			step := 1 + 30*math.Abs(m.Heights[nb]-m.Heights[it.cell])
			if m.Water[nb] {
				step += 14
			} else if m.Heights[nb] >= m.MountainLevel {
				step += 3
			}
			if s.river[nb] != s.river[it.cell] {
				step += 1.5
			}
			if c := it.cost + dist*step*rough[nb]*expand[it.k]; c < cost[nb] {
				cost[nb] = c
				heap.Push(pq, regionItem{c, nb, it.k})
			}
		})
	}
	// One majority pass removes single-cell specks along the borders.
	for i := range n {
		m.Region[i] = owner[i]
		if m.Water[i] {
			m.Region[i] = -1
		}
	}
	for i := range n {
		if m.Water[i] || slices.Contains(caps, i) {
			continue
		}
		var votes [MaxKingdoms]int
		same, land := 0, 0
		m.each(i, func(nb int, _ float64) {
			if m.Water[nb] {
				return
			}
			land++
			votes[owner[nb]]++
			if owner[nb] == owner[i] {
				same++
			}
		})
		if land >= 5 && same <= 1 {
			best := 0
			for k := range votes {
				if votes[k] > votes[best] {
					best = k
				}
			}
			m.Region[i] = int16(best)
		}
	}
	for i := range n {
		if m.Region[i] >= 0 {
			m.Kingdoms[m.Region[i]].Cells++
		}
	}
	return nil
}

func (m *Map) cellDist(a, b int) float64 {
	return math.Hypot(float64(a%m.GridW-b%m.GridW), float64(a/m.GridW-b/m.GridW))
}

// cultureFor picks the culture of a kingdom whose capital is cell c: usually the one its climate suggests, sometimes any.
func (m *Map) cultureFor(c int, rng *random.Stream) int {
	if rng.Chance(0.3) {
		return rng.Intn(len(cultures))
	}
	switch b := m.Biome[c]; {
	case b == BiomeTundra || b == BiomeTaiga || b == BiomeGlacier || m.Temperature[c] < 0.3:
		return 0
	case b == BiomeDesert || b == BiomeSavanna:
		return 3
	case b == BiomeForest || b == BiomeRainforest:
		return 1
	case m.elevation(c) > 0.3:
		return 4
	}
	return 2
}
