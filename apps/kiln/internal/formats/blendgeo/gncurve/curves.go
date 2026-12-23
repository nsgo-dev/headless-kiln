package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The curve types, numbered as the curve_type attribute numbers them.
const (
	catmullRom = 0
	poly       = 1
	bezier     = 2
	nurbs      = 3
)

// The handle types, as handle_type_left and handle_type_right number them.
const (
	handleFree   = 0
	handleAuto   = 1
	handleVector = 2
	handleAlign  = 3
)

// The NURBS knots modes, as knots_mode numbers them.
const (
	knotsNormal         = 0
	knotsEndpoint       = 1
	knotsBezier         = 2
	knotsEndpointBezier = 3
)

// view reads a curves component's built-in attributes, each its default where the component lacks it: Catmull-Rom curves of resolution 12, open, NURBS of order 4 and weight 1 with normal knots, free handles, no tilt and a radius of one.
type view struct {
	c                        *gn.Curves
	pos, left, right         *gn.Array
	types, res, order, knots *gn.Array
	cyclic                   *gn.Array
	typeLeft, typeRight      *gn.Array
	weight                   *gn.Array
}

func newView(c *gn.Curves) *view {
	get := func(name string, d gn.Domain, t gn.Type) *gn.Array {
		a, ok, _ := gn.Read(c, name, d)
		if !ok {
			return nil
		}
		return gn.ConvertArray(a, t)
	}
	return &view{
		c:         c,
		pos:       get("position", gn.Point, gn.TVector),
		left:      get("handle_left", gn.Point, gn.TVector),
		right:     get("handle_right", gn.Point, gn.TVector),
		types:     get("curve_type", gn.Curve, gn.TInt),
		res:       get("resolution", gn.Curve, gn.TInt),
		order:     get("nurbs_order", gn.Curve, gn.TInt),
		knots:     get("knots_mode", gn.Curve, gn.TInt),
		cyclic:    get("cyclic", gn.Curve, gn.TBool),
		typeLeft:  get("handle_type_left", gn.Point, gn.TInt),
		typeRight: get("handle_type_right", gn.Point, gn.TInt),
		weight:    get("nurbs_weight", gn.Point, gn.TFloat),
	}
}

func intOr(a *gn.Array, i int, def int) int {
	if a == nil {
		return def
	}
	return int(a.Int(i))
}

func (v *view) curves() int { return v.c.Size(gn.Curve) }
func (v *view) span(k int) (int, int) {
	return int(v.c.CurveOffsets[k]), int(v.c.CurveOffsets[k+1])
}
func (v *view) typ(k int) int        { return intOr(v.types, k, catmullRom) }
func (v *view) resolution(k int) int { return intOr(v.res, k, 12) }
func (v *view) isCyclic(k int) bool  { return v.cyclic != nil && v.cyclic.Bool(k) }
func (v *view) point(i int) v3 {
	if v.pos == nil {
		return v3{}
	}
	return of(v.pos.Vec(i))
}

// handle returns point i's left handle, or its right one; the point itself where the curves have no handles.
func (v *view) handle(i int, left bool) v3 {
	a := v.right
	if left {
		a = v.left
	}
	if a == nil {
		return v.point(i)
	}
	return of(a.Vec(i))
}

// spline returns curve k as a blendcurve spline, its points indexed from the curve's first.
func (v *view) spline(k int) blendcurve.Spline {
	lo, hi := v.span(k)
	s := blendcurve.Spline{U: blendcurve.Dir{Points: hi - lo, Resolution: v.resolution(k), Cyclic: v.isCyclic(k)}}
	switch v.typ(k) {
	case bezier:
		s.Type = blendcurve.Bezier
	case nurbs:
		s.Type = blendcurve.NURBS
		s.U.Order = intOr(v.order, k, 4)
		switch intOr(v.knots, k, knotsNormal) {
		case knotsEndpoint:
			s.U.Endpoint = true
		case knotsBezier:
			s.U.BezierKnots = true
		case knotsEndpointBezier:
			s.U.Endpoint, s.U.BezierKnots = true, true
		}
	default:
		s.Type = blendcurve.Poly
	}
	s.Points = make([]blendcurve.Point, hi-lo)
	for i := lo; i < hi; i++ {
		p := blendcurve.Point{Pos: v.point(i), Weight: 1, Radius: 1}
		if v.weight != nil {
			p.Weight = float64(v.weight.Float(i))
		}
		if v.left != nil {
			p.Left = of(v.left.Vec(i))
		}
		if v.right != nil {
			p.Right = of(v.right.Vec(i))
		}
		p.LeftVector = intOr(v.typeLeft, i, handleFree) == handleVector
		p.RightVector = intOr(v.typeRight, i, handleFree) == handleVector
		s.Points[i-lo] = p
	}
	return s
}

// evaluated is a curves component evaluated as Blender draws it: each curve's evaluated points in one run, and per evaluated point the control points it mixes.
type evaluated struct {
	// offsets bounds curve k's evaluated points: offsets[k] up to offsets[k+1].
	offsets []int32
	pos     []v3
	terms   [][]blendcurve.Term
	// ctrl gives each control point the evaluated point that lies on it, -1 for the points of NURBS curves, which the curve does not pass through.
	ctrl []int32
}

