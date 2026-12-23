// Package blendhair evaluates the hair and particles of .blend files: Curves objects' curves at the points Blender draws them through, hair particle systems' hairs along the paths Blender draws, and the particles emitters show at a frame.
//
// It was written from Blender's manual and from the curves Blender 5.2 evaluates for the fixture testdata/gen/make_curves.py makes, read through geometry nodes' Curve to Mesh, which the tests compare against; no Blender source was read to write it.
package blendhair

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
)

// Evaluated is curves evaluated as Blender draws them: each curve's evaluated points in one run, with the curves' point attributes interpolated to them and their curve attributes given to every point of their curve.
type Evaluated struct {
	// Offsets bounds the evaluated curves' points: curve c has points Offsets[c] up to Offsets[c+1].
	Offsets []int32
	// Source is the index in Curves of each evaluated curve, and Cyclic whether it closes.
	Source    []int
	Cyclic    []bool
	Positions [][3]float32
	Radius    []float32
	// Attributes holds Curves.Attributes at the evaluated points, Domain "point".
	Attributes []blend.Attribute
	// Skipped counts the curves left out by type: CurveNURBS for NURBS curves of custom knots, which Evaluate does not evaluate.
	Skipped map[int8]int
}

// Evaluate returns curves c at their evaluated points. A Catmull-Rom curve of n control points has Resolution evaluated segments between each two, n-1 such spans, or n when it is cyclic, on the uniform Catmull-Rom spline through them, the ends of an open curve repeated to bound its first and last span; a poly curve's evaluated points are its control points; Bézier and NURBS curves are evaluated as blendcurve.Spline evaluates a legacy curve's splines, Resolution points per Bézier segment, one for a segment between two vector handles, and per NURBS knot span, a NURBS curve of fewer points than its order evaluated as a poly curve. Radius and attributes are interpolated with the control points' weights at each evaluated point: floats and colours as they are, integers rounded to the nearest and booleans true where the weights give at least one half. NURBS curves of custom knots are left out and counted in Skipped, and string attributes are left out.
func Evaluate(c *blend.Curves) *Evaluated {
	e := &Evaluated{Offsets: []int32{0}}
	type attr struct {
		src   blend.Attribute
		curve bool
		round bool
		bool  bool
	}
	var attrs []attr
	for _, a := range c.Attributes {
		if a.Components == 0 {
			continue
		}
		at := attr{src: a, curve: a.Domain == "curve"}
		switch a.Type {
		case "int8", "int32", "int16_2d", "int32_2d":
			at.round = true
		case "bool":
			at.bool = true
		}
		attrs = append(attrs, at)
		e.Attributes = append(e.Attributes, blend.Attribute{Name: a.Name, Domain: "point", Type: a.Type, Components: a.Components})
	}
	// add appends the evaluated point that mixes control points idx of curve k by weights w, at position at when it is not nil, or else at the mix of their positions.
	add := func(k int, idx []int, w []float64, at *blendcurve.Vec3) {
		var p [3]float64
		var r float64
		for j, i := range idx {
			for d := range 3 {
				p[d] += w[j] * float64(c.Positions[i][d])
			}
			r += w[j] * float64(c.Radius[i])
		}
		if at != nil {
			p = *at
		}
		e.Positions = append(e.Positions, [3]float32{float32(p[0]), float32(p[1]), float32(p[2])})
		e.Radius = append(e.Radius, float32(r))
		for ai, a := range attrs {
			n := a.src.Components
			out := &e.Attributes[ai]
			if a.curve {
				out.Values = append(out.Values, a.src.Values[k*n:(k+1)*n]...)
				continue
			}
			for comp := range n {
				var v float64
				for j, i := range idx {
					v += w[j] * float64(a.src.Values[i*n+comp])
				}
				switch {
				case a.round:
					v = math.Round(v)
				case a.bool:
					v = boolValue(v >= 0.5)
				}
				out.Values = append(out.Values, float32(v))
			}
		}
	}
	for k := range len(c.Offsets) - 1 {
		lo, hi := int(c.Offsets[k]), int(c.Offsets[k+1])
		n := hi - lo
		if n == 0 {
			continue
		}
		switch c.Types[k] {
		case blend.CurveCatmullRom:
			for _, terms := range blendcurve.CatmullRom(n, int(c.Resolution[k]), c.Cyclic[k]) {
				idx, w := make([]int, len(terms)), make([]float64, len(terms))
				for j, t := range terms {
					idx[j], w[j] = lo+t.Point, t.Weight
				}
				add(k, idx, w, nil)
			}
		case blend.CurvePoly:
			for i := lo; i < hi; i++ {
				add(k, []int{i}, []float64{1}, nil)
			}
		case blend.CurveBezier, blend.CurveNURBS:
			if c.Types[k] == blend.CurveNURBS && at(c.KnotsMode, k, blend.KnotsNormal) == blend.KnotsCustom {
				if e.Skipped == nil {
					e.Skipped = map[int8]int{}
				}
				e.Skipped[c.Types[k]]++
				continue
			}
			s := spline(c, k)
			samples, weights := s.Evaluate(), s.Weights()
			for i, sm := range samples {
				idx, w := make([]int, len(weights[i])), make([]float64, len(weights[i]))
				for j, t := range weights[i] {
					idx[j], w[j] = lo+t.Point, t.Weight
				}
				add(k, idx, w, &sm.Pos)
			}
		default:
			if e.Skipped == nil {
				e.Skipped = map[int8]int{}
			}
			e.Skipped[c.Types[k]]++
			continue
		}
		e.Offsets = append(e.Offsets, int32(len(e.Positions)))
		e.Source = append(e.Source, k)
		e.Cyclic = append(e.Cyclic, c.Cyclic[k])
	}
	return e
}

