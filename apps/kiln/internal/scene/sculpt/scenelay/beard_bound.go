package scenelay

import "math"

// span is the values from lo to hi.
type span struct{ lo, hi float64 }

func (a span) plus(b span) span  { return span{a.lo + b.lo, a.hi + b.hi} }
func (a span) minus(b span) span { return span{a.lo - b.hi, a.hi - b.lo} }
func (a span) most(b span) span  { return span{max(a.lo, b.lo), max(a.hi, b.hi)} }

func (a span) times(b span) span {
	p, q, r, s := a.lo*b.lo, a.lo*b.hi, a.hi*b.lo, a.hi*b.hi
	return span{min(p, q, r, s), max(p, q, r, s)}
}

// rising is f over a when it never falls, and falling when it never rises.
func (a span) rising(f func(float64) float64) span  { return span{f(a.lo), f(a.hi)} }
func (a span) falling(f func(float64) float64) span { return span{f(a.hi), f(a.lo)} }

// size is the span of the magnitude.
func (a span) size() span {
	return span{max(a.lo, -a.hi, 0), max(math.Abs(a.lo), math.Abs(a.hi))}
}

// within is v give or take d, kept from lo to hi, where its value lies whatever d is.
func within(v, d, lo, hi float64) span { return span{max(v-d, lo), min(v+d, hi)} }

// joined is smax over k of two spans, which rises with both.
func (a span) joined(b span, k float64) span {
	return span{smax(a.lo, b.lo, k), smax(a.hi, b.hi, k)}
}

// around is what value, given at whole steps round a lock and straight between them, takes from step a to b.
func around(value func(i int) float64, a, b float64) span {
	at := func(x float64) float64 {
		i := math.Floor(x)
		v := value(int(i))
		return v + (value(int(i)+1)-v)*(x-i)
	}
	s := span{at(a), at(a)}
	add := func(v float64) { s.lo, s.hi = min(s.lo, v), max(s.hi, v) }
	add(at(b))
	for i := int(math.Floor(a)) + 1; float64(i) <= b; i++ {
		add(value(i))
	}
	return s
}

// Interval follows Dist with the span of each of its terms over the ball. No one slope would do: where the line turns sharply, in the grooves of many narrow tufts and close to the axis the distance changes several times as fast as a point moves, for most beards 4 to 15 times.
func (b *Beard) Interval(p Vec, r float64) (lo, hi float64) {
	box := boxDist(p, b.lo, b.hi)
	size := norm(sub(b.hi, b.lo))
	if box > r+size/2 {
		return box - r, 2*box + 8*size + 2*r
	}
	var d span
	for k := range b.locks {
		e := b.lockSpan(&b.locks[k], p, r)
		if k == 0 {
			d = e
		} else {
			d = span{-smax(-d.lo, -e.lo, 2*b.thickness), -smax(-d.hi, -e.hi, 2*b.thickness)}
		}
	}
	// A hair for the rounding of sums done in another order.
	const hair = 1e-9
	lo, hi = min(d.lo, 6*b.thickness), min(d.hi, 6*b.thickness)
	return least(lo, box, r) - hair, most(hi, p, b.lo, b.hi, r) + hair
}

