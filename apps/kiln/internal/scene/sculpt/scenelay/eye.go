package scenelay

import (
	"math"
	"sort"
)

// Eye is an eye laid on a solid: painted on it, or a lens standing out of it. A point near it has a place on the face, s along u and t along v from the eye's middle, and a height w along n over the plane there.
type Eye struct {
	art *EyeArt
	// half is half the eye's height in metres.
	half    float64
	mid     Vec
	u, v, n Vec
	// out is 1 where u leads away from the nose and -1 where it leads towards it, and flip whether the eye's reflection turns left and right about.
	out  float64
	flip bool
	// bulge is how far the lens stands out at its middle and sunk how far it reaches in, both in half-heights, or 0 for a painted eye.
	bulge, sunk float64
	// quad is the face's own curve, a quadric in s and t, and rest how far the face is from that on a grid of side by side places, cell apart from -span on.
	quad       [6]float64
	rest       []float64
	span, cell float64
	side       int
	lift       float64
	lo, hi     Vec
	blinks     bool
}

// EyePlace is where an eye goes: near Pos, with Up its upward direction.
type EyePlace struct {
	Pos, Up Vec
	// Half is half its height, and Bulge how far a lens stands out over its rim, in half-heights, 0 for an eye painted on the face.
	Half, Bulge float64
	// Axis is the mirror axis, -1 for none, which says which side is the outer one.
	Axis int
	// Blinks is whether the eye can close.
	Blinks bool
}

// NewEye lays the drawing art on solid at p.
func NewEye(solid Solid, art *EyeArt, p EyePlace) (*Eye, error) {
	sk := &skin{solid: solid, reach: p.Half}
	mid, ok := sk.settle(p.Pos, max(6*p.Half, .02))
	if !ok {
		return nil, &Error{Key: "pos", Index: -1, Msg: "an eye sits on the surface of what the file built before it, and there is none near", Fix: "move pos onto the face, and write the eye after the head"}
	}
	e := &Eye{art: art, half: p.Half, mid: mid, out: 1, bulge: p.Bulge, side: 41, blinks: p.Blinks}
	if p.Bulge > 0 {
		e.sunk = .35
	}
	e.face(p.Up, unit(sk.slope(mid)))
	// The eye looks the way the face does over all of it, not at its middle alone.
	var sum Vec
	for k := range 12 {
		s, c := math.Sincos(float64(k) * math.Pi / 6)
		q, ok := sk.settle(add(mid, add(mul(e.u, c*art.Aspect*p.Half*.7), mul(e.v, s*p.Half*.7))), p.Half)
		if g := unit(sk.slope(q)); ok && dot(g, e.n) > .2 {
			sum = add(sum, g)
		}
	}
	if norm(sum) > 1e-6 {
		e.face(p.Up, unit(sum))
	}
	if a := p.Axis; a >= 0 {
		if mid[a]*e.u[a] < 0 {
			e.out = -1
		}
		e.flip = math.Abs(e.u[a]) > .3
	}
	rx, ry := art.Reach()
	e.span = 1.12 * p.Half * max(rx, ry)
	e.cell = 2 * e.span / float64(e.side-1)
	if miss := e.trace(sk); miss > .35 {
		return nil, &Error{Key: "radius", Index: -1, Msg: "the eye reaches past the edge of what it sits on", Fix: "make radius smaller, or move pos in from the edge"}
	}
	e.bounds()
	return e, nil
}

// face turns the eye to look along n.
func (e *Eye) face(up, n Vec) {
	e.n = n
	if d := dot(up, n); math.Abs(d) > .94 {
		// An eye that looks straight up has its top at the back.
		up = Vec{0, 0, -math.Copysign(1, d)}
	}
	e.v = unit(sub(up, mul(n, dot(up, n))))
	e.u = cross(e.v, n)
}

// at is the place of cell i of the grid.
func (e *Eye) at(i int) float64 { return float64(i)*e.cell - e.span }

