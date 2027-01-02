package sceneplume

import (
	"math"
)

// CoatBody is the body a plumage covers: its solid, the line through it from the head to the tail, and where no feather may grow.
type CoatBody struct {
	Solid Solid
	// Skin is the surface the feathers lie on where other parts are blended into the body, nil for its own.
	Skin  Solid
	Line  []Vec
	Reach float64
	// Capped is whether the line starts inside the body, as the one through a tube does, whose round end is to be covered too.
	Capped bool
	// Coated is whether another plumage lies on the body already, over whose edge this one goes.
	Coated bool
	// Blocked is whether another part of the sculpt is at p, Bare whether one is that no feather may touch, such as an eye, and Hidden whether something laid over the body covers it there, n being the way out.
	Blocked func(p Vec) bool
	Bare    func(p Vec) bool
	Hidden  func(p, n Vec) bool
	// Over is how high a folded wing stands over the place p of the body, and how much the plumage there lies over its edge instead of under it.
	Over func(p, n Vec) (high, share float64)
}

// most is the most feathers one plumage may have.
const most = 6000

// Coat lays contour feathers over a body in rows from its head to its tail, each row over the roots of the next.
func Coat(s *Spec, bodies []CoatBody, seed int64) (*Plumage, error) {
	if err := s.check("plumage"); err != nil {
		return nil, err
	}
	p := &Plumage{Shape: "plumage"}
	size := 0.0
	for k, b := range bodies {
		if b.Skin == nil {
			b.Skin = b.Solid
		}
		l, err := p.cover(s, b, seed+int64(1000003*k))
		if err != nil {
			return nil, err
		}
		size = max(size, l)
	}
	if len(p.feathers) == 0 {
		return nil, bad("range", "name the body with on, and give range and around a stretch of it that nothing else covers", "no feather found a place on the body")
	}
	p.palette = palette{over: .6}
	p.grown = func(by float64) (*Plumage, error) {
		larger := *s
		larger.grow = by
		return Coat(&larger, bodies, seed)
	}
	return p.ready(s, size)
}

