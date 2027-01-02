package scenelay

import "math"

// Fringe is what the maps draw on the solid at the edge of a ragged coat: the coat's own colour up to its edge, and beyond that crumbs which get fewer and smaller. The coat's mesh ends in triangles, which alone would show as a saw.
type Fringe struct {
	c *Coat
	// wide is how far beyond the edge the crumbs reach.
	wide   float64
	lo, hi Vec
}

// The form of a fringe, in thicknesses of its coat.
const (
	fringeWide = 1.9
	// fringeCrumb and fringeGrain are how far apart the large and the small crumbs lie, and fringeRise how high they stand.
	fringeCrumb, fringeGrain = .62, .24
	fringeRise               = .09
	// fringeSoft is how wide the edges of its colour are.
	fringeSoft = .03
)

// Fringe is the fringe of the coat, or nil for one with a clean edge.
func (c *Coat) Fringe() *Fringe {
	if c.ragged == 0 {
		return nil
	}
	f := &Fringe{c: c, wide: fringeWide * c.ragged * c.thickness, lo: c.lo, hi: c.hi}
	for k := range 3 {
		f.lo[k] -= f.wide
		f.hi[k] += f.wide
	}
	return f
}

// in is how far p lies inside the fringe, about in metres.
func (f *Fringe) in(p Vec) float64 {
	e := f.c.edge(p, f.c.within(p))
	switch {
	case e >= 0:
		return e + f.wide
	case e <= -f.wide:
		return e
	}
	t := f.c.thickness
	a := max(1+6*e/f.wide, crumb(mul(p, 1/(fringeCrumb*t)), f.c.seed+8), .8*crumb(mul(p, 1/(fringeGrain*t)), f.c.seed+9))
	return e + f.wide*a
}

// crumb is 1 in the middle of the largest crumbs of a field with a place for one in each unit, less in smaller ones, and 0 between them.
func crumb(p Vec, seed uint64) float64 {
	var i [3]int64
	for k := range 3 {
		i[k] = int64(math.Floor(p[k]))
	}
	best := 0.0
	for c := range 27 {
		at := [3]int64{i[0] + int64(c%3) - 1, i[1] + int64(c/3%3) - 1, i[2] + int64(c/9) - 1}
		h := mix(at[0], at[1], at[2], seed)
		d := 0.0
		for k := range 3 {
			o := float64(at[k]) + .5 + .8*(float64(h>>(16*k)&0xffff)/0x10000-.5) - p[k]
			d += float64(o * o)
		}
		size := float64(h>>48) / 0x10000
		best = max(best, size*(1-d/.36))
	}
	return best
}

func (f *Fringe) Dist(p Vec) float64 { return f.Under(p, math.Inf(1)) }

func (f *Fringe) Under(p Vec, lose float64) float64 {
	if far := boxDist(p, f.lo, f.hi); far > lose {
		return far
	}
	d := -f.in(p)
	if d < 0 {
		// What stands out of the solid within the coat's area, and is none of it, keeps its colour.
		d = max(d, f.c.height(p)-f.c.thickness)
	}
	return beyond(d, p, f.lo, f.hi)
}

func (f *Fringe) Interval(p Vec, r float64) (lo, hi float64) {
	in := f.c.inside(p, r)
	out := f.c.fray()
	return least(-(in.hi + out + f.wide), boxDist(p, f.lo, f.hi), r), most(max(-(in.lo-out), f.c.heights(p, r).hi-f.c.thickness), p, f.lo, f.hi, r)
}

func (f *Fringe) Bounds() (lo, hi Vec) { return f.lo, f.hi }

func (f *Fringe) Thickness() float64 { return fringeCrumb * f.c.thickness }

// Soft is how wide the edges of its colour are, in metres.
func (f *Fringe) Soft() float64 { return fringeSoft * f.c.thickness }

func (f *Fringe) Thickened(float64) Layer { return f }

func (f *Fringe) Ground(p Vec) Vec { return p }

func (f *Fringe) Over(s Solid) Layer { return f.c.Over(s).(*Coat).Fringe() }

func (f *Fringe) Seam(Vec) Seam { return Seam{} }

// Fine lifts the crumbs off the solid.
func (f *Fringe) Fine(p Vec, _ float64) Fine {
	return Fine{Height: fringeRise * f.c.thickness * smooth(2*f.in(p)/f.wide)}
}
