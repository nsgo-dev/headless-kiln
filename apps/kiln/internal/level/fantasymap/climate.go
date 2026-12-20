package fantasymap

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// Biome is a cell's climate zone.
type Biome uint8

const (
	BiomeOcean Biome = iota
	BiomeLake
	BiomeGlacier
	BiomeTundra
	BiomeTaiga
	BiomeGrassland
	BiomeForest
	BiomeSwamp
	BiomeDesert
	BiomeSavanna
	BiomeRainforest
	BiomeAlpine
	biomeCount
)

// BiomeInfo names a biome and gives its colour in the biome layer.
type BiomeInfo struct {
	Name  string
	Color [3]uint8
}

// Biomes are the biomes by Biome value.
var Biomes = [biomeCount]BiomeInfo{
	{"ocean", [3]uint8{46, 86, 140}},
	{"lake", [3]uint8{74, 128, 178}},
	{"glacier", [3]uint8{236, 242, 246}},
	{"tundra", [3]uint8{170, 176, 150}},
	{"taiga", [3]uint8{74, 110, 80}},
	{"grassland", [3]uint8{156, 186, 102}},
	{"forest", [3]uint8{70, 132, 64}},
	{"swamp", [3]uint8{92, 112, 76}},
	{"desert", [3]uint8{226, 196, 130}},
	{"savanna", [3]uint8{196, 186, 104}},
	{"rainforest", [3]uint8{36, 110, 52}},
	{"alpine", [3]uint8{150, 136, 120}},
}

// distanceTo returns every cell's chamfer distance in cells to the nearest cell where is is true (+Inf without one).
func (m *Map) distanceTo(is func(i int) bool) []float64 {
	w, h := m.GridW, m.GridH
	d := make([]float64, w*h)
	for i := range d {
		if is(i) {
			d[i] = 0
		} else {
			d[i] = math.Inf(1)
		}
	}
	relax := func(i, x, y, dx, dy int, c float64) {
		nx, ny := x+dx, y+dy
		if nx < 0 || ny < 0 || nx >= w || ny >= h {
			return
		}
		if v := d[ny*w+nx] + c; v < d[i] {
			d[i] = v
		}
	}
	for y := range h {
		for x := range w {
			i := y*w + x
			relax(i, x, y, -1, 0, 1)
			relax(i, x, y, 0, -1, 1)
			relax(i, x, y, -1, -1, math.Sqrt2)
			relax(i, x, y, 1, -1, math.Sqrt2)
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			i := y*w + x
			relax(i, x, y, 1, 0, 1)
			relax(i, x, y, 0, 1, 1)
			relax(i, x, y, 1, 1, math.Sqrt2)
			relax(i, x, y, -1, 1, math.Sqrt2)
		}
	}
	return d
}

// elevation is how far cell i stands above the sea, 0 at the coast and 1 on the highest peak.
func (m *Map) elevation(i int) float64 {
	return clamp01((m.Heights[i] - m.SeaLevel) / math.Max(1e-9, 1-m.SeaLevel))
}

// climate sets moisture from noise and nearness to water, wetter on the windward west, and temperature falling from the warm south to the cold north and with height.
func (m *Map) climate(nz *random.Noise) {
	n := len(m.Heights)
	m.Moisture = make([]float64, n)
	m.Temperature = make([]float64, n)
	toWater := m.distanceTo(func(i int) bool { return m.Water[i] })
	scale := 1 / float64(max(m.GridW, m.GridH))
	cfg := random.FractalConfig{Octaves: 4, Frequency: 3.2}
	tcfg := random.FractalConfig{Octaves: 3, Frequency: 2.4}
	reach := float64(max(m.GridW, m.GridH)) / 14
	for i := range n {
		x, y := float64(i%m.GridW)*scale, float64(i/m.GridW)*scale
		noise := 0.5 + 0.5*nz.FBM2D(x, y, cfg)
		near := math.Exp(-toWater[i] / reach)
		west := 1 - float64(i%m.GridW)/float64(m.GridW)
		m.Moisture[i] = clamp01(0.62*noise + 0.38*near + 0.12*(west-0.5))
		lat := float64(i/m.GridW) / float64(m.GridH-1)
		tn := nz.FBM2D(x+17.3, y-9.1, tcfg)
		m.Temperature[i] = clamp01(0.12 + 0.8*lat + 0.16*tn - 0.75*m.elevation(i)*boolF(!m.Water[i]))
	}
}

func boolF(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// flowAccumulation passes every land cell's rainfall down its drainage path, highest cells first.
func (m *Map) flowAccumulation() {
	n := len(m.Heights)
	m.Flow = make([]float64, n)
	order := make([]int, 0, n)
	for i := range n {
		if !m.Water[i] || m.Lake[i] {
			m.Flow[i] = 0.4 + 0.6*m.Moisture[i]
			order = append(order, i)
		}
	}
	slices.SortFunc(order, func(a, b int) int {
		if m.Heights[a] != m.Heights[b] {
			if m.Heights[a] > m.Heights[b] {
				return -1
			}
			return 1
		}
		return a - b
	})
	for _, c := range order {
		if d := m.Down[c]; d >= 0 {
			m.Flow[d] += m.Flow[c]
		}
	}
}

// biomes classifies land on a Whittaker diagram of temperature and moisture, with rivers wetting their banks, mountains above MountainLevel alpine and cold peaks glaciers.
func (m *Map) biomes() {
	m.MountainLevel = m.landQuantile(0.9)
	m.HillLevel = m.landQuantile(0.74)
	river := make([]bool, len(m.Heights))
	for _, r := range m.Rivers {
		for _, c := range r.Cells {
			river[c] = true
		}
	}
	toRiver := m.distanceTo(func(i int) bool { return river[i] })
	m.Biome = make([]Biome, len(m.Heights))
	for i := range m.Heights {
		if m.Water[i] {
			m.Biome[i] = BiomeLake
			if m.Ocean[i] {
				m.Biome[i] = BiomeOcean
			}
			continue
		}
		t := m.Temperature[i]
		mo := clamp01(m.Moisture[i] + 0.25*math.Exp(-toRiver[i]/3))
		e := m.elevation(i)
		var b Biome
		switch {
		case t < 0.1:
			b = BiomeGlacier
		case m.Heights[i] >= m.MountainLevel:
			b = BiomeAlpine
		case t < 0.24:
			b = BiomeTundra
		case t < 0.42:
			b = BiomeGrassland
			if mo > 0.5 {
				b = BiomeTaiga
			}
		case e < 0.08 && mo > 0.78:
			b = BiomeSwamp
		case t < 0.68:
			switch {
			case mo > 0.56:
				b = BiomeForest
			case mo < 0.26:
				b = BiomeDesert
			default:
				b = BiomeGrassland
			}
		default:
			switch {
			case mo > 0.62:
				b = BiomeRainforest
			case mo > 0.4:
				b = BiomeSavanna
			default:
				b = BiomeDesert
			}
		}
		m.Biome[i] = b
	}
}
