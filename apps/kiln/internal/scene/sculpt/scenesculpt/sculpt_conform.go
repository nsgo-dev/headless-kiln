package scenesculpt

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

// A conforming panel lies conform metres off the solid the primitives before it built, as cloth lies on a body: its outline still cuts the sheet where the panel's own (u, v) places it, flat or wrapped, but the sheet's offset n is the distance from that solid less conform, read from a grid of it sampled once over the panel's box, and only where the solid lies within the band of the wrap. So a rough wrap only has to come near the body, and the collar, sash or cuff drapes over shoulders, waist and leg however the body is shaped.

// Conform grid limits: the most samples along one side, and the margin beyond the panel's box the grid reaches, as a fraction of its largest side, so a body some way off the wrap still meets the sheet.
const (
	SculptConformMaxSide = 72
	SculptConformMargin  = 0.25
	// sculptConformBand is how far, as a fraction of the panel's largest wrap radius (or, flat, of its outline's largest extent), the solid may lie from the wrap and still carry the sheet, so a face or arm that the wrap's (u, v) also reaches stays bare.
	SculptConformBand = 0.3
)

// panelBody is the solid a conforming panel lies on, sampled in the panel's unscaled frame: values at the corners of cells cell wide from org, dims along each axis, in the frame's units (the distance in metres over the panel's scale).
type PanelBody struct {
	Org  [3]float64 `json:"-" yaml:"-" xml:"-"`
	Cell float64
	Dims [3]int
	Vals []float64 `json:"-" yaml:"-" xml:"-"`
	Gap  float64
	// band is how far off the wrap (or a flat panel's plane) the sheet may lie.
	Band float64 `json:"-" yaml:"-" xml:"-"`
	// inv scales the panel's distance so it changes by at most 1 per metre: the trilinear grid can change by up to √3 per metre where the outline's distance changes by 1, and the sheet's distance combines both.
	Inv float64 `json:"-" yaml:"-" xml:"-"`
}

// at is the solid's distance at q, trilinear in its grid; beyond the grid it is at least the distance to the grid's box, so the sheet ends at its faces.
func (b *PanelBody) At(q [3]float64) float64 {
	var g [3]float64
	var i [3]int
	var out float64
	for c := range 3 {
		g[c] = (q[c] - b.Org[c]) / b.Cell
		hi := float64(b.Dims[c] - 1)
		if g[c] < 0 {
			out += Sq(-g[c])
			g[c] = 0
		} else if g[c] > hi {
			out += Sq(g[c] - hi)
			g[c] = hi
		}
		i[c] = min(int(g[c]), b.Dims[c]-2)
		g[c] -= float64(i[c])
	}
	idx := func(x, y, z int) float64 { return b.Vals[(z*b.Dims[1]+y)*b.Dims[0]+x] }
	lerp := func(a, c, t float64) float64 { return a + (c-a)*t }
	x0, y0, z0 := i[0], i[1], i[2]
	c00 := lerp(idx(x0, y0, z0), idx(x0+1, y0, z0), g[0])
	c10 := lerp(idx(x0, y0+1, z0), idx(x0+1, y0+1, z0), g[0])
	c01 := lerp(idx(x0, y0, z0+1), idx(x0+1, y0, z0+1), g[0])
	c11 := lerp(idx(x0, y0+1, z0+1), idx(x0+1, y0+1, z0+1), g[0])
	v := lerp(lerp(c00, c10, g[1]), lerp(c01, c11, g[1]), g[2])
	if out > 0 {
		v = math.Max(v, math.Sqrt(out)*b.Cell+b.Gap)
	}
	return v
}

// world is the sculpt-space point of q in the unscaled frame of cp's panel.
func (cp *CompiledPrim) World(q [3]float64) [3]float64 {
	q = Scale3(q, cp.Panel.Scale)
	if cp.Rotated {
		q = RotateAbout(cp.Rot, [3]float64{}, q)
	}
	return scenecore1.Add3(cp.Pos, q)
}

// conformBounds sets the panel's box to the grid cells whose centre lies within reach of the sheet: inside the outline's band and the body's offset band, each widened by the cell's half-diagonal times the most either can change across it.
func (pn *compiledPanel) ConformBounds() bool {
	b := pn.Body
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	reach := pn.half + pn.stand() + pn.roll*2 + 2*math.Sqrt(3)*b.Cell
	// The outline is measured around the wrap at the radius of the meridian point, which can stretch it by up to the aspect's inverse.
	stretch := 2 / pn.Lip
	for z := range b.Dims[2] - 1 {
		for y := range b.Dims[1] - 1 {
			for x := range b.Dims[0] - 1 {
				q := [3]float64{b.Org[0] + (float64(x)+0.5)*b.Cell, b.Org[1] + (float64(y)+0.5)*b.Cell, b.Org[2] + (float64(z)+0.5)*b.Cell}
				if math.Abs(b.At(q)-b.Gap) > reach {
					continue
				}
				u, v, n := pn.Local(q)
				if math.Abs(n) > b.Band+stretch*reach || pn.outline(u, v) > stretch*reach {
					continue
				}
				for c := range 3 {
					lo[c] = math.Min(lo[c], q[c]-b.Cell)
					hi[c] = math.Max(hi[c], q[c]+b.Cell)
				}
			}
		}
	}
	if lo[0] > hi[0] {
		return false
	}
	pn.Lo, pn.Hi = lo, hi
	return true
}
