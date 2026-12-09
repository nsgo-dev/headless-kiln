package scene

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// SurfaceKind names an analytic surface EncodeSTEP can write a curved face on.
type SurfaceKind uint8

const (
	SurfaceCylinder SurfaceKind = iota + 1
	SurfaceCone
	SurfaceSphere
	SurfaceTorus
)

// Surface is an exact surface of revolution that some triangles of a drawable approximate, in the drawable's mesh coordinates.
type Surface struct {
	Kind SurfaceKind
	// Origin is a point on the axis: the centre of a sphere or torus, and the point where a cone has radius Radius.
	Origin [3]float64
	// Axis is the unit axis, and Ref a unit direction perpendicular to it where a seam may run.
	Axis, Ref [3]float64
	// Radius is the radius of a cylinder or sphere, a cone's radius at Origin and a torus's major radius.
	Radius float64
	// Minor is a torus's tube radius.
	Minor float64
	// Slope is how much a cone's radius grows per unit along Axis.
	Slope float64
}

// DrawableSurfaces says which Surface each triangle of a drawable's parts lies on: Parts[i][t] indexes Surfaces for triangle t of part i, or is -1. A part whose triangle count differs from its list is taken as having none.
type DrawableSurfaces struct {
	Surfaces []Surface
	Parts    [][]int32
}

// transformed maps s by m, a similarity, scaling its radii by the scale of m's first column.
func (s Surface) transformed(m math3d.Mat4) Surface {
	pt := func(p [3]float64) [3]float64 {
		var o [3]float64
		for r := range 3 {
			o[r] = float64(m.At(r, 0))*p[0] + float64(m.At(r, 1))*p[1] + float64(m.At(r, 2))*p[2] + float64(m.At(r, 3))
		}
		return o
	}
	dir := func(d [3]float64) [3]float64 {
		var o [3]float64
		for r := range 3 {
			o[r] = float64(m.At(r, 0))*d[0] + float64(m.At(r, 1))*d[1] + float64(m.At(r, 2))*d[2]
		}
		return o
	}
	sc := math.Sqrt(dot3(dir([3]float64{1, 0, 0}), dir([3]float64{1, 0, 0})))
	out := s
	out.Origin = pt(s.Origin)
	out.Axis = unit3(dir(s.Axis))
	out.Ref = unit3(dir(s.Ref))
	out.Radius *= sc
	out.Minor *= sc
	return out
}

// TransformSurfaces maps the surfaces of every drawable by m, the similarity ApplyMeshModifiers reports having baked into the meshes.
func TransformSurfaces(hints map[*scenemodel.Drawable]DrawableSurfaces, m math3d.Mat4) {
	for _, h := range hints {
		for i, s := range h.Surfaces {
			h.Surfaces[i] = s.transformed(m)
		}
	}
}

// stepSurface is a face's surface in the file's Z-up frame and unit: a plane (kind 0) through o with normal a, or a Surface with a cone's axis turned so that it widens along it.
type stepSurface struct {
	kind   SurfaceKind
	o, a   [3]float64
	ref    [3]float64
	r      float64
	minor  float64
	slope  float64
	planar bool
}

// fileSurface converts s, in a Y-up metre frame, to the Z-up frame scaled to the file unit.
func fileSurface(s Surface, scale float64) stepSurface {
	z := func(p [3]float64) [3]float64 { return [3]float64{p[0], -p[2], p[1]} }
	out := stepSurface{kind: s.Kind, o: scale3(z(s.Origin), scale), a: unit3(z(s.Axis)), r: s.Radius * scale, minor: s.Minor * scale, slope: s.Slope}
	// The reference direction is made exactly perpendicular to the axis.
	ref := z(s.Ref)
	out.ref = unit3(sub3(ref, scale3(out.a, dot3(ref, out.a))))
	if out.kind == SurfaceCone {
		switch {
		case out.slope == 0:
			out.kind = SurfaceCylinder
		case out.slope < 0:
			out.a, out.slope = scale3(out.a, -1), -out.slope
		}
	}
	return out
}

// radial splits p about the axis into its height along it, its distance from it and the unit direction away from it, which is zero on the axis.
func (s *stepSurface) radial(p [3]float64) (h, rho float64, dir [3]float64) {
	q := sub3(p, s.o)
	h = dot3(q, s.a)
	rv := sub3(q, scale3(s.a, h))
	rho = norm3(rv)
	if rho > 0 {
		dir = scale3(rv, 1/rho)
	}
	return h, rho, dir
}

