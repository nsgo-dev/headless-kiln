package heatmap

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Density modes.
const (
	ModeKernel = "kernel"
	ModeCell   = "cell"
)

// Normalizations: per-type scales each layer by its own peak, global by the peak of all layers.
const (
	NormalizePerType = "per-type"
	NormalizeGlobal  = "global"
)

// kernelSpan is how many standard deviations the Gaussian reaches before it is cut off; the weights inside are renormalized, so each event still adds exactly 1.
const kernelSpan = 3.0

// maxKernelPixels bounds the kernel's reach in pixels.
const maxKernelPixels = 4096

// Options configures Build.
type Options struct {
	// Meta is the minimap's world-to-pixel projection; density is estimated on its pixel grid.
	Meta mediatexdelight.MinimapMeta
	// Radius is the Gaussian kernel's standard deviation in metres; 0 picks AutoRadius. It is ignored when Cell is set.
	Radius float64
	// Cell, when above 0, bins events into square world cells of this size in metres, aligned to the minimap's origin, instead of the kernel.
	Cell float64
	// Top is how many hotspots each layer lists.
	Top int
}

// AutoRadius is the kernel radius Build uses when Options.Radius is 0: 1/64 of the map's width.
func AutoRadius(m mediatexdelight.MinimapMeta) float64 {
	return m.MetersPerPixel * float64(m.ImageSize) / 64
}

// Hotspot is a local peak of one layer.
type Hotspot struct {
	Rank int `json:"rank"`
	// X, Y and Z are the peak's world position in metres; Y is the mean height of the events counted.
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
	// PX and PY are the peak's continuous minimap pixel position, pixel (i, j) being centred at (i+0.5, j+0.5).
	PX float64 `json:"px"`
	PY float64 `json:"py"`
	// Count is the number of events within twice the radius of the peak, or in its cell.
	Count int `json:"count"`
	// Density is the peak's events per square metre.
	Density float64 `json:"density"`
}

// Layer is the density of one event type on the minimap's pixel grid.
type Layer struct {
	Type string
	// Events are the layer's events, OffMap of which fall outside the minimap.
	Events []Event
	OffMap int
	// Pix holds, per pixel in row-major order, the kernel mass in events (summing to the number of events on the map) or, in cell mode, the count of the cell holding the pixel's centre.
	Pix []float64
	// Cells holds the cell counts in cell mode, CellsX by CellsZ in row-major order.
	Cells          []int
	CellsX, CellsZ int
	// Peak is the highest density in events per square metre.
	Peak     float64
	Hotspots []Hotspot
}

// Map holds every layer of one heatmap.
type Map struct {
	Meta   mediatexdelight.MinimapMeta
	Mode   string
	Radius float64
	Cell   float64
	Layers []*Layer
}

// ValidateMeta checks that m is a usable minimap projection.
func ValidateMeta(m mediatexdelight.MinimapMeta) error {
	if m.ImageSize < mediatexdelight.MinimapMinSize || m.ImageSize > mediatexdelight.MinimapMaxSize {
		return fmt.Errorf("imageSize %d is not between %d and %d", m.ImageSize, mediatexdelight.MinimapMinSize, mediatexdelight.MinimapMaxSize)
	}
	if !(m.MetersPerPixel > 0) || math.IsInf(m.MetersPerPixel, 0) {
		return fmt.Errorf("metersPerPixel %v is not a positive number", m.MetersPerPixel)
	}
	for _, v := range append(m.WorldToPixel[:], m.PixelToWorld[:]...) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("worldToPixel and pixelToWorld must hold finite numbers")
		}
	}
	if det := m.WorldToPixel[0]*m.WorldToPixel[4] - m.WorldToPixel[1]*m.WorldToPixel[3]; math.Abs(det) < 1e-12 {
		return errors.New("worldToPixel is singular")
	}
	return nil
}

