package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
)

// conversion is one curve as Set Spline Type makes it: its points' positions, handles and handle types, and for each point the old point whose other attributes it takes.
type conversion struct {
	pos, left, right []v3
	typeLeft         []int32
	typeRight        []int32
	src              []int
	// handles says the conversion places handles, which a curve that becomes a NURBS curve clears instead.
	handles bool
	// rebuild says the conversion makes new points, as one between Bezier and NURBS curves does, rather than keeping the curve's own.
	rebuild bool
}

// setSplineType turns the selected curves into the type its setting picks.
//
//   - Poly, Catmull-Rom and NURBS curves keep their control points as Bezier curves' points: a poly curve's with vector handles a third of the way to their neighbours, a Catmull-Rom curve's with aligned handles a sixth of the way between their neighbours, and a NURBS curve's as the cubic B-spline through them, whatever its order and weights, cut into Bezier segments (with Bezier knots, every three points are a handle, a point and a handle).
//   - Bezier and Catmull-Rom curves become NURBS curves with Bezier knots, each point with its handles three control points; poly curves keep their points, with endpoint knots when open.
//   - Every type keeps its control points as a poly or Catmull-Rom curve.
//
// Unless a curve changes between Bezier and NURBS and so gets new points, the attributes the remaining types do not use are removed: the handles without Bezier curves, the NURBS order, weights and knots without NURBS curves, the resolution when all curves are poly and the type when all are Catmull-Rom.
func setSplineType(x *gn.Exec) error {
	want := int(x.Storage().Int("spline_type"))
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	return gngeom.GeometryNode(x, "Curve", func(comp gn.Component) (gn.Component, error) {
		c, ok := comp.(*gn.Curves)
		if !ok {
			return comp, nil
		}
		s, err := gn.NewContext(c, gn.Curve).EvalFull(sel)
		if err != nil {
			return nil, err
		}
		return convertCurves(c, want, s), nil
	})
}

func convertCurves(c *gn.Curves, want int, sel *gn.Array) *gn.Curves {
	v := newView(c)
	convs := make([]*conversion, v.curves())
	changed, rebuilt := false, false
	for k := range convs {
		if !sel.Bool(k) || v.typ(k) == want {
			continue
		}
		convs[k] = v.convert(k, want)
		changed = true
		rebuilt = rebuilt || convs[k].rebuild
	}
	if !changed {
		return c
	}
	out := &gn.Curves{CurveOffsets: []int32{0}}
	var src []int
	for k := range convs {
		lo, hi := v.span(k)
		if convs[k] != nil {
			src = append(src, convs[k].src...)
		} else {
			for i := lo; i < hi; i++ {
				src = append(src, i)
			}
		}
		out.CurveOffsets = append(out.CurveOffsets, int32(len(src)))
	}
	for _, a := range c.List {
		if a.Domain == gn.Point && rebuilt {
			data := gn.NewArray(a.Data.Type, len(src))
			full := a.Data.Expand(c.Size(gn.Point))
			for i, j := range src {
				data.Copy(i, full, j)
			}
			out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
			continue
		}
		out.Set(a)
	}
	ov := newView(out)
	n := len(src)
	pos := fresh(orZero(ov.pos, gn.TVector), n)
	types := fresh(orZero(ov.types, gn.TInt), v.curves())
	var left, right, typeLeft, typeRight, order, knots *gn.Array
	needHandles, needNURBS := ov.left != nil, ov.order != nil
	for _, cv := range convs {
		if cv == nil {
			continue
		}
		needHandles = needHandles || cv.handles
		needNURBS = needNURBS || want == nurbs
	}
	if needHandles {
		left, right = fresh(orZero(ov.left, gn.TVector), n), fresh(orZero(ov.right, gn.TVector), n)
		typeLeft, typeRight = fresh(orZero(ov.typeLeft, gn.TInt), n), fresh(orZero(ov.typeRight, gn.TInt), n)
	}
	if needNURBS {
		order, knots = fresh(orValue(ov.order, 4, v.curves()), v.curves()), fresh(orZero(ov.knots, gn.TInt), v.curves())
	}
	for k, cv := range convs {
		if cv == nil {
			continue
		}
		types.I[k] = int32(want)
		base := int(out.CurveOffsets[k])
		for i := range cv.src {
			pos.SetVec(base+i, cv.pos[i].vec())
			if left == nil {
				continue
			}
			if cv.handles {
				left.SetVec(base+i, cv.left[i].vec())
				right.SetVec(base+i, cv.right[i].vec())
				typeLeft.I[base+i], typeRight.I[base+i] = cv.typeLeft[i], cv.typeRight[i]
			} else {
				left.SetVec(base+i, gn.Vec3{})
				right.SetVec(base+i, gn.Vec3{})
				typeLeft.I[base+i], typeRight.I[base+i] = handleFree, handleFree
			}
		}
		if want == nurbs {
			order.I[k] = 4
			if v.typ(k) != poly {
				knots.I[k] = knotsBezier
			} else if v.isCyclic(k) {
				knots.I[k] = knotsNormal
			} else {
				knots.I[k] = knotsEndpoint
			}
		}
	}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	out.Set(&gn.Attribute{Name: "curve_type", Domain: gn.Curve, DataType: gn.DInt8, Data: types})
	if left != nil {
		out.Set(&gn.Attribute{Name: "handle_left", Domain: gn.Point, DataType: gn.DFloat3, Data: left})
		out.Set(&gn.Attribute{Name: "handle_right", Domain: gn.Point, DataType: gn.DFloat3, Data: right})
		out.Set(&gn.Attribute{Name: "handle_type_left", Domain: gn.Point, DataType: gn.DInt8, Data: typeLeft})
		out.Set(&gn.Attribute{Name: "handle_type_right", Domain: gn.Point, DataType: gn.DInt8, Data: typeRight})
	}
	if order != nil {
		out.Set(&gn.Attribute{Name: "nurbs_order", Domain: gn.Curve, DataType: gn.DInt8, Data: order})
		out.Set(&gn.Attribute{Name: "knots_mode", Domain: gn.Curve, DataType: gn.DInt8, Data: knots})
	}
	if !rebuilt {
		removeUnused(out, types)
	}
	return out
}