// dist is how far p is from the surface.
func (s *stepSurface) dist(p [3]float64) float64 {
	if s.planar {
		return math.Abs(dot3(sub3(p, s.o), s.a))
	}
	h, rho, _ := s.radial(p)
	switch s.kind {
	case SurfaceCylinder:
		return math.Abs(rho - s.r)
	case SurfaceCone:
		want := s.r + s.slope*h
		if want < 0 {
			return math.Hypot(rho, h+s.r/s.slope)
		}
		return math.Abs(rho-want) / math.Sqrt(1+s.slope*s.slope)
	case SurfaceSphere:
		return math.Abs(math.Hypot(rho, h) - s.r)
	case SurfaceTorus:
		return math.Abs(math.Hypot(rho-s.r, h) - s.minor)
	}
	return math.Inf(1)
}

// normal is the surface's outward normal at p, the direction STEP gives the surface.
func (s *stepSurface) normal(p [3]float64) [3]float64 {
	if s.planar {
		return s.a
	}
	h, rho, d := s.radial(p)
	switch s.kind {
	case SurfaceCylinder:
		return d
	case SurfaceCone:
		c := 1 / math.Sqrt(1+s.slope*s.slope)
		return sub3(scale3(d, c), scale3(s.a, s.slope*c))
	case SurfaceSphere:
		return unit3(add3(scale3(d, rho), scale3(s.a, h)))
	case SurfaceTorus:
		return unit3(add3(scale3(d, rho-s.r), scale3(s.a, h)))
	}
	return [3]float64{}
}

// theta is p's angle about the axis from the reference direction; ok is false on the axis.
func (s *stepSurface) theta(p [3]float64, tol float64) (float64, bool) {
	_, rho, d := s.radial(p)
	if rho <= tol {
		return 0, false
	}
	return math.Atan2(dot3(d, cross3(s.a, s.ref)), dot3(d, s.ref)), true
}

// phi is p's angle around a torus's tube, zero on its outer equator.
func (s *stepSurface) phi(p [3]float64, _ float64) (float64, bool) {
	h, rho, _ := s.radial(p)
	return math.Atan2(h, rho-s.r), true
}

// wrapAngle maps a to (-pi, pi].
func wrapAngle(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	switch {
	case a > math.Pi:
		a -= 2 * math.Pi
	case a <= -math.Pi:
		a += 2 * math.Pi
	}
	return a
}

// stepCurve is the exact curve of one edge: a line, or a conic with centre c, unit normal n and unit x axis, radius r1 along x and r2 along n x x, a circle when they are equal.
type stepCurve struct {
	line   bool
	c, n   [3]float64
	x      [3]float64
	r1, r2 float64
}

func (c *stepCurve) y() [3]float64 { return cross3(c.n, c.x) }

func (c *stepCurve) at(t float64) [3]float64 {
	return add3(c.c, add3(scale3(c.x, c.r1*math.Cos(t)), scale3(c.y(), c.r2*math.Sin(t))))
}

// param is p's parameter on the conic and how far p is from it.
func (c *stepCurve) param(p [3]float64) (t, off float64) {
	q := sub3(p, c.c)
	u, v := dot3(q, c.x)/c.r1, dot3(q, c.y())/c.r2
	return math.Atan2(v, u), max(math.Abs(dot3(q, c.n)), math.Abs(math.Hypot(u, v)-1)*min(c.r1, c.r2))
}

// fitConic checks that the chain pts runs along conic c once, in either direction, with every point within tol, and that the conic between them lies on every surface in on within 2 tol; it returns c turned to run with the chain.
func fitConic(c stepCurve, pts [][3]float64, closed bool, on []*stepSurface, tol float64) (stepCurve, bool) {
	if c.r1 <= tol || c.r2 <= tol {
		return c, false
	}
	ts := make([]float64, len(pts))
	for i, p := range pts {
		t, off := c.param(p)
		if off > tol {
			return c, false
		}
		ts[i] = t
	}
	if wrapAngle(ts[1]-ts[0]) < 0 {
		c.n = scale3(c.n, -1)
		for i := range ts {
			ts[i] = -ts[i]
		}
	}
	total := 0.0
	for i := 0; i+1 < len(ts); i++ {
		d := wrapAngle(ts[i+1] - ts[i])
		if d <= 1e-9 {
			return c, false
		}
		for _, f := range [3]float64{0.25, 0.5, 0.75} {
			q := c.at(ts[i] + f*d)
			for _, s := range on {
				if s.dist(q) > 2*tol {
					return c, false
				}
			}
		}
		total += d
	}
	if closed != (math.Abs(total-2*math.Pi) < 1e-6) || total > 2*math.Pi+1e-6 {
		return c, false
	}
	return c, true
}