func (p *Plumage) cover(s *Spec, b CoatBody, seed int64) (float64, error) {
	line := b.Line
	if b.Capped && len(line) > 1 {
		line = b.front()
	}
	line, total := even(line, 200)
	from, to := .02, .98
	if b.Capped {
		from = 0
	}
	if s.Range != nil {
		from, to = s.Range[0], s.Range[1]
	}
	size := vec2{.055 * total, .1 * total}
	if s.Size != nil {
		size = *s.Size
	}
	grow := max(s.grow, 1)
	size = vec2{size[0] * grow, size[1] * grow}
	wide, rough, lift := or(s.Width, .62), s.ruffle(), or(s.Lift, 1)
	step := .36
	if s.Count != nil {
		// Plates stand further apart, and lie on the body alone: another part goes through them.
		rough, step, b.Skin = .25*rough, .6, b.Solid
	}
	at := func(t float64) (Vec, Vec) {
		q := clamp(t, 0, 1) * float64(len(line)-1)
		k := min(int(q), len(line)-2)
		// The way along is that of a longer stretch, so that rows do not cross in a bend.
		lo, hi := line[max(k-6, 0)], line[min(k+7, len(line)-1)]
		return mix(line[k], line[k+1], q-float64(k)), unit(sub(hi, lo), Vec{0, 0, -1})
	}
	around := vec2{-math.Pi, math.Pi}
	if s.Around != nil {
		around = *s.Around
	}
	whole := around[1]-around[0] > 2*math.Pi-.01
	type rooted struct {
		p   Vec
		row int
	}
	var roots []rooted
	const rays = 96
	// ringAt is the ring of the body about the line at t, and how far round it each ray is.
	ringAt := func(t float64) (ring [rays + 1]Vec, run [rays + 1]float64, along Vec, ok bool) {
		c, along := at(t)
		top := off(Vec{0, 1, 0}, along, off(Vec{0, 0, 1}, along, Vec{1, 0, 0}))
		left := cross(top, along)
		if left[0] < 0 {
			left = mul(left, -1)
		}
		for i := range ring {
			sin, cos := math.Sincos(lerp(around[0], around[1], float64(i)/rays))
			d := add(mul(top, cos), mul(left, sin))
			r, hit := b.Solid.leave(c, d, b.Reach)
			if !hit {
				return ring, run, along, false
			}
			ring[i] = add(c, mul(d, r))
			if i > 0 {
				run[i] = run[i-1] + norm(sub(ring[i], ring[i-1]))
			}
		}
		return ring, run, along, true
	}
	var last [rays + 1]Vec
	row, laid, before := 0, false, from
	for t := from; t <= to+1e-9; row++ {
		u := clamp((t-from)/max(to-from, 1e-9), 0, 1)
		l := lerp(size[0], size[1], u)
		half := wide * l / 2
		ring, run, along, ok := ringAt(t)
		for laid && ok && t-before > .1*l/total {
			// Where the line bends the rows part on the outside, and another goes between them.
			apart := 0.0
			for i := range ring {
				apart = max(apart, norm(sub(ring[i], last[i])))
			}
			if apart < 1.25*step*l {
				break
			}
			t = (t + before) / 2
			ring, run, along, ok = ringAt(t)
		}
		before = t
		t += step * l / total
		if !ok || s.Count == nil && run[rays] < half {
			continue
		}
		last, laid = ring, true
		n := max(int(math.Round(run[rays]/(1.5*half))), 1)
		if whole {
			n = max(n, 5)
		}
		shift := .5 * float64(row&1)
		if s.Count != nil {
			// Plates in columns, each as broad as its share of the way round.
			n, shift = *s.Count, .5
			half = .53 * run[rays] / float64(n)
		}
		for j := range n + 1 {
			w := (float64(j) + shift) / float64(n)
			if w > 1 || whole && w > 1-1e-9 {
				continue
			}
			// Counted from the top both ways, so that both sides are alike.
			if whole {
				if w += .5; w >= 1 {
					w--
				}
			}
			want := clamp(w*run[rays]+.5*rough*half*(rnd(seed, row*997+j, 8)-.5), 0, run[rays])
			k := 1
			for k < rays && run[k] < want {
				k++
			}
			root := mix(ring[k-1], ring[k], clamp((want-run[k-1])/max(run[k]-run[k-1], 1e-12), 0, 1))
			crowded := false
			for q := len(roots) - 1; q >= 0 && !crowded; q-- {
				if roots[q].row < row-8 {
					break
				}
				crowded = roots[q].row < row && norm(sub(roots[q].p, root)) < .22*l
			}
			if crowded && s.Count == nil {
				continue
			}
			over := 0.0
			if b.Coated && !whole {
				// Side by side on one level, feathers of two coats would cut through each other.
				over = 3.2 * (1 - smooth(2*half, 5*half, min(want, run[rays]-want)))
			}
			f, grown := p.contour(s, b, root, along, l, half, u, lift, over, rough, seed, row*997+j)
			if !grown {
				continue
			}
			roots = append(roots, rooted{root, row})
			p.feathers = append(p.feathers, f)
			if len(p.feathers) > most {
				return 0, bad("size", "make size larger, or cover less with range and around", "the body would take more than the %d feathers kiln lays", most)
			}
		}
	}
	return size[1], nil
}

// front is the line with its first end moved on to just inside the surface. Its last one stays, since the last row reaches over the round end there.
func (b *CoatBody) front() []Vec {
	p := b.Line[0]
	d := unit(sub(p, b.Line[1]), Vec{0, 0, 1})
	r, hit := b.Solid.leave(p, d, b.Reach)
	if !hit {
		return b.Line
	}
	return append([]Vec{add(p, mul(d, .97*r))}, b.Line...)
}

