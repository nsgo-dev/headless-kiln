package scenelay

import (
	"math"
	"slices"
)

// Beard grows from a line over a face to one tip or several. From the line, which runs down one cheek, over the lip and up the other, and back behind the jaw, it narrows to each tip by Fullness: 1 for a straight cone, 3 for a beard that stays wide and then closes fast. It starts flush with the face along the whole line and grows to Thickness over it, so it has no cut edge, and its tufts run from the line to the tip, closing up as it narrows.
type Beard struct {
	skin
	thickness float64
	fullness  float64
	seed      int
	locks     []lock
	lo, hi    Vec
}

// lock is the beard's run to one tip: its axis from root, and, for each of lockSteps equal angles about it, how far out and how far along the axis the line lies and where along the line that is, from 0 at its start to 1 at its end and on to turns behind the jaw.
type lock struct {
	root, axis, front, side Vec
	length                  float64
	out, from, at           []float64
	turns                   float64
	// total is the number of tufts round the whole lock.
	total float64
}

const (
	lockSteps = 256
	lineSteps = 96
)

// NewBeard grows a beard over solid, the head, which fills the box from lo to hi, from line, which is moved onto it, to tips.
func NewBeard(solid Solid, lo, hi Vec, line, tips []Vec, thickness, fullness float64, tufts, seed int) (*Beard, error) {
	b := &Beard{skin: skin{solid: solid, reach: thickness}, thickness: thickness, fullness: fullness, seed: seed}
	size := norm(sub(hi, lo))
	switch {
	case len(line) < 3:
		return nil, &Error{Key: "line", Index: -1, Msg: "a beard's line needs at least 3 points", Fix: "give the line from in front of the ear down the cheek to the lip, as [x, y, z] points"}
	case len(tips) == 0:
		return nil, &Error{Key: "tips", Index: -1, Msg: "a beard needs a tip", Fix: "set tips to where it ends, such as [[0, 0.45, 0.1]], or to several points for a forked beard"}
	case !(thickness > 0) || math.IsInf(thickness, 0):
		return nil, &Error{Key: "thickness", Index: -1, Msg: "a beard needs a positive thickness", Fix: "set thickness, how far the hair stands off the cheek in metres"}
	case !(fullness >= 1 && fullness <= 8):
		return nil, &Error{Key: "fullness", Index: -1, Msg: "must be between 1, a straight cone, and 8", Fix: "drop it, or give 2 for a lean beard and 4 for a full one"}
	case tufts < 3 || tufts > 64:
		return nil, &Error{Key: "tufts", Index: -1, Msg: "must be between 3 and 64", Fix: "drop it, or give about 12"}
	}
	edge, err := b.edge(line, size)
	if err != nil {
		return nil, err
	}
	for k, tip := range tips {
		l, ok := newLock(edge, tip, tufts)
		if !ok {
			return nil, &Error{Key: "tips", Index: k, Msg: "the tip lies inside the line, so the beard has no length", Fix: "move it below the chin"}
		}
		b.locks = append(b.locks, l)
	}
	b.bound()
	return b, nil
}

// edge is the line, settled on the head and divided evenly.
func (b *Beard) edge(line []Vec, size float64) ([]Vec, error) {
	on := make([]Vec, len(line))
	for k, p := range line {
		q, ok := b.settle(p, size/2)
		if !ok {
			return nil, &Error{Key: "line", Index: k, Msg: "does not reach the body the beard grows on", Fix: "give points on or near its surface"}
		}
		on[k] = q
	}
	cum := make([]float64, len(on))
	for k := 1; k < len(on); k++ {
		cum[k] = cum[k-1] + norm(sub(on[k], on[k-1]))
	}
	if !(cum[len(on)-1] > 1e-6) {
		return nil, &Error{Key: "line", Index: -1, Msg: "the points are all in one place", Fix: "run them from in front of the ear down the cheek to the lip"}
	}
	out := make([]Vec, lineSteps+1)
	for k := range out {
		s := cum[len(on)-1] * float64(k) / lineSteps
		i, _ := slices.BinarySearch(cum, s)
		i = min(max(i, 1), len(on)-1)
		p := on[i-1]
		if d := cum[i] - cum[i-1]; d > 0 {
			p = curve(on, i-1, clamp01((s-cum[i-1])/d))
		}
		if q, ok := b.settle(p, size/2); ok {
			p = q
		}
		out[k] = p
	}
	return out, nil
}