// trace reads the face's height over the eye's plane from the middle out, each place from the ones already read beside it, so a brow that overhangs the eye is not taken for the face, and returns the share of the eye with no face under it.
func (e *Eye) trace(sk *skin) float64 {
	n := e.side
	c := n / 2
	order := make([][2]int, 0, n*n)
	for j := range n {
		for i := range n {
			order = append(order, [2]int{i, j})
		}
	}
	far := func(q [2]int) int { return (q[0]-c)*(q[0]-c) + (q[1]-c)*(q[1]-c) }
	sort.SliceStable(order, func(a, b int) bool { return far(order[a]) < far(order[b]) })
	h, on, done := make([]float64, n*n), make([]bool, n*n), make([]bool, n*n)
	lost, all := 0, 0
	for _, q := range order {
		// Where the face should be: carried on from the two places nearer the middle.
		guess, k := 0.0, 0.0
		for dj := -1; dj <= 1; dj++ {
			for di := -1; di <= 1; di++ {
				i, j := q[0]+di, q[1]+dj
				if i < 0 || j < 0 || i >= n || j >= n || !done[j*n+i] {
					continue
				}
				g := h[j*n+i]
				if i2, j2 := i+di, j+dj; i2 >= 0 && j2 >= 0 && i2 < n && j2 < n && done[j2*n+i2] {
					g += g - h[j2*n+i2]
				}
				guess, k = guess+g, k+1
			}
		}
		if k > 0 {
			guess /= k
		}
		s, t := e.at(q[0]), e.at(q[1])
		foot := add(e.mid, add(mul(e.u, s), mul(e.v, t)))
		w, ok := guess, false
		for range 12 {
			p := add(foot, mul(e.n, w))
			d := sk.solid(p)
			if math.Abs(d) < 1e-4*e.half {
				ok = true
				break
			}
			w -= d / max(dot(sk.slope(p), e.n), .25)
			if math.Abs(w-guess) > .5*e.half {
				break
			}
		}
		if !ok {
			w = guess
		}
		if e.art.gauge(s/e.half*e.out, t/e.half) < 1 {
			all++
			if !ok {
				lost++
			}
		}
		k2 := q[1]*n + q[0]
		h[k2], on[k2], done[k2] = w, ok, true
	}
	e.fit(h, on)
	for j := range n {
		for i := range n {
			h[j*n+i] -= e.curve(e.at(i), e.at(j))
		}
	}
	e.rest = h
	if e.bulge > 0 {
		// The lens clears whatever stands up inside its rim.
		e.lift = .03 * e.half
		for j := range n {
			for i := range n {
				if r := e.art.gauge(e.place(e.at(i), e.at(j))); r < .96 && on[j*n+i] {
					e.lift = max(e.lift, h[j*n+i]*(1-smooth((r-.45)/.55))-e.bulge*e.half*math.Sqrt(1-r*r)+.04*e.half)
				}
			}
		}
	}
	return float64(lost) / float64(max(all, 1))
}

// fit sets quad to the quadric nearest the heights h inside the eye.
func (e *Eye) fit(h []float64, on []bool) {
	var m [6][7]float64
	for j := range e.side {
		for i := range e.side {
			s, t := e.at(i)/e.half, e.at(j)/e.half
			if !on[j*e.side+i] || e.art.gauge(e.out*s, t) > 1.15 {
				continue
			}
			b := [6]float64{1, s, t, s * s, s * t, t * t}
			for a := range 6 {
				for c := range 6 {
					m[a][c] += b[a] * b[c]
				}
				m[a][6] += b[a] * h[j*e.side+i]
			}
		}
	}
	for a := range 6 {
		m[a][a] += 1e-9
	}
	for a := range 6 {
		p := a
		for r := a + 1; r < 6; r++ {
			if math.Abs(m[r][a]) > math.Abs(m[p][a]) {
				p = r
			}
		}
		m[a], m[p] = m[p], m[a]
		for r := range 6 {
			if r == a {
				continue
			}
			f := m[r][a] / m[a][a]
			for c := a; c < 7; c++ {
				m[r][c] -= f * m[a][c]
			}
		}
	}
	for a := range 6 {
		e.quad[a] = m[a][6] / m[a][a]
	}
}

