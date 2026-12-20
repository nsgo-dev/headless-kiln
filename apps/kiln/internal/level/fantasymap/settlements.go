package fantasymap

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// placeSettlements makes each kingdom's capital its first settlement, then places Towns more on the most habitable land, best first, each at least MinSpacing pixels from all others; the best third are towns, the rest villages.
func (m *Map) placeSettlements(rng *random.Stream, names *namer) {
	s := m.sites()
	landPx := float64(s.land) * m.CellX * m.CellY
	spacing := 0.6 * math.Sqrt(landPx/float64(len(m.Kingdoms)+m.Towns))
	for a := range m.Kingdoms {
		for b := a + 1; b < len(m.Kingdoms); b++ {
			spacing = math.Min(spacing, m.pixelDist(m.capitalCell(a), m.capitalCell(b)))
		}
	}
	add := func(cell int, kind string) {
		k := int(m.Region[cell])
		m.Settlements = append(m.Settlements, Settlement{
			ID: len(m.Settlements), Name: names.settlement(m.Kingdoms[k].culture), Kind: kind, Cell: cell, Kingdom: k,
			Coastal: s.coastal[cell], River: m.besideRiver(s, cell),
		})
	}
	caps := make([]int, len(m.Kingdoms))
	for k := range m.Kingdoms {
		caps[k] = m.capitalCell(k)
	}
	for k := range m.Kingdoms {
		add(caps[k], "capital")
		m.Kingdoms[k].Capital = k
	}
	type cand struct {
		cell  int
		score float64
	}
	// Islets and spits too small to draw clearly take no settlement.
	minMass := max(12, s.land/300)
	var cands []cand
	for i := range m.Heights {
		if m.Water[i] || !m.inMargin(i) || s.landmass[i] < minMass {
			continue
		}
		landNb := 0
		m.each(i, func(nb int, _ float64) {
			if !m.Water[nb] {
				landNb++
			}
		})
		if landNb < 4 {
			continue
		}
		if sc := m.habitability(s, i) * (0.7 + 0.6*rng.Float64()); sc > 0 {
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
	placed := 0
	for try := 0; try < 3 && placed < m.Towns; try++ {
		for _, c := range cands {
			if placed == m.Towns {
				break
			}
			ok := true
			for _, o := range m.Settlements {
				if m.pixelDist(o.Cell, c.cell) < spacing {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			kind := "village"
			if placed < (m.Towns+2)/3 {
				kind = "town"
			}
			add(c.cell, kind)
			placed++
		}
		if placed < m.Towns {
			spacing *= 0.75
		}
	}
	m.MinSpacing = spacing
}

// capitalCell is the cell kingdom k grew from.
func (m *Map) capitalCell(k int) int { return m.capitals[k] }

func (m *Map) besideRiver(s sites, c int) bool {
	r := s.river[c]
	m.each(c, func(nb int, _ float64) { r = r || s.river[nb] })
	return r
}

func (m *Map) pixelDist(a, b int) float64 {
	ax, ay := m.Pos(a)
	bx, by := m.Pos(b)
	return math.Hypot(ax-bx, ay-by)
}