// steps is how many stretches a contour feather bends in along its length.
const steps = 5

// contour lays one feather from root on along the body, which it hugs as far as its stiffness lets it, layers higher than its row asks for, or reports false where there is no place for it.
func (p *Plumage) contour(s *Spec, b CoatBody, root, along Vec, l, half, u, lift, layers, rough float64, seed int64, id int) (*feather, bool) {
	l *= 1 + .36*rough*(rnd(seed, id, 1)-.5)
	half *= 1 + .24*rough*(rnd(seed, id, 9)-.5)
	type station struct {
		p, side, up Vec
		drop        [2]float64
	}
	var st [steps + 1]station
	// The rows are not in step: a root is a little before or behind its own.
	root = add(root, mul(along, .3*rough*l*(rnd(seed, id, 10)-.5)))
	q, n := b.Skin.settle(root, Vec{0, 1, 0})
	dir := off(along, n, along)
	if yaw := .55 * rough * (rnd(seed, id, 2) - .5); yaw != 0 {
		sin, cos := math.Sincos(yaw)
		dir = add(mul(dir, cos), mul(cross(n, dir), sin))
	}
	if b.Over != nil {
		if _, share := b.Over(q, n); share >= .5 {
			if high, _ := b.Over(add(q, mul(dir, .7*l)), n); high > 0 {
				// Over the round edge of a wing neighbours part, and wider ones close the gaps.
				half *= 1.35
			}
		}
	}
	free := false
	const give = .32
	for k := range st {
		if k > 0 {
			next := add(q, mul(dir, l/steps))
			if !free {
				on, m := b.Skin.settle(next, n)
				to := unit(sub(on, q), dir)
				if dot(to, dir) < math.Cos(give) || norm(sub(on, next)) > .6*l/steps {
					// The body turns away faster than the feather bends.
					if dot(to, n) < 0 {
						to = unit(add(mul(dir, math.Cos(give)), mul(off(to, dir, mul(n, -1)), math.Sin(give))), dir)
					} else {
						to = dir
					}
					next = add(q, mul(to, l/steps))
					m, free = off(n, to, n), true
				} else {
					next = on
				}
				dir, n = to, m
			}
			q = next
			dir = off(dir, n, dir)
		}
		side := cross(n, dir)
		st[k] = station{p: q, side: side, up: n}
		if !free {
			for e, sign := range []float64{-1, 1} {
				w := half * min(1, .4+float64(k)/2)
				on, _ := b.Skin.settle(add(q, mul(side, sign*w)), n)
				st[k].drop[e] = clamp(dot(sub(on, q), n), -.8*w, .5*w) / (w * w)
			}
		} else {
			st[k].drop = st[k-1].drop
		}
	}
	mid := st[steps/2]
	if b.Blocked != nil && (b.Blocked(add(mid.p, mul(mid.up, .02*l))) || b.Blocked(add(st[1].p, mul(st[1].up, .02*l)))) {
		return nil, false
	}
	if b.Bare != nil {
		for k := range st {
			for _, x := range []float64{-.8 * half, 0, .8 * half} {
				if b.Bare(add(add(st[k].p, mul(st[k].side, x)), mul(st[k].up, .02*l))) {
					return nil, false
				}
			}
		}
	}
	lifted, over := b.lifts(half, func(k int) (at, side, up Vec) { return st[k].p, st[k].side, st[k].up })
	if b.Hidden != nil && !over {
		// A feather goes only where all of it lies under others.
		seen := false
		for k := range st {
			for _, x := range []float64{-half, 0, half} {
				seen = seen || !b.Hidden(add(st[k].p, mul(st[k].side, x)), st[k].up)
			}
		}
		if !seen {
			return nil, false
		}
	}
	clear := .02 * l * lift
	// A contour feather melts into the next: it lies close, has a soft edge and a tone of its own only in the middle, and the coat is lighter here and darker there over a few feathers.
	f := &feather{
		kind: contour, length: l, half: [2]float64{half, half}, tip: .55, blunt: 2, camber: .1 * half, thick: .45 * clear, lid: !free, soft: .6,
		part: u, tone: .3 * rough * (rnd(seed, id, 3) - .5), patch: .24 * rough * drift(seed, mul(root, 1/(3.2*l))),
	}
	if over {
		// It follows the round edge of the wing, and its lower side is seen there from the front.
		f.lid, f.arched = false, true
		lifted.ease(.45 * half / rideAt)
	}
	if .35*s.splits() > rnd(seed, id, 4) {
		f.cuts = []cut{{s: .6 + .25*rnd(seed, id, 5), side: int(2 * rnd(seed, id, 6)), deep: .5 + .3*rnd(seed, id, 7)}}
	}
	high := .5 * clear * float64(id&1)
	if f.broad = s.Count != nil && 2*half > l; f.broad {
		clear *= 1.6
		p.plank(f, b, half, func(k int) (Vec, Vec, Vec) { return st[k].p, st[k].side, st[k].up }, func(s float64) float64 { return clear*(.6+2.4*s+layers*smooth(0, .3, s)) + high })
		f.root = st[0].p
		return f, true
	}
	// The flat faces of the vane cut off the round of the body, which they stay above.
	for k := range st {
		sag := max(-st[k].drop[0], -st[k].drop[1], 0) * half * half / 4
		if k > 0 && k < steps {
			if turn := dot(unit(sub(st[k+1].p, st[k].p), Vec{}), st[k].up) - dot(unit(sub(st[k].p, st[k-1].p), Vec{}), st[k].up); turn < 0 {
				sag += -turn * steps * l / 64
			}
		}
		high = max(high, sag+.2*clear*float64(id&1))
	}
	f.at = func(s, y, z float64) Vec {
		x := clamp(s, 0, 1) * steps
		k := min(int(x), steps-1)
		a, c, t := &st[k], &st[k+1], x-float64(k)
		e := 0
		if y > 0 {
			e = 1
		}
		at, side, up := bent(st[max(k-1, 0)].p, a.p, c.p, st[min(k+2, steps)].p, t), unit(mix(a.side, c.side, t), a.side), unit(mix(a.up, c.up, t), a.up)
		// A feather lies on the next row at its tip, and under the one before it at its root.
		rise := clear*(.6+2.4*s+layers) + high
		if w := clamp(y/half, -1, 1)*rideAt + rideAt; over {
			rise += lifted.at(k, w, t)
		} else {
			// What goes in under a wing is pressed flat by it.
			rise *= 1 - .9*smooth(0, .05*l, lifted.at(k, w, t))
		}
		drop := lerp(a.drop[e], c.drop[e], t) * y * y
		return add(add(at, mul(side, y)), mul(up, rise+drop+z))
	}
	f.root = st[0].p
	return f, true
}