// curve is the height of the face's own curve at (s, t). Past the eye it stays level, so nothing far off lies on it.
func (e *Eye) curve(s, t float64) float64 {
	k := 1 / e.half
	if l := math.Hypot(s, t); l > e.span {
		k *= e.span / l
	}
	s, t = s*k, t*k
	q := &e.quad
	return q[0] + q[1]*s + q[2]*t + q[3]*s*s + q[4]*s*t + q[5]*t*t
}

// cubic is the Catmull-Rom curve through b and c, t of the way between them.
func cubic(a, b, c, d, t float64) float64 {
	return b + .5*t*(c-a+t*(2*a-5*b+4*c-d+t*(3*(b-c)+d-a)))
}

// height is how high the face is at (s, t).
func (e *Eye) height(s, t float64) float64 {
	top := float64(e.side - 1)
	fx, fy := min(max((s+e.span)/e.cell, 0), top), min(max((t+e.span)/e.cell, 0), top)
	i, j := min(int(fx), e.side-2), min(int(fy), e.side-2)
	fx, fy = fx-float64(i), fy-float64(j)
	at := func(i, j int) float64 {
		return e.rest[min(max(j, 0), e.side-1)*e.side+min(max(i, 0), e.side-1)]
	}
	var row [4]float64
	for k := range 4 {
		row[k] = cubic(at(i-1, j+k-1), at(i, j+k-1), at(i+1, j+k-1), at(i+2, j+k-1), fx)
	}
	return e.curve(s, t) + cubic(row[0], row[1], row[2], row[3], fy)
}

// place is where (s, t) is in the drawing: as far from its middle as the straight line to there is long, so a drawing keeps its size on a round head.
func (e *Eye) place(s, t float64) (x, y float64) {
	k := 1 / e.half
	if l := math.Hypot(s, t); l > 1e-12 {
		k *= math.Hypot(l, e.curve(s, t)-e.quad[0]) / l
	}
	return e.out * s * k, t * k
}

// unplace is the place on the face of (x, y) in the drawing.
func (e *Eye) unplace(x, y float64) (s, t float64) {
	s, t = e.out*x*e.half, y*e.half
	want := math.Hypot(s, t)
	lo, hi := 0.0, 1.0
	for range 40 {
		m := (lo + hi) / 2
		if math.Hypot(want*m, e.curve(s*m, t*m)-e.quad[0]) < want {
			lo = m
		} else {
			hi = m
		}
	}
	return s * hi, t * hi
}

// local is p in the eye's axes, and world back from them.
func (e *Eye) local(p Vec) (s, t, w float64) {
	d := sub(p, e.mid)
	return dot(d, e.u), dot(d, e.v), dot(d, e.n)
}

func (e *Eye) world(s, t, w float64) Vec {
	return add(e.mid, add(add(mul(e.u, s), mul(e.v, t)), mul(e.n, w)))
}

// base is the height the lens stands on at (s, t), r of the way to its rim: the face at the rim, and the face's own curve inside it.
func (e *Eye) base(s, t, r float64) float64 {
	c := e.curve(s, t)
	if k := smooth((r - .45) / .55); k > 0 {
		c += (e.height(s, t) - c) * k
	}
	return c + e.lift
}

// Dist is the distance to the lens, or to the paint, which is as deep as it is high.
func (e *Eye) Dist(p Vec) float64 { return beyond(e.dist(p), p, e.lo, e.hi) }

// Under gives the distance to the eye's box where that loses already.
func (e *Eye) Under(p Vec, lose float64) float64 {
	if box := boxDist(p, e.lo, e.hi); box > max(lose, 0) {
		return box
	}
	return e.Dist(p)
}

