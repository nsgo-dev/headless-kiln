package propkit

import (
	"math"
)

// Vec is a point or direction in metres, Y up.
type Vec = [3]float64

func Add(a, b Vec) Vec                { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func Sub(a, b Vec) Vec                { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func Scale(a Vec, s float64) Vec      { return Vec{a[0] * s, a[1] * s, a[2] * s} }
func Dot(a, b Vec) float64            { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func Len(a Vec) float64               { return math.Sqrt(Dot(a, a)) }
func Lerp(a, b Vec, t float64) Vec    { return Add(a, Scale(Sub(b, a), t)) }
func Mix(a, b, t float64) float64     { return a + (b-a)*t }
func Clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

func Cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func Unit(a Vec) Vec {
	if l := Len(a); l > 1e-12 {
		return Scale(a, 1/l)
	}
	return Vec{0, 1, 0}
}

// Smooth is 0 below a, 1 above b and eases between them.
func Smooth(a, b, x float64) float64 {
	t := Clamp((x-a)/(b-a), 0, 1)
	return t * t * (3 - 2*t)
}

// Shell is one closed surface, or an open sheet, before its normals are worked out.
type Shell struct {
	P []Vec
	// UV lies beside P. In metres it tiles; a shell for an image is laid out on 0 to 1, V down the image.
	UV [][2]float64
	T  [][3]int
	// Color multiplies the material's base colour, linear RGB; nil leaves it.
	Color *Vec
}

func (s *Shell) vert(p Vec, u, v float64) int {
	s.P = append(s.P, p)
	s.UV = append(s.UV, [2]float64{u, v})
	return len(s.P) - 1
}

func (s *Shell) quad(a, b, c, d int) {
	s.T = append(s.T, [3]int{a, b, c}, [3]int{a, c, d})
}

// Map moves every point.
func (s *Shell) Map(f func(Vec) Vec) *Shell {
	for i := range s.P {
		s.P[i] = f(s.P[i])
	}
	return s
}

func (s *Shell) Move(x, y, z float64) *Shell {
	return s.Map(func(p Vec) Vec { return Vec{p[0] + x, p[1] + y, p[2] + z} })
}

func rotated(p Vec, axis int, a float64) Vec {
	sin, cos := math.Sincos(a)
	i, j := (axis+1)%3, (axis+2)%3
	p[i], p[j] = p[i]*cos-p[j]*sin, p[i]*sin+p[j]*cos
	return p
}

// RotX, RotY and RotZ turn the shell about an axis through the origin, in radians.
func (s *Shell) RotX(a float64) *Shell { return s.Map(func(p Vec) Vec { return rotated(p, 0, a) }) }
func (s *Shell) RotY(a float64) *Shell { return s.Map(func(p Vec) Vec { return rotated(p, 1, a) }) }
func (s *Shell) RotZ(a float64) *Shell { return s.Map(func(p Vec) Vec { return rotated(p, 2, a) }) }

// Tint sets the shell's colour, linear RGB, which multiplies the material's.
func (s *Shell) Tint(c Vec) *Shell {
	s.Color = &c
	return s
}

// Lathe revolves the profile, points of radius and height, about Y. The profile runs so that the solid lies on its left, as from the middle of the base outwards, up the outside and back to the axis; it must start and end on the axis, or where it started. U runs round in metres at the widest radius and V along the profile.
func Lathe(profile [][2]float64, segs int) *Shell {
	s := &Shell{}
	wide := 0.0
	for _, p := range profile {
		wide = max(wide, p[0])
	}
	v := 0.0
	for i, p := range profile {
		if i > 0 {
			v += math.Hypot(p[0]-profile[i-1][0], p[1]-profile[i-1][1])
		}
		for k := range segs + 1 {
			sin, cos := math.Sincos(2 * math.Pi * float64(k%segs) / float64(segs))
			s.vert(Vec{p[0] * sin, p[1], p[0] * cos}, 2*math.Pi*wide*float64(k)/float64(segs), -v)
		}
	}
	n := segs + 1
	for i := range len(profile) - 1 {
		for k := range segs {
			a := i*n + k
			s.quad(a, a+1, a+n+1, a+n)
		}
	}
	return s
}

// Spline resamples a curve through the points to n segments, Catmull-Rom with even steps between the points.
func Spline(points []Vec, n int) []Vec {
	out := make([]Vec, 0, n+1)
	last := len(points) - 1
	at := func(i int) Vec {
		switch {
		case i < 0:
			return Sub(Scale(points[0], 2), points[1])
		case i > last:
			return Sub(Scale(points[last], 2), points[last-1])
		}
		return points[i]
	}
	for i := range n + 1 {
		f := float64(i) / float64(n) * float64(last)
		k := min(int(f), last-1)
		t := f - float64(k)
		a, b, c, d := at(k-1), at(k), at(k+1), at(k+2)
		var p Vec
		for j := range 3 {
			p[j] = 0.5 * (2*b[j] + (c[j]-a[j])*t + (2*a[j]-5*b[j]+4*c[j]-d[j])*t*t + (3*b[j]-a[j]-3*c[j]+d[j])*t*t*t)
		}
		out = append(out, p)
	}
	return out
}

// Profile smooths a lathe profile: it runs a curve through the points, with corners where a point is given twice, n segments between neighbours.
func Profile(points [][2]float64, n int) [][2]float64 {
	var out [][2]float64
	flush := func(run []Vec) {
		if len(run) == 1 {
			return
		}
		seg := run
		if len(run) > 2 {
			seg = Spline(run, n*(len(run)-1))
		}
		for _, p := range seg {
			q := [2]float64{max(0, p[0]), p[1]}
			if len(out) == 0 || out[len(out)-1] != q {
				out = append(out, q)
			}
		}
	}
	var run []Vec
	for i, p := range points {
		if i > 0 && p == points[i-1] {
			flush(run)
			run = nil
		}
		run = append(run, Vec{p[0], p[1], 0})
	}
	flush(run)
	return thin(out, 2e-4)
}

// thin leaves out the points of a line that lie within tolerance, a share of its extent, of the line without them, so that straight runs cost no rings.
func thin(p [][2]float64, tolerance float64) [][2]float64 {
	size := 0.0
	for _, q := range p {
		size = max(size, math.Hypot(q[0]-p[0][0], q[1]-p[0][1]))
	}
	keep := make([]bool, len(p))
	keep[0], keep[len(p)-1] = true, true
	var split func(a, b int)
	split = func(a, b int) {
		far, at := tolerance*size, -1
		dx, dy := p[b][0]-p[a][0], p[b][1]-p[a][1]
		l := math.Hypot(dx, dy)
		for i := a + 1; i < b; i++ {
			d := math.Hypot(p[i][0]-p[a][0], p[i][1]-p[a][1])
			if l > 1e-12 {
				d = math.Abs((p[i][0]-p[a][0])*dy-(p[i][1]-p[a][1])*dx) / l
			}
			if d > far {
				far, at = d, i
			}
		}
		if at >= 0 {
			keep[at] = true
			split(a, at)
			split(at, b)
		}
	}
	split(0, len(p)-1)
	var out [][2]float64
	for i, k := range keep {
		if k {
			out = append(out, p[i])
		}
	}
	return out
}

// Frames returns a pair of directions across the path at each point that turn as little as they can along it.
func Frames(path []Vec, up Vec) (side, over []Vec) {
	n := len(path)
	side, over = make([]Vec, n), make([]Vec, n)
	for i := range path {
		t := Unit(Sub(path[min(i+1, n-1)], path[max(i-1, 0)]))
		ref := up
		if i > 0 {
			ref = over[i-1]
		}
		if math.Abs(Dot(ref, t)) > 0.98 {
			ref = Vec{t[2], t[0], t[1]}
		}
		side[i] = Unit(Cross(ref, t))
		over[i] = Unit(Cross(t, side[i]))
	}
	return side, over
}

// Tube sweeps an ellipse along path, closed with flat ends. size gives its half width across side and over at t from 0 to 1; up says where over starts.
func Tube(path []Vec, up Vec, segs int, size func(t float64) (side, over float64)) *Shell {
	return Sweep(path, up, segs, func(t, a float64) (float64, float64) {
		w, h := size(t)
		sin, cos := math.Sincos(a)
		return w * cos, h * sin
	})
}

// Round is the size of a tube with one radius.
func Round(r float64) func(float64) (float64, float64) {
	return func(float64) (float64, float64) { return r, r }
}

// RoundedEnds shrinks a tube's size to domes, over at each end the share e of its length.
func RoundedEnds(e float64, size func(float64) (float64, float64)) func(float64) (float64, float64) {
	return func(t float64) (float64, float64) {
		a, b := size(t)
		k := 1.0
		if d := min(t, 1-t); d < e {
			x := 1 - d/e
			k = max(0.02, math.Sqrt(max(0, 1-x*x)))
		}
		return a * k, b * k
	}
}

// Sweep sweeps a section along path, closed with flat ends: section gives a point across the path at t from 0 to 1 and angle a.
func Sweep(path []Vec, up Vec, segs int, section func(t, a float64) (side, over float64)) *Shell {
	s := &Shell{}
	n := len(path)
	side, over := Frames(path, up)
	v, girth := 0.0, 0.0
	for k := range segs {
		x0, y0 := section(0.5, 2*math.Pi*float64(k)/float64(segs))
		x1, y1 := section(0.5, 2*math.Pi*float64(k+1)/float64(segs))
		girth += math.Hypot(x1-x0, y1-y0)
	}
	for i := range path {
		if i > 0 {
			v += Len(Sub(path[i], path[i-1]))
		}
		for k := range segs + 1 {
			x, y := section(float64(i)/float64(n-1), 2*math.Pi*float64(k%segs)/float64(segs))
			s.vert(Add(path[i], Add(Scale(side[i], x), Scale(over[i], y))), girth*float64(k)/float64(segs), -v)
		}
	}
	for i := range n - 1 {
		for k := range segs {
			a := i*(segs+1) + k
			s.quad(a, a+1, a+segs+2, a+segs+1)
		}
	}
	for _, end := range []int{0, n - 1} {
		c := s.vert(path[end], 0, 0)
		first := len(s.P)
		for k := range segs {
			p := s.P[end*(segs+1)+k]
			d := Sub(p, path[end])
			s.vert(p, Dot(d, side[end]), -Dot(d, over[end]))
		}
		for k := range segs {
			a, b := first+k, first+(k+1)%segs
			if end == 0 {
				a, b = b, a
			}
			s.T = append(s.T, [3]int{c, a, b})
		}
	}
	return s
}

// Handle is the grip of a cup, pot or jug: one closed tube through the points, which lie in the walls at both ends, with its bends eased in steps segments between neighbours and its ends widened by the share flare where they join. side is its half width across the plane of the points and over in it.
func Handle(points []Vec, steps, segs int, side, over, flare float64) *Shell {
	path := eased(points, steps)
	var across Vec
	for i := 2; i < len(points); i++ {
		across = Add(across, Cross(Sub(points[i-1], points[i-2]), Sub(points[i], points[i-1])))
	}
	up := Cross(Sub(path[1], path[0]), across)
	if Len(up) < 1e-12 {
		up = Vec{0, 1, 0}
	}
	return Tube(path, Unit(up), segs, func(t float64) (float64, float64) {
		k := 1 + flare*(math.Pow(1-Smooth(0, 0.25, t), 2)+math.Pow(1-Smooth(0, 0.25, 1-t), 2))
		return side * k, over * k
	})
}

// eased runs a smooth curve through the points, n segments between neighbours. Unlike Spline it allows for how far apart they are, so that a short step beside a long one makes no kink.
func eased(points []Vec, n int) []Vec {
	last := len(points) - 1
	step, slope := make([]float64, last), make([]Vec, last)
	for i := range step {
		step[i] = max(Len(Sub(points[i+1], points[i])), 1e-9)
		slope[i] = Scale(Sub(points[i+1], points[i]), 1/step[i])
	}
	dir := make([]Vec, last+1)
	for i := 1; i < last; i++ {
		dir[i] = Lerp(slope[i-1], slope[i], step[i-1]/(step[i-1]+step[i]))
	}
	dir[0], dir[last] = slope[0], slope[last-1]
	if last > 1 {
		dir[0] = Sub(Scale(slope[0], 1.5), Scale(dir[1], 0.5))
		dir[last] = Sub(Scale(slope[last-1], 1.5), Scale(dir[last-1], 0.5))
	}
	out := []Vec{points[0]}
	for i := range last {
		for k := 1; k <= n; k++ {
			t := float64(k) / float64(n)
			s := t * t * (3 - 2*t)
			p := Lerp(points[i], points[i+1], s)
			p = Add(p, Scale(dir[i], step[i]*t*(1-t)*(1-t)))
			out = append(out, Sub(p, Scale(dir[i+1], step[i]*t*t*(1-t))))
		}
	}
	return out
}

// Box is a box of the given size about the origin with its edges rounded to radius r in n steps.
func Box(w, h, d, r float64, n int) *Shell {
	s := &Shell{}
	half := Vec{w / 2, h / 2, d / 2}
	r = min(r, w/2, h/2, d/2)
	axis := func(e float64) []float64 {
		if r <= 0 {
			return []float64{-e, e}
		}
		var c []float64
		for i := range n + 1 {
			c = append(c, -e+r*(1-math.Tan(math.Pi/4*float64(n-i)/float64(n))))
		}
		if e-r > r-e+1e-9 {
			c = append(c, e-r)
		}
		for i := 1; i <= n; i++ {
			c = append(c, e-r*(1-math.Tan(math.Pi/4*float64(i)/float64(n))))
		}
		return c
	}
	put := func(p Vec, u, v float64) int {
		if r > 0 {
			var core Vec
			for k := range 3 {
				core[k] = Clamp(p[k], -half[k]+r, half[k]-r)
			}
			p = Add(core, Scale(Unit(Sub(p, core)), r))
		}
		return s.vert(p, u, v)
	}
	for k := range 3 {
		i, j := (k+1)%3, (k+2)%3
		us, vs := axis(half[i]), axis(half[j])
		for _, sign := range []float64{-1, 1} {
			base := len(s.P)
			for _, v := range vs {
				for _, u := range us {
					var p Vec
					p[k], p[i], p[j] = sign*half[k], u, v
					put(p, u, v)
				}
			}
			for a := range len(vs) - 1 {
				for b := range len(us) - 1 {
					q := base + a*len(us) + b
					if sign > 0 {
						s.quad(q, q+1, q+len(us)+1, q+len(us))
					} else {
						s.quad(q, q+len(us), q+len(us)+1, q+1)
					}
				}
			}
		}
	}
	return s
}

// Beam is a rounded bar of section w by h from a to b, h along up.
func Beam(a, b, up Vec, w, h, r float64, n int) *Shell {
	l := Sub(b, a)
	z := Unit(l)
	x := Unit(Cross(up, z))
	y := Cross(z, x)
	mid := Lerp(a, b, 0.5)
	return Box(w, h, Len(l), r, n).Map(func(p Vec) Vec {
		return Add(mid, Add(Scale(x, p[0]), Add(Scale(y, p[1]), Scale(z, p[2]))))
	})
}

// Grid is an open sheet of nu by nv cells; f gives its points for u and v from 0 to 1 and the UVs are u and v.
func Grid(nu, nv int, f func(u, v float64) Vec) *Shell {
	s := &Shell{}
	for j := range nv + 1 {
		for i := range nu + 1 {
			u, v := float64(i)/float64(nu), float64(j)/float64(nv)
			s.vert(f(u, v), u, v)
		}
	}
	for j := range nv {
		for i := range nu {
			a := j*(nu+1) + i
			s.quad(a, a+nu+1, a+nu+2, a+1)
		}
	}
	return s
}

// Slab is a closed plate from the sheet f(u, v) of its top and g of its bottom, joined round the edge. The top has UVs u and v, V down the image when f runs from the back to the front; the image's outermost rows cover the edge, and the bottom shows it the right way round from below.
func Slab(nu, nv int, f, g func(u, v float64) Vec) *Shell {
	const rim = 0.004
	s := Grid(nu, nv, f)
	for i, p := range s.UV {
		s.UV[i] = [2]float64{Mix(rim, 1-rim, p[0]), Mix(rim, 1-rim, p[1])}
	}
	n := len(s.P)
	under := Grid(nu, nv, g)
	s.P = append(s.P, under.P...)
	for _, p := range under.UV {
		s.UV = append(s.UV, [2]float64{1 - p[0], p[1]})
	}
	for _, t := range under.T {
		s.T = append(s.T, [3]int{t[0] + n, t[2] + n, t[1] + n})
	}
	at := func(i, j int) int { return j*(nu+1) + i }
	edge := func(ai, aj, bi, bj int) {
		out := func(i, j int) (u, v float64) {
			u, v = s.UV[at(i, j)][0], s.UV[at(i, j)][1]
			switch {
			case ai == bi:
				u = float64(i / nu)
			default:
				v = float64(j / nv)
			}
			return u, v
		}
		top := func(i, j int) int { k := at(i, j); return s.vert(s.P[k], s.UV[k][0], s.UV[k][1]) }
		low := func(i, j int) int { u, v := out(i, j); return s.vert(s.P[at(i, j)+n], u, v) }
		s.quad(top(ai, aj), top(bi, bj), low(bi, bj), low(ai, aj))
	}
	for i := range nu {
		edge(i, 0, i+1, 0)
		edge(i+1, nv, i, nv)
	}
	for j := range nv {
		edge(0, j+1, 0, j)
		edge(nu, j, nu, j+1)
	}
	return s
}

// Extrude pushes a polygon in X and Y, counter-clockwise, from -depth/2 to depth/2 along Z, its edges cut back by bevel in n steps.
func Extrude(poly [][2]float64, depth, bevel float64, n int) *Shell {
	s := &Shell{}
	type level struct{ in, z float64 }
	var levels []level
	for i := range n + 1 {
		a := math.Pi / 2 * float64(i) / float64(max(n, 1))
		levels = append(levels, level{bevel * (1 - math.Sin(a)), -depth/2 + bevel*(1-math.Cos(a))})
	}
	if bevel <= 0 {
		levels = []level{{0, -depth / 2}}
	}
	for i := len(levels) - 1; i >= 0; i-- {
		levels = append(levels, level{levels[i].in, -levels[i].z})
	}
	m := len(poly)
	inset := func(d float64) [][2]float64 {
		out := make([][2]float64, m)
		for i := range poly {
			a, b, c := poly[(i+m-1)%m], poly[i], poly[(i+1)%m]
			n1, n2 := edgeNormal(a, b), edgeNormal(b, c)
			k := 1 + n1[0]*n2[0] + n1[1]*n2[1]
			k = max(k, 0.3)
			out[i] = [2]float64{b[0] - d*(n1[0]+n2[0])/k, b[1] - d*(n1[1]+n2[1])/k}
		}
		return out
	}
	for li, l := range levels {
		ring := inset(l.in)
		u := 0.0
		for i := range m + 1 {
			p := ring[i%m]
			if i > 0 {
				q := poly[i-1]
				u += math.Hypot(poly[i%m][0]-q[0], poly[i%m][1]-q[1])
			}
			s.vert(Vec{p[0], p[1], l.z}, u, -l.z)
		}
		if li > 0 {
			for i := range m {
				a := (li-1)*(m+1) + i
				s.quad(a, a+1, a+m+2, a+m+1)
			}
		}
	}
	ring := inset(levels[0].in)
	tris := earClip(ring)
	for _, end := range []int{0, len(levels) - 1} {
		base := len(s.P)
		for _, p := range ring {
			s.vert(Vec{p[0], p[1], levels[end].z}, p[0], -p[1])
		}
		for _, t := range tris {
			if end == 0 {
				t[1], t[2] = t[2], t[1]
			}
			s.T = append(s.T, [3]int{base + t[0], base + t[1], base + t[2]})
		}
	}
	return s
}

func edgeNormal(a, b [2]float64) [2]float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := max(math.Hypot(dx, dy), 1e-12)
	return [2]float64{dy / l, -dx / l}
}

// earClip triangulates a simple counter-clockwise polygon.
func earClip(p [][2]float64) [][3]int {
	idx := make([]int, len(p))
	for i := range idx {
		idx[i] = i
	}
	area := func(a, b, c [2]float64) float64 { return (b[0]-a[0])*(c[1]-a[1]) - (c[0]-a[0])*(b[1]-a[1]) }
	var out [][3]int
	for len(idx) > 3 {
		best, at := -1.0, 0
		for i := range idx {
			a, b, c := idx[(i+len(idx)-1)%len(idx)], idx[i], idx[(i+1)%len(idx)]
			if area(p[a], p[b], p[c]) <= 0 {
				continue
			}
			clear := true
			for _, q := range idx {
				if q != a && q != b && q != c && area(p[a], p[b], p[q]) >= 0 && area(p[b], p[c], p[q]) >= 0 && area(p[c], p[a], p[q]) >= 0 {
					clear = false
					break
				}
			}
			// The ear with the shortest cut keeps the triangles even.
			if d := math.Hypot(p[a][0]-p[c][0], p[a][1]-p[c][1]); clear && (best < 0 || d < best) {
				best, at = d, i
			}
		}
		n := len(idx)
		out = append(out, [3]int{idx[(at+n-1)%n], idx[at], idx[(at+1)%n]})
		idx = append(idx[:at], idx[at+1:]...)
	}
	return append(out, [3]int{idx[0], idx[1], idx[2]})
}

// Loft joins rings of as many points each, every ring counter-clockwise seen from the end, and closes both ends with a fan about the ring's middle.
func Loft(rings [][]Vec) *Shell {
	s := &Shell{}
	n := len(rings[0])
	girth := 0.0
	for k := range n {
		girth += Len(Sub(rings[0][(k+1)%n], rings[0][k]))
	}
	v := 0.0
	middle := func(r []Vec) Vec {
		var c Vec
		for _, p := range r {
			c = Add(c, Scale(p, 1/float64(n)))
		}
		return c
	}
	for i, r := range rings {
		if i > 0 {
			step := 0.0
			for k := range r {
				step += Len(Sub(r[k], rings[i-1][k])) / float64(n)
			}
			v += step
		}
		for k := range n + 1 {
			s.vert(r[k%n], girth*float64(k)/float64(n), -v)
		}
	}
	for i := range len(rings) - 1 {
		for k := range n {
			a := i*(n+1) + k
			s.quad(a, a+1, a+n+2, a+n+1)
		}
	}
	for _, end := range []int{0, len(rings) - 1} {
		c := s.vert(middle(rings[end]), 0, 0)
		first := len(s.P)
		x := Unit(Sub(rings[end][0], s.P[c]))
		y := Unit(Cross(Cross(x, Sub(rings[end][n/4], s.P[c])), x))
		for _, p := range rings[end] {
			d := Sub(p, s.P[c])
			s.vert(p, Dot(d, x), -Dot(d, y))
		}
		for k := range n {
			a, b := first+k, first+(k+1)%n
			if end == 0 {
				a, b = b, a
			}
			s.T = append(s.T, [3]int{c, a, b})
		}
	}
	return s
}

// Spout sweeps an open pipe along path: a tube of the given size whose far end is a rounded lip of the wall's thickness, hollow back to depth of its points.
func Spout(path []Vec, up Vec, segs int, wall float64, depth int, size func(t float64) (side, over float64)) *Shell {
	n := len(path)
	side, over := Frames(path, up)
	ring := func(i int, in, along float64) []Vec {
		w, h := size(float64(i) / float64(n-1))
		t := Unit(Sub(path[min(i+1, n-1)], path[max(i-1, 0)]))
		r := make([]Vec, segs)
		for k := range r {
			sin, cos := math.Sincos(2 * math.Pi * float64(k) / float64(segs))
			r[k] = Add(Add(path[i], Scale(t, along)), Add(Scale(side[i], (w-in)*cos), Scale(over[i], (h-in)*sin)))
		}
		return r
	}
	var rings [][]Vec
	for i := range n {
		rings = append(rings, ring(i, 0, 0))
	}
	rings = append(rings, ring(n-1, wall*0.2, wall*0.4), ring(n-1, wall*0.5, wall*0.5), ring(n-1, wall*0.8, wall*0.4))
	for i := range depth {
		rings = append(rings, ring(n-1-i, wall, 0))
	}
	return Loft(rings)
}

// Fit lays the shell's UVs out on a rectangle of an image, which runs from u0, v0 at its top left to u1, v1.
func (s *Shell) Fit(u0, v0, u1, v1 float64) *Shell {
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, p := range s.UV {
		for k := range 2 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	for i, p := range s.UV {
		s.UV[i] = [2]float64{Mix(u0, u1, (p[0]-lo[0])/max(hi[0]-lo[0], 1e-12)), Mix(v0, v1, (p[1]-lo[1])/max(hi[1]-lo[1], 1e-12))}
	}
	return s
}

// Torus is a ring about Y of radius r at height y, its section an ellipse of half width a and half height b.
func Torus(r, y, a, b float64, segs, around int) *Shell {
	var p [][2]float64
	for i := range around + 1 {
		sin, cos := math.Sincos(2*math.Pi*float64(i%around)/float64(around) - math.Pi/2)
		p = append(p, [2]float64{r + a*cos, y + b*sin})
	}
	return Lathe(p, segs)
}

// Join adds the faces of other shells, which stay pieces of their own.
func (s *Shell) Join(others ...*Shell) *Shell {
	for _, o := range others {
		n := len(s.P)
		s.P, s.UV = append(s.P, o.P...), append(s.UV, o.UV...)
		for _, t := range o.T {
			s.T = append(s.T, [3]int{t[0] + n, t[1] + n, t[2] + n})
		}
	}
	return s
}

// Mirror swaps left and right and turns the faces round, so that they still look outwards.
func (s *Shell) Mirror() *Shell {
	for i := range s.P {
		s.P[i][0] = -s.P[i][0]
	}
	for i, t := range s.T {
		s.T[i] = [3]int{t[0], t[2], t[1]}
	}
	return s
}