// lockSpan is the span of the lock's distance within r of p.
func (b *Beard) lockSpan(l *lock, p Vec, r float64) span {
	th := b.thickness
	h := b.hair(l, p)
	s := dot(sub(p, l.root), l.axis)
	rho := span{max(h.rho-r, 0), h.rho + r}
	// The ball's half angle about the axis, in steps.
	wide := float64(lockSteps) / 2
	if r < h.rho {
		wide = min(wide, math.Asin(r/h.rho)/(2*math.Pi)*lockSteps+1e-9)
	}
	wrap := func(i int) int { return (i%lockSteps + lockSteps) % lockSteps }
	from, to := h.step-wide, h.step+wide
	out := around(func(i int) float64 { return l.out[wrap(i)] }, from, to)
	slant := around(func(i int) float64 { return l.out[wrap(i+1)] - l.out[wrap(i-1)] }, from, to).size()
	start := around(func(i int) float64 { return l.from[wrap(i)] }, from, to)
	start = start.times(span{smooth(rho.lo / (.6 * out.hi)), smooth(rho.hi / (.6 * out.lo))})

	along := span{s - r, s + r}.minus(start)
	run := span{l.length - start.hi, l.length - start.lo}
	t := along.times(span{1 / run.hi, 1 / run.lo})
	shape := t.falling(func(t float64) float64 {
		if t >= 1 {
			return 0
		}
		return 1 - math.Pow(max(t, 0), b.fullness)
	})
	steep := t.rising(func(t float64) float64 { return b.fullness * math.Pow(clamp01(t), b.fullness-1) })
	radius := out.times(shape)
	drop := out.times(steep).times(span{1 / run.hi, 1 / run.lo})
	base := rho.most(radius).most(out.times(span{.3, .3}))
	turn := slant.times(shape).times(span{lockSteps / (4 * math.Pi) / base.hi, lockSteps / (4 * math.Pi) / base.lo})
	scale := span{1 / math.Sqrt(1+drop.hi*drop.hi+turn.hi*turn.hi), 1 / math.Sqrt(1+drop.lo*drop.lo+turn.lo*turn.lo)}

	moved := l.moved(h.step, wide)
	stands := b.standSpan(l, &h, along, t, radius, out, rho, max(t.hi-h.t, h.t-t.lo), moved)
	past := t.times(span{l.length, l.length}).minus(span{l.length, l.length})
	off := rho.minus(radius).times(scale).most(past)
	e := rho.minus(radius).minus(stands).times(scale).most(past.minus(stands.times(scale))).most(span{-3 * th, -3 * th})
	above := span{-along.hi, -along.lo}
	e = e.joined(above, th)

	face := above.most(off.minus(span{jut * th, jut * th}))
	if face.lo >= e.hi+th {
		return e
	}
	in := min(h.at, 1-h.at)
	if h.at > 1 {
		in = -min(h.at-1, l.turns-h.at)
	}
	on := span{in - moved, in + moved}.rising(func(in float64) float64 { return smooth((in + .02) / .09) })
	on = on.times(t.falling(func(t float64) float64 { return 1 - smooth((t-.45)/.35) }))
	sunk := span{1.5 * th, 1.5 * th}
	lie := stands.plus(sunk).times(on).minus(sunk)
	over := b.height(p)
	face = face.most(span{over - slack*r, over + slack*r}.minus(lie))
	return span{-smax(-e.lo, -face.lo, th), -smax(-e.hi, -face.hi, th)}
}

// moved is the farthest the place along the line gets from that at step within wide steps of it.
func (l *lock) moved(step, wide float64) float64 {
	if wide >= lockSteps/2 {
		return l.turns
	}
	rise := func(i int) float64 {
		i = (i%lockSteps + lockSteps) % lockSteps
		d := l.at[(i+1)%lockSteps] - l.at[i]
		if d > l.turns/2 {
			return d - l.turns
		} else if d < -l.turns/2 {
			return d + l.turns
		}
		return d
	}
	far, sum := 0.0, 0.0
	for x, end := step, step+wide; x < end; {
		next := min(math.Floor(x)+1, end)
		sum += rise(int(math.Floor(x))) * (next - x)
		x, far = next, max(far, math.Abs(sum))
	}
	sum = 0
	for x, end := step, step-wide; x > end; {
		next := max(math.Ceil(x)-1, end)
		sum -= rise(int(math.Ceil(x))-1) * (x - next)
		x, far = next, max(far, math.Abs(sum))
	}
	return far
}

// standSpan is the span of how far the hair stands over the outline, puff and relief, where h is the ball's middle, from which the share of the way changes by up to share and the place along the line by up to moved.
func (b *Beard) standSpan(l *lock, h *hair, along, t, radius, out, rho span, share, moved float64) span {
	th := b.thickness
	// How far the place among the tufts gets, by the slopes of the waves they wander in.
	tufts := moved/l.turns*(l.total+2*math.Pi*(3*.22+5*.1+2*.42+5*.12)) + share*(3*(.42+.12)+3.4*.42+8*.12)
	g, n := groove(h.tuft, l.total)
	_, between := groove(h.tuft+.5, l.total)
	strand, _ := groove(3*h.tuft+.35*math.Sin(5*h.t+float64(n))*(1-g), 3*l.total)
	lean := math.Pi * tufts
	own := within(.5*th*(hash(n, b.seed)-.5)*(1-g), .25*th*lean, -.25*th, .25*th)
	own = own.times(t.falling(func(t float64) float64 { return clamp01(4 * (1 - t)) }))
	deep := within(g*(.35+.65*hash(between, b.seed+3)), lean, 0, 1)
	fine := within(strand, math.Pi*(3*tufts+.35*(5*share+lean)), 0, 1)
	wide := .42 * 2 * math.Pi / l.total
	cut := radius.rising(func(r float64) float64 { return min(wide*r, .9*th) })
	relief := own.minus(cut.times(deep.plus(fine.times(span{.1, .1}))))
	edge := span{smooth(2*rho.lo/max(radius.hi, .3*out.hi) - 1), smooth(2*rho.hi/max(radius.lo, .3*out.lo) - 1)}
	relief = relief.times(edge.times(along.rising(func(s float64) float64 { return smooth(s / (1.5 * th)) })))
	puff := along.rising(func(s float64) float64 { return th * smooth(s/(2.2*th)) })
	puff = puff.times(t.falling(func(t float64) float64 { t = clamp01(t); return 1 - t*t*t }))
	return puff.plus(relief)
}