// curve is the Catmull-Rom curve through pts at t on the way from i to i+1.
func curve(pts []Vec, i int, t float64) Vec {
	p1, p2 := pts[i], pts[i+1]
	p0, p3 := pts[max(i-1, 0)], pts[min(i+2, len(pts)-1)]
	m1, m2 := mul(sub(p2, p0), .5), mul(sub(p3, p1), .5)
	t2, t3 := t*t, t*t*t
	return add(add(mul(p1, 2*t3-3*t2+1), mul(m1, t3-2*t2+t)), add(mul(p2, 3*t2-2*t3), mul(m2, t3-t2)))
}

// newLock reads the closed line edge off rays about the axis from its middle to tip.
func newLock(edge []Vec, tip Vec, tufts int) (lock, bool) {
	n := len(edge)
	length := 0.0
	for k := 1; k < n; k++ {
		length += norm(sub(edge[k], edge[k-1]))
	}
	back := norm(sub(edge[0], edge[n-1]))
	// The loop: the line, then straight back behind the jaw.
	loop, at := slices.Clone(edge), make([]float64, n)
	for k := range at {
		at[k] = float64(k) / float64(n-1)
	}
	const behind = 32
	for k := 1; k <= behind; k++ {
		t := float64(k) / behind
		loop, at = append(loop, lerp(edge[n-1], edge[0], t)), append(at, 1+t*back/length)
	}
	l := lock{turns: 1 + back/length}
	// The middle of the area the loop spans, by its triangles about the mean of its points.
	var mean, sum Vec
	for _, p := range loop {
		mean = add(mean, mul(p, 1/float64(len(loop))))
	}
	area := 0.0
	for k := 1; k < len(loop); k++ {
		a := norm(cross(sub(loop[k-1], mean), sub(loop[k], mean)))
		sum, area = add(sum, mul(add(add(loop[k-1], loop[k]), mean), a/3)), area+a
	}
	if !(area > 1e-12) {
		return l, false
	}
	l.root = mul(sum, 1/area)
	l.length = norm(sub(tip, l.root))
	l.axis = unit(sub(tip, l.root))
	f := sub(edge[n/2], l.root)
	l.front = unit(sub(f, mul(l.axis, dot(f, l.axis))))
	l.side = cross(l.axis, l.front)
	if norm(l.front) < .5 {
		return l, false
	}
	l.out, l.from, l.at = make([]float64, lockSteps), make([]float64, lockSteps), make([]float64, lockSteps)
	flat := make([]Vec, len(loop))
	for k, p := range loop {
		q := sub(p, l.root)
		flat[k] = Vec{dot(q, l.front), dot(q, l.side), dot(q, l.axis)}
		if flat[k][2] > .9*l.length {
			return l, false
		}
	}
	for k := range lockSteps {
		s, c := math.Sincos(2 * math.Pi * float64(k) / lockSteps)
		for i := 1; i < len(flat); i++ {
			// Where the ray crosses this piece of the loop, seen along the axis.
			p, q := flat[i-1], flat[i]
			vp, vq := float64(p[1]*c)-float64(p[0]*s), float64(q[1]*c)-float64(q[0]*s)
			if (vp > 0) == (vq > 0) {
				continue
			}
			t := vp / (vp - vq)
			r := lerp(p, q, t)
			if u := float64(r[0]*c) + float64(r[1]*s); u > l.out[k] {
				l.out[k], l.from[k], l.at[k] = u, r[2], at[i-1]+(at[i]-at[i-1])*t
			}
		}
		if l.out[k] <= 0 {
			return l, false
		}
	}
	// The line turns sharply back at the ears; rounding it there rounds the beard's edge behind them.
	for range 6 {
		l.out, l.from = ease(l.out), ease(l.from)
	}
	l.total = math.Round(float64(tufts) * l.turns)
	return l, true
}

// ease averages a closed row of samples with their neighbours.
func ease(v []float64) []float64 {
	n := len(v)
	out := make([]float64, n)
	for k := range v {
		out[k] = (v[(k+n-1)%n] + 2*v[k] + v[(k+1)%n]) / 4
	}
	return out
}

// hair is where a point lies in a lock: rho out from the axis, along past the line (negative above it), t the share of the way to the tip, tuft the place among the tufts and face 1 in front of the jaw, 0 behind it. radius is the lock's outline there, drop and turn its slopes along and round the axis, and edge 1 at the outline, 0 from half way in. step is its angle in steps of the lock's samples, and at its place along the line.
type hair struct {
	rho, along, t, tuft, face float64
	radius, drop, turn, edge  float64
	step, at                  float64
}

