// Package sceneplume lays the feathers of a sculpt: the flight feathers and coverts of a wing, the fan of a tail, a plume, and the contour feathers over a body. Every feather is a thin closed vane with a mesh of its own, so its edge is as crisp as it is written whatever the sculpt's grid, and the maps add its shaft and barbs.
package sceneplume

import "math"

// Vec is a point or direction in sculpt space.
type Vec = [3]float64

func add(a, b Vec) Vec         { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec) Vec         { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mul(a Vec, s float64) Vec { return Vec{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b Vec) float64 {
	return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2])
}
func norm(a Vec) float64           { return math.Sqrt(dot(a, a)) }
func mix(a, b Vec, t float64) Vec  { return add(a, mul(sub(b, a), t)) }
func lerp(a, b, t float64) float64 { return a + float64((b-a)*t) }
func clamp(v, lo, hi float64) float64 {
	return max(lo, min(hi, v))
}

func cross(a, b Vec) Vec {
	return Vec{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}

// unit is a over its length, or b when it has none.
func unit(a, b Vec) Vec {
	l := norm(a)
	if l < 1e-12 {
		return b
	}
	return mul(a, 1/l)
}

// off is a less its part along the unit vector n, at length 1.
func off(a, n, b Vec) Vec { return unit(sub(a, mul(n, dot(a, n))), b) }

// smooth is 0 below lo, 1 above hi and eases between them.
func smooth(lo, hi, v float64) float64 {
	t := clamp((v-lo)/(hi-lo), 0, 1)
	return t * t * (3 - 2*t)
}

// rnd is a number in [0, 1) for the seed and two indices.
func rnd(seed int64, a, b int) float64 {
	x := uint64(seed)*0xd6e8feb86659fd93 ^ uint64(a+1)*0x9e3779b97f4a7c15 ^ uint64(b+7)*0xbf58476d1ce4e5b9
	for range 2 {
		x ^= x >> 30
		x *= 0xbf58476d1ce4e5b9
		x ^= x >> 27
		x *= 0x94d049bb133111eb
		x ^= x >> 31
	}
	return float64(x>>11) / (1 << 53)
}

// Solid is the signed distance to what feathers lie on, negative inside; it may be an estimate.
type Solid func(p Vec) float64

// slope is the gradient of the solid's distance at p.
func (s Solid) slope(p Vec) Vec {
	const h = 2e-5
	a := s(Vec{p[0] + h, p[1] - h, p[2] - h})
	b := s(Vec{p[0] - h, p[1] - h, p[2] + h})
	c := s(Vec{p[0] - h, p[1] + h, p[2] - h})
	d := s(Vec{p[0] + h, p[1] + h, p[2] + h})
	return Vec{(a - b - c + d) / (4 * h), (-a - b + c + d) / (4 * h), (-a + b - c + d) / (4 * h)}
}

// settle moves p onto the solid and returns the surface's normal there.
func (s Solid) settle(p, up Vec) (q, n Vec) {
	q = p
	for range 12 {
		d := s(q)
		if math.Abs(d) < 1e-6 {
			break
		}
		g := s.slope(q)
		q = sub(q, mul(g, d/max(dot(g, g), .25)))
	}
	return q, unit(s.slope(q), up)
}

// leave is how far along the unit vector d from p, inside the solid, its surface lies, or false when that is farther than reach or p is outside.
func (s Solid) leave(p, d Vec, reach float64) (float64, bool) {
	v := s(p)
	if v >= 0 {
		return 0, false
	}
	t, last := 0.0, 0.0
	for range 400 {
		last = t
		t += max(.7*math.Abs(v), 1e-3*reach)
		if t > reach {
			return 0, false
		}
		if v = s(add(p, mul(d, t))); v >= 0 {
			for range 30 {
				m := (last + t) / 2
				if s(add(p, mul(d, m))) < 0 {
					last = m
				} else {
					t = m
				}
			}
			return (last + t) / 2, true
		}
	}
	return 0, false
}

// meet is how far along the unit vector d from p, outside the solid, its surface lies, or false when a ray of length reach passes it by.
func (s Solid) meet(p, d Vec, reach float64) (float64, bool) {
	t, last := 0.0, 0.0
	for range 400 {
		v := s(add(p, mul(d, t)))
		if v < 0 {
			for range 30 {
				m := (last + t) / 2
				if s(add(p, mul(d, m))) < 0 {
					t = m
				} else {
					last = m
				}
			}
			return (last + t) / 2, true
		}
		last = t
		if t += max(.7*v, 2e-3*reach); t > reach {
			return 0, false
		}
	}
	return 0, false
}
