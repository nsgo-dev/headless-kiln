// Package blendhair evaluates the hair and particles of .blend files: Curves objects' curves at the points Blender draws them through, hair particle systems' hairs along the paths Blender draws, and the particles emitters show at a frame.
//
// It was written from Blender's manual and from the curves Blender 5.2 evaluates for the fixture testdata/gen/make_curves.py makes, read through geometry nodes' Curve to Mesh, which the tests compare against; no Blender source was read to write it.
package blendhair

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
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
	// Skipped counts the curves left out by type, CurveBezier or CurveNURBS, which Evaluate does not evaluate.
	Skipped map[int8]int
}

// Evaluate returns curves c at their evaluated points. A Catmull-Rom curve of n control points has Resolution evaluated segments between each two, n-1 such spans, or n when it is cyclic, on the uniform Catmull-Rom spline through them, the ends of an open curve repeated to bound its first and last span; a poly curve's evaluated points are its control points. Attributes are interpolated with the same weights: floats and colours as they are, integers rounded to the nearest and booleans true where the weights give at least one half. Bézier and NURBS curves are left out and counted in Skipped, and string attributes are left out.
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
	// add appends the evaluated point that mixes control points idx of curve k by weights w.
	add := func(k int, idx []int, w []float64) {
		var p [3]float64
		var r float64
		for j, i := range idx {
			for d := range 3 {
				p[d] += w[j] * float64(c.Positions[i][d])
			}
			r += w[j] * float64(c.Radius[i])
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
			cyclic := c.Cyclic[k]
			if n == 1 {
				add(k, []int{lo}, []float64{1})
				break
			}
			res := max(1, int(c.Resolution[k]))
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
				idx := []int{at(s - 1), at(s), at(s + 1), at(s + 2)}
				for j := range res {
					add(k, idx, catmullRom(float64(j)/float64(res)))
				}
			}
			if !cyclic {
				add(k, []int{hi - 1}, []float64{1})
			}
		case blend.CurvePoly:
			for i := lo; i < hi; i++ {
				add(k, []int{i}, []float64{1})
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

// catmullRom returns the weights of the four control points around a span of the uniform Catmull-Rom spline at t in [0, 1] along it.
func catmullRom(t float64) []float64 {
	t2, t3 := t*t, t*t*t
	return []float64{0.5 * (-t3 + 2*t2 - t), 0.5 * (3*t3 - 5*t2 + 2), 0.5 * (-3*t3 + 4*t2 + t), 0.5 * (t3 - t2)}
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
