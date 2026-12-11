package scene

import (
	"math"
	"sync"
)

// A conforming panel lies conform metres off the solid the primitives before it built, as cloth lies on a body: its outline still cuts the sheet where the panel's own (u, v) places it, flat or wrapped, but the sheet's offset n is the distance from that solid less conform, read from a grid of it sampled once over the panel's box, and only where the solid lies within the band of the wrap. So a rough wrap only has to come near the body, and the collar, sash or cuff drapes over shoulders, waist and leg however the body is shaped.

// Conform grid limits: the most samples along one side, and the margin beyond the panel's box the grid reaches, as a fraction of its largest side, so a body some way off the wrap still meets the sheet.
const (
	sculptConformMaxSide = 72
	sculptConformMargin  = 0.25
	// sculptConformBand is how far, as a fraction of the panel's largest wrap radius (or, flat, of its outline's largest extent), the solid may lie from the wrap and still carry the sheet, so a face or arm that the wrap's (u, v) also reaches stays bare.
	sculptConformBand = 0.3
)

// panelBody is the solid a conforming panel lies on, sampled in the panel's unscaled frame: values at the corners of cells cell wide from org, dims along each axis, in the frame's units (the distance in metres over the panel's scale).
type panelBody struct {
	org  [3]float64
	cell float64
	dims [3]int
	vals []float64
	gap  float64
	// band is how far off the wrap (or a flat panel's plane) the sheet may lie.
	band float64
	// inv scales the panel's distance so it changes by at most 1 per metre: the trilinear grid can change by up to √3 per metre where the outline's distance changes by 1, and the sheet's distance combines both.
	inv float64
}

// at is the solid's distance at q, trilinear in its grid; beyond the grid it is at least the distance to the grid's box, so the sheet ends at its faces.
func (b *panelBody) at(q [3]float64) float64 {
	var g [3]float64
	var i [3]int
	var out float64
	for c := range 3 {
		g[c] = (q[c] - b.org[c]) / b.cell
		hi := float64(b.dims[c] - 1)
		if g[c] < 0 {
			out += sq(-g[c])
			g[c] = 0
		} else if g[c] > hi {
			out += sq(g[c] - hi)
			g[c] = hi
		}
		i[c] = min(int(g[c]), b.dims[c]-2)
		g[c] -= float64(i[c])
	}
	idx := func(x, y, z int) float64 { return b.vals[(z*b.dims[1]+y)*b.dims[0]+x] }
	lerp := func(a, c, t float64) float64 { return a + (c-a)*t }
	x0, y0, z0 := i[0], i[1], i[2]
	c00 := lerp(idx(x0, y0, z0), idx(x0+1, y0, z0), g[0])
	c10 := lerp(idx(x0, y0+1, z0), idx(x0+1, y0+1, z0), g[0])
	c01 := lerp(idx(x0, y0, z0+1), idx(x0+1, y0, z0+1), g[0])
	c11 := lerp(idx(x0, y0+1, z0+1), idx(x0+1, y0+1, z0+1), g[0])
	v := lerp(lerp(c00, c10, g[1]), lerp(c01, c11, g[1]), g[2])
	if out > 0 {
		v = math.Max(v, math.Sqrt(out)*b.cell+b.gap)
	}
	return v
}

// conformPanel samples the solid before cp (through snapper's target, the main solid without detail) over cp's panel's box widened by the margin, then shrinks the box to the cells the sheet can reach.
func conformPanel(cp *compiledPrim, snapper *snapContext, field string, gap float64) error {
	if err := checkFinite(field, gap); err != nil {
		return err
	}
	t, err := snapper.target(&resolvedSnap{field: field, to: -1})
	if err != nil {
		return err
	}
	pn := cp.panel
	var span float64
	for c := range 3 {
		span = math.Max(span, pn.hi[c]-pn.lo[c])
	}
	margin := sculptConformMargin*span + math.Abs(gap)/pn.scale
	b := &panelBody{cell: (span + 2*margin) / (sculptConformMaxSide - 1), gap: gap / pn.scale, inv: 1 / math.Sqrt(1+3*sq(pn.lip))}
	for _, w := range pn.wrap {
		b.band = math.Max(b.band, w[0])
	}
	if pn.wrap == nil {
		for _, c := range pn.poly {
			b.band = math.Max(b.band, math.Max(math.Abs(c[0]), math.Abs(c[1])))
		}
	}
	b.band = sculptConformBand*b.band + math.Abs(gap)/pn.scale
	for c := range 3 {
		b.org[c] = pn.lo[c] - margin
		b.dims[c] = max(2, int(math.Ceil((pn.hi[c]-pn.lo[c]+2*margin)/b.cell))+1)
	}
	b.vals = make([]float64, b.dims[0]*b.dims[1]*b.dims[2])
	// Each z slice is its own goroutine's, writing only its own samples, so the grid is the same however they are scheduled.
	var wg sync.WaitGroup
	for z := range b.dims[2] {
		wg.Go(func() {
			for y := range b.dims[1] {
				for x := range b.dims[0] {
					q := [3]float64{b.org[0] + float64(x)*b.cell, b.org[1] + float64(y)*b.cell, b.org[2] + float64(z)*b.cell}
					b.vals[(z*b.dims[1]+y)*b.dims[0]+x] = t.sdf(cp.world(q)) / pn.scale
				}
			}
		})
	}
	wg.Wait()
	pn.body = b
	if !pn.conformBounds() {
		return sculptFieldErrFix(field, "move the panel's pos or wrap onto the body, or change conform", "the sheet %v m off the solid built so far never meets the panel's outline", gap)
	}
	return nil
}

// world is the sculpt-space point of q in the unscaled frame of cp's panel.
func (cp *compiledPrim) world(q [3]float64) [3]float64 {
	q = scale3(q, cp.panel.scale)
	if cp.rotated {
		q = rotateAbout(cp.rot, [3]float64{}, q)
	}
	return add3(cp.pos, q)
}

// conformBounds sets the panel's box to the grid cells whose centre lies within reach of the sheet: inside the outline's band and the body's offset band, each widened by the cell's half-diagonal times the most either can change across it.
func (pn *compiledPanel) conformBounds() bool {
	b := pn.body
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	reach := pn.half + pn.roll*2 + 2*math.Sqrt(3)*b.cell
	// The outline is measured around the wrap at the radius of the meridian point, which can stretch it by up to the aspect's inverse.
	stretch := 2 / pn.lip
	for z := range b.dims[2] - 1 {
		for y := range b.dims[1] - 1 {
			for x := range b.dims[0] - 1 {
				q := [3]float64{b.org[0] + (float64(x)+0.5)*b.cell, b.org[1] + (float64(y)+0.5)*b.cell, b.org[2] + (float64(z)+0.5)*b.cell}
				if math.Abs(b.at(q)-b.gap) > reach {
					continue
				}
				u, v, n := pn.local(q)
				if math.Abs(n) > b.band+stretch*reach || pn.outline(u, v) > stretch*reach {
					continue
				}
				for c := range 3 {
					lo[c] = math.Min(lo[c], q[c]-b.cell)
					hi[c] = math.Max(hi[c], q[c]+b.cell)
				}
			}
		}
	}
	if lo[0] > hi[0] {
		return false
	}
	pn.lo, pn.hi = lo, hi
	return true
}
