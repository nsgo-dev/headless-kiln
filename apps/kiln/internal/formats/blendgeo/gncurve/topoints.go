package gncurve

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The modes of Curve to Points, as its mode setting numbers them.
const (
	pointsCount     = 0
	pointsLength    = 1
	pointsEvaluated = 2
)

// sample is a place on a curve's evaluated points: between evaluated points a and b, f of the way.
type sample struct {
	a, b int
	f    float64
}

// samples returns count places spread evenly by length along curve k's evaluated points, from its start, to its end when it is open.
func (m *measure) samples(k, count int) []sample {
	if count < 1 || m.e.offsets[k+1] == m.e.offsets[k] {
		return nil
	}
	step := 0.0
	switch {
	case m.v.isCyclic(k):
		step = m.length[k] / float64(count)
	case count > 1:
		step = m.length[k] / float64(count-1)
	}
	out := make([]sample, count)
	for s := range out {
		out[s] = m.at(k, step*float64(s))
	}
	return out
}

// segmentEnd returns the length along curve k to the end of its evaluated segment seg, the closing one of a cyclic curve included.
func (m *measure) segmentEnd(k, seg int) float64 {
	lo, hi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
	if lo+seg+1 < hi {
		return m.along[lo+seg+1]
	}
	return m.length[k]
}

// curveToPoints makes a point cloud of points on the curves: their evaluated points, or Count points (at least one) or points about Length apart spread evenly along each curve; with each point's tangent, normal and the rotation of those (the normal as X, the tangent crossed with the normal as Y and the tangent as Z). The curves' attributes are interpolated to the points, their radius becoming the points' radius.
func curveToPoints(x *gn.Exec) error {
	g, err := x.Geometry("Curve")
	if err != nil {
		return err
	}
	mode := int(x.Storage().Int("mode"))
	count, length := 0, 0.0
	switch mode {
	case pointsCount:
		c, err := resolutionIn(x, "Count")
		if err != nil {
			return err
		}
		count = max(c, 1)
	case pointsLength:
		l, err := floatIn(x, "Length")
		if err != nil {
			return err
		}
		length = max(l, 0.0001)
	}
	names := map[string]string{"Tangent": gn.NewAnonymous("Tangent"), "Normal": gn.NewAnonymous("Normal"), "Rotation": gn.NewAnonymous("Rotation")}
	out := &gn.Geometry{}
	if g.Curves != nil && g.Curves.Size(gn.Curve) > 0 {
		if out.Points, err = curvePoints(g.Curves, mode, count, length, names); err != nil {
			return err
		}
	}
	x.Set("Points", gn.GeometryValue(out))
	x.SetField("Tangent", gn.FromInput(gn.TVector, gn.NamedInput{Name: names["Tangent"], Type: gn.TVector}))
	x.SetField("Normal", gn.FromInput(gn.TVector, gn.NamedInput{Name: names["Normal"], Type: gn.TVector}))
	x.SetField("Rotation", gn.FromInput(gn.TRotation, gn.NamedInput{Name: names["Rotation"], Type: gn.TRotation}))
	return nil
}

func curvePoints(c *gn.Curves, mode, count int, length float64, names map[string]string) (*gn.PointCloud, error) {
	m := newMeasure(c)
	if mode != pointsEvaluated {
		total := 0.0
		for k := range m.v.curves() {
			if mode == pointsLength {
				total += m.length[k] / length
			} else {
				total += float64(count)
			}
		}
		if err := blend.CheckSize("points", int(min(total, math.MaxInt32))); err != nil {
			return nil, err
		}
	}
	var all []sample
	for k := range m.v.curves() {
		lo, hi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
		switch mode {
		case pointsEvaluated:
			for i := lo; i < hi; i++ {
				all = append(all, sample{i, i, 0})
			}
		case pointsLength:
			all = append(all, m.samples(k, int(math.Floor(m.length[k]/length))+1)...)
		default:
			all = append(all, m.samples(k, count)...)
		}
	}
	n := len(all)
	tan, nrm := m.evalTangents(), m.evalNormals()
	pos := make([]v3, n)
	tv, nv := make([]v3, n), make([]v3, n)
	rot := gn.NewArray(gn.TRotation, n)
	for i, s := range all {
		lerp := func(a []v3) v3 { return a[s.a].scale(1 - s.f).add(a[s.b].scale(s.f)) }
		pos[i] = lerp(m.e.pos)
		tv[i], nv[i] = lerp(tan).normalized(), lerp(nrm).normalized()
		// The rotation squares the normal to the tangent first.
		y := tv[i].cross(nv[i]).normalized()
		xa := y.cross(tv[i])
		rot.SetQuat(i, gn.Mat3ToQuat([3][3]float64{{xa[0], y[0], tv[i][0]}, {xa[1], y[1], tv[i][1]}, {xa[2], y[2], tv[i][2]}}))
	}
	p := &gn.PointCloud{}
	p.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(pos)})
	mix := func(a *gn.Array) *gn.Array {
		out := gn.NewArray(a.Type, n)
		for i, s := range all {
			mixValue(out, i, a, s)
		}
		return out
	}
	sw := &sweptCurve{c: c, v: m.v, e: m.e, pos: m.e.pos}
	if r, ok, _ := gn.Read(c, "radius", gn.Point); ok {
		p.Set(&gn.Attribute{Name: "radius", Domain: gn.Point, DataType: gn.DFloat, Data: mix(m.e.interpolate(gn.ConvertArray(r, gn.TFloat), c.Size(gn.Point)))})
	}
	for _, a := range sw.values() {
		p.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: mix(a.Data)})
	}
	p.Set(&gn.Attribute{Name: names["Tangent"], Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(tv)})
	p.Set(&gn.Attribute{Name: names["Normal"], Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(nv)})
	p.Set(&gn.Attribute{Name: names["Rotation"], Domain: gn.Point, DataType: gn.DQuat, Data: rot})
	return p, nil
}
