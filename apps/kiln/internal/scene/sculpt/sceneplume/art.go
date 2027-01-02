package sceneplume

import "math"

// RGB is a linear colour.
type RGB = [3]float64

// Art is the colours of a plumage: Run from its first part to its last, and a colour for the tip, the edge, the shaft and the bars of every feather, nil for what follows from Run.
type Art struct {
	Run                   []RGB
	Tip, Edge, Shaft, Bar *RGB
	Bars                  int
}

// palette says how Run is spread: in steps over the parts of a wing or a fan, along each feather of a plume, or blended over the rows of a coat.
type palette struct {
	step, along bool
	// over is how far the vane's root is shaded, which sets each row off from the next.
	over float64
}

// Paint gives the feathers their colours.
func (p *Plumage) Paint(a Art) { p.art = a }

func blend(a, b RGB, t float64) RGB {
	for k := range a {
		a[k] = lerp(a[k], b[k], t)
	}
	return a
}

func (p *Plumage) run(t float64) RGB {
	run := p.art.Run
	if len(run) == 0 {
		return RGB{.5, .5, .5}
	}
	q := clamp(t, 0, 1) * float64(len(run)-1)
	if p.palette.step {
		return run[int(math.Round(q))]
	}
	k := min(int(q), max(len(run)-2, 0))
	if len(run) == 1 {
		return run[0]
	}
	return blend(run[k], run[k+1], q-float64(k))
}

// Beneath is the colour of what the feathers cover at q, and how much of its own it gives up for it, 1 under a feather and 0 away from them.
func (p *Plumage) Beneath(q Vec) (RGB, float64) {
	s := p.near(q)
	f := p.mesh.owner[s.tri]
	if f < 0 {
		return RGB{}, 0
	}
	reach := .25 * p.feathers[f].length
	if s.d2 >= reach*reach {
		return RGB{}, 0
	}
	return p.Color(q), 1 - smooth(.5*reach, reach, math.Sqrt(s.d2))
}

// Lie is the number of the feather at q from 1, or 0 on a wing's arm, how far q lies in under the feathers over it and how near it is to the feather's free edge, each from 0 to 1.
func (p *Plumage) Lie(q Vec) (id int, nest, rim float64) {
	n := p.near(q)
	f, s, _, t, top := p.place(n)
	if f == nil {
		return 0, 0, 0
	}
	id = int(p.mesh.owner[n.tri]) + 1
	if !top {
		return id, .7, 0
	}
	return id, 1 - smooth(.25, .7, s), smooth(.78, .97, max(math.Abs(t), smooth(.55, 1, s)*.98))
}

// Color is the colour at q.
func (p *Plumage) Color(q Vec) RGB {
	f, s, y, t, top := p.place(p.near(q))
	if f == nil {
		return p.run(0)
	}
	part := f.part
	if p.palette.along {
		part = s
	}
	c := p.run(part)
	base := c
	// The small feathers over the root of a wing or a tail have neither bars nor tips, and the primaries of a folded wing, of which a narrow strip shows, would be a jumble of them.
	plain := p.palette.step && f.part < .4 || p.fold != nil && f.part == 1
	if p.art.Bars > 0 && p.art.Bar != nil && !plain {
		// Bars is for the longest feathers; shorter ones have as many as fit at the same distance.
		// They lean less than the barbs, so that those of feathers side by side meet.
		x := (s - .2*math.Abs(y)/f.length) * max(math.Round(float64(p.art.Bars)*f.length/p.longest), 1)
		if p.fold != nil {
			// On a folded wing they run in rows across all of it, wherever the feathers begin.
			x = (f.behind + s*f.length - .2*math.Abs(y)) * float64(p.art.Bars) / p.longest
		}
		x -= math.Floor(x)
		c = blend(c, *p.art.Bar, smooth(.62, .69, x)*(1-smooth(.93, 1, x)))
	}
	if p.art.Tip != nil && !plain {
		from := 1 - clamp(1.2*f.half[1]/f.length, .05, .22)
		if p.Shape == "wing" && f.part == 1 {
			// A row of primaries shows nothing but their ends, which would make one broad patch.
			from = .7 + .3*from
		}
		c = blend(c, *p.art.Tip, smooth(from, from+.3*(1-from), f.leaves(s, .5*y)))
	}
	rim := smooth(.74, .96, max(math.Abs(t), smooth(.55, 1, s)*.98))
	light := .3*base[0] + .6*base[1] + .1*base[2]
	// A feather that melts into the coat loses its own tone towards its edge.
	shade := 1 + f.patch + f.tone*(1-f.soft*smooth(.3, 1, max(math.Abs(t), smooth(.35, 1, s))))
	if p.scale {
		// The root of a scale is darker, in the shade of the one before it, and so is the seam along its rim.
		shade *= lerp(.55, 1.12, smooth(.2, .75, s)) * (1 - .45*rim)
	}
	if !p.plate && !p.scale {
		// The barbs differ a little from one to the next, and the root lies in the shade of the feathers before it.
		if f.strip > 0 {
			// What shows of a primary of a folded wing is a strip along its outer edge, in the shade of the one over it on its other side.
			shade *= 1 - .6*smooth(.2, 1.1, (y+f.half[0])/f.strip)
		}
		barb := .07
		if p.fold != nil {
			barb = .03
		}
		shade *= 1 + barb*math.Sin(2*math.Pi*f.leaves(s, y)*f.length/f.pitch()) + .05*math.Sin(11*f.leaves(s, y)*f.length/f.pitch()/math.Pi+40*f.tone)
		shade *= 1 - .3*min(p.palette.over, 1)*(1-.7*f.soft)*(1-smooth(.15, .95, s))
		if !top {
			shade *= .92
		}
	}
	for k := range c {
		c[k] *= shade
	}
	switch {
	case p.art.Edge != nil:
		c = blend(c, *p.art.Edge, .85*rim)
	case !p.plate && !p.scale:
		c = blend(c, RGB{1, 1, 1}, .1*(1-f.soft)*rim*(1-light))
	}
	if r := f.shaftAt(s); math.Abs(y) < 1.3*r {
		k := 1 - smooth(.7*r, 1.3*r, math.Abs(y))
		if p.art.Shaft == nil {
			k *= 1 - .7*f.soft
		}
		switch {
		case p.art.Shaft != nil:
			c = blend(c, *p.art.Shaft, k)
		case p.plate, p.scale:
		case light < .25:
			c = blend(c, blend(base, RGB{.75, .7, .6}, .3), .4*k)
		default:
			c = blend(c, blend(base, RGB{}, .45), .4*k)
		}
	}
	for k := range c {
		c[k] = clamp(c[k], 0, 1)
	}
	return c
}
