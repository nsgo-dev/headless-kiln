// Package blendcurve evaluates Blender's legacy curve and surface objects (the Curve, Nurb, BezTriple and BPoint data of OB_CURVES_LEGACY and OB_SURF) and turns them into the meshes Blender evaluates for them, so a converted .blend keeps its pipes, cables, logos and lofted shapes.
//
// It is written from Blender's documented behaviour (Bezier segments at the spline's resolution, NURBS from their order, knots and weights, bevel depth and resolution, extrude, offset, fill modes, taper and bevel objects, twist modes) and held to the meshes Blender 5.2 evaluates by the fixtures under formats/blend/testdata, vertex for vertex; it shares no code with Blender.
//
// Blender evaluates a curve in two ways, and Curve.Mesh follows both. Without bevel or extrude a curve takes its points from Blender's curve geometry (Spline.Evaluate, NURBS at Resolution points per knot span): a wire of them, or for a filled 2D curve one face up over its closed splines. With either it is swept along Blender's bevel list (Curve.Paths, NURBS at Resolution points per control point), its 2D fills and end caps first and the swept surfaces after them, spline by spline. The tangent twist mode, twist smoothing and bevel start and end factors are not modelled; the caller reports them.
package blendcurve

import "math"

// Vec3 is a point or direction in the curve's object space, Z up.
type Vec3 = [3]float64

// SplineType is a spline's kind, numbered as Blender numbers it (Nurb.type).
type SplineType int

// Spline types.
const (
	Poly   SplineType = 0
	Bezier SplineType = 1
	NURBS  SplineType = 4
)

// Interp is how a Bezier spline's tilt or radius runs between its points in the bevel sweep (Nurb.tilt_interp and radius_interp).
type Interp int

// Interpolation modes.
const (
	Linear   Interp = 0
	Cardinal Interp = 1
	BSpline  Interp = 2
	Ease     Interp = 3
)

// Point is one control point: its position, NURBS weight, Bezier handles (and whether each is a vector handle), tilt in radians and radius.
type Point struct {
	Pos         Vec3
	Weight      float64
	Left, Right Vec3
	// LeftVector and RightVector mark vector handles: a segment between a vector right handle and a vector left handle is a straight line, evaluated as its first point alone.
	LeftVector, RightVector bool
	// LeftAuto, RightAuto, LeftAligned and RightAligned mark automatic and aligned handles, which Spline.Recalculate places again after the points move.
	LeftAuto, RightAuto, LeftAligned, RightAligned bool
	Tilt, Radius                                   float64
}

// Smooth reports whether p's handles are not vector ones and lie on one line through it, pointing opposite ways, as a glyph outline's smooth points have them, which Blender gives aligned handles: its glyphs show at most 0.006 of the handles' lengths across, and 0.87 at a corner.
func (p Point) Smooth() bool {
	ux, uy := p.Pos[0]-p.Left[0], p.Pos[1]-p.Left[1]
	vx, vy := p.Right[0]-p.Pos[0], p.Right[1]-p.Pos[1]
	n := math.Hypot(ux, uy) * math.Hypot(vx, vy)
	return !p.LeftVector && !p.RightVector && n > 0 && ux*vx+uy*vy > 0 && math.Abs(ux*vy-uy*vx) <= 0.05*n
}

// Dir is one parametric direction of a spline: U along a curve, U and V across a surface.
type Dir struct {
	// Points is the number of control points in this direction.
	Points int
	Order  int
	// Resolution is the evaluated points per Bezier segment, or per NURBS span or control point.
	Resolution int
	Cyclic     bool
	// Endpoint and BezierKnots are the NURBS knot modes: clamped ends, and inner knots repeated order-1 times.
	Endpoint, BezierKnots bool
}

// Spline is one spline of a curve or surface. A surface spline's points run along U first, V rows after one another.
type Spline struct {
	Type   SplineType
	Points []Point
	U, V   Dir
	// Smooth shades its faces smooth; Material is its material slot.
	Smooth   bool
	Material int
	// FillGroup keeps splines' 2D fills apart: closed splines are filled together, holes cut where one lies inside another, only with those of the same material and fill group. A text object gives each character its own, so overlapping characters fill as Blender fills them.
	FillGroup    int
	TiltInterp   Interp
	RadiusInterp Interp
}

// Sample is one evaluated point of a spline.
type Sample struct {
	Pos          Vec3
	Tilt, Radius float64
}

// Evaluate returns the spline's points as Blender's curve geometry evaluates them: a poly spline's points, Resolution points per Bezier segment (one for a straight segment between vector handles) and Resolution points per NURBS knot span, plus the end point of a spline that is not cyclic.
func (s *Spline) Evaluate() []Sample {
	switch s.Type {
	case Bezier:
		return s.bezier(false)
	case NURBS:
		if s.evaluates() {
			return s.nurbs(false)
		}
	}
	return s.poly()
}

