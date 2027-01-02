package sceneplume

import (
	"math"
	"slices"
)

// Crystals is the shape of the crystals that grow on a body. They are no feathers, but lie on a body and bring their own mesh as those do.
const Crystals = "crystals"

// Druse is how crystals grow over a body: Length is how far the longest stands out, At and Radius the stretch of the body they grow on, all of it when At is nil, and Dir the way they lean towards, nil for straight out. Least is the shortest as a share of the longest, leastCrystal when it is 0, and Most the most triangles they have, mostFacets when it is 0.
type Druse struct {
	Length float64
	At     *Vec
	Radius float64
	Dir    *Vec
	Least  float64
	Most   int
}

// DruseBody is a solid that crystals grow on, within Lo and Hi. Blocked and Bare are as those of CoatBody.
type DruseBody struct {
	Solid   Solid
	Lo, Hi  Vec
	Blocked func(p Vec) bool
	Bare    func(p Vec) bool
}

const (
	// mostFacets is the most triangles of one druse.
	mostFacets = 20000
	// plain is the length, as a share of the longest, below which a point has three faces instead of six.
	plain = 0.35
	// leastCrystal is how long the shortest crystal is, as a share of the longest.
	leastCrystal = 0.1
	// leanMost is the most a crystal leans away from straight out, in radians.
	leanMost = math.Pi / 6
	// druseRays is how many places on the body are looked at.
	druseRays = 12000
)

// crystal is one of them: a prism of six uneven faces along axes[2] from root on, cut to a point. long is its length from the root, half the mean distance of its faces from its middle line and planes what bounds it.
type crystal struct {
	root   Vec
	axes   [3]Vec
	long   float64
	half   float64
	planes []plane
	seed   uint64
}

// plane holds what lies at most d along n, in the crystal's own axes from its root.
type plane struct {
	n Vec
	d float64
}

// Grow lays crystals over bodies: few large ones, set apart, and ever more of the smaller sizes in what is left between them.
func Grow(d Druse, bodies []DruseBody, seed int64) (*Plumage, error) { return grow(d, bodies, seed, 1) }

