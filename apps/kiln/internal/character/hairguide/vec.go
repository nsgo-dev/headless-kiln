package hairguide

import "math"

// Vec is a point or direction in metres.
type Vec [3]float64

// Quat is a unit rotation, x, y, z, w.
type Quat [4]float64

func (a Vec) add(b Vec) Vec { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a Vec) sub(b Vec) Vec { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a Vec) scale(s float64) Vec { return Vec{a[0] * s, a[1] * s, a[2] * s} }

// plus is a + b·s.
func (a Vec) plus(b Vec, s float64) Vec {
	return Vec{a[0] + float64(b[0]*s), a[1] + float64(b[1]*s), a[2] + float64(b[2]*s)}
}

func (a Vec) dot(b Vec) float64 { return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2]) }

func (a Vec) cross(b Vec) Vec {
	return Vec{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}

func (a Vec) len() float64 { return math.Sqrt(a.dot(a)) }

// dir is a's direction, or down when a has no length.
func (a Vec) dir() Vec {
	l := a.len()
	if l < 1e-12 {
		return Vec{0, -1, 0}
	}
	return a.scale(1 / l)
}

func (q Quat) mul(b Quat) Quat {
	return Quat{
		float64(q[3]*b[0]) + float64(q[0]*b[3]) + float64(q[1]*b[2]) - float64(q[2]*b[1]),
		float64(q[3]*b[1]) - float64(q[0]*b[2]) + float64(q[1]*b[3]) + float64(q[2]*b[0]),
		float64(q[3]*b[2]) + float64(q[0]*b[1]) - float64(q[1]*b[0]) + float64(q[2]*b[3]),
		float64(q[3]*b[3]) - float64(q[0]*b[0]) - float64(q[1]*b[1]) - float64(q[2]*b[2]),
	}
}

func (q Quat) inv() Quat { return Quat{-q[0], -q[1], -q[2], q[3]} }

func (q Quat) norm() Quat {
	l := math.Sqrt(float64(q[0]*q[0]) + float64(q[1]*q[1]) + float64(q[2]*q[2]) + float64(q[3]*q[3]))
	if l < 1e-12 {
		return Quat{0, 0, 0, 1}
	}
	return Quat{q[0] / l, q[1] / l, q[2] / l, q[3] / l}
}

func (q Quat) rotate(v Vec) Vec {
	u := Vec{q[0], q[1], q[2]}
	t := u.cross(v).scale(2)
	return v.plus(t, q[3]).add(u.cross(t))
}

// between is the least turn of the direction a onto the direction b.
func between(a, b Vec) Quat {
	c := a.cross(b)
	w := 1 + a.dot(b)
	if w < 1e-9 {
		// Opposite: half a turn about any axis square to a.
		c = a.cross(Vec{1, 0, 0})
		if c.dot(c) < 1e-6 {
			c = a.cross(Vec{0, 0, 1})
		}
		w = 0
	}
	return Quat{c[0], c[1], c[2], w}.norm()
}

func clamp(x, lo, hi float64) float64 { return min(max(x, lo), hi) }

// ease is the smooth step from 0 at a to 1 at b.
func ease(a, b, x float64) float64 {
	t := clamp((x-a)/(b-a), 0, 1)
	return float64(t*t) * (3 - float64(2*t))
}

// closest is the point of the segment ab nearest p.
func closest(a, b, p Vec) Vec {
	d := b.sub(a)
	l := d.dot(d)
	if l < 1e-12 {
		return a
	}
	return a.plus(d, clamp(p.sub(a).dot(d)/l, 0, 1))
}

// apart is the way from the segment ab to the segment pq where the two are nearest, and how far along pq that is, 0 to 1.
func apart(p, q, a, b Vec) (Vec, float64) {
	d1, d2, r := q.sub(p), b.sub(a), p.sub(a)
	l1, l2, f, c := d1.dot(d1), d2.dot(d2), d2.dot(r), d1.dot(r)
	if l1 < 1e-12 {
		return p.sub(closest(a, b, p)), 1
	}
	if l2 < 1e-12 {
		s := clamp(-c/l1, 0, 1)
		return r.plus(d1, s), s
	}
	m := d1.dot(d2)
	s, den := 1.0, float64(l1*l2)-float64(m*m)
	if den > 1e-9*l1*l2 {
		s = clamp((float64(m*f)-float64(c*l2))/den, 0, 1)
	}
	t := (float64(m*s) + f) / l2
	if t < 0 {
		t, s = 0, clamp(-c/l1, 0, 1)
	} else if t > 1 {
		t, s = 1, clamp((m-c)/l1, 0, 1)
	}
	return r.plus(d1, s).plus(d2, -t), s
}
