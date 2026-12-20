package fantasymap

import (
	"container/heap"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// heightfield returns gw x gh normalized heights: o.From resampled, or continents from kiln terrain's hills preset sinking to the sea at the map's border, ridged inland with its mountains preset and eroded by its droplet erosion.
func heightfield(o Options, gw, gh int) ([]float64, error) {
	base := sceneterraingen.TerrainOptions{ResX: gw, ResZ: gh, SizeX: float64(o.Width), SizeZ: float64(o.Height)}
	if o.From != nil {
		t := base
		t.Heightmap = o.From
		res, err := sceneterraingen.BuildTerrain(t)
		if err != nil {
			return nil, err
		}
		return res.Heightfield, nil
	}
	seed := int64(o.Seed & math.MaxInt64)
	cont := base
	cont.Preset = sceneterraingen.TerrainPresetHills
	cont.Seed = seed
	cont.Scale = 1.3
	cont.Noise = sceneterraingen.TerrainNoiseControls{Warp: 0.7, WarpSet: true}
	c, err := sceneterraingen.BuildTerrain(cont)
	if err != nil {
		return nil, err
	}
	ridge := base
	ridge.Preset = sceneterraingen.TerrainPresetMountains
	ridge.Seed = seed ^ 0x5bd1e995
	ridge.Scale = 1.5
	r, err := sceneterraingen.BuildTerrain(ridge)
	if err != nil {
		return nil, err
	}
	// The land sinks into the sea along a ragged margin inside the map's border, so no coast runs along the frame.
	nz := random.NewNoise(o.Seed ^ 0x2545f4914f6cdd1d)
	short := float64(min(gw, gh))
	img := image.NewGray16(image.Rect(0, 0, gw, gh))
	for i, ch := range c.Heightfield {
		x, y := float64(i%gw), float64(i/gw)
		edge := math.Min(math.Min(x, float64(gw-1)-x), math.Min(y, float64(gh-1)-y)) / short
		edge += 0.07 * nz.FBM2D(x/short*3, y/short*3, random.FractalConfig{Octaves: 4})
		ch *= smoothstep(0.03, 0.2, edge)
		h := 0.6*ch + 0.4*r.Heightfield[i]*smoothstep(0.05, 0.45, ch)
		v := uint16(math.Round(clamp01(h) * 65535))
		img.Pix[2*i], img.Pix[2*i+1] = byte(v>>8), byte(v)
	}
	erode := base
	erode.Heightmap = img
	erode.Seed = seed
	erode.ErodeDroplets = min(gw*gh/2, sceneterraingen.MaxTerrainErodeDroplets)
	erode.ErodeRadius = 2
	e, err := sceneterraingen.BuildTerrain(erode)
	if err != nil {
		return nil, err
	}
	return e.Heightfield, nil
}

// seaAndDrainage sets the sea level so Sea of the cells are water, separates the ocean from lakes, and fills every depression by priority flood (Barnes et al. 2014, with an epsilon gradient) so each land cell has a strictly lower cell to drain to.
func (m *Map) seaAndDrainage(nz *random.Noise) {
	n := len(m.Heights)
	sorted := slices.Clone(m.Heights)
	slices.Sort(sorted)
	m.SeaLevel = sorted[min(int(m.Sea*float64(n)), n-1)]
	m.Water = make([]bool, n)
	for i, h := range m.Heights {
		m.Water[i] = h <= m.SeaLevel
	}
	m.sinkIslets(max(4, n/40000))
	m.markOcean()
	orig := slices.Clone(m.Heights)

	// A filled flat rises by an epsilon that varies with noise, so the paths across it wander instead of running straight to the spill point.
	const eps = 1e-7
	scale := 1 / float64(max(m.GridW, m.GridH))
	cfg := random.FractalConfig{Octaves: 4, Frequency: 40}
	rise := make([]float64, n)
	for i := range n {
		rise[i] = eps * (1 + 40*(0.5+0.5*nz.FBM2D(float64(i%m.GridW)*scale, float64(i/m.GridW)*scale, cfg)))
	}
	m.Down = make([]int32, n)
	done := make([]bool, n)
	pq := &cellHeap{}
	for i := range n {
		m.Down[i] = -1
		x, y := i%m.GridW, i/m.GridW
		edge := x == 0 || y == 0 || x == m.GridW-1 || y == m.GridH-1
		if m.Water[i] || edge {
			done[i] = true
			heap.Push(pq, cellItem{m.Heights[i], i})
		}
	}
	for pq.Len() > 0 {
		c := heap.Pop(pq).(cellItem)
		m.each(c.i, func(nb int, _ float64) {
			if done[nb] {
				return
			}
			done[nb] = true
			m.Heights[nb] = math.Max(m.Heights[nb], m.Heights[c.i]+rise[nb])
			m.Down[nb] = int32(c.i)
			heap.Push(pq, cellItem{m.Heights[nb], nb})
		})
	}
	m.fillLakes(orig)
}

// fillLakes turns basins the fill raised deeply over enough cells into lakes: water whose cells still drain on through the basin's outlet, so the river leaving a lake carries what flows into it. It also sets the shore field the coastlines are drawn from.
func (m *Map) fillLakes(orig []float64) {
	n := len(m.Heights)
	land := 0
	for _, w := range m.Water {
		if !w {
			land++
		}
	}
	minDepth := 0.012 * (1 - m.SeaLevel)
	minSize := max(8, land/400)
	deep := func(i int) bool { return !m.Water[i] && m.Heights[i]-orig[i] > minDepth }
	m.Lake = make([]bool, n)
	seen := make([]bool, n)
	var comp, stack []int
	for s := range n {
		if seen[s] || !deep(s) {
			continue
		}
		comp, stack = comp[:0], append(stack[:0], s)
		seen[s] = true
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, c)
			m.each(c, func(nb int, _ float64) {
				if !seen[nb] && deep(nb) {
					seen[nb] = true
					stack = append(stack, nb)
				}
			})
		}
		if len(comp) < minSize {
			continue
		}
		for _, c := range comp {
			m.Water[c], m.Lake[c] = true, true
		}
	}
	m.shore = make([]float64, n)
	for i, h := range m.Heights {
		m.shore[i] = h - m.SeaLevel
		if m.Lake[i] {
			m.shore[i] = -(h - orig[i])
		}
	}
}

