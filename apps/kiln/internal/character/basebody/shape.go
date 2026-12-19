// Package basebody generates the quad template parts a character is assembled from, procedurally and fitted to measurements, rather than repairing a generated mesh. It holds only the anime head so far: a quad cube-sphere shaped to the head, with eyelid and lip edge loops, a front UV island for the face's art, and the jaw and eye bones.
package basebody

import (
	"math"
	"sort"
)

// V3 is a point or direction in metres, Y up, the head facing +Z.
type V3 = [3]float64

// V2 is a point seen from the front: world X and Y.
type V2 = [2]float64

func add(a, b V3) V3           { return V3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b V3) V3           { return V3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a V3, s float64) V3 { return V3{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b V3) float64      { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func length(a V3) float64      { return math.Sqrt(dot(a, a)) }
func norm(a V3) V3 {
	l := length(a)
	if l == 0 {
		return a
	}
	return scale(a, 1/l)
}
func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func smoothstep(e0, e1, x float64) float64 {
	t := min(max((x-e0)/(e1-e0), 0), 1)
	return t * t * (3 - 2*t)
}

// Row is the head's cross-section at height Y: centred on X = Shape.CX and Z = (Front+Back)/2, HalfWidth across, reaching forward to Front and back to Back, its front half a superellipse of exponent N (2 is an ellipse; more is a flatter face) and its back half an ellipse.
type Row struct {
	Y, HalfWidth, Front, Back, N float64
}

// Shape is the head's surface: the cross-sections from the chin tip, the lowest row, to the crown, the highest, each closing to nothing at its end.
type Shape struct {
	CX   float64
	Rows []Row
	// slopes caches each row's tangents, the spline's, once the shape is first read.
	slopes [][4]float64
}

// row is the cross-section at y, a cubic Hermite spline through the rows so the surface has no creases along them; false outside them.
func (s *Shape) row(y float64) (Row, bool) {
	rs := s.Rows
	n := len(rs)
	if n < 2 || y < rs[0].Y || y > rs[n-1].Y {
		return Row{}, false
	}
	i := max(sort.Search(n, func(i int) bool { return rs[i].Y >= y }), 1)
	a, b := rs[i-1], rs[i]
	h := b.Y - a.Y
	if h <= 0 {
		return b, true
	}
	t := (y - a.Y) / h
	if len(s.slopes) != n {
		s.slopes = tangents(rs)
	}
	va, vb, ma, mb := rowValues(a), rowValues(b), s.slopes[i-1], s.slopes[i]
	t2, t3 := t*t, t*t*t
	h00, h10, h01, h11 := 2*t3-3*t2+1, t3-2*t2+t, -2*t3+3*t2, t3-t2
	var v [4]float64
	for c := range 4 {
		v[c] = h00*va[c] + h10*h*ma[c] + h01*vb[c] + h11*h*mb[c]
	}
	return Row{y, max(v[0], 0), v[1], v[2], v[3]}, true
}

func rowValues(r Row) [4]float64 { return [4]float64{r.HalfWidth, r.Front, r.Back, r.N} }

// tangents are each row's values' rates of change along Y: Fritsch and Carlson's monotone tangents, flat at a row that is a peak or a dip, so the spline never overshoots the rows.
func tangents(rs []Row) [][4]float64 {
	n := len(rs)
	secant := func(k, c int) float64 {
		return (rowValues(rs[k+1])[c] - rowValues(rs[k])[c]) / max(rs[k+1].Y-rs[k].Y, 1e-9)
	}
	out := make([][4]float64, n)
	for k := range n {
		for c := range 4 {
			switch {
			case k == 0:
				out[k][c] = secant(0, c)
			case k == n-1:
				out[k][c] = secant(n-2, c)
			default:
				s0, s1 := secant(k-1, c), secant(k, c)
				if s0*s1 > 0 {
					out[k][c] = math.Copysign(min((math.Abs(s0)+math.Abs(s1))/2, 3*min(math.Abs(s0), math.Abs(s1))), s0)
				}
			}
		}
	}
	return out
}

// field is negative inside the head and positive outside: the cross-section's superellipse norm of p, less one.
func (s *Shape) field(p V3) float64 {
	r, ok := s.row(p[1])
	if !ok || r.HalfWidth <= 1e-6 || r.Front-r.Back <= 1e-6 {
		return 1
	}
	zc := (r.Front + r.Back) / 2
	hd := (r.Front - r.Back) / 2
	dx := math.Abs(p[0]-s.CX) / r.HalfWidth
	dz := (p[2] - zc) / hd
	n := 2.0
	if dz > 0 {
		n = max(r.N, 2)
	}
	dz = math.Abs(dz)
	return math.Pow(math.Pow(dx, n)+math.Pow(dz, n), 1/n) - 1
}

// cast is the head's surface along the ray from o in direction d, which must start inside: the farthest crossing within half a metre, found by bisection.
func (s *Shape) cast(o, d V3) V3 {
	lo, hi := 0.0, 0.5
	// Step out to bracket the last crossing: the head is star-shaped about o, so there is one.
	const steps = 96
	last := 0.0
	for i := 1; i <= steps; i++ {
		t := hi * float64(i) / steps
		if s.field(add(o, scale(d, t))) <= 0 {
			last = t
		}
	}
	lo, hi = last, min(last+hi/steps, hi)
	for range 32 {
		m := (lo + hi) / 2
		if s.field(add(o, scale(d, m))) <= 0 {
			lo = m
		} else {
			hi = m
		}
	}
	return add(o, scale(d, (lo+hi)/2))
}

// normal is the outward unit normal of the surface at p, from the field's gradient.
func (s *Shape) normal(p V3) V3 {
	const h = 2e-4
	g := V3{}
	for k := range 3 {
		a, b := p, p
		a[k] += h
		b[k] -= h
		g[k] = s.field(a) - s.field(b)
	}
	if length(g) == 0 {
		return V3{0, 0, 1}
	}
	return norm(g)
}

// At is the head's cross-section at height y, false outside its rows.
func (s *Shape) At(y float64) (Row, bool) { return s.row(y) }

// Cast is the head's surface along the ray from o, inside the head, in unit direction d.
func (s *Shape) Cast(o, d V3) V3 { return s.cast(o, d) }