func (b *Beard) hair(l *lock, p Vec) hair {
	q := sub(p, l.root)
	x, y, s := dot(q, l.front), dot(q, l.side), dot(q, l.axis)
	h := hair{rho: math.Hypot(x, y)}
	a := 0.0
	if h.rho > 1e-9 {
		a = math.Atan2(y, x) / (2 * math.Pi)
	}
	a = (a - math.Floor(a)) * lockSteps
	i := int(a) % lockSteps
	j, u := (i+1)%lockSteps, a-math.Floor(a)
	out := l.out[i] + (l.out[j]-l.out[i])*u
	// Every angle meets at the axis, so what turns with the angle fades out towards it.
	from := (l.from[i] + (l.from[j]-l.from[i])*u) * smooth(h.rho/(.6*out))
	at, next := l.at[i], l.at[j]
	// at runs one way round, and jumps by a whole turn once.
	if next-at > l.turns/2 {
		next -= l.turns
	} else if at-next > l.turns/2 {
		next += l.turns
	}
	at += (next - at) * u
	at -= l.turns * math.Floor(at/l.turns)
	h.step, h.at = a, at
	h.along = s - from
	run := l.length - from
	h.t = h.along / run
	t := max(h.t, 0)
	// Past the tip there is nothing left.
	shape, slope := 0.0, b.fullness
	if t < 1 {
		e := math.Pow(t, b.fullness-1)
		shape, slope = 1-e*t, b.fullness*e
	}
	h.radius, h.drop = out*shape, out*slope/run
	before, after := l.out[j]-l.out[(i+lockSteps-1)%lockSteps], l.out[(j+1)%lockSteps]-l.out[i]
	h.turn = (before + (after-before)*u) * lockSteps / (4 * math.Pi) * max(shape, 0) / max(h.rho, h.radius, .3*out)
	h.edge = smooth(2*h.rho/max(h.radius, .3*out) - 1)
	// How far inside the line's two ends, in lengths of the line, and how far past them behind the jaw.
	in := min(at, 1-at)
	if at > 1 {
		in = -min(at-1, l.turns-at)
	}
	h.face = smooth((in + .02) / .09)
	// No two tufts are as wide, and they wander on their way to the tip, each its own way.
	w := 2 * math.Pi * (at/l.turns + hash(b.seed, 0))
	h.tuft = at/l.turns*l.total + .22*math.Sin(3*w+1) + .1*math.Sin(5*w+4) + smooth(2*t)*(.42*math.Sin(3.4*t+2*w)+.12*math.Sin(8*t+5*w+2))
	return h
}

// puff is how far the hair stands over its outline: nothing at the line, all of the thickness a little below it, and nothing at the tip.
func (b *Beard) puff(h *hair) float64 {
	t := clamp01(h.t)
	return b.thickness * smooth(h.along/(2.2*b.thickness)) * (1 - t*t*t)
}

// groove is how deep a place among total tufts lies between two of them, 0 on a tuft's crown and 1 in the groove beside it, and the tuft's own number.
func groove(at, total float64) (float64, int) {
	k := math.Floor(at)
	n := int(k) % int(total)
	if n < 0 {
		n += int(total)
	}
	s := math.Abs(math.Sin(math.Pi * (at - k)))
	return 1 - s, n
}

// relief is how far the tufts move the surface at h: each stands its own height, some grooves between them are deep and some shallow but none deeper than it is wide, and fine ones run down each tuft.
func (b *Beard) relief(l *lock, h *hair) float64 {
	wide := 2 * math.Pi * max(h.radius, 0) / l.total
	g, n := groove(h.tuft, l.total)
	_, between := groove(h.tuft+.5, l.total)
	strand, _ := groove(3*h.tuft+.35*math.Sin(5*h.t+float64(n))*(1-g), 3*l.total)
	own := .5 * b.thickness * (hash(n, b.seed) - .5) * (1 - g) * clamp01(4*(1-h.t))
	g *= .35 + .65*hash(between, b.seed+3)
	return h.edge * smooth(h.along/(1.5*b.thickness)) * (own - min(.42*wide, .9*b.thickness)*(g+.1*strand))
}

func (b *Beard) Dist(p Vec) float64 { return b.Under(p, math.Inf(1)) }