// sinkIslets lowers land specks of fewer than size cells under the sea: drawn, they are only a dot inside their ripples.
func (m *Map) sinkIslets(size int) {
	seen := make([]bool, len(m.Heights))
	var comp []int
	for s := range m.Heights {
		if seen[s] || m.Water[s] {
			continue
		}
		comp = append(comp[:0], s)
		seen[s] = true
		for k := 0; k < len(comp); k++ {
			m.each(comp[k], func(nb int, _ float64) {
				if !seen[nb] && !m.Water[nb] {
					seen[nb] = true
					comp = append(comp, nb)
				}
			})
		}
		if len(comp) < size {
			for _, c := range comp {
				m.Water[c] = true
				m.Heights[c] = m.SeaLevel
			}
		}
	}
}

// markOcean flags the water connected to the map's edge, or the largest body of water when none touches it.
func (m *Map) markOcean() {
	n := len(m.Heights)
	label := make([]int32, n)
	var sizes []int
	edgeTouch := []bool{}
	stack := []int{}
	for s := range n {
		if !m.Water[s] || label[s] != 0 {
			continue
		}
		id := int32(len(sizes) + 1)
		sizes = append(sizes, 0)
		edgeTouch = append(edgeTouch, false)
		label[s] = id
		stack = append(stack[:0], s)
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			sizes[id-1]++
			x, y := c%m.GridW, c/m.GridW
			if x == 0 || y == 0 || x == m.GridW-1 || y == m.GridH-1 {
				edgeTouch[id-1] = true
			}
			m.each(c, func(nb int, _ float64) {
				if m.Water[nb] && label[nb] == 0 {
					label[nb] = id
					stack = append(stack, nb)
				}
			})
		}
	}
	largest := -1
	for i, s := range sizes {
		if largest < 0 || s > sizes[largest] {
			largest = i
		}
	}
	m.Ocean = make([]bool, n)
	for i, l := range label {
		if l == 0 {
			continue
		}
		k := int(l - 1)
		m.Ocean[i] = edgeTouch[k] || k == largest || sizes[k] > n/50
	}
}

type cellItem struct {
	h float64
	i int
}

// cellHeap is a min-heap of cells by height, ties broken by index so the flood is deterministic.
type cellHeap []cellItem

func (h cellHeap) Len() int { return len(h) }
func (h cellHeap) Less(a, b int) bool {
	if h[a].h != h[b].h {
		return h[a].h < h[b].h
	}
	return h[a].i < h[b].i
}
func (h cellHeap) Swap(a, b int) { h[a], h[b] = h[b], h[a] }
func (h *cellHeap) Push(x any)   { *h = append(*h, x.(cellItem)) }
func (h *cellHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// landQuantile returns the height below which q of the land cells lie.
func (m *Map) landQuantile(q float64) float64 {
	var hs []float64
	for i, h := range m.Heights {
		if !m.Water[i] {
			hs = append(hs, h)
		}
	}
	if len(hs) == 0 {
		return 1
	}
	slices.Sort(hs)
	return hs[min(int(q*float64(len(hs))), len(hs)-1)]
}