func (e *Eye) dist(p Vec) float64 {
	s, t, w := e.local(p)
	x, y := e.place(s, t)
	if e.bulge <= 0 {
		return max(e.art.Edge(x, y)*e.half, math.Abs(w-e.height(s, t))-.5*e.half)
	}
	x, y = e.art.turn(x, y)
	r := e.art.gauge(x, y)
	h := (w - e.base(s, t, r)) / e.half
	a := e.bulge
	if h < 0 {
		a = e.sunk
	}
	// The distance to an ellipsoid as high as the lens and as wide as it is this way.
	wide := 1.0
	if r > 1e-9 {
		wide = math.Hypot(x, y) / r
	}
	k0 := math.Hypot(r, h/a)
	k1 := math.Hypot(r/wide, h/(a*a))
	if k1 < 1e-6 {
		return -a * e.half
	}
	return max((k0-1)*k0/k1, -a) * e.half
}

// Interval bounds the distance within r of p.
func (e *Eye) Interval(p Vec, r float64) (lo, hi float64) {
	d := e.Dist(p)
	return least(d-5*r, boxDist(p, e.lo, e.hi), r), d + 5*r
}

// Bounds is the box the eye lies in.
func (e *Eye) Bounds() (lo, hi Vec) { return e.lo, e.hi }

func (e *Eye) bounds() {
	e.lo, e.hi = Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	rx, ry := e.art.Reach()
	grow := func(x, y float64) {
		s, t := e.unplace(x, y)
		up, down := e.height(s, t)+.5*e.half, e.height(s, t)-.5*e.half
		if e.bulge > 0 {
			r := min(e.art.gauge(e.art.turn(x, y)), 1)
			b, z := e.base(s, t, r), math.Sqrt(1-r*r)
			up, down = b+e.bulge*e.half*z, b-e.sunk*e.half*z
		}
		for _, w := range [2]float64{up, down} {
			p := e.world(s, t, w)
			for c := range 3 {
				e.lo[c], e.hi[c] = min(e.lo[c], p[c]), max(e.hi[c], p[c])
			}
		}
	}
	const n = 16
	for i := -n; i <= n; i++ {
		for j := -n; j <= n; j++ {
			grow(rx*float64(i)/n, ry*float64(j)/n)
		}
	}
	for c := range 3 {
		e.lo[c] -= .02 * e.half
		e.hi[c] += .02 * e.half
	}
}

// Thickness is the eye's height: a lens has a mesh of its own, which no grid can lose.
func (e *Eye) Thickness() float64 { return 2 * e.half }

// Thickened is the eye itself, whose mesh is its own in a draft too.
func (e *Eye) Thickened(float64) Layer { return e }

// Ground is the eye's middle whatever p is, so all of it follows one place of the face and stays whole.
func (e *Eye) Ground(Vec) Vec { return e.mid }

// Over is the eye itself: relief on the face does not move it.
func (e *Eye) Over(Solid) Layer { return e }

// Seam and Fine are a lens's: it has no hem and no relief.
func (e *Eye) Seam(Vec) Seam { return Seam{} }

func (e *Eye) Fine(Vec, float64) Fine { return Fine{} }

// Half is half the eye's height in metres, and Blinks whether it can close.
func (e *Eye) Half() float64 { return e.half }

func (e *Eye) Blinks() bool { return e.blinks }

// Painted reports whether the eye is a paint on the face rather than a lens.
func (e *Eye) Painted() bool { return e.bulge <= 0 }

// Detail is the width of the finest part of the drawing a texture has to show.
func (e *Eye) Detail() float64 { return .1 * e.half }

// Color is the drawing's colour at p, a point of the eye as it is written; mirrored is whether its reflection wears it, so the light stands on the same side of both.
func (e *Eye) Color(p Vec, mirrored bool) RGB {
	s, t, _ := e.local(p)
	x, y := e.place(s, t)
	side := e.out
	if mirrored && e.flip {
		side = -side
	}
	return e.art.At(x, y, side)
}

// OnTop reports whether p is on the lens's outer face.
func (e *Eye) OnTop(p Vec) bool {
	if e.Painted() || boxDist(p, e.lo, e.hi) > 0 {
		return false
	}
	s, t, w := e.local(p)
	r := e.art.gauge(e.art.turn(e.place(s, t)))
	return r < 1.02 && w > e.base(s, t, r)-.02*e.half && math.Abs(e.dist(p)) < .05*e.half
}