// fitLine checks that pts run straight and forward from the first to the last within tol, and that the line between them lies on every surface in on within 2 tol.
func fitLine(pts [][3]float64, on []*stepSurface, tol float64) bool {
	d := sub3(pts[len(pts)-1], pts[0])
	l := norm3(d)
	if l <= tol {
		return false
	}
	d = scale3(d, 1/l)
	prev := 0.0
	for i, p := range pts {
		q := sub3(p, pts[0])
		t := dot3(q, d)
		if norm3(sub3(q, scale3(d, t))) > tol || (i > 0 && t <= prev) {
			return false
		}
		prev = t
		if i == 0 {
			continue
		}
		for _, f := range [3]float64{0.25, 0.5, 0.75} {
			m := add3(scale3(pts[i-1], 1-f), scale3(p, f))
			for _, s := range on {
				if s.dist(m) > 2*tol {
					return false
				}
			}
		}
	}
	return true
}

// circleThrough returns the circle through a, b and c, or false when they are collinear.
func circleThrough(a, b, c [3]float64) (stepCurve, bool) {
	ab, ac := sub3(b, a), sub3(c, a)
	n := cross3(ab, ac)
	nn := dot3(n, n)
	if nn <= 1e-24*dot3(ab, ab)*dot3(ac, ac) {
		return stepCurve{}, false
	}
	// The circumcentre of a triangle, from its edge vectors.
	off := scale3(add3(scale3(cross3(n, ab), dot3(ac, ac)), scale3(cross3(ac, n), dot3(ab, ab))), 1/(2*nn))
	centre := add3(a, off)
	r := norm3(off)
	return stepCurve{c: centre, n: unit3(n), x: unit3(sub3(a, centre)), r1: r, r2: r}, true
}

// conicCandidates lists the conics the chain pts between faces on surfaces s1 and s2 may run along: circles about either axis, the circle a plane cuts from a sphere, the circle through three of its points and the ellipse a plane cuts from a cylinder.
func conicCandidates(pts [][3]float64, closed bool, s1, s2 *stepSurface, tol float64) []stepCurve {
	var out []stepCurve
	p0 := pts[0]
	circle := func(centre, n [3]float64) {
		x := sub3(p0, centre)
		x = sub3(x, scale3(n, dot3(x, n)))
		r := norm3(x)
		if r > tol {
			out = append(out, stepCurve{c: centre, n: n, x: scale3(x, 1/r), r1: r, r2: r})
		}
	}
	for _, s := range [2]*stepSurface{s1, s2} {
		if !s.planar {
			h, _, _ := s.radial(p0)
			circle(add3(s.o, scale3(s.a, h)), s.a)
		}
	}
	for _, pair := range [2][2]*stepSurface{{s1, s2}, {s2, s1}} {
		pl, o := pair[0], pair[1]
		if !pl.planar || o.planar {
			continue
		}
		if o.kind == SurfaceSphere {
			circle(sub3(o.o, scale3(pl.a, dot3(sub3(o.o, pl.o), pl.a))), pl.a)
		}
		if o.kind == SurfaceCylinder {
			cosA := dot3(pl.a, o.a)
			if math.Abs(cosA) > 1e-6 && math.Abs(cosA) < 1-1e-9 {
				centre := add3(o.o, scale3(o.a, dot3(sub3(pl.o, o.o), pl.a)/cosA))
				minor := unit3(cross3(o.a, pl.a))
				major := unit3(cross3(pl.a, minor))
				out = append(out, stepCurve{c: centre, n: pl.a, x: major, r1: o.r / math.Abs(cosA), r2: o.r})
			}
		}
	}
	if k := len(pts) - 1; k >= 2 {
		a, b, c := pts[0], pts[k/2], pts[k]
		if closed {
			a, b, c = pts[0], pts[k/3], pts[2*k/3]
		}
		if cc, ok := circleThrough(a, b, c); ok {
			out = append(out, cc)
		}
	}
	return out
}
