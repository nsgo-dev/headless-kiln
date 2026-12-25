package gncurve

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

func init() {
	gn.CurveNormals = func(c *gn.Curves) *gn.Array { return vecs(newMeasure(c).normals()) }
	gn.MoveHandles = moveHandles
	gn.CurvePositions = func(c *gn.Curves) *gn.Array { return vecs(evaluate(c).pos) }
}

// The normal modes, as normal_mode numbers them and Set Curve Normal's menu lists them.
const (
	normalMinimumTwist = 0
	normalZUp          = 1
	normalFree         = 2
)

func vecs(v []v3) *gn.Array {
	out := gn.NewArray(gn.TVector, len(v))
	for i, d := range v {
		out.SetVec(i, d.vec())
	}
	return out
}

func vecsOf(a *gn.Array) []v3 {
	out := make([]v3, a.Len())
	for i := range out {
		out[i] = of(a.Vec(i))
	}
	return out
}

// perpendicular returns a unit vector square to unit t: across it from the Z axis, or along X where t is vertical.
func perpendicular(t v3) v3 {
	if n := t.cross(v3{0, 0, 1}); n.length() > 1e-6 {
		return n.normalized()
	}
	return v3{1, 0, 0}.sub(t.scale(t[0])).normalized()
}

// transport turns v by the smallest rotation that takes unit a to unit b.
func transport(v, a, b v3) v3 {
	axis := a.cross(b)
	s := axis.length()
	if s < 1e-12 {
		return v
	}
	return rotate(v, axis.scale(1/s), math.Atan2(s, a.dot(b)))
}

// runNormals returns the normal at each point of a run with tangents tan, as normal mode mode makes them, then turned about the tangent by the tilt. Minimum twist starts across the first tangent from the Z axis and carries it along the run by the smallest rotation from each tangent to the next; on a cyclic run the twist that leaves at its end is spread over its points by their index. Z up is across each tangent from the Z axis, and free the custom normals as they are.
func runNormals(tan []v3, tilt []float64, custom []v3, mode int, cyclic bool) []v3 {
	n := len(tan)
	out := make([]v3, n)
	if n == 0 {
		return out
	}
	switch mode {
	case normalZUp:
		for i, t := range tan {
			out[i] = perpendicular(t)
		}
	case normalFree:
		copy(out, custom)
	default:
		out[0] = perpendicular(tan[0])
		for i := 1; i < n; i++ {
			out[i] = transport(out[i-1], tan[i-1], tan[i])
		}
		if cyclic && n > 1 {
			end := transport(out[n-1], tan[n-1], tan[0])
			angle := math.Atan2(end.cross(out[0]).dot(tan[0]), end.dot(out[0]))
			for i := 1; i < n; i++ {
				out[i] = rotate(out[i], tan[i], angle*float64(i)/float64(n))
			}
		}
	}
	for i := range out {
		if tilt != nil && tilt[i] != 0 {
			out[i] = rotate(out[i], tan[i], tilt[i])
		}
	}
	return out
}

// evalTangents returns the tangent at each evaluated point: from the evaluated points about it, an open Bezier curve's ends along their handles.
func (m *measure) evalTangents() []v3 {
	out := make([]v3, len(m.e.pos))
	for k := range m.v.curves() {
		lo, hi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
		copy(out[lo:hi], runTangents(m.e.pos[lo:hi], m.v.isCyclic(k)))
		plo, phi := m.v.span(k)
		if m.v.typ(k) == bezier && !m.v.isCyclic(k) && hi > lo {
			if d := m.v.handle(plo, false).sub(m.v.point(plo)); d.length() > 0 {
				out[lo] = d.normalized()
			}
			if d := m.v.point(phi - 1).sub(m.v.handle(phi-1, true)); d.length() > 0 {
				out[hi-1] = d.normalized()
			}
		}
	}
	return out
}