// Build estimates one layer per type, in the order of types, from events of those types.
func Build(events []Event, types []string, o Options) (*Map, error) {
	if err := ValidateMeta(o.Meta); err != nil {
		return nil, err
	}
	m := &Map{Meta: o.Meta, Mode: ModeKernel, Radius: o.Radius}
	if o.Cell > 0 {
		m.Mode, m.Radius, m.Cell = ModeCell, 0, o.Cell
		if n := o.Meta.MetersPerPixel * float64(o.Meta.ImageSize) / o.Cell; n > float64(mediatexdelight.MinimapMaxSize) {
			return nil, fmt.Errorf("cell %g m makes more than %d cells across the %g m map", o.Cell, mediatexdelight.MinimapMaxSize, o.Meta.MetersPerPixel*float64(o.Meta.ImageSize))
		}
	} else {
		if m.Radius == 0 {
			m.Radius = AutoRadius(o.Meta)
		}
		if m.Radius/o.Meta.MetersPerPixel*kernelSpan > maxKernelPixels {
			return nil, fmt.Errorf("radius %g m reaches more than %d pixels", m.Radius, maxKernelPixels)
		}
	}
	byType := map[string][]Event{}
	for _, e := range events {
		byType[e.Type] = append(byType[e.Type], e)
	}
	for _, t := range types {
		l := &Layer{Type: t, Events: byType[t]}
		if m.Mode == ModeCell {
			m.binCells(l)
		} else {
			m.splatKernel(l)
		}
		m.findHotspots(l, o.Top)
		m.Layers = append(m.Layers, l)
	}
	return m, nil
}

// onMap reports whether continuous pixel (px, py) lies on the image.
func (m *Map) onMap(px, py float64) bool {
	s := float64(m.Meta.ImageSize)
	return px >= 0 && py >= 0 && px < s && py < s
}

// gauss1D returns the kernel weights of pixels lo..lo+len-1 along one axis around continuous centre c, normalized to sum to 1.
func gauss1D(c, sigma float64, reach int) (int, []float64) {
	lo := int(math.Floor(c)) - reach
	w := make([]float64, 2*reach+1)
	sum := 0.0
	for i := range w {
		d := float64(lo+i) + 0.5 - c
		w[i] = math.Exp(-d * d / (2 * sigma * sigma))
		sum += w[i]
	}
	for i := range w {
		w[i] /= sum
	}
	return lo, w
}

func (m *Map) splatKernel(l *Layer) {
	n := m.Meta.ImageSize
	l.Pix = make([]float64, n*n)
	sigma := m.Radius / m.Meta.MetersPerPixel
	reach := int(math.Ceil(kernelSpan * sigma))
	for _, e := range l.Events {
		px, py := m.Meta.ProjectWorldToPixel(e.Pos[0], e.Pos[2])
		if !m.onMap(px, py) {
			l.OffMap++
		}
		x0, wx := gauss1D(px, sigma, reach)
		y0, wy := gauss1D(py, sigma, reach)
		for j, vy := range wy {
			y := y0 + j
			if y < 0 || y >= n {
				continue
			}
			row := l.Pix[y*n : (y+1)*n]
			for i, vx := range wx {
				if x := x0 + i; x >= 0 && x < n {
					row[x] += vx * vy
				}
			}
		}
	}
	area := m.Meta.MetersPerPixel * m.Meta.MetersPerPixel
	for _, v := range l.Pix {
		l.Peak = max(l.Peak, v/area)
	}
}

func (m *Map) binCells(l *Layer) {
	n := m.Meta.ImageSize
	extent := m.Meta.MetersPerPixel * float64(n)
	l.CellsX = int(math.Ceil(extent/m.Cell - 1e-9))
	l.CellsZ = l.CellsX
	l.Cells = make([]int, l.CellsX*l.CellsZ)
	ox, oz := m.Meta.ProjectPixelToWorld(0, 0)
	for _, e := range l.Events {
		cx := int(math.Floor((e.Pos[0] - ox) / m.Cell))
		cz := int(math.Floor((e.Pos[2] - oz) / m.Cell))
		px, py := m.Meta.ProjectWorldToPixel(e.Pos[0], e.Pos[2])
		if !m.onMap(px, py) || cx < 0 || cz < 0 || cx >= l.CellsX || cz >= l.CellsZ {
			l.OffMap++
			continue
		}
		l.Cells[cz*l.CellsX+cx]++
	}
	l.Pix = make([]float64, n*n)
	peak := 0
	for _, c := range l.Cells {
		peak = max(peak, c)
	}
	l.Peak = float64(peak) / (m.Cell * m.Cell)
	for y := range n {
		for x := range n {
			wx, wz := m.Meta.ProjectPixelToWorld(float64(x)+0.5, float64(y)+0.5)
			cx := int(math.Floor((wx - ox) / m.Cell))
			cz := int(math.Floor((wz - oz) / m.Cell))
			if cx >= 0 && cz >= 0 && cx < l.CellsX && cz < l.CellsZ {
				l.Pix[y*n+x] = float64(l.Cells[cz*l.CellsX+cx])
			}
		}
	}
}