func grow(d Druse, bodies []DruseBody, seed int64, by float64) (*Plumage, error) {
	type place struct {
		p, n Vec
		// gap is how far off the nearest crystal stands.
		gap  float64
		body int
		// out is how far towards the border of the clump it lies, from 0 in its inner part to 1 there and more beyond.
		out float64
		// not is the crystal that did not fit here, counted from 1.
		not int
	}
	var places []place
	area, whole := 0.0, 0.0
	// aim is the ball the rays at body b go through.
	aim := func(b *DruseBody) (Vec, float64) {
		if d.At != nil {
			return *d.At, stray * d.Radius
		}
		return mix(b.Lo, b.Hi, .5), .5 * norm(sub(b.Hi, b.Lo))
	}
	for k := range bodies {
		_, r := aim(&bodies[k])
		whole += r * r
	}
	// low is where each body's surface ends below, which a cut may have raised.
	low := make([]float64, len(bodies))
	for k := range bodies {
		b := &bodies[k]
		c, r := aim(b)
		low[k] = math.Inf(1)
		far := norm(sub(b.Hi, b.Lo)) + norm(sub(c, mix(b.Lo, b.Hi, .5)))
		n := int(druseRays * r * r / whole)
		for i := range n {
			// Lines that go every way alike through the ball meet each stretch of a surface in it as often as it is large.
			z, a := 2*rnd(seed, i, 101+k)-1, 2*math.Pi*rnd(seed, i, 201+k)
			flat := math.Sqrt(max(0, 1-float64(z*z)))
			way := Vec{flat * math.Cos(a), z, flat * math.Sin(a)}
			u := off(Vec{0, 1, 0}, way, off(Vec{1, 0, 0}, way, Vec{0, 0, 1}))
			s, e := r*math.Sqrt(rnd(seed, i, 301+k)), 2*math.Pi*rnd(seed, i, 401+k)
			from := add(add(c, add(mul(u, s*math.Cos(e)), mul(cross(way, u), s*math.Sin(e)))), mul(way, -far))
			p, hit := b.Solid.enter(from, way, 2*far)
			if !hit {
				continue
			}
			p, out := b.Solid.settle(p, mul(way, -1))
			low[k] = min(low[k], p[1])
			border := 0.0
			if d.At != nil {
				if border = d.border(p, seed); border > 1 && (norm(sub(p, c)) > r || rnd(seed, i, 501+k) > .04) {
					continue
				}
			}
			if border < 1 {
				area += 4 * math.Pi * r * r / float64(n)
			}
			if b.Blocked != nil && b.Blocked(add(p, mul(out, .05*d.Length))) || b.Bare != nil && b.Bare(p) {
				continue
			}
			places = append(places, place{p: p, n: out, gap: math.Inf(1), body: k, out: border})
		}
	}
	if d.At != nil {
		for k := range bodies {
			low[k] = bodies[k].foot()
		}
	}
	p := &Plumage{Shape: Crystals, size: d.Length}
	// Of the largest there are as many as the body has room for, and the length falls with the number of those before.
	few := max(area/(2.5*d.Length*d.Length*by), 1)
	least := leastCrystal
	if d.Least > 0 {
		least = d.Least
	}
	least = min(least*by, .8)
	// Crystals by times as large fill a budget that is smaller by as much as they are seen better.
	facets, most := 0, d.Most
	if most <= 0 {
		most = mostFacets
	}
	most = int(float64(most) / (by * by))
	for k := range 5000 {
		size := max(math.Pow(1+float64(k)/few, -.45)*(1+.16*(rnd(seed, k, 11)-.5)), least)
		long := size * d.Length
		half := long * lerp(.11, .19, rnd(seed, k, 12)) * (1.45 - .45*size)
		var q place
		var g *crystal
		full := false
		for range 60 {
			best, near := -1, math.Inf(1)
			for i, seen := 0, 0; i < len(places) && seen < 14; i++ {
				q := &places[i]
				// Towards the border of a clump they stand ever farther apart and are ever shorter.
				if q.not == k+1 || q.gap < max(.6*half, .2*long)*by*(1+3*min(q.out, 1)) || size > max(1-.75*q.out, least) {
					continue
				}
				seen++
				away := rnd(seed, i, 13)
				if size < .6 {
					// The smaller ones crowd about the larger.
					away = .3*away + min(q.gap/d.Length, 1)
				}
				if d.At != nil {
					// The largest stand in the middle.
					away = .35*away + size*norm(sub(q.p, *d.At))/d.Radius
				}
				if away < near {
					best, near = i, away
				}
			}
			if full = best < 0; full {
				break
			}
			q = places[best]
			if g = d.crystal(q.p, q.n, min(q.out, 1), long, half, &bodies[q.body], low[q.body], seed, k); g != nil {
				break
			}
			// A smaller one may still fit there, unless this is among the smallest.
			if places[best].not = k + 1; size < 2*least {
				places = slices.Delete(places, best, best+1)
			}
		}
		if g == nil {
			if full && size <= least {
				break
			}
			continue
		}
		m := mesh{}
		if m.grown(g, 0); facets+len(m.idx)/3 > most {
			break
		}
		facets += len(m.idx) / 3
		p.crystals = append(p.crystals, g)
		for i := range places {
			places[i].gap = min(places[i].gap, norm(sub(places[i].p, q.p))-.6*half)
		}
	}
	if len(p.crystals) == 0 {
		return nil, &Error{Key: "on", Own: true, Msg: "no crystal found a place on the body", Fix: "give pos on the surface of the body and a radius round it, or drop both to cover all of it"}
	}
	p.grown = func(by float64) (*Plumage, error) { return grow(d, bodies, seed, by) }
	p.build(0)
	return p, nil
}

// stray is how far off its middle the last crystal of a clump stands, in radii.
const stray = 1.3

// border is how far p lies towards the border of the clump, which runs in and out about the radius: 0 within two thirds of the way there, 1 on it and more beyond.
func (d *Druse) border(p Vec, seed int64) float64 {
	q := mul(sub(p, *d.At), 1/d.Radius)
	wave := 0.0
	for k := range 4 {
		z, a := 2*rnd(seed, k, 61)-1, 2*math.Pi*rnd(seed, k, 62)
		flat := math.Sqrt(max(0, 1-float64(z*z)))
		way := Vec{flat * math.Cos(a), z, flat * math.Sin(a)}
		wave += math.Sin(dot(q, way)*lerp(4, 11, rnd(seed, k, 63))+2*math.Pi*rnd(seed, k, 64)) / 4
	}
	return max(0, 3*norm(q)/(1+.35*wave)-2)
}

// enter is where the line from p along the unit vector way first enters the solid, within reach.
func (s Solid) enter(p, way Vec, reach float64) (Vec, bool) {
	least := 1e-4 * reach
	for t := 0.0; t < reach; {
		q := add(p, mul(way, t))
		d := s(q)
		if d < least {
			return q, true
		}
		t += max(.8*d, least)
	}
	return p, false
}

// foot is how low the body's surface reaches, which a cut may have raised over its Lo.
func (b *DruseBody) foot() float64 {
	const lines = 24
	low := b.Hi[1]
	for i := range lines * lines {
		from := Vec{lerp(b.Lo[0], b.Hi[0], (float64(i%lines)+.5)/lines), b.Lo[1] - .01*(b.Hi[1]-b.Lo[1]), lerp(b.Lo[2], b.Hi[2], (float64(i/lines)+.5)/lines)}
		if p, hit := b.Solid.enter(from, Vec{0, 1, 0}, 1.02*(b.Hi[1]-b.Lo[1])); hit {
			low = min(low, p[1])
		}
	}
	return low
}