func (b *Beard) Under(p Vec, lose float64) float64 {
	if box := boxDist(p, b.lo, b.hi); box > max(lose, 0) {
		return box
	}
	d := math.Inf(1)
	over, read := 0.0, false
	for k := range b.locks {
		l := &b.locks[k]
		h := b.hair(l, p)
		stands := b.puff(&h) + b.relief(l, &h)
		// The outline's own slope, so that the distance is one where the beard narrows fast.
		s := 1 / math.Sqrt(1+h.drop*h.drop+h.turn*h.turn)
		out := max((h.rho-h.radius)*s, (h.t-1)*l.length)
		e := smax(max(out-stands*s, -3*b.thickness), -h.along, b.thickness)
		// Over the cheek and the chin the hair lies on the face itself, wherever that stands out of the outline. Behind the jaw and down the neck it sinks into the body instead, so it ends under the skin.
		on := h.face * (1 - smooth((h.t-.45)/.35))
		lie := stands*on - 1.5*b.thickness*(1-on)
		// No nearer than this, whatever the face does there; where that loses to the outline the face need not be read.
		if face := max(-h.along, out-jut*b.thickness); face < e+b.thickness {
			if !read {
				over, read = b.height(p), true
			}
			e = -smax(-e, -max(over-lie, face), b.thickness)
		}
		if k == 0 {
			d = e
		} else {
			d = -smax(-d, -e, 2*b.thickness)
		}
	}
	// Far off, how far is enough.
	return beyond(min(d, 6*b.thickness), p, b.lo, b.hi)
}

// jut is how far, in thicknesses, a chin may stand out of the beard's outline and still be covered.
const jut = 4

// bound sets the box of the beard from its outline, as full as it gets.
func (b *Beard) bound() {
	b.lo = Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	b.hi = Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range b.locks {
		l := &b.locks[i]
		for k := range lockSteps {
			s, c := math.Sincos(2 * math.Pi * float64(k) / lockSteps)
			for j := range 33 {
				t := float64(j) / 32
				out := l.out[k] * (1 - math.Pow(t, b.fullness))
				p := add(l.root, add(mul(l.axis, l.from[k]+t*(l.length-l.from[k])), add(mul(l.front, out*c), mul(l.side, out*s))))
				for a := range 3 {
					b.lo[a], b.hi[a] = min(b.lo[a], p[a]), max(b.hi[a], p[a])
				}
			}
		}
	}
	for a := range 3 {
		b.lo[a] -= (jut + .5) * b.thickness
		b.hi[a] += (jut + .5) * b.thickness
	}
}

func (b *Beard) Bounds() (lo, hi Vec) { return b.lo, b.hi }

// Thickness is how wide the beard is at its line; it thins only towards the tip, as a horn does.
func (b *Beard) Thickness() float64 {
	w := math.Inf(1)
	for i := range b.locks {
		w = min(w, 2*slices.Min(b.locks[i].out))
	}
	return w
}

func (b *Beard) Thickened(float64) Layer { return b }

func (b *Beard) Over(s Solid) Layer {
	c := *b
	c.solid = s
	return &c
}

func (b *Beard) Ground(p Vec) Vec {
	_, q := b.over(p)
	return q
}

// Seam is that of no edge: a beard has none.
func (b *Beard) Seam(Vec) Seam { return Seam{} }

// hairs is how many fine strands one tuft shows in the maps.
const hairs = 9

// Fine draws the strands of each tuft, which follow it to the tip and fade out where the map has no texels for them, and darkens the grooves.
func (b *Beard) Fine(p Vec, texel float64) Fine {
	var f Fine
	best := math.Inf(1)
	for k := range b.locks {
		l := &b.locks[k]
		h := b.hair(l, p)
		d := math.Abs(h.rho - h.radius)
		if d >= best {
			continue
		}
		best = d
		wide := 2 * math.Pi * max(h.radius, 0) / l.total
		g, n := groove(h.tuft, l.total)
		up := smooth(h.along / b.thickness)
		strand := h.tuft*hairs + 1.3*math.Sin(9*h.t+6*hash(n, b.seed+1))*(1-g)
		sg, sn := groove(strand, l.total*hairs)
		show := 1.0
		if texel > 0 {
			show = clamp01(wide/hairs/(3*texel) - .5)
		}
		f = Fine{Height: -.16 * wide / hairs * sg * show * up, Dark: up * (.26*g*g + .2*show*(.6*sg+.2*hash(sn, b.seed+2)))}
	}
	return f
}