// near counts the events within r metres of (x, z) in the ground plane and averages their heights.
func near(events []Event, x, z, r float64) (int, float64) {
	count, sumY := 0, 0.0
	for _, e := range events {
		dx, dz := e.Pos[0]-x, e.Pos[2]-z
		if dx*dx+dz*dz <= r*r {
			count++
			sumY += e.Pos[1]
		}
	}
	if count == 0 {
		return 0, 0
	}
	return count, sumY / float64(count)
}

func (m *Map) findHotspots(l *Layer, top int) {
	if top <= 0 || len(l.Events) == l.OffMap {
		return
	}
	if m.Mode == ModeCell {
		idx := make([]int, 0, len(l.Cells))
		for i, c := range l.Cells {
			if c > 0 {
				idx = append(idx, i)
			}
		}
		sort.SliceStable(idx, func(a, b int) bool { return l.Cells[idx[a]] > l.Cells[idx[b]] })
		ox, oz := m.Meta.ProjectPixelToWorld(0, 0)
		for _, i := range idx[:min(top, len(idx))] {
			cx, cz := i%l.CellsX, i/l.CellsX
			x0, z0 := ox+float64(cx)*m.Cell, oz+float64(cz)*m.Cell
			sumY := 0.0
			for _, e := range l.Events {
				if math.Floor((e.Pos[0]-ox)/m.Cell) == float64(cx) && math.Floor((e.Pos[2]-oz)/m.Cell) == float64(cz) {
					sumY += e.Pos[1]
				}
			}
			x, z := x0+m.Cell/2, z0+m.Cell/2
			px, py := m.Meta.ProjectWorldToPixel(x, z)
			l.Hotspots = append(l.Hotspots, Hotspot{
				Rank: len(l.Hotspots) + 1, X: x, Y: sumY / float64(l.Cells[i]), Z: z, PX: px, PY: py,
				Count: l.Cells[i], Density: float64(l.Cells[i]) / (m.Cell * m.Cell),
			})
		}
		return
	}
	n := m.Meta.ImageSize
	// Candidates are the pixels no neighbour beats, ties going to the earlier pixel in row-major order.
	var cand []int
	for y := range n {
		for x := range n {
			i := y*n + x
			v := l.Pix[i]
			if v <= 0 {
				continue
			}
			peak := true
			for dy := -1; dy <= 1 && peak; dy++ {
				for dx := -1; dx <= 1; dx++ {
					xx, yy := x+dx, y+dy
					if (dx == 0 && dy == 0) || xx < 0 || yy < 0 || xx >= n || yy >= n {
						continue
					}
					j := yy*n + xx
					if w := l.Pix[j]; w > v || (w == v && j < i) {
						peak = false
						break
					}
				}
			}
			if peak {
				cand = append(cand, i)
			}
		}
	}
	slices.SortStableFunc(cand, func(a, b int) int {
		switch {
		case l.Pix[a] > l.Pix[b]:
			return -1
		case l.Pix[a] < l.Pix[b]:
			return 1
		}
		return 0
	})
	// A peak closer than twice the radius to a stronger one belongs to it.
	sep := 2 * m.Radius
	area := m.Meta.MetersPerPixel * m.Meta.MetersPerPixel
	for _, i := range cand {
		if len(l.Hotspots) == top {
			break
		}
		px, py := float64(i%n)+0.5, float64(i/n)+0.5
		x, z := m.Meta.ProjectPixelToWorld(px, py)
		taken := false
		for _, h := range l.Hotspots {
			if dx, dz := h.X-x, h.Z-z; dx*dx+dz*dz < sep*sep {
				taken = true
				break
			}
		}
		if taken {
			continue
		}
		count, y := near(l.Events, x, z, sep)
		l.Hotspots = append(l.Hotspots, Hotspot{Rank: len(l.Hotspots) + 1, X: x, Y: y, Z: z, PX: px, PY: py, Count: count, Density: l.Pix[i] / area})
	}
}

// Scales returns the value each layer's pixels are divided by to colour them: its own peak (per-type) or the highest peak of all layers (global).
func (m *Map) Scales(normalize string) []float64 {
	out := make([]float64, len(m.Layers))
	top := 0.0
	for i, l := range m.Layers {
		for _, v := range l.Pix {
			out[i] = max(out[i], v)
		}
		top = max(top, out[i])
	}
	if normalize == NormalizeGlobal {
		for i := range out {
			out[i] = top
		}
	}
	return out
}