// crystal is number k, which stands at p on b, whose way out is n and where the clump thins out by out, or nil where it would reach into something else or under the body's foot.
func (d *Druse) crystal(p, n Vec, out, long, half float64, b *DruseBody, low float64, seed int64, k int) *crystal {
	r := func(i int) float64 { return rnd(seed, k, 20+i) }
	way := n
	if d.At != nil {
		// A clump opens like a fan, and the short ones at its border stand up again, or they would look like grains lying there.
		way = unit(add(n, mul(sub(p, *d.At), .5*(1-.8*out)/d.Radius)), n)
	}
	if d.Dir != nil {
		way = unit(add(way, mul(*d.Dir, .9)), way)
	}
	u := off(Vec{0.36, 0.48, 0.8}, way, off(Vec{1, 0, 0}, way, Vec{0, 1, 0}))
	v := cross(way, u)
	lean, a := leanMost*math.Sqrt(r(0))*(1-.4*long/d.Length)*(1-.6*out), 2*math.Pi*r(1)
	ax := unit(add(mul(way, math.Cos(lean)), mul(add(mul(u, math.Cos(a)), mul(v, math.Sin(a))), math.Sin(lean))), way)
	sunk := .1*long + .7*half
	g := &crystal{root: sub(p, mul(ax, sunk)), long: long + sunk, half: half, seed: uint64(seed)*31 + uint64(k)}
	u = off(u, ax, v)
	g.axes = [3]Vec{u, cross(ax, u), ax}
	tip := add(p, mul(ax, long))
	if b.Blocked != nil && (b.Blocked(add(p, mul(ax, .5*long))) || b.Blocked(tip)) {
		return nil
	}
	// Its edges stand up to 1.4 times as far off its middle line as its faces.
	if wide := 1.4 * half * math.Sqrt(max(0, 1-ax[1]*ax[1])); tip[1] < low || min(g.root[1], tip[1]-half*ax[1])-wide < low {
		return nil
	}
	turn := math.Pi / 3 * r(2)
	g.planes = append(g.planes, plane{Vec{0, 0, -1}, 0})
	var side [6]float64
	for i := range 6 {
		// The faces along it stand at even angles and uneven distances, and close in a little towards the tip.
		sin, cos := math.Sincos(turn + math.Pi/3*float64(i))
		in := .015 + .03*r(3+i)
		side[i] = half * (1 + .42*(r(9+i)-.5))
		l := math.Sqrt(1 + in*in)
		g.planes = append(g.planes, plane{Vec{cos / l, sin / l, in / l}, (side[i] + .5*in*g.long) / l})
	}
	// Three faces of the point reach up to the tip and the three between them stop short of it, each by another way.
	first := int(2 * r(15))
	steep := lerp(1.3, 2.1, r(16))
	for i := range 6 {
		if i%2 != first && long < plain*d.Length {
			continue
		}
		sin, cos := math.Sincos(turn + math.Pi/3*float64(i) + .12*(r(17+i)-.5))
		s := steep * (1 + .2*(r(29+i)-.5))
		// The plane crosses the middle line at high and falls by s for each step away from it.
		high := g.long - .25*half*r(23+i)
		if i%2 != first {
			high = g.long + half*steep*(.12+.4*r(23+i))
		}
		l := math.Sqrt(1 + s*s)
		g.planes = append(g.planes, plane{Vec{s * cos / l, s * sin / l, 1 / l}, high / l})
	}
	if k > 0 && r(35) < .1 {
		// Now and then a tip is broken off.
		sin, cos := math.Sincos(2 * math.Pi * r(36))
		n := unit(Vec{.5 * cos, .5 * sin, 1}, Vec{0, 0, 1})
		g.planes = append(g.planes, plane{n, n[2] * (g.long - half*lerp(.5, 1.1, r(37)))})
	}
	return g
}

// face is the outline of plane i of the crystal: what the others leave of it, anticlockwise from outside.
func (g *crystal) face(i int) []Vec {
	n := g.planes[i].n
	u := off(Vec{1, 0, 0}, n, off(Vec{0, 1, 0}, n, Vec{0, 0, 1}))
	v, c, r := cross(n, u), mul(n, g.planes[i].d), 4*g.long
	out := []Vec{add(c, add(mul(u, r), mul(v, r))), add(c, add(mul(u, -r), mul(v, r))), add(c, add(mul(u, -r), mul(v, -r))), add(c, add(mul(u, r), mul(v, -r)))}
	for k, q := range g.planes {
		if k == i {
			continue
		}
		var kept []Vec
		for j, a := range out {
			b := out[(j+1)%len(out)]
			da, db := dot(a, q.n)-q.d, dot(b, q.n)-q.d
			if da <= 0 {
				kept = append(kept, a)
			}
			if da < 0 && db > 0 || da > 0 && db < 0 {
				kept = append(kept, mix(a, b, da/(da-db)))
			}
		}
		if out = kept; len(out) < 3 {
			return nil
		}
	}
	return out
}

