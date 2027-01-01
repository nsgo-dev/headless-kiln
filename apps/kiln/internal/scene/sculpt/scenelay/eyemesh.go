package scenelay

import "math"

// eyeLid is the least share of the eye the lid line takes in its mesh, so a bead without one still has an edge to close with.
const eyeLid = .06

// turnBack undoes turn.
func (a *EyeArt) turnBack(x, y float64) (float64, float64) {
	s, c := math.Sincos(a.Tilt)
	return x*c - y*s, x*s + y*c
}

// ray is the point of the eye's own axes at gauge r in the direction (c, s) of a circle drawn out to the eye's width.
func (a *EyeArt) ray(c, s, r float64) (x, y float64) {
	lo, hi := 0.0, 1.5
	for range 40 {
		m := (lo + hi) / 2
		if a.gauge(c*m*a.Aspect, s*m) < r {
			lo = m
		} else {
			hi = m
		}
	}
	return c * lo * a.Aspect, s * lo
}

// strip is how wide the edge of the lens is towards (x, y) that closes as its lid.
func (a *EyeArt) strip(x, y float64) float64 { return max(a.lid(x, y), eyeLid) }

// EyeMesh is the closed surface of a lens.
type EyeMesh struct {
	Positions, Normals []Vec
	Indices            []uint32
}

// Mesh is the lens as triangles that run along its outline and its lid line, so few of them draw a smooth edge; fine has enough for vertex colours to carry the drawing.
func (e *Eye) Mesh(fine bool) EyeMesh {
	segs := 48
	inner := []float64{.84, .5}
	if fine {
		segs, inner = 72, nil
		for i := range 24 {
			inner = append(inner, 1-float64(i+1)/25)
		}
	}
	a := e.art
	var m EyeMesh
	put := func(x, y, z float64, top bool) uint32 {
		x, y = a.turnBack(x, y)
		s, t := e.unplace(x, y)
		r := a.gauge(a.turn(x, y))
		w := e.base(s, t, r) + z*e.half
		p := e.world(s, t, w)
		m.Positions = append(m.Positions, p)
		m.Normals = append(m.Normals, e.normal(p, top))
		return uint32(len(m.Positions) - 1)
	}
	ring := func(at func(t float64) float64, k float64) []uint32 {
		ids := make([]uint32, segs)
		for i := range ids {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(segs))
			// Seen along the face's own axes every ring runs anticlockwise, whichever side the nose is on.
			c *= e.out
			r := at(a.strip(a.ray(c, s, 1)))
			x, y := a.ray(c, s, r)
			if r == 1 {
				ids[i] = put(x, y, 0, k > 0)
				continue
			}
			ids[i] = put(x, y, k*math.Sqrt(1-r*r), k > 0)
		}
		return ids
	}
	tri := func(a, b, c uint32) { m.Indices = append(m.Indices, a, b, c) }
	join := func(out, in []uint32) {
		for i := range out {
			j := (i + 1) % len(out)
			tri(out[i], out[j], in[i])
			tri(in[i], out[j], in[j])
		}
	}
	rim := ring(func(float64) float64 { return 1 }, e.bulge)
	last := rim
	tops := []func(t float64) float64{
		func(t float64) float64 { return 1 - .12*t },
		func(t float64) float64 { return 1 - .5*t },
		func(t float64) float64 { return 1 - .93*t },
		func(t float64) float64 { return 1 - 1.12*t },
	}
	for _, k := range inner {
		tops = append(tops, func(t float64) float64 { return k * (1 - 1.12*t) })
	}
	for _, at := range tops {
		next := ring(at, e.bulge)
		join(last, next)
		last = next
	}
	mid := put(0, 0, e.bulge*math.Sqrt(1-a.gauge(0, 0)*a.gauge(0, 0)), true)
	for i := range last {
		tri(last[i], last[(i+1)%segs], mid)
	}
	last = rim
	for _, r := range [1]float64{.8} {
		next := ring(func(float64) float64 { return r }, -e.sunk)
		join(next, last)
		last = next
	}
	mid = put(0, 0, -e.sunk*math.Sqrt(1-a.gauge(0, 0)*a.gauge(0, 0)), false)
	for i := range last {
		tri(last[(i+1)%segs], last[i], mid)
	}
	return m
}

// normal is the lens's outward normal at p, on its outer face when top.
func (e *Eye) normal(p Vec, top bool) Vec {
	h := 1e-3 * e.half
	if top {
		// A hair out, so the rim takes its slope from the outer face alone.
		p = add(p, mul(e.n, 2*h))
	}
	var g Vec
	for c := range 3 {
		a, b := p, p
		a[c] += h
		b[c] -= h
		g[c] = e.dist(a) - e.dist(b)
	}
	return unit(g)
}

// spot is where a vertex of the lens's mesh lies: at (x, y) in the eye's own axes, r of the way to the rim and z half-heights over the base.
func (e *Eye) spot(p Vec) (x, y, r, z float64) {
	s, t, w := e.local(p)
	x, y = e.art.turn(e.place(s, t))
	r = e.art.gauge(x, y)
	return x, y, r, (w - e.base(s, t, r)) / e.half
}

// shutLine is how high the line of a closed eye runs, c of the way from its middle to a corner.
func shutLine(c float64) float64 { return -.12 - .28*(1-c*c) }

// Shut is where the vertex p of the lens's mesh goes when the eye closes, and its normal there when lid: the lid line over the eye slides down and lies on the face as the line of a closed eye, and the rest folds up under it.
func (e *Eye) Shut(p Vec) (q, n Vec, lid bool) {
	a := e.art
	x, y, r, z := e.spot(p)
	// A mesh keeps its places as float32, so what is asked of them here leaves room for that.
	s, c := y, x/a.Aspect
	l := math.Hypot(c, s)
	if l > 1e-9 {
		s, c = s/l, c/l
	}
	rx, ry := a.ray(c, s, 1)
	wide := a.strip(rx, ry)
	v := (1 - r) / wide
	if z < -.01 || s < -.05 || v > 1.05 {
		// Flat under the line, so an eye half shut is the same eye half as high.
		c = min(max(x/a.Aspect, -1), 1)
		u, t := e.unplace(a.turnBack(x*.96, shutLine(c)))
		return e.world(u, t, e.height(u, t)+(min(z, 0)-.025)*e.half), Vec{}, false
	}
	v, s = clamp01(v), max(s, 0)
	th := .5*max(1.15*a.Top, .13)*math.Sqrt(1-c*c) + .01
	y = shutLine(c) + th*(1-2*v)
	u, t := e.unplace(a.turnBack(rx*.98, y))
	q = e.world(u, t, e.height(u, t)+(.03+.05*4*v*(1-v))*e.half)
	return q, unit(add(e.n, mul(e.v, .8*(1-2*v)))), true
}

// Follow is where the vertex p of the lens's mesh goes when the eye becomes to, the same eye at another place, and how its normal n turns.
func (e *Eye) Follow(to *Eye, p, n Vec) (q, m Vec) {
	s, t, w := e.local(p)
	x, y := e.place(s, t)
	r := e.art.gauge(e.art.turn(x, y))
	z := (w - e.base(s, t, r)) / e.half
	s, t = to.unplace(x, y)
	r = to.art.gauge(to.art.turn(x, y))
	q = to.world(s, t, to.base(s, t, r)+z*to.half)
	return q, add(add(mul(to.u, dot(n, e.u)), mul(to.v, dot(n, e.v))), mul(to.n, dot(n, e.n)))
}