// removeUnused removes the attributes no curve of the types types uses.
func removeUnused(c *gn.Curves, types *gn.Array) {
	var count [4]int
	for _, t := range types.I {
		if t >= 0 && t < 4 {
			count[t]++
		}
	}
	if count[bezier] == 0 {
		for _, name := range []string{"handle_left", "handle_right", "handle_type_left", "handle_type_right"} {
			c.Remove(name)
		}
	}
	if count[nurbs] == 0 {
		for _, name := range []string{"nurbs_order", "nurbs_weight", "knots_mode"} {
			c.Remove(name)
		}
	}
	if count[poly] == len(types.I) {
		c.Remove("resolution")
	}
	if count[catmullRom] == len(types.I) {
		c.Remove("curve_type")
	}
}

func orZero(a *gn.Array, t gn.Type) *gn.Array {
	if a == nil {
		return gn.NewArray(t, 1)
	}
	return a
}

func orValue(a *gn.Array, v int32, n int) *gn.Array {
	if a != nil {
		return a
	}
	out := gn.NewArray(gn.TInt, n)
	for i := range out.I {
		out.I[i] = v
	}
	return out
}

// convert returns curve k turned into type want.
func (v *view) convert(k, want int) *conversion {
	lo, hi := v.span(k)
	n := hi - lo
	pts := make([]v3, n)
	for i := range pts {
		pts[i] = v.point(lo + i)
	}
	identity := func() []int {
		src := make([]int, n)
		for i := range src {
			src[i] = lo + i
		}
		return src
	}
	from := v.typ(k)
	cyclic := v.isCyclic(k)
	switch want {
	case poly, catmullRom:
		return &conversion{pos: pts, src: identity()}
	case bezier:
		switch from {
		case nurbs:
			if knots := intOr(v.knots, k, knotsNormal); knots == knotsBezier || knots == knotsEndpointBezier {
				return groupedBezier(pts, lo)
			}
			return bsplineBezier(pts, lo, cyclic, intOr(v.knots, k, knotsNormal) == knotsEndpoint)
		case catmullRom:
			cv := &conversion{pos: pts, src: identity(), handles: true}
			cv.left, cv.right = make([]v3, n), make([]v3, n)
			cv.typeLeft, cv.typeRight = make([]int32, n), make([]int32, n)
			for i := range pts {
				prev, next := pts[max(i-1, 0)], pts[min(i+1, n-1)]
				if cyclic {
					prev, next = pts[(i+n-1)%n], pts[(i+1)%n]
				}
				d := next.sub(prev).scale(1.0 / 6)
				cv.left[i], cv.right[i] = pts[i].sub(d), pts[i].add(d)
				cv.typeLeft[i], cv.typeRight[i] = handleAlign, handleAlign
			}
			return cv
		default:
			cv := &conversion{pos: pts, src: identity(), handles: true}
			cv.left, cv.right = make([]v3, n), make([]v3, n)
			cv.typeLeft, cv.typeRight = make([]int32, n), make([]int32, n)
			for i := range pts {
				prev, next := neighbourPoints(pts, i, cyclic)
				cv.left[i] = pts[i].add(prev.sub(pts[i]).scale(1.0 / 3))
				cv.right[i] = pts[i].add(next.sub(pts[i]).scale(1.0 / 3))
				cv.typeLeft[i], cv.typeRight[i] = handleVector, handleVector
			}
			return cv
		}
	default: // nurbs
		switch from {
		case bezier, catmullRom:
			left, right := make([]v3, n), make([]v3, n)
			if from == bezier {
				for i := range pts {
					left[i], right[i] = v.handle(lo+i, true), v.handle(lo+i, false)
				}
			} else {
				b := v.convert(k, bezier)
				left, right = b.left, b.right
			}
			cv := &conversion{rebuild: true}
			for i := range pts {
				cv.pos = append(cv.pos, left[i], pts[i], right[i])
				cv.src = append(cv.src, lo+i, lo+i, lo+i)
			}
			return cv
		default:
			return &conversion{pos: pts, src: identity()}
		}
	}
}

