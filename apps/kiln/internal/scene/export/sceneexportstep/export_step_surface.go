package sceneexportstep

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	SurfaceCylinder scenecore.SurfaceKind = iota + 1
	SurfaceCone
	SurfaceSphere
	SurfaceTorus
)

// TransformSurfaces maps the surfaces of every drawable by m, the similarity ApplyMeshModifiers reports having baked into the meshes.
func TransformSurfaces(hints map[*scenemodel.Drawable]scenecore.DrawableSurfaces, m math3d.Mat4) {
	for _, h := range hints {
		for i, s := range h.Surfaces {
			h.Surfaces[i] = s.Transformed(m)
		}
	}
}

// stepSurface is a face's surface in the file's Z-up frame and unit: a plane (kind 0) through o with normal a, or a Surface with a cone's axis turned so that it widens along it.
type stepSurface struct {
	kind   scenecore.SurfaceKind
	o, a   [3]float64
	ref    [3]float64
	r      float64
	minor  float64
	slope  float64
	planar bool
}

// fileSurface converts s, in a Y-up metre frame, to the Z-up frame scaled to the file unit.
func fileSurface(s scenecore.Surface, scale float64) stepSurface {
	z := func(p [3]float64) [3]float64 { return [3]float64{p[0], -p[2], p[1]} }
	out := stepSurface{kind: s.Kind, o: scenesculpt.Scale3(z(s.Origin), scale), a: scenesculpt.Unit3(z(s.Axis)), r: s.Radius * scale, minor: s.Minor * scale, slope: s.Slope}
	// The reference direction is made exactly perpendicular to the axis.
	ref := z(s.Ref)
	out.ref = scenesculpt.Unit3(scenecore3.Sub3(ref, scenesculpt.Scale3(out.a, scenecore3.Dot3(ref, out.a))))
	if out.kind == SurfaceCone {
		switch {
		case out.slope == 0:
			out.kind = SurfaceCylinder
		case out.slope < 0:
			out.a, out.slope = scenesculpt.Scale3(out.a, -1), -out.slope
		}
	}
	return out
}

// radial splits p about the axis into its height along it, its distance from it and the unit direction away from it, which is zero on the axis.
func (s *stepSurface) Radial(p [3]float64) (h, rho float64, dir [3]float64) {
	q := scenecore3.Sub3(p, s.o)
	h = scenecore3.Dot3(q, s.a)
	rv := scenecore3.Sub3(q, scenesculpt.Scale3(s.a, h))
	rho = scenesculpt.Norm3(rv)
	if rho > 0 {
		dir = scenesculpt.Scale3(rv, 1/rho)
	}
	return h, rho, dir
}

