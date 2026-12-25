package gncurve

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The curve primitives, each one curve with the attributes Blender 5.2 gives it: its positions and type, cyclic set only on a closed curve, and a Bezier segment's resolution and aligned handles.

// polyCurve returns one poly curve through pts, cyclic when closed.
func polyCurve(pts []v3, closed bool) *gn.Curves {
	c := &gn.Curves{CurveOffsets: []int32{0, int32(len(pts))}}
	pos := gn.NewArray(gn.TVector, len(pts))
	for i, p := range pts {
		pos.SetVec(i, p.vec())
	}
	c.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	c.Set(&gn.Attribute{Name: "curve_type", Domain: gn.Curve, DataType: gn.DInt8, Data: intArray(poly)})
	if closed {
		cy := gn.NewArray(gn.TBool, 1)
		cy.B[0] = true
		c.Set(&gn.Attribute{Name: "cyclic", Domain: gn.Curve, DataType: gn.DBool, Data: cy})
	}
	return c
}

func intArray(vals ...int) *gn.Array {
	a := gn.NewArray(gn.TInt, len(vals))
	for i, v := range vals {
		a.I[i] = int32(v)
	}
	return a
}

func vecArray(vals ...v3) *gn.Array {
	a := gn.NewArray(gn.TVector, len(vals))
	for i, v := range vals {
		a.SetVec(i, v.vec())
	}
	return a
}

func setCurve(x *gn.Exec, c *gn.Curves) { x.Set("Curve", gn.GeometryValue(&gn.Geometry{Curves: c})) }

// curveLine makes a line from Start to End, or in direction mode Length along Direction from Start.
func curveLine(x *gn.Exec) error {
	start, err := vecIn(x, "Start")
	if err != nil {
		return err
	}
	var end v3
	if x.Storage().Int("mode") == 1 {
		dir, err := vecIn(x, "Direction")
		if err != nil {
			return err
		}
		l, err := floatIn(x, "Length")
		if err != nil {
			return err
		}
		end = start.add(dir.normalized().scale(l))
	} else if end, err = vecIn(x, "End"); err != nil {
		return err
	}
	setCurve(x, polyCurve([]v3{start, end}, false))
	return nil
}

// circumcircle returns the centre of the circle through a, b and c and the normal of their plane, cross(b-a, c-a); ok is false when they lie on a line.
func circumcircle(a, b, c v3) (centre, n v3, ok bool) {
	u, w := b.sub(a), c.sub(a)
	n = u.cross(w)
	nn := n.dot(n)
	if nn < 1e-12 {
		return v3{}, v3{}, false
	}
	centre = a.add(w.cross(n).scale(u.dot(u)).add(n.cross(u).scale(w.dot(w))).scale(1 / (2 * nn)))
	return centre, n, true
}

// lineSpan returns the two outermost of three points on a line, ordered along the direction from start to end.
func lineSpan(start, mid, end v3) (v3, v3) {
	d := end.sub(start)
	a, b := start, end
	if t := mid.sub(start).dot(d); t < 0 {
		a = mid
	} else if t > d.dot(d) {
		b = mid
	}
	return a, b
}

// angleAbout returns the angle from a to b about the unit axis, in [0, 2π).
func angleAbout(a, b, axis v3) float64 {
	t := math.Atan2(axis.dot(a.cross(b)), a.dot(b))
	if t < 0 {
		t += 2 * math.Pi
	}
	return t
}

// curveCircle makes a closed circle of Resolution points: of Radius about the origin in the XY plane from the X axis, or in points mode the circle through Point 1, 2 and 3, from the point opposite the middle of Point 1 and 2, run against the turn from Point 1 through 2, with its Center; points on a line make no curve.
func curveCircle(x *gn.Exec) error {
	res, err := resolutionIn(x, "Resolution")
	if err != nil {
		return err
	}
	res = max(res, 3)
	pts := make([]v3, res)
	if x.Storage().Int("mode") == 0 {
		var q [3]v3
		for i, k := range []string{"Point 1", "Point 2", "Point 3"} {
			if q[i], err = vecIn(x, k); err != nil {
				return err
			}
		}
		c, n, ok := circumcircle(q[0], q[1], q[2])
		x.Set("Center", gn.FieldValue(gn.Single(gn.VecValue(c.vec()))))
		if !ok {
			x.Set("Curve", gn.GeometryValue(&gn.Geometry{}))
			return nil
		}
		n = n.normalized()
		r1, r2 := q[0].sub(c), q[1].sub(c)
		first := rotate(r1, n, angleAbout(r1, r2, n)/2+math.Pi)
		for i := range res {
			pts[i] = c.add(rotate(first, n, -2*math.Pi*float64(i)/float64(res)))
		}
		setCurve(x, polyCurve(pts, true))
		return nil
	}
	r, err := floatIn(x, "Radius")
	if err != nil {
		return err
	}
	for i := range res {
		a := 2 * math.Pi * float64(i) / float64(res)
		pts[i] = v3{r * math.Cos(a), r * math.Sin(a), 0}
	}
	setCurve(x, polyCurve(pts, true))
	return nil
}