// neighbourPoints returns point i's neighbours in pts, an open run's ends mirroring their one neighbour.
func neighbourPoints(pts []v3, i int, cyclic bool) (prev, next v3) {
	n := len(pts)
	switch {
	case n < 2:
		return pts[i], pts[i]
	case cyclic:
		return pts[(i+n-1)%n], pts[(i+1)%n]
	case i == 0:
		return pts[0].sub(pts[1].sub(pts[0])), pts[1]
	case i == n-1:
		return pts[n-2], pts[n-1].add(pts[n-1].sub(pts[n-2]))
	}
	return pts[i-1], pts[i+1]
}

// groupedBezier reads a NURBS curve with Bezier knots as Bezier points, each three control points a left handle, the point and a right handle, all aligned.
func groupedBezier(pts []v3, lo int) *conversion {
	cv := &conversion{handles: true, rebuild: true}
	for j := 0; j+2 < len(pts); j += 3 {
		cv.left = append(cv.left, pts[j])
		cv.pos = append(cv.pos, pts[j+1])
		cv.right = append(cv.right, pts[j+2])
		cv.src = append(cv.src, lo+j+1)
		cv.typeLeft = append(cv.typeLeft, handleAlign)
		cv.typeRight = append(cv.typeRight, handleAlign)
	}
	return cv
}

// bsplineBezier cuts the uniform cubic B-spline through control points pts into Bezier segments, its handles aligned: clamped to its end points with endpoint knots, closed when cyclic. An open curve of fewer than four points is a single point at its first.
func bsplineBezier(pts []v3, lo int, cyclic, endpoint bool) *conversion {
	n := len(pts)
	cv := &conversion{handles: true, rebuild: true}
	add := func(l, p, r v3, src int) {
		cv.left, cv.pos, cv.right = append(cv.left, l), append(cv.pos, p), append(cv.right, r)
		cv.src = append(cv.src, lo+src)
		cv.typeLeft, cv.typeRight = append(cv.typeLeft, handleAlign), append(cv.typeRight, handleAlign)
	}
	switch {
	case cyclic && n > 0:
		for i := range n {
			a, b, c := pts[i], pts[(i+1)%n], pts[(i+2)%n]
			add(a.add(b.scale(2)).scale(1.0/3), a.add(b.scale(4)).add(c).scale(1.0/6), b.scale(2).add(c).scale(1.0/3), (i+1)%n)
		}
	case n < 4:
		if n > 0 {
			add(pts[0], pts[0], pts[0], n-1)
		}
	case endpoint:
		poly := clampedBezierPolygon(pts)
		m := (len(poly)-1)/3 + 1
		for j := range m {
			p := poly[3*j]
			var l, r v3
			if j > 0 {
				l = poly[3*j-1]
			} else {
				l = p.sub(poly[1].sub(p))
			}
			if j < m-1 {
				r = poly[3*j+1]
			} else {
				r = p.add(p.sub(poly[3*j-1]))
			}
			src := j + 1
			if j == 0 {
				src = 0
			} else if j == m-1 {
				src = n - 1
			}
			add(l, p, r, src)
		}
	default:
		for i := 0; i+2 < n; i++ {
			a, b, c := pts[i], pts[i+1], pts[i+2]
			add(a.add(b.scale(2)).scale(1.0/3), a.add(b.scale(4)).add(c).scale(1.0/6), b.scale(2).add(c).scale(1.0/3), i+1)
		}
	}
	return cv
}

// clampedBezierPolygon returns the Bezier control polygon of the cubic B-spline with control points pts and the clamped uniform knot vector, by inserting each inner knot until it is threefold (Boehm's knot insertion).
func clampedBezierPolygon(pts []v3) []v3 {
	n := len(pts)
	knots := make([]float64, 0, n+4)
	for range 4 {
		knots = append(knots, 0)
	}
	for i := 1; i <= n-4; i++ {
		knots = append(knots, float64(i))
	}
	for range 4 {
		knots = append(knots, float64(n-3))
	}
	p := append([]v3(nil), pts...)
	for t := 1; t <= n-4; t++ {
		for range 2 {
			p, knots = insertKnot(p, knots, float64(t))
		}
	}
	return p
}

// insertKnot inserts knot t into the cubic B-spline with control points p and knots u, which keeps its shape.
func insertKnot(p []v3, u []float64, t float64) ([]v3, []float64) {
	const deg = 3
	s := 0
	for i := range len(u) - 1 {
		if u[i] <= t && t < u[i+1] {
			s = i
		}
	}
	q := make([]v3, len(p)+1)
	for i := range q {
		switch {
		case i <= s-deg:
			q[i] = p[i]
		case i >= s+1:
			q[i] = p[i-1]
		default:
			a := (t - u[i]) / (u[i+deg] - u[i])
			q[i] = p[i-1].scale(1 - a).add(p[i].scale(a))
		}
	}
	nu := make([]float64, 0, len(u)+1)
	nu = append(nu, u[:s+1]...)
	nu = append(nu, t)
	nu = append(nu, u[s+1:]...)
	return q, nu
}