// dist is how far p is from the surface.
func (s *stepSurface) Dist(p [3]float64) float64 {
	if s.planar {
		return math.Abs(scenecore3.Dot3(scenecore3.Sub3(p, s.o), s.a))
	}
	h, rho, _ := s.Radial(p)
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
func (s *stepSurface) Normal(p [3]float64) [3]float64 {
	if s.planar {
		return s.a
	}
	h, rho, d := s.Radial(p)
	switch s.kind {
	case SurfaceCylinder:
		return d
	case SurfaceCone:
		c := 1 / math.Sqrt(1+s.slope*s.slope)
		return scenecore3.Sub3(scenesculpt.Scale3(d, c), scenesculpt.Scale3(s.a, s.slope*c))
	case SurfaceSphere:
		return scenesculpt.Unit3(scenecore1.Add3(scenesculpt.Scale3(d, rho), scenesculpt.Scale3(s.a, h)))
	case SurfaceTorus:
		return scenesculpt.Unit3(scenecore1.Add3(scenesculpt.Scale3(d, rho-s.r), scenesculpt.Scale3(s.a, h)))
	}
	return [3]float64{}
}

// theta is p's angle about the axis from the reference direction; ok is false on the axis.
func (s *stepSurface) theta(p [3]float64, tol float64) (float64, bool) {
	_, rho, d := s.Radial(p)
	if rho <= tol {
		return 0, false
	}
	return math.Atan2(scenecore3.Dot3(d, scenecore3.Cross3(s.a, s.ref)), scenecore3.Dot3(d, s.ref)), true
}

// phi is p's angle around a torus's tube, zero on its outer equator.
func (s *stepSurface) phi(p [3]float64, _ float64) (float64, bool) {
	h, rho, _ := s.Radial(p)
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

func (c *stepCurve) Y() [3]float64 { return scenecore3.Cross3(c.n, c.x) }

func (c *stepCurve) At(t float64) [3]float64 {
	return scenecore1.Add3(c.c, scenecore1.Add3(scenesculpt.Scale3(c.x, c.r1*math.Cos(t)), scenesculpt.Scale3(c.Y(), c.r2*math.Sin(t))))
}

// param is p's parameter on the conic and how far p is from it.
func (c *stepCurve) param(p [3]float64) (t, off float64) {
	q := scenecore3.Sub3(p, c.c)
	u, v := scenecore3.Dot3(q, c.x)/c.r1, scenecore3.Dot3(q, c.Y())/c.r2
	return math.Atan2(v, u), max(math.Abs(scenecore3.Dot3(q, c.n)), math.Abs(math.Hypot(u, v)-1)*min(c.r1, c.r2))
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
		c.n = scenesculpt.Scale3(c.n, -1)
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
			q := c.At(ts[i] + f*d)
			for _, s := range on {
				if s.Dist(q) > 2*tol {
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
	d := scenecore3.Sub3(pts[len(pts)-1], pts[0])
	l := scenesculpt.Norm3(d)
	if l <= tol {
		return false
	}
	d = scenesculpt.Scale3(d, 1/l)
	prev := 0.0
	for i, p := range pts {
		q := scenecore3.Sub3(p, pts[0])
		t := scenecore3.Dot3(q, d)
		if scenesculpt.Norm3(scenecore3.Sub3(q, scenesculpt.Scale3(d, t))) > tol || (i > 0 && t <= prev) {
			return false
		}
		prev = t
		if i == 0 {
			continue
		}
		for _, f := range [3]float64{0.25, 0.5, 0.75} {
			m := scenecore1.Add3(scenesculpt.Scale3(pts[i-1], 1-f), scenesculpt.Scale3(p, f))
			for _, s := range on {
				if s.Dist(m) > 2*tol {
					return false
				}
			}
		}
	}
	return true
}

// circleThrough returns the circle through a, b and c, or false when they are collinear.
func circleThrough(a, b, c [3]float64) (stepCurve, bool) {
	ab, ac := scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)
	n := scenecore3.Cross3(ab, ac)
	nn := scenecore3.Dot3(n, n)
	if nn <= 1e-24*scenecore3.Dot3(ab, ab)*scenecore3.Dot3(ac, ac) {
		return stepCurve{}, false
	}
	// The circumcentre of a triangle, from its edge vectors.
	off := scenesculpt.Scale3(scenecore1.Add3(scenesculpt.Scale3(scenecore3.Cross3(n, ab), scenecore3.Dot3(ac, ac)), scenesculpt.Scale3(scenecore3.Cross3(ac, n), scenecore3.Dot3(ab, ab))), 1/(2*nn))
	centre := scenecore1.Add3(a, off)
	r := scenesculpt.Norm3(off)
	return stepCurve{c: centre, n: scenesculpt.Unit3(n), x: scenesculpt.Unit3(scenecore3.Sub3(a, centre)), r1: r, r2: r}, true
}

// conicCandidates lists the conics the chain pts between faces on surfaces s1 and s2 may run along: circles about either axis, the circle a plane cuts from a sphere, the circle through three of its points and the ellipse a plane cuts from a cylinder.
func conicCandidates(pts [][3]float64, closed bool, s1, s2 *stepSurface, tol float64) []stepCurve {
	var out []stepCurve
	p0 := pts[0]
	circle := func(centre, n [3]float64) {
		x := scenecore3.Sub3(p0, centre)
		x = scenecore3.Sub3(x, scenesculpt.Scale3(n, scenecore3.Dot3(x, n)))
		r := scenesculpt.Norm3(x)
		if r > tol {
			out = append(out, stepCurve{c: centre, n: n, x: scenesculpt.Scale3(x, 1/r), r1: r, r2: r})
		}
	}
	for _, s := range [2]*stepSurface{s1, s2} {
		if !s.planar {
			h, _, _ := s.Radial(p0)
			circle(scenecore1.Add3(s.o, scenesculpt.Scale3(s.a, h)), s.a)
		}
	}
	for _, pair := range [2][2]*stepSurface{{s1, s2}, {s2, s1}} {
		pl, o := pair[0], pair[1]
		if !pl.planar || o.planar {
			continue
		}
		if o.kind == SurfaceSphere {
			circle(scenecore3.Sub3(o.o, scenesculpt.Scale3(pl.a, scenecore3.Dot3(scenecore3.Sub3(o.o, pl.o), pl.a))), pl.a)
		}
		if o.kind == SurfaceCylinder {
			cosA := scenecore3.Dot3(pl.a, o.a)
			if math.Abs(cosA) > 1e-6 && math.Abs(cosA) < 1-1e-9 {
				centre := scenecore1.Add3(o.o, scenesculpt.Scale3(o.a, scenecore3.Dot3(scenecore3.Sub3(pl.o, o.o), pl.a)/cosA))
				minor := scenesculpt.Unit3(scenecore3.Cross3(o.a, pl.a))
				major := scenesculpt.Unit3(scenecore3.Cross3(pl.a, minor))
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