// faces are the triangles of each plane of the crystal, which close it all round: two faces that meet share their corners to the last bit, and corners closer than can be seen are one.
func (g *crystal) faces() [][][3]Vec {
	var at []Vec
	out := make([][][3]Vec, len(g.planes))
	for i := range g.planes {
		var f []Vec
		for _, q := range g.face(i) {
			q = g.world(q)
			k := slices.IndexFunc(at, func(c Vec) bool { return norm(sub(c, q)) < .01*g.half })
			if k < 0 {
				k, at = len(at), append(at, q)
			}
			if !slices.Contains(f, at[k]) {
				f = append(f, at[k])
			}
		}
		// The fan starts at the corner that leaves no triangle a mere line.
		best, from := 0.0, -1
		for k := range f {
			thin := math.Inf(1)
			for j := 2; j < len(f); j++ {
				p, q, r := f[k], f[(k+j-1)%len(f)], f[(k+j)%len(f)]
				thin = min(thin, norm(cross(sub(q, p), sub(r, p))))
			}
			if len(f) > 2 && thin > best {
				best, from = thin, k
			}
		}
		for j := 2; from >= 0 && j < len(f); j++ {
			out[i] = append(out[i], [3]Vec{f[from], f[(from+j-1)%len(f)], f[(from+j)%len(f)]})
		}
	}
	return out
}

// world is the place q of the crystal's own axes in the sculpt.
func (g *crystal) world(q Vec) Vec {
	return add(g.root, add(mul(g.axes[0], q[0]), add(mul(g.axes[1], q[1]), mul(g.axes[2], q[2]))))
}

// own is the place p of the sculpt in the crystal's own axes.
func (g *crystal) own(p Vec) Vec {
	r := sub(p, g.root)
	return Vec{dot(r, g.axes[0]), dot(r, g.axes[1]), dot(r, g.axes[2])}
}

// grown adds the faces of crystal number id, each with corners of its own, so that all its edges are sharp.
func (m *mesh) grown(g *crystal, id int32) {
	for i, f := range g.faces() {
		n := sub(g.world(g.planes[i].n), g.root)
		for _, t := range f {
			for _, p := range t {
				k := uint32(len(m.pos))
				// The corners of one face are shared.
				for j := len(m.pos) - 1; j >= 0 && j >= len(m.pos)-3*len(f) && m.nrm[j] == n; j-- {
					if m.pos[j] == p {
						k = uint32(j)
						break
					}
				}
				if int(k) == len(m.pos) {
					m.pos, m.nrm, m.uv = append(m.pos, p), append(m.nrm, n), append(m.uv, vec2{})
				}
				m.idx = append(m.idx, k)
			}
			m.owner, m.top = append(m.owner, id), append(m.top, true)
		}
	}
}

// Lode is a point in the frame of the crystal it is on: P with its third coordinate along the crystal from its root, in metres times Times, which makes every crystal as broad as the broadest, Axes those directions in the sculpt, Along the fraction of its length, and Edge how close the point lies to an edge of it, from 0 to 1.
type Lode struct {
	P     Vec
	Axes  [3]Vec
	Along float64
	Times float64
	Edge  float64
}

// Breadth is how broad the broadest crystal is, 0 without any.
func (p *Plumage) Breadth() float64 {
	b := 0.0
	for _, g := range p.crystals {
		b = max(b, 2*g.half)
	}
	return b
}

// Lode is where q lies on the crystals, or false when there are none.
func (p *Plumage) Lode(q Vec) (Lode, bool) {
	if len(p.crystals) == 0 {
		return Lode{}, false
	}
	g := p.crystals[p.mesh.owner[p.near(q).tri]]
	o := g.own(q)
	l := Lode{Axes: g.axes, Along: clamp(o[2]/g.long, 0, 1), Times: p.breadth / (2 * g.half)}
	first, second := math.Inf(1), math.Inf(1)
	for _, s := range g.planes[1:] {
		in := s.d - dot(o, s.n)
		if in < first {
			first, second = in, first
		} else {
			second = min(second, in)
		}
	}
	l.Edge = 1 - clamp(second/(.12*g.half), 0, 1)
	l.P = mul(o, l.Times)
	// Each has clouds and veils of its own.
	for k := range 2 {
		l.P[k] += 40 * p.breadth * rnd(int64(g.seed), k, 5)
	}
	return l, true
}