// rideAt is how many places the height of a wing under a feather is taken at from its middle to either edge.
const rideAt = 3

// rides is how high a folded wing stands over the body at each station of a feather, from one edge to the other.
type rides [steps + 1][2*rideAt + 1]float64

// at is the height t of the way from station k to the next, w places from the first edge.
func (r *rides) at(k int, w, t float64) float64 {
	j := min(int(w), 2*rideAt-1)
	return lerp(lerp(r[k][j], r[k][j+1], w-float64(j)), lerp(r[k+1][j], r[k+1][j+1], w-float64(j)), t)
}

// ease raises the low places next to high ones, so that a feather bends by no more than lim from one place to the next across it.
func (r *rides) ease(lim float64) {
	for k := range r {
		for j := 1; j < len(r[k]); j++ {
			r[k][j] = max(r[k][j], r[k][j-1]-lim)
		}
		for j := len(r[k]) - 2; j >= 0; j-- {
			r[k][j] = max(r[k][j], r[k][j+1]-lim)
		}
	}
}

// lifts is how high a folded wing stands over the body under a feather, and whether the feather grows where the plumage goes over the wing and meets it at all.
func (b *CoatBody) lifts(half float64, at func(k int) (at, side, up Vec)) (o rides, over bool) {
	if b.Over == nil {
		return o, false
	}
	belongs := false
	for k := range o {
		c, side, up := at(k)
		for e := range o[k] {
			h, share := b.Over(add(c, mul(side, half*(float64(e)/rideAt-1))), up)
			belongs = belongs || k == 0 && e == rideAt && share >= .5
			o[k][e] = h
			over = over || h > 0
		}
	}
	return o, over && belongs
}

