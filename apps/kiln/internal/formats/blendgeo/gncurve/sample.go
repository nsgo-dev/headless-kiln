package gncurve

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// at returns the place length s along curve k's evaluated points, clamped to the curve.
func (m *measure) at(k int, s float64) sample {
	lo, hi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
	n := hi - lo
	if n <= 1 {
		return sample{lo, lo, 0}
	}
	s = min(max(s, 0), m.length[k])
	segs := n - 1
	if m.v.isCyclic(k) {
		segs = n
	}
	seg := 0
	for seg < segs-1 && m.segmentEnd(k, seg) < s {
		seg++
	}
	a, b := lo+seg, lo+(seg+1)%n
	start, end := m.along[a], m.segmentEnd(k, seg)
	f := 0.0
	if end > start {
		f = (s - start) / (end - start)
	}
	return sample{a, b, min(1, max(0, f))}
}

// sampleCurve gives, wherever it is evaluated, the value of Value, the position, tangent and normal of the curves at Factor of the way along curve Curve Index, or Length along it, zero for an index out of range; with all curves on, along all the curves one after another.
func sampleCurve(x *gn.Exec) error {
	st := x.Storage()
	byLength := st.Int("mode") == 1
	all := st.Int("use_all_curves") != 0
	dt, ok := gn.DataTypeStored(st.Int("data_type"))
	if !ok {
		return fmt.Errorf("its data type %d is not known", st.Int("data_type"))
	}
	g, err := x.Geometry("Curves")
	if err != nil {
		return err
	}
	value, err := x.Field("Value", dt.Type())
	if err != nil {
		return err
	}
	key := "Factor"
	if byLength {
		key = "Length"
	}
	where, err := x.Field(key, gn.TFloat)
	if err != nil {
		return err
	}
	index, err := x.Field("Curve Index", gn.TInt)
	if err != nil {
		return err
	}
	s := &curveSampler{byLength: byLength, all: all, where: where, index: index}
	if g.Curves != nil && g.Curves.Size(gn.Curve) > 0 && g.Curves.Size(gn.Point) > 0 {
		s.m = newMeasure(g.Curves)
		vals, err := gn.NewContext(g.Curves, gn.Point).EvalFull(value)
		if err != nil {
			return err
		}
		s.values = s.m.e.interpolate(vals, g.Curves.Size(gn.Point))
		s.tan, s.nrm = s.m.evalTangents(), s.m.evalNormals()
	}
	x.SetField("Value", gn.FromInput(dt.Type(), sampleOutput{s, "value", dt.Type()}))
	x.SetField("Position", gn.FromInput(gn.TVector, sampleOutput{s, "position", gn.TVector}))
	x.SetField("Tangent", gn.FromInput(gn.TVector, sampleOutput{s, "tangent", gn.TVector}))
	x.SetField("Normal", gn.FromInput(gn.TVector, sampleOutput{s, "normal", gn.TVector}))
	return nil
}

type curveSampler struct {
	m             *measure
	byLength, all bool
	where, index  *gn.Field
	values        *gn.Array
	tan, nrm      []v3
}

// places returns where each element of the context samples.
func (s *curveSampler) places(ctx *gn.Context) ([]sample, error) {
	w, err := ctx.EvalFull(s.where)
	if err != nil {
		return nil, err
	}
	idx, err := ctx.EvalFull(s.index)
	if err != nil {
		return nil, err
	}
	curves := s.m.v.curves()
	total := 0.0
	for _, l := range s.m.length {
		total += l
	}
	out := make([]sample, ctx.N)
	for i := range out {
		d := float64(w.Float(i))
		if s.all {
			if !s.byLength {
				d *= total
			}
			k := 0
			for k < curves-1 && d > s.m.length[k] {
				d -= s.m.length[k]
				k++
			}
			out[i] = s.m.at(k, d)
			continue
		}
		k := int(idx.Int(i))
		if k < 0 || k >= curves {
			out[i] = sample{a: -1}
			continue
		}
		if !s.byLength {
			d *= s.m.length[k]
		}
		out[i] = s.m.at(k, d)
	}
	return out, nil
}

type sampleOutput struct {
	s    *curveSampler
	what string
	t    gn.Type
}

func (o sampleOutput) Eval(ctx *gn.Context) (*gn.Array, error) {
	if o.s.m == nil {
		return gn.NewArray(o.t, ctx.N), nil
	}
	places, err := o.s.places(ctx)
	if err != nil {
		return nil, err
	}
	out := gn.NewArray(o.t, ctx.N)
	for i, p := range places {
		if p.a < 0 {
			// A curve index out of range samples nothing, zero.
			continue
		}
		lerp := func(a []v3) v3 { return a[p.a].scale(1 - p.f).add(a[p.b].scale(p.f)) }
		switch o.what {
		case "position":
			out.SetVec(i, lerp(o.s.m.e.pos).vec())
		case "tangent":
			out.SetVec(i, lerp(o.s.tan).normalized().vec())
		case "normal":
			out.SetVec(i, lerp(o.s.nrm).normalized().vec())
		default:
			mixValue(out, i, o.s.values, p)
		}
	}
	return out, nil
}

// mixValue sets element i of out to values mixed at place p: numbers mixed, integers rounded, and other values the nearer point's.
func mixValue(out *gn.Array, i int, a *gn.Array, p sample) {
	comps := a.Type.Comps()
	switch {
	case a.F != nil:
		for q := range comps {
			out.F[i*comps+q] = float32((1-p.f)*float64(a.F[p.a*comps+q]) + p.f*float64(a.F[p.b*comps+q]))
		}
	case a.I != nil:
		for q := range comps {
			out.I[i*comps+q] = int32(roundHalfAway((1-p.f)*float64(a.I[p.a*comps+q]) + p.f*float64(a.I[p.b*comps+q])))
		}
	default:
		src := p.a
		if p.f >= 0.5 {
			src = p.b
		}
		out.Copy(i, a, src)
	}
}