// evaluates reports whether a NURBS spline can be evaluated (validNURBS); as curve geometry, one that cannot gives its control points, and swept with a bevel it gives nothing.
func (s *Spline) evaluates() bool {
	d := s.U
	d.Points = len(s.Points)
	return validNURBS(d)
}

func (s *Spline) poly() []Sample {
	out := make([]Sample, len(s.Points))
	for i, p := range s.Points {
		out[i] = Sample{Pos: p.Pos, Tilt: p.Tilt, Radius: p.Radius}
	}
	return out
}

// bezier evaluates a Bezier spline. The bevel sweep (legacy) starts a cyclic spline at its closing segment and runs tilt and radius through the spline's interpolation modes; the curve geometry starts at the first point and runs them linearly.
func (s *Spline) bezier(legacy bool) []Sample {
	pts := s.Points
	n := len(pts)
	if n == 0 {
		return nil
	}
	if n == 1 {
		return []Sample{{Pos: pts[0].Pos, Tilt: pts[0].Tilt, Radius: pts[0].Radius}}
	}
	res := max(1, s.U.Resolution)
	cyclic := s.U.Cyclic
	segs := n - 1
	if cyclic {
		segs = n
	}
	at := func(i int) Point {
		if cyclic {
			return pts[((i%n)+n)%n]
		}
		return pts[max(0, min(n-1, i))]
	}
	var out []Sample
	for k := range segs {
		i := k
		if legacy && cyclic {
			i = k - 1
		}
		a, b := at(i), at(i+1)
		if a.RightVector && b.LeftVector {
			out = append(out, Sample{Pos: a.Pos, Tilt: a.Tilt, Radius: a.Radius})
			continue
		}
		for j := range res {
			t := float64(j) / float64(res)
			sm := Sample{Pos: cubic(a.Pos, a.Right, b.Left, b.Pos, t)}
			if legacy {
				sm.Tilt = interp(s.TiltInterp, at(i-1).Tilt, a.Tilt, b.Tilt, at(i+2).Tilt, t)
				sm.Radius = interp(s.RadiusInterp, at(i-1).Radius, a.Radius, b.Radius, at(i+2).Radius, t)
			} else {
				sm.Tilt = a.Tilt + (b.Tilt-a.Tilt)*t
				sm.Radius = a.Radius + (b.Radius-a.Radius)*t
			}
			out = append(out, sm)
		}
	}
	if !cyclic {
		p := pts[n-1]
		out = append(out, Sample{Pos: p.Pos, Tilt: p.Tilt, Radius: p.Radius})
	}
	return out
}

func cubic(p0, p1, p2, p3 Vec3, t float64) Vec3 {
	u := 1 - t
	a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
	return Vec3{a*p0[0] + b*p1[0] + c*p2[0] + d*p3[0], a*p0[1] + b*p1[1] + c*p2[1] + d*p3[1], a*p0[2] + b*p1[2] + c*p2[2] + d*p3[2]}
}

// cardinalTension is the tension of the cardinal interpolation Blender's tilt and radius use.
const cardinalTension = 0.71

// interp runs a value from b (t=0) to c (t=1) by mode, a and d being the values at the points before and after.
func interp(mode Interp, a, b, c, d, t float64) float64 {
	switch mode {
	case Ease:
		f := 3*t*t - 2*t*t*t
		return b + (c-b)*f
	case Cardinal:
		s := cardinalTension
		t2, t3 := t*t, t*t*t
		w0 := -s*t3 + 2*s*t2 - s*t
		w1 := (2-s)*t3 + (s-3)*t2 + 1
		w2 := (s-2)*t3 + (3-2*s)*t2 + s*t
		w3 := s*t3 - s*t2
		return w0*a + w1*b + w2*c + w3*d
	case BSpline:
		t2, t3 := t*t, t*t*t
		w0 := (1 - 3*t + 3*t2 - t3) / 6
		w1 := (4 - 6*t2 + 3*t3) / 6
		w2 := (1 + 3*t + 3*t2 - 3*t3) / 6
		w3 := t3 / 6
		return w0*a + w1*b + w2*c + w3*d
	}
	return b + (c-b)*t
}

func add(a, b Vec3) Vec3           { return Vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec3) Vec3           { return Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a Vec3, s float64) Vec3 { return Vec3{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b Vec3) float64        { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b Vec3) Vec3 {
	return Vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a Vec3) float64 { return math.Sqrt(dot(a, a)) }
func normalize(a Vec3) Vec3 {
	if l := length(a); l > 0 {
		return scale(a, 1/l)
	}
	return a
}

// rotate turns v about the unit axis by angle radians (Rodrigues).
func rotate(v, axis Vec3, angle float64) Vec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return add(add(scale(v, c), scale(cross(axis, v), s)), scale(axis, dot(axis, v)*(1-c)))
}
