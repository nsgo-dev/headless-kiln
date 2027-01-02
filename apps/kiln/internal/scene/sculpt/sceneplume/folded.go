package sceneplume

import "math"

// foldedFrom is the fold from which a wing lies closed on the body, its feathers laid out as they show there, and below which its arm swings out with them.
const foldedFrom = .8

// closed is the outline of a folded wing in its sheet: u runs from the bend at its front to the tip of the longest primary and f from its upper to its lower edge.
type closed struct {
	l, front, down float64
}

// foldedLength is how long a folded wing is for the length it has when spread.
const foldedLength = .64

func (c *closed) edges(u float64) (top, bottom float64) {
	// The lower edge, that of the outermost primary, runs nearly straight from the breast to the tip, and the upper one falls towards it behind the tertials.
	top = curve(u, vec2{0, .055}, vec2{.03, .022}, vec2{.08, -.003}, vec2{.16, -.02}, vec2{.3, -.034}, vec2{.5, -.026}, vec2{.7, .002}, vec2{.86, .044}, vec2{1, .098})
	bottom = curve(u, vec2{0, .075}, vec2{.03, .112}, vec2{.08, .14}, vec2{.16, .163}, vec2{.3, .174}, vec2{.5, .164}, vec2{.75, .139}, vec2{1, .113})
	return top * c.l, bottom * c.l
}

func (c *closed) at(u, f float64) vec2 {
	top, bottom := c.edges(u)
	return vec2{c.down + lerp(top, bottom, f), c.front + u*foldedLength*c.l}
}

// place is the inverse of at.
func (c *closed) place(q vec2) (u, f float64) {
	u = (q[1] - c.front) / (foldedLength * c.l)
	top, bottom := c.edges(clamp(u, 0, 1))
	return u, (q[0] - c.down - top) / (bottom - top)
}

// flow is the way the feathers point at a place, along the outline but for the round front of it.
func (c *closed) flow(u, f float64) vec2 {
	u = clamp(u, .14, .96)
	p, q := c.at(u-.04, f), c.at(u+.04, f)
	d := vec2{q[0] - p[0], q[1] - p[1]}
	n := math.Hypot(d[0], d[1])
	return vec2{d[0] / n, d[1] / n}
}

// swell is how far the wing stands over the body at a place, where stack is the height of the feathers themselves: it falls off towards the edges, where the wing tucks into the plumage round it.
func (c *closed) swell(q vec2, stack float64) float64 {
	u, f := c.place(q)
	f = clamp(f, 0, 1)
	rim := smooth(-.02, .2, f) * smooth(-.02, .2, 1-f) * smooth(-.03, .12, u)
	rim = lerp(rim, 1, smooth(.5, .8, u))
	// In front of the long feathers' roots there are only small ones, and the bend of the wing lies flat.
	stack *= lerp(.2, 1, smooth(.02, .32, u))
	muscle := .012 * c.l * math.Sqrt(max(4*f*(1-f), 0)) * smooth(0, .15, u) * (1 - smooth(.3, .8, u))
	// The edges go in under the plumage round them, the bend at the front most of all.
	return rim*(.25*stack+muscle) + .75*stack*(.3+.7*rim) - .012*c.l*(2-rim-smooth(-.02, .13, u))
}

// Tucked is how far a folded wing stands over the place q of the body, whose way out is n, and how much the plumage of the body there belongs over it: wholly along the front of the wing and its upper edge, which a bird wears under the feathers of its breast and its shoulders, and not at all further in. It is for places beside the wing too.
func (p *Plumage) Tucked(q, n Vec) (high, share float64) {
	if p.fold == nil || dot(n, p.lies.n) < .1 {
		return 0, 0
	}
	d := sub(q, p.lies.org)
	u, f := p.fold.place(vec2{dot(d, p.lies.a), dot(d, p.lies.b)})
	front := 1 - smooth(.01, .07, u)
	upper := (1 - smooth(.06, .3, f)) * (1 - smooth(.45, .6, u))
	lower := (1 - smooth(.02, .2, 1-f)) * (1 - smooth(.25, .4, u))
	return p.lid.over(p, q) * dot(n, p.lies.n), max(front, upper, lower)
}