// spline returns curve k of c, a Bézier or NURBS curve, as a blendcurve.Spline; a NURBS curve of fewer points than its order becomes a poly spline, as Blender draws it through its control points.
func spline(c *blend.Curves, k int) *blendcurve.Spline {
	lo, hi := int(c.Offsets[k]), int(c.Offsets[k+1])
	s := &blendcurve.Spline{Type: blendcurve.Bezier, U: blendcurve.Dir{Points: hi - lo, Resolution: int(c.Resolution[k]), Cyclic: c.Cyclic[k]}}
	if c.Types[k] == blend.CurveNURBS {
		s.Type = blendcurve.NURBS
		s.U.Order = int(at(c.NURBSOrder, k, 4))
		switch at(c.KnotsMode, k, blend.KnotsNormal) {
		case blend.KnotsEndpoint:
			s.U.Endpoint = true
		case blend.KnotsBezier:
			s.U.BezierKnots = true
		case blend.KnotsEndpointBezier:
			s.U.Endpoint, s.U.BezierKnots = true, true
		}
		if s.U.Order < 2 || hi-lo < s.U.Order {
			s.Type = blendcurve.Poly
		}
	}
	vec := func(h [][3]float32, i int) blendcurve.Vec3 {
		if i >= len(h) {
			return blendcurve.Vec3{}
		}
		return blendcurve.Vec3{float64(h[i][0]), float64(h[i][1]), float64(h[i][2])}
	}
	s.Points = make([]blendcurve.Point, hi-lo)
	for i := lo; i < hi; i++ {
		s.Points[i-lo] = blendcurve.Point{
			Pos:         vec(c.Positions, i),
			Weight:      float64(at(c.NURBSWeight, i, 1)),
			Left:        vec(c.HandleLeft, i),
			Right:       vec(c.HandleRight, i),
			LeftVector:  at(c.HandleTypeLeft, i, blend.HandleFree) == blend.HandleVector,
			RightVector: at(c.HandleTypeRight, i, blend.HandleFree) == blend.HandleVector,
			Radius:      1,
		}
	}
	return s
}

// at returns vs[i], or def when vs does not reach i.
func at[T any](vs []T, i int, def T) T {
	if i < len(vs) {
		return vs[i]
	}
	return def
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