// pointFloats returns the curves' point attribute name as floats on their points, nil where they lack it.
func (m *measure) pointFloats(name string) []float64 {
	a, ok, _ := gn.Read(m.v.c, name, gn.Point)
	if !ok {
		return nil
	}
	a = gn.ConvertArray(a, gn.TFloat).Expand(m.v.c.Size(gn.Point))
	out := make([]float64, a.Len())
	for i := range out {
		out[i] = float64(a.Float(i))
	}
	return out
}

func (m *measure) pointVecs(name string) []v3 {
	a, ok, _ := gn.Read(m.v.c, name, gn.Point)
	if !ok {
		return make([]v3, m.v.c.Size(gn.Point))
	}
	return vecsOf(gn.ConvertArray(a, gn.TVector).Expand(m.v.c.Size(gn.Point)))
}

func (m *measure) normalMode(k int) int {
	a, ok, _ := gn.Read(m.v.c, "normal_mode", gn.Curve)
	if !ok {
		return normalMinimumTwist
	}
	return int(gn.ConvertArray(a, gn.TInt).Int(k))
}

// evalNormals returns the normal at each evaluated point, with the tilt and custom normals interpolated to them.
func (m *measure) evalNormals() []v3 {
	tan := m.evalTangents()
	var tilt []float64
	if t := m.pointFloats("tilt"); t != nil {
		a := m.e.interpolate(floats(t), len(t))
		tilt = make([]float64, a.Len())
		for i := range tilt {
			tilt[i] = float64(a.Float(i))
		}
	}
	custom := vecsOf(m.e.interpolate(vecs(m.pointVecs("custom_normal")), m.v.c.Size(gn.Point)))
	out := make([]v3, len(tan))
	for k := range m.v.curves() {
		lo, hi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
		var tl []float64
		if tilt != nil {
			tl = tilt[lo:hi]
		}
		copy(out[lo:hi], runNormals(tan[lo:hi], tl, custom[lo:hi], m.normalMode(k), m.v.isCyclic(k)))
	}
	return out
}

// normals returns the normal at each control point: that of its evaluated point, and for a NURBS curve that of its control polygon.
func (m *measure) normals() []v3 {
	en := m.evalNormals()
	tan := m.tangents()
	tilt := m.pointFloats("tilt")
	custom := m.pointVecs("custom_normal")
	out := make([]v3, m.v.c.Size(gn.Point))
	for k := range m.v.curves() {
		lo, hi := m.v.span(k)
		if m.polygon(k) {
			var tl []float64
			if tilt != nil {
				tl = tilt[lo:hi]
			}
			copy(out[lo:hi], runNormals(tan[lo:hi], tl, custom[lo:hi], m.normalMode(k), m.v.isCyclic(k)))
			continue
		}
		for i := lo; i < hi; i++ {
			out[i] = en[m.e.ctrl[i]]
		}
	}
	return out
}

// setCurveNormal sets the normal mode of the selected curves to Mode, and in free mode the custom normal of their points to Normal.
func setCurveNormal(x *gn.Exec) error {
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	normal, err := x.Field("Normal", gn.TVector)
	if err != nil {
		return err
	}
	return curvesNode(x, "Curve", func(c *gn.Curves) (gn.Component, error) {
		out, err := writeCurves(c, "normal_mode", gn.Curve, gn.DInt8, sel, gn.Single(gn.IntValue(mode.I[0])))
		if err != nil || mode.I[0] != normalFree {
			return out, err
		}
		// The selection picks curves, all of whose points take the custom normal.
		curveSel := gn.FromInput(gn.TBool, curveSelection{sel})
		return writeCurves(out.(*gn.Curves), "custom_normal", gn.Point, gn.DFloat3, curveSel, normal)
	})
}

// curveSelection is selection field sel evaluated on the curve domain and given to each curve's points.
type curveSelection struct{ sel *gn.Field }

func (s curveSelection) Eval(ctx *gn.Context) (*gn.Array, error) {
	c, ok := ctx.Comp.(*gn.Curves)
	if !ok {
		return ctx.Eval(s.sel)
	}
	a, err := gn.NewContext(c, gn.Curve).EvalFull(s.sel)
	if err != nil {
		return nil, err
	}
	return c.Adapt(a, gn.Curve, ctx.Domain)
}