// evaluate evaluates every curve of c, its terms indexed among all of c's points.
func evaluate(c *gn.Curves) *evaluated {
	v := newView(c)
	e := &evaluated{offsets: []int32{0}}
	for k := range v.curves() {
		lo, hi := v.span(k)
		if v.typ(k) == catmullRom {
			e.catmullRom(v, k)
		} else {
			s := v.spline(k)
			samples := s.Evaluate()
			w := s.Weights()
			for i, sm := range samples {
				terms := make([]blendcurve.Term, len(w[i]))
				for j, t := range w[i] {
					terms[j] = blendcurve.Term{Point: t.Point + lo, Weight: t.Weight}
				}
				e.pos = append(e.pos, sm.Pos)
				e.terms = append(e.terms, terms)
			}
		}
		_ = hi
		e.offsets = append(e.offsets, int32(len(e.pos)))
	}
	// A control point's evaluated point is the first that takes all its weight from it.
	e.ctrl = make([]int32, c.Size(gn.Point))
	for i := range e.ctrl {
		e.ctrl[i] = -1
	}
	for k := range v.curves() {
		if v.typ(k) == nurbs {
			continue
		}
		for i := e.offsets[k]; i < e.offsets[k+1]; i++ {
			for _, t := range e.terms[i] {
				if t.Weight == 1 && e.ctrl[t.Point] < 0 {
					e.ctrl[t.Point] = i
				}
			}
		}
	}
	return e
}

// catmullRom evaluates curve k as a uniform Catmull-Rom spline through its points: Resolution points per span, an open curve's end points repeated to bound its first and last span, and its last point.
func (e *evaluated) catmullRom(v *view, k int) {
	lo, hi := v.span(k)
	n := hi - lo
	if n == 0 {
		return
	}
	add := func(terms []blendcurve.Term) {
		var p v3
		for _, t := range terms {
			p = p.add(v.point(t.Point).scale(t.Weight))
		}
		e.pos = append(e.pos, p)
		e.terms = append(e.terms, terms)
	}
	if n == 1 {
		add([]blendcurve.Term{{Point: lo, Weight: 1}})
		return
	}
	cyclic := v.isCyclic(k)
	res := max(1, v.resolution(k))
	spans := n - 1
	if cyclic {
		spans = n
	}
	at := func(i int) int {
		switch {
		case cyclic:
			return lo + (i%n+n)%n
		case i < 0:
			return lo
		case i >= n:
			return hi - 1
		}
		return lo + i
	}
	for s := range spans {
		for j := range res {
			t := float64(j) / float64(res)
			t2, t3 := t*t, t*t*t
			w := [4]float64{0.5 * (-t3 + 2*t2 - t), 0.5 * (3*t3 - 5*t2 + 2), 0.5 * (-3*t3 + 4*t2 + t), 0.5 * (t3 - t2)}
			terms := make([]blendcurve.Term, 4)
			for q := range 4 {
				terms[q] = blendcurve.Term{Point: at(s - 1 + q), Weight: w[q]}
			}
			add(terms)
		}
	}
	if !cyclic {
		add([]blendcurve.Term{{Point: hi - 1, Weight: 1}})
	}
}

// interpolate returns the values a of the component's points points at the evaluated points: numbers, vectors and colours mixed by the terms' weights, integers rounded to the nearest and booleans true where the weights of the true ones reach one half; rotations and matrices take the value of the point that weighs most.
func (e *evaluated) interpolate(a *gn.Array, points int) *gn.Array {
	a = a.Expand(points)
	n := len(e.terms)
	out := gn.NewArray(a.Type, n)
	comps := a.Type.Comps()
	for i, terms := range e.terms {
		switch {
		case a.Type == gn.TBool:
			w := 0.0
			for _, t := range terms {
				if a.Bool(t.Point) {
					w += t.Weight
				}
			}
			out.SetBool(i, w >= 0.5)
		case a.Type == gn.TRotation || a.Type == gn.TMatrix || a.Type == gn.TString || (a.F == nil && a.I == nil):
			best := terms[0]
			for _, t := range terms[1:] {
				if t.Weight > best.Weight {
					best = t
				}
			}
			out.Copy(i, a, best.Point)
		case a.F != nil:
			for c := range comps {
				s := 0.0
				for _, t := range terms {
					s += t.Weight * float64(a.F[t.Point*comps+c])
				}
				out.F[i*comps+c] = float32(s)
			}
		default:
			for c := range comps {
				s := 0.0
				for _, t := range terms {
					s += t.Weight * float64(a.I[t.Point*comps+c])
				}
				out.I[i*comps+c] = int32(roundHalfAway(s))
			}
		}
	}
	return out
}

func roundHalfAway(x float64) float64 {
	if x < 0 {
		return -float64(int64(-x + 0.5))
	}
	return float64(int64(x + 0.5))
}