// curveArc makes an arc of Resolution points: of Radius about the origin in the XY plane, Sweep Angle round from Start Angle; or in points mode the arc from Start through Middle to End, the rest of their circle with Invert Arc, its ends turned by Offset Angle, with its Center, Normal and Radius. Connect Center closes it through its centre.
func curveArc(x *gn.Exec) error {
	res, err := resolutionIn(x, "Resolution")
	if err != nil {
		return err
	}
	res = max(res, 2)
	connect, err := boolIn(x, "Connect Center")
	if err != nil {
		return err
	}
	invert, err := boolIn(x, "Invert Arc")
	if err != nil {
		return err
	}
	pts := make([]v3, res)
	var centre v3
	if x.Storage().Int("mode") == 1 {
		r, err := floatIn(x, "Radius")
		if err != nil {
			return err
		}
		a0, err := floatIn(x, "Start Angle")
		if err != nil {
			return err
		}
		sweep, err := floatIn(x, "Sweep Angle")
		if err != nil {
			return err
		}
		if invert {
			// The inverted arc keeps its start and turns a full circle less, the rest of the circle the other way for a positive sweep.
			sweep -= 2 * math.Pi
		}
		for i := range res {
			a := a0 + sweep*float64(i)/float64(res-1)
			pts[i] = v3{r * math.Cos(a), r * math.Sin(a), 0}
		}
	} else {
		start, err := vecIn(x, "Start")
		if err != nil {
			return err
		}
		mid, err := vecIn(x, "Middle")
		if err != nil {
			return err
		}
		end, err := vecIn(x, "End")
		if err != nil {
			return err
		}
		offset, err := floatIn(x, "Offset Angle")
		if err != nil {
			return err
		}
		c, _, ok := circumcircle(start, mid, end)
		var normal v3
		radius := 0.0
		if !ok {
			// Points on a line make a straight arc across all three, run the way Start goes to End.
			a, b := lineSpan(start, mid, end)
			c = start.add(end).scale(0.5)
			for i := range res {
				pts[i] = a.add(b.sub(a).scale(float64(i) / float64(res-1)))
			}
		} else {
			normal = start.sub(mid).cross(end.sub(mid)).normalized()
			s, e := start.sub(c), end.sub(c)
			radius = s.length()
			s, e = rotate(s, normal, -offset), rotate(e, normal, -offset)
			sweep := -angleAbout(e, s, normal)
			if invert {
				sweep = 2*math.Pi + sweep
			}
			for i := range res {
				pts[i] = c.add(rotate(s, normal, sweep*float64(i)/float64(res-1)))
			}
		}
		centre = c
		x.Set("Center", gn.FieldValue(gn.Single(gn.VecValue(c.vec()))))
		x.Set("Normal", gn.FieldValue(gn.Single(gn.VecValue(normal.vec()))))
		x.Set("Radius", gn.FieldValue(gn.Single(gn.FloatValue(float32(radius)))))
	}
	if connect {
		pts = append(pts, centre)
	}
	setCurve(x, polyCurve(pts, connect))
	return nil
}

// bezierSegment makes one Bezier segment from Start to End of Resolution, its inner handles at Start Handle and End Handle, or in offset mode that far from their points, and its outer handles mirrored, all aligned.
func bezierSegment(x *gn.Exec) error {
	res, err := resolutionIn(x, "Resolution")
	if err != nil {
		return err
	}
	var p [4]v3
	for i, k := range []string{"Start", "Start Handle", "End Handle", "End"} {
		if p[i], err = vecIn(x, k); err != nil {
			return err
		}
	}
	start, sh, eh, end := p[0], p[1], p[2], p[3]
	var startLeft, startRight, endLeft, endRight v3
	if x.Storage().Int("mode") == 1 {
		startRight, startLeft = start.add(sh), start.sub(sh)
		endLeft, endRight = end.add(eh), end.sub(eh)
	} else {
		startRight, startLeft = sh, start.scale(2).sub(sh)
		endLeft, endRight = eh, end.scale(2).sub(eh)
	}
	c := &gn.Curves{CurveOffsets: []int32{0, 2}}
	c.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: vecArray(start, end)})
	c.Set(&gn.Attribute{Name: "curve_type", Domain: gn.Curve, DataType: gn.DInt8, Data: intArray(bezier)})
	c.Set(&gn.Attribute{Name: "resolution", Domain: gn.Curve, DataType: gn.DInt, Data: intArray(max(1, res))})
	c.Set(&gn.Attribute{Name: "handle_type_left", Domain: gn.Point, DataType: gn.DInt8, Data: intArray(handleAlign, handleAlign)})
	c.Set(&gn.Attribute{Name: "handle_type_right", Domain: gn.Point, DataType: gn.DInt8, Data: intArray(handleAlign, handleAlign)})
	c.Set(&gn.Attribute{Name: "handle_right", Domain: gn.Point, DataType: gn.DFloat3, Data: vecArray(startRight, endRight)})
	c.Set(&gn.Attribute{Name: "handle_left", Domain: gn.Point, DataType: gn.DFloat3, Data: vecArray(startLeft, endLeft)})
	setCurve(x, c)
	return nil
}