// closedWing lays a folded wing: the primaries with their tips one behind the other, over them the secondaries and tertials, the upper ones over the lower, and the coverts in rows from there to the bend of the wing.
func (p *Plumage) closedWing(s *Spec, at WingPlace, sh *sheet, front vec2, seed int64) {
	l := at.Length
	c := &closed{l: l, down: front[0], front: front[1]}
	p.fold, p.lies, p.lid = c, sh, &lid{}
	if at.Body != nil {
		sh.drape = 1
		lo, hi := vec2{c.down - .07*l, c.front - .04*l}, vec2{c.down + .22*l, c.front + (foldedLength+.04)*l}
		sh.lay(at.Body, lo, hi, 1.2*l, .004*l)
	}
	rough := s.ruffle()
	clear := .0024 * l * or(s.Lift, 1)
	thick := .5 * clear
	put := func(f *flight, z func(s float64) float64) {
		f.trail = vec2{-f.dir[1], f.dir[0]}
		f.thick = thick
		f.behind = f.root[1] - c.front
		f.at = func(s, y, dz float64) Vec {
			m := f.mid(s)
			q := vec2{m[0] + y*f.trail[0], m[1] + y*f.trail[1]}
			return sh.point(q[0], q[1], c.swell(q, z(s)+f.off-f.rollAt(s)*y)+dz)
		}
		// Near the rim the wing tucks in over less than the width of a feather.
		f.arched = f.arch() > .15*clear
		p.feathers = append(p.feathers, &f.feather)
	}
	// between is a feather from one place to another.
	between := func(a, b vec2, id int) *flight {
		d := vec2{b[0] - a[0], b[1] - a[1]}
		f := &flight{root: a}
		f.length = math.Hypot(d[0], d[1])
		turn := math.Atan2(d[1], d[0]) + .02*rough*(rnd(seed, id, 1)-.5)
		f.length *= 1 + .03*rough*(rnd(seed, id, 2)-.5)
		f.dir = polar(turn, 1)
		f.tone = .1 * rough * (rnd(seed, id, 3) - .5)
		f.kind = flightFeather
		if s.splits() > rnd(seed, id, 4) {
			f.cuts = []cut{{s: .62 + .28*rnd(seed, id, 5), side: 1, deep: .4 + .3*rnd(seed, id, 6)}}
		}
		return f
	}

	np, ns, nt := orInt(s.Primaries, 10), orInt(s.Secondaries, 12), orInt(s.Tertials, 3)
	pointed := or(s.Pointed, 0)
	for j := range np {
		t := float64(j) / float64(np-1)
		// The outer ones are longer and lie lower, next to the body, and the outer edge of each shows below the one before it all the way from the coverts.
		tip := lerp(.78-.05*pointed, 1, math.Pow(t, .9))
		f := between(c.at(.18, lerp(.58, .93, t)), c.at(tip, lerp(.66, .5, t)), 300+j)
		w := .03 * l * lerp(1, .8, t)
		f.half = [2]float64{.55 * w, w}
		f.tip, f.blunt, f.camber = .17, 1.9, .08*w
		f.part = 1
		f.strip = .0075 * l
		f.off = .7 * clear * float64(np-1-j)
		f.roll = [5]float64{.05, .05, .05, .05, .05}
		// Their ends lie on the plumage of the rump.
		put(f, func(s float64) float64 { return thick + clear*smooth(.4, .8, s) })
	}
	over := .7*clear*float64(np) + 1.5*clear

	var row []*flight
	for k := range nt + ns {
		f, part := (*flight)(nil), .8
		w := .5 * 1.9 * .2 * l / float64(max(ns, 8))
		if k < nt {
			t := (float64(k) + .5) / float64(nt)
			f, part = between(c.at(.15, lerp(.05, .14, t)), c.at(lerp(.66, .82, t), lerp(.09, .18, t)), 200+k), .6
			w *= 1.35
		} else {
			t := (float64(k-nt) + .5) / float64(ns)
			// They cover the upper half and a little more: below them lie the primaries.
			f = between(c.at(.15, lerp(.14, .62, t)), c.at(lerp(.87, .74, t), lerp(.18, .66, t)), 200+k)
		}
		f.half = [2]float64{.9 * w, w}
		f.tip, f.blunt, f.camber, f.lid = .1, 2.3, .1*w, true
		f.part = part
		f.trail = vec2{-f.dir[1], f.dir[0]}
		row = append(row, f)
	}
	lie(row, clear)
	for _, f := range row {
		put(f, func(float64) float64 { return over })
	}

	// Each row of coverts lies over the roots of the one behind it.
	type covert struct{ u, len, wide, part, z, rise float64 }
	rows := []covert{{.12, .14, .32, .45, over + 2.6*clear, .4}, {.095, .09, .46, .25, over + 4.6*clear, .6}}
	const small = 4
	for k := range small {
		t := float64(k) / (small - 1)
		rows = append(rows, covert{lerp(.08, 0, t), lerp(.08, .05, t), .66, .12 * (1 - t), over + (4.7-4.5*t)*clear, 5})
	}
	for k, r := range rows {
		top, bottom := c.edges(r.u)
		length := r.len * l
		w := .5 * r.wide * length
		n := max(int(math.Round((bottom-top)/(1.4*w))), 2)
		var out []*flight
		for j := range n + k&1 {
			f0 := (float64(j) + .5 - .5*float64(k&1)) / float64(n)
			id := 1000*(k+1) + j
			g := &flight{root: c.at(r.u, lerp(.02, .98, f0))}
			d := c.flow(r.u+.5*length/(foldedLength*l), f0)
			g.dir = polar(math.Atan2(d[1], d[0])+.1*rough*(rnd(seed, id, 1)-.5), 1)
			g.trail = vec2{-g.dir[1], g.dir[0]}
			g.length = length * (1 + .12*rough*(rnd(seed, id, 2)-.5))
			g.half, g.tip, g.blunt = [2]float64{.95 * w, w}, .42, 2.1
			g.camber, g.lid, g.soft = .14*w, true, .35
			g.part, g.tone = r.part, .12*rough*(rnd(seed, id, 3)-.5)
			if .5*s.splits() > rnd(seed, id, 4) {
				g.cuts = []cut{{s: .55 + .3*rnd(seed, id, 5), side: int(2 * rnd(seed, id, 7)), deep: .45 + .3*rnd(seed, id, 6)}}
			}
			out = append(out, g)
		}
		lie(out, .8*clear)
		for _, g := range out {
			g.off = 0
			put(g, func(s float64) float64 { return r.z + r.rise*clear*s })
		}
	}
}