// across is how many places a broad plate is laid on the body at from its middle to either edge.
const across = 4

// plank lays the broad plate f, whose middle runs through steps places, round the body: from each of them it walks over the skin to both edges. rise is how far off the skin it lies at a fraction of its length.
func (p *Plumage) plank(f *feather, b CoatBody, half float64, middle func(k int) (at, side, up Vec), rise func(s float64) float64) {
	var at, up [steps + 1][2*across + 1]Vec
	sag := 0.0
	for k := range at {
		c, side, n := middle(k)
		at[k][across], up[k][across] = c, n
		for _, sign := range []int{-1, 1} {
			q, m, d := c, n, mul(side, float64(sign))
			for j := 1; j <= across; j++ {
				q, m = b.Skin.settle(add(q, mul(d, half/across)), m)
				d = off(d, m, d)
				at[k][across+sign*j], up[k][across+sign*j] = q, m
			}
			sag = max(sag, dot(sub(c, q), n)/(4*across*across))
		}
	}
	f.at = func(s, y, z float64) Vec {
		x, w := clamp(s, 0, 1)*steps, clamp(y/half, -1, 1)*across+across
		k, j := min(int(x), steps-1), min(int(w), 2*across-1)
		t, u := x-float64(k), w-float64(j)
		// along is the column j of places at s.
		along := func(j int) Vec {
			j = min(max(j, 0), 2*across)
			return bent(at[max(k-1, 0)][j], at[k][j], at[k+1][j], at[min(k+2, steps)][j], t)
		}
		n := unit(mix(mix(up[k][j], up[k+1][j], t), mix(up[k][j+1], up[k+1][j+1], t), u), up[k][j])
		// Its edges come down to the body, so that no light falls in under them.
		down := 1 - .9*smooth(.55, 1, math.Abs(y)/half)
		return add(bent(along(j-1), along(j), along(j+1), along(j+2), u), mul(n, rise(s)*down+sag+z))
	}
}

// bent is the point t of the way from b to c on the smooth curve through a, b, c and d.
func bent(a, b, c, d Vec, t float64) Vec {
	var o Vec
	for k := range o {
		p, q := (c[k]-a[k])/2, (d[k]-b[k])/2
		u := 3*(c[k]-b[k]) - 2*p - q
		v := p + q - 2*(c[k]-b[k])
		o[k] = b[k] + float64(t*(p+float64(t*(u+float64(t*v)))))
	}
	return o
}

// drift is smooth noise from -1 to 1 at q, which changes over a length of about 1.
func drift(seed int64, q Vec) float64 {
	var cell [3]int
	var w Vec
	for k := range q {
		f := math.Floor(q[k])
		cell[k], w[k] = int(f), smooth(0, 1, q[k]-f)
	}
	sum := 0.0
	for c := range 8 {
		share, id := 1.0, 0
		for k := range 3 {
			bit := c >> k & 1
			if bit == 1 {
				share *= w[k]
			} else {
				share *= 1 - w[k]
			}
			id = id*8191 + cell[k] + bit
		}
		sum += share * (2*rnd(seed, id, 11) - 1)
	}
	return sum
}