// quadrilateral makes a closed four-point curve in the XY plane: a rectangle, parallelogram, trapezoid or kite of the given sizes, or through its four points.
func quadrilateral(x *gn.Exec) error {
	var err error
	f := func(k string) float64 {
		v, e := floatIn(x, k)
		if e != nil && err == nil {
			err = e
		}
		return v
	}
	var pts []v3
	switch x.Storage().Int("mode") {
	case 0:
		w, h := f("Width")/2, f("Height")/2
		pts = []v3{{w, h, 0}, {-w, h, 0}, {-w, -h, 0}, {w, -h, 0}}
	case 1:
		w, h, o := f("Width")/2, f("Height")/2, f("Offset")/2
		pts = []v3{{w + o, h, 0}, {-w + o, h, 0}, {-w - o, -h, 0}, {w - o, -h, 0}}
	case 2:
		bw, tw, h, o := f("Bottom Width")/2, f("Top Width")/2, f("Height")/2, f("Offset")
		pts = []v3{{tw + o, h, 0}, {-tw + o, h, 0}, {-bw, -h, 0}, {bw, -h, 0}}
	case 3:
		w, bh, th := f("Width")/2, f("Bottom Height"), f("Top Height")
		pts = []v3{{0, -bh, 0}, {w, 0, 0}, {0, th, 0}, {-w, 0, 0}}
	default:
		for _, k := range []string{"Point 1", "Point 2", "Point 3", "Point 4"} {
			p, e := vecIn(x, k)
			if e != nil {
				return e
			}
			pts = append(pts, p)
		}
	}
	if err != nil {
		return err
	}
	setCurve(x, polyCurve(pts, true))
	return nil
}

// quadraticBezier makes the quadratic Bezier curve from Start to End pulled toward Middle, as a poly curve of Resolution segments.
func quadraticBezier(x *gn.Exec) error {
	res, err := resolutionIn(x, "Resolution")
	if err != nil {
		return err
	}
	res = max(res, 1)
	var p [3]v3
	for i, k := range []string{"Start", "Middle", "End"} {
		if p[i], err = vecIn(x, k); err != nil {
			return err
		}
	}
	pts := make([]v3, res+1)
	for i := range pts {
		t := float64(i) / float64(res)
		u := 1 - t
		pts[i] = p[0].scale(u * u).add(p[1].scale(2 * u * t)).add(p[2].scale(t * t))
	}
	setCurve(x, polyCurve(pts, false))
	return nil
}

// spiral makes a spiral of Resolution points per rotation, rising Height over its Rotations from Start Radius to End Radius, clockwise from the X axis seen from above, anticlockwise with Reverse.
func spiral(x *gn.Exec) error {
	res, err := resolutionIn(x, "Resolution")
	if err != nil {
		return err
	}
	var v [4]float64
	for i, k := range []string{"Rotations", "Start Radius", "End Radius", "Height"} {
		if v[i], err = floatIn(x, k); err != nil {
			return err
		}
	}
	reverse, err := boolIn(x, "Reverse")
	if err != nil {
		return err
	}
	rot, r0, r1, h := v[0], v[1], v[2], v[3]
	turns := float32(max(res, 1)) * float32(rot)
	if err := blend.CheckSize("points", int(min(turns, math.MaxInt32))); err != nil {
		return err
	}
	n := int(turns) + 1
	if n < 2 {
		x.Set("Curve", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	dir := -1.0
	if reverse {
		dir = 1
	}
	pts := make([]v3, n)
	for i := range n {
		f := float64(i) / float64(n-1)
		a := dir * 2 * math.Pi * rot * f
		r := r0 + (r1-r0)*f
		pts[i] = v3{r * math.Cos(a), r * math.Sin(a), h * f}
	}
	setCurve(x, polyCurve(pts, false))
	return nil
}

// star makes a closed star of Points outer points at Outer Radius from the X axis, an inner point at Inner Radius between each two turned by Twist, with the outer points selected.
func star(x *gn.Exec) error {
	n, err := resolutionIn(x, "Points")
	if err != nil {
		return err
	}
	n = max(n, 3)
	var v [3]float64
	for i, k := range []string{"Inner Radius", "Outer Radius", "Twist"} {
		if v[i], err = floatIn(x, k); err != nil {
			return err
		}
	}
	inner, outer, twist := v[0], v[1], v[2]
	pts := make([]v3, 2*n)
	sel := gn.NewArray(gn.TBool, 2*n)
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		pts[2*i] = v3{outer * math.Cos(a), outer * math.Sin(a), 0}
		b := a + math.Pi/float64(n) + twist
		pts[2*i+1] = v3{inner * math.Cos(b), inner * math.Sin(b), 0}
		sel.B[2*i] = true
	}
	c := polyCurve(pts, true)
	name := gn.NewAnonymous("Outer Points")
	c.Set(&gn.Attribute{Name: name, Domain: gn.Point, DataType: gn.DBool, Data: sel})
	x.SetField("Outer Points", gn.FromInput(gn.TBool, gn.NamedInput{Name: name, Type: gn.TBool}))
	setCurve(x, c)
	return nil
}
