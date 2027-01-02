package brush

import (
	"math"
	"slices"
)

// Paint is how much ink lies at p, 0 to 1, when a pixel is px wide and the brush ran dry by dry, 0 to 1: full and even at 0, and at 1 streaked where a stroke has gone far and worn through on the way.
func (k *Ink) Paint(p Pt, px, dry float64) float64 {
	far := px + .02
	d, near := math.Inf(1), -1
	var at, side float64
	for i := range k.Marks {
		m := &k.Marks[i]
		if p.X < m.lo.X-far || p.X > m.hi.X+far || p.Y < m.lo.Y-far || p.Y > m.hi.Y+far {
			continue
		}
		e, a, s := m.dist(p)
		if h := k.Pool - math.Abs(d-e); h > 0 {
			d = min(d, e) - h*h/(4*k.Pool)
		} else {
			d = min(d, e)
		}
		// Where strokes cross, the wetter one shows: the one this point lies deeper in.
		if near < 0 || e < 0 && m.soaked(p, a) > k.Marks[near].soaked(p, at) {
			near, at, side = i, a, s
		}
	}
	if near < 0 {
		return 0
	}
	m := &k.Marks[near]
	// The tip's hairs leave the edge a little rough.
	d += dry * .006 * (noise(p.X*60, p.Y*60, near) - .5)
	full := min(max(.5-d/px, 0), 1)
	if dry == 0 || full == 0 {
		return full
	}
	// Each hair draws a line of its own along the stroke, which breaks off and comes again.
	// Hairs finer than a pixel blend into one tone, or they would leave pinholes.
	shown := func(hairs float64) float64 { return min(max(m.wide(p, at)/hairs/px-.5, 0), 1) }
	hair := .5 + .65*shown(9)*(noise(side*9, at*3, near+7)-.5) + .35*shown(22)*(noise(side*22, at*9, near+13)-.5)
	gone := (1 - m.soaked(p, at)) * dry
	bare := min(max((hair-.92+.72*gone)*6, 0), 1)
	// The ground of paper or wood shows through in grains where the coat is thin.
	grain := noise(p.X*90, p.Y*90, 3)
	return full * (1 - bare) * (1 - .3*gone*grain)
}

// wide is the radius of the ink at along a stroke, near p.
func (m *Mark) wide(p Pt, at float64) float64 {
	if m.form != nil {
		return m.form.runAt(p).half * m.form.scale
	}
	i, _ := slices.BinarySearch(m.At, at)
	return m.R[min(i, len(m.R)-1)]
}

// soaked is how much ink the brush still holds at along a stroke, near p, 1 to 0.
func (m *Mark) soaked(p Pt, at float64) float64 {
	l := m.At[len(m.At)-1]
	if m.form != nil {
		l = m.form.runAt(p).long * m.form.scale
	}
	t := min(max(at/max(l, 1e-9), 0), 1)
	s := 1 - .55*t*t
	if m.Runs {
		s -= .45 * t * t * t
	}
	return s
}

// noise is smooth noise, 0 to 1, with one value a unit.
func noise(x, y float64, seed int) float64 {
	i, j := math.Floor(x), math.Floor(y)
	h := func(a, b float64) float64 {
		n := uint32(int64(a))*374761393 + uint32(int64(b))*668265263 + uint32(seed)*2147483647
		n = (n ^ n>>13) * 1274126177
		return float64((n^n>>16)&0xffff) / 0xffff
	}
	u, v := x-i, y-j
	u, v = u*u*(3-2*u), v*v*(3-2*v)
	return lerp(lerp(h(i, j), h(i+1, j), u), lerp(h(i, j+1), h(i+1, j+1), u), v)
}
