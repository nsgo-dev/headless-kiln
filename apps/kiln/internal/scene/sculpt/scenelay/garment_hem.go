package scenelay

import "math"

// Hem is a turned edge Width wide, 0 for what suits the cloth.
type Hem struct{ Width float64 }

// hemmed works out how wide and how far over the cloth a hem lies.
func (p *plan) hemmed(h *Hem) error {
	if h == nil {
		return nil
	}
	if !(h.Width >= 0) || h.Width > .6*p.half {
		return &Error{Key: "hem", Index: -1, Msg: "a hem is up to a third of the body's width wide", Fix: "write hem: true for what suits the cloth, or a width in metres, such as 0.02"}
	}
	p.hemWide = h.Width
	if p.hemWide == 0 {
		p.hemWide = max(.15*p.half, 2*p.thick)
	}
	return nil
}

// Strip is the hem of a garment: a strip of its own that is turned over each edge of the cloth and lies on both of its faces, so that its border is an edge of the mesh, whatever colour it has.
type Strip struct {
	*Garment
	rise   float64
	lo, hi Vec
	bounds *pyramid
}

// Strip is the garment's hem, nil when it has none or no edge with room for one.
func (g *Garment) Strip() *Strip {
	if g.strip == nil {
		return nil
	}
	s := &Strip{Garment: g, rise: .4 * g.plan.thick}
	s.weigh()
	if s.lo[0] > s.hi[0] {
		return nil
	}
	return s
}

// sheet is the distance to the strip at a place h over the body, in from its edges by in and from every edge of the cloth by e; at is the height of the cloth's middle.
func (s *Strip) sheet(h, in, e, at float64) float64 {
	p := &s.plan
	half := p.thick/2 + s.rise
	r := .6 * half
	a := math.Abs(h-at) - half + r
	b := max(in-p.hemWide, -s.rise-min(in, e)) + r
	return min(max(a, b), 0) + math.Hypot(max(a, 0), max(b, 0)) - r
}

// distAt is the distance to the strip at a place on the lattice.
func (s *Strip) distAt(pl *place) float64 {
	p := &s.plan
	mid := p.ease + p.thick/2
	h, e, in := s.read(s.h, pl), s.read(s.e, pl), s.read(s.strip, pl)
	d := s.sheet(h, in, e, mid)
	if s.lap != nil {
		lap := s.read(s.lap, pl)
		d = min(d, s.sheet(h, min(in, lap), min(e, lap), mid+s.lapUp(lap)))
	}
	return d
}

func (s *Strip) weigh() {
	type bound struct{ lo, hi, steep []float32 }
	of := func(a []float32) (b bound) {
		if a != nil {
			b.lo, b.hi, b.steep = s.spans(a)
		}
		return b
	}
	h, e, in, lap := of(s.h), of(s.e), of(s.strip), of(s.lap)
	get := func(b bound, i int) (span, float64) {
		if b.lo == nil {
			return span{}, 0
		}
		return span{float64(b.lo[i]), float64(b.hi[i])}, float64(b.steep[i])
	}
	n := s.size()
	lo, hi, steep := make([]float32, n), make([]float32, n), make([]float32, n)
	p := &s.plan
	mid := p.ease + p.thick/2
	lapSlope := .95 * p.thick * 1.5 / (.55 * p.half)
	s.each(func(i, _, _, _ int) {
		hs, hk := get(h, i)
		es, ek := get(e, i)
		ns, nk := get(in, i)
		// The distance grows with the height over or under the middle, and is least inside the strip's run.
		of := func(in, e, at span) (float64, float64) {
			a := hs.minus(at).size()
			half := p.thick/2 + s.rise
			r := .6 * half
			box := func(a, b float64) float64 {
				a, b = a-half+r, b+r
				return min(max(a, b), 0) + math.Hypot(max(a, 0), max(b, 0)) - r
			}
			l, m := span{min(in.lo, e.lo), min(in.hi, e.hi)}, in
			return box(a.lo, max(m.lo-p.hemWide, -s.rise-l.hi)), box(a.hi, max(m.hi-p.hemWide, -s.rise-l.lo))
		}
		least, most := of(ns, es, span{mid, mid})
		slope := math.Hypot(hk, max(ek, nk))
		if s.lap != nil {
			ls, lk := get(lap, i)
			at := span{mid + s.lapUp(ls.hi), mid + s.lapUp(ls.lo)}
			a, b := of(span{min(ns.lo, ls.lo), min(ns.hi, ls.hi)}, span{min(es.lo, ls.lo), min(es.hi, ls.hi)}, at)
			least, most, slope = min(least, a), min(most, b), max(slope, math.Hypot(hk+lapSlope*lk, max(ek, nk, lk)))
		}
		lo[i], hi[i], steep[i] = below32(least), above32(most), above32(slope)
	})
	s.bounds = newPyramid(s.n, lo, hi, steep)
	s.lo, s.hi = Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for z := 1; z < s.n[2]-2; z++ {
		for y := 1; y < s.n[1]-2; y++ {
			for x := 1; x < s.n[0]-2; x++ {
				i := s.at(x, y, z)
				if lo[i] >= 0 {
					continue
				}
				pl, _ := s.find(add(s.node(x, y, z), Vec{s.cell / 2, s.cell / 2, s.cell / 2}))
				if s.distAt(&pl) > float64(steep[i])*s.cell*.8661 {
					continue
				}
				for k, v := range s.node(x, y, z) {
					s.lo[k], s.hi[k] = min(s.lo[k], v), max(s.hi[k], v+s.cell)
				}
			}
		}
	}
}

func (s *Strip) Dist(p Vec) float64 { return s.Under(p, math.Inf(1)) }

func (s *Strip) Under(p Vec, lose float64) float64 {
	box := boxDist(p, s.lo, s.hi)
	if box > lose {
		return box
	}
	pl, ok := s.find(p)
	if !ok {
		return max(box, 0)
	}
	d := s.distAt(&pl)
	if box > 0 {
		d = max(d, box)
	}
	return d
}

func (s *Strip) Interval(p Vec, r float64) (lo, hi float64) {
	return s.within(s.bounds, p, r, s.lo, s.hi, s.distAt)
}

func (s *Strip) Bounds() (lo, hi Vec) { return s.lo, s.hi }

func (s *Strip) Thickness() float64 { return s.plan.thick + 2*s.rise }

func (s *Strip) Thickened(min float64) Layer {
	if s.Thickness() >= min {
		return s
	}
	c := *s
	c.rise = (min - s.plan.thick) / 2
	c.weigh()
	return &c
}

func (s *Strip) Over(Solid) Layer { return s }

// Seam is how far in from the strip's own border p lies.
func (s *Strip) Seam(p Vec) Seam {
	out := s.Garment.Seam(p)
	out.Depth = -clear
	if pl, ok := s.find(p); ok {
		in := s.read(s.strip, &pl)
		if s.lap != nil {
			in = min(in, s.read(s.lap, &pl))
		}
		out.Depth = min(in+s.rise, s.plan.hemWide-in)
	}
	return out
}

// On is the strip of g, the garment it belongs to over another solid of the same shape.
func (s *Strip) On(g *Garment) *Strip {
	c := *s
	c.Garment = g
	return &c
}
