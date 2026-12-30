package sceneclothedit2

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// primDetail is primitive cp's detail displacement of its own distance d at (x, y, z), or d when the field evaluates no detail.
func (f *SculptField) primDetail(cp *scenesculpt.CompiledPrim, d, x, y, z float64) float64 {
	if cp.Detail == nil || f.noDetail {
		return d
	}
	return cp.Detail.Displace(d, x, y, z, f.NormalLayers)
}

// losesAbove is the distance above which an operand joined to the solid d by op over at most k leaves it exactly as it is: +Inf for an intersect, which such an operand changes.
func losesAbove(d float64, op string, k float64) float64 {
	switch op {
	case "subtract":
		d = -d
	case "intersect":
		return math.Inf(1)
	}
	d += scenesculpt.SminTerm(k)
	return d + scenesculpt.SculptMargin(d)
}

// detailLoses reports whether the distance d stays above lose however far the detail c moves it, so evaluating c is wasted.
func (f *SculptField) detailLoses(c *scenesculpt.CompiledDetail, d, lose float64) bool {
	return c != nil && d-c.MaxReach(f.NormalLayers) > lose
}

// detailReach is how far primitive cp's detail can move its surface in the ball of radius r about (x, y, z) or, when it mirrors, about the reflected centre (mx, my, mz): the wider of the two, which widens the hard union of both halves' intervals.
func (f *SculptField) detailReach(cp *scenesculpt.CompiledPrim, x, y, z, mx, my, mz, r float64) float64 {
	if cp.Detail == nil || f.noDetail {
		return 0
	}
	a := cp.Detail.Reach(x, y, z, r, f.NormalLayers)
	if cp.MirrorAxis != "" {
		a = max(a, cp.Detail.Reach(mx, my, mz, r, f.NormalLayers))
	}
	return a
}

// groupDetail is group g's detail displacement of its folded field gd at (x, y, z), or gd when the field evaluates no detail.
func (f *SculptField) groupDetail(g *scenesculpt.CompiledGroup, gd, x, y, z float64) float64 {
	if g.Detail == nil || f.noDetail {
		return gd
	}
	return g.Detail.Displace(gd, x, y, z, f.NormalLayers)
}

// groupDetailReach is how far group g's detail can move its surface in the ball of radius r about (x, y, z).
func (f *SculptField) groupDetailReach(g *scenesculpt.CompiledGroup, x, y, z, r float64) float64 {
	if g.Detail == nil || f.noDetail {
		return 0
	}
	return g.Detail.Reach(x, y, z, r, f.NormalLayers)
}

// docDetail is the document's detail displacement of the folded field d at (x, y, z), or d when the field evaluates no detail.
func (f *SculptField) docDetail(d, x, y, z float64) float64 {
	if f.Detail == nil || f.noDetail {
		return d
	}
	return f.Detail.Displace(d, x, y, z, f.NormalLayers)
}

// docDetailReach is how far the document's detail can move the surface in the ball of radius r about (x, y, z).
func (f *SculptField) docDetailReach(x, y, z, r float64) float64 {
	if f.Detail == nil || f.noDetail {
		return 0
	}
	return f.Detail.Reach(x, y, z, r, f.NormalLayers)
}

// eachDetail calls fn for every compiled detail of the field's document, primitives and groups.
func (f *SculptField) eachDetail(fn func(c *scenesculpt.CompiledDetail)) {
	if f.Detail != nil {
		fn(f.Detail)
	}
	for i := range f.Prims {
		if c := f.Prims[i].Detail; c != nil {
			fn(c)
		}
	}
	for g := range f.Groups {
		if c := f.Groups[g].Detail; c != nil {
			fn(c)
		}
	}
}

// HasNormalLayers reports whether the document or any primitive or group has a `layer: normal` detail layer, which only a baked normal map carries.
func (f *SculptField) HasNormalLayers() bool {
	has := false
	f.eachDetail(func(c *scenesculpt.CompiledDetail) {
		for i := range c.Layers {
			has = has || c.Layers[i].Normal
		}
	})
	return has
}

// finestDetail is the smallest wavelength of any detail layer in sculpt units, its finest octave's, or +Inf without detail.
func (f *SculptField) FinestDetail() float64 {
	m := math.Inf(1)
	f.eachDetail(func(c *scenesculpt.CompiledDetail) {
		for i := range c.Layers {
			l := &c.Layers[i]
			lac := l.Lacunarity
			if lac == 0 {
				lac = 2
			}
			m = min(m, l.Scale*c.S/math.Pow(lac, float64(l.Octaves-1)))
		}
	})
	return m
}

// Lipschitz bounds how fast the field's distance changes per metre, taking every primitive's own distance to change by at most 1 as the samplers do: 1 plus the steepest primitive's detail, the steepest group's detail and the document's detail, which a smooth or hard union, subtraction or intersection of operands never exceeds; a sharpWith seam, whose blend radius follows its neighbours' distances, can add up to 3/4 of that. It is 1 for a field without detail or seams.
func (f *SculptField) Lipschitz() float64 {
	if f.noDetail {
		return 1
	}
	var ps, gs float64
	pairs := false
	for i := range f.Prims {
		if c := f.Prims[i].Detail; c != nil {
			ps = max(ps, c.Slope(f.NormalLayers))
		}
		pairs = pairs || len(f.Prims[i].Pairs) > 0
	}
	for g := range f.Groups {
		if c := f.Groups[g].Detail; c != nil {
			gs = max(gs, c.Slope(f.NormalLayers))
		}
	}
	l := 1 + ps + gs
	if f.Detail != nil {
		l += f.Detail.Slope(f.NormalLayers)
	}
	if pairs {
		l *= 1.75
	}
	return l
}
