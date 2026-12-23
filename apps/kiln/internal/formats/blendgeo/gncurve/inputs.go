package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// curveInput is a field input computed for a curves component on domain from, then carried to the domain it is evaluated on; it is zero on other components.
type curveInput struct {
	t    gn.Type
	from gn.Domain
	fn   func(ctx *gn.Context, c *gn.Curves) (*gn.Array, error)
}

func (in curveInput) Eval(ctx *gn.Context) (*gn.Array, error) {
	c, ok := ctx.Comp.(*gn.Curves)
	if !ok {
		return gn.NewArray(in.t, ctx.N), nil
	}
	a, err := in.fn(ctx, c)
	if err != nil {
		return nil, err
	}
	return c.Adapt(a, in.from, ctx.Domain)
}

func setCurveInput(x *gn.Exec, out string, t gn.Type, from gn.Domain, fn func(ctx *gn.Context, c *gn.Curves) (*gn.Array, error)) {
	x.SetField(out, gn.FromInput(t, curveInput{t: t, from: from, fn: fn}))
}

func floats(v []float64) *gn.Array {
	a := gn.NewArray(gn.TFloat, len(v))
	for i, f := range v {
		a.F[i] = float32(f)
	}
	return a
}

// splineResolution gives each curve's resolution, 12 where the curves have none.
func splineResolution(x *gn.Exec) error {
	setCurveInput(x, "Resolution", gn.TInt, gn.Curve, func(_ *gn.Context, c *gn.Curves) (*gn.Array, error) {
		v := newView(c)
		a := gn.NewArray(gn.TInt, v.curves())
		for k := range v.curves() {
			a.I[k] = int32(v.resolution(k))
		}
		return a, nil
	})
	return nil
}

// namedInput returns the node that gives attribute name, as type t, at output out.
func namedInput(out, name string, t gn.Type) gn.NodeFunc {
	return func(x *gn.Exec) error {
		x.SetField(out, gn.FromInput(t, gn.NamedInput{Name: name, Type: t}))
		return nil
	}
}

// handlePositions gives each point's left and right handle positions, less its position where Relative is on.
func handlePositions(x *gn.Exec) error {
	rel, err := x.Field("Relative", gn.TBool)
	if err != nil {
		return err
	}
	for _, side := range []struct{ out, name string }{{"Left", "handle_left"}, {"Right", "handle_right"}} {
		h := gn.FromInput(gn.TVector, gn.NamedInput{Name: side.name, Type: gn.TVector})
		setCurveInput(x, side.out, gn.TVector, gn.Point, func(ctx *gn.Context, c *gn.Curves) (*gn.Array, error) {
			pc := gn.NewContext(c, gn.Point)
			hv, err := pc.EvalFull(h)
			if err != nil {
				return nil, err
			}
			r, err := pc.EvalFull(rel)
			if err != nil {
				return nil, err
			}
			v := newView(c)
			out := gn.NewArray(gn.TVector, pc.N)
			for i := range pc.N {
				p := of(hv.Vec(i))
				if r.Bool(i) {
					p = p.sub(v.point(i))
				}
				out.SetVec(i, p.vec())
			}
			return out, nil
		})
	}
	return nil
}

// endpointSelection selects the first Start Size and last End Size points of each curve, both evaluated per curve.
func endpointSelection(x *gn.Exec) error {
	fs, err := x.Fields(gn.TInt, "Start Size", "End Size")
	if err != nil {
		return err
	}
	setCurveInput(x, "Selection", gn.TBool, gn.Point, func(_ *gn.Context, c *gn.Curves) (*gn.Array, error) {
		cc := gn.NewContext(c, gn.Curve)
		start, err := cc.EvalFull(fs[0])
		if err != nil {
			return nil, err
		}
		end, err := cc.EvalFull(fs[1])
		if err != nil {
			return nil, err
		}
		v := newView(c)
		out := gn.NewArray(gn.TBool, c.Size(gn.Point))
		for k := range v.curves() {
			lo, hi := v.span(k)
			for i := lo; i < hi; i++ {
				out.B[i] = i-lo < int(start.Int(k)) || hi-i <= int(end.Int(k))
			}
		}
		return out, nil
	})
	return nil
}

// The sides Handle Type Selection and Set Handle Type act on, as their mode flags hold them.
const (
	sideLeft  = 1
	sideRight = 2
)

// handleTypeSelection selects the points of Bezier curves whose handle on a side its mode picks is of its handle type.
func handleTypeSelection(x *gn.Exec) error {
	st := x.Storage()
	want, mode := int32(st.Int("handle_type")), st.Int("mode")
	setCurveInput(x, "Selection", gn.TBool, gn.Point, func(_ *gn.Context, c *gn.Curves) (*gn.Array, error) {
		v := newView(c)
		out := gn.NewArray(gn.TBool, c.Size(gn.Point))
		for k := range v.curves() {
			if v.typ(k) != bezier {
				continue
			}
			lo, hi := v.span(k)
			for i := lo; i < hi; i++ {
				out.B[i] = (mode&sideLeft != 0 && int32(intOr(v.typeLeft, i, handleFree)) == want) || (mode&sideRight != 0 && int32(intOr(v.typeRight, i, handleFree)) == want)
			}
		}
		return out, nil
	})
	return nil
}

// splineLength gives each curve's length along its evaluated points and its point count.
func splineLength(x *gn.Exec) error {
	setCurveInput(x, "Length", gn.TFloat, gn.Curve, func(_ *gn.Context, c *gn.Curves) (*gn.Array, error) {
		return floats(newMeasure(c).length), nil
	})
	setCurveInput(x, "Point Count", gn.TInt, gn.Curve, func(_ *gn.Context, c *gn.Curves) (*gn.Array, error) {
		a := gn.NewArray(gn.TInt, c.Size(gn.Curve))
		for k := range a.I {
			a.I[k] = c.CurveOffsets[k+1] - c.CurveOffsets[k]
		}
		return a, nil
	})
	return nil
}

// splineParameter gives each point the length along its curve to it, that as a factor of the curve's length and its index in the curve; on the curve domain, each curve the length of the curves before it, that as a factor of all of their lengths, and zero.
func splineParameter(x *gn.Exec) error {
	param := func(factor bool) func(ctx *gn.Context, c *gn.Curves) (*gn.Array, error) {
		return func(ctx *gn.Context, c *gn.Curves) (*gn.Array, error) {
			m := newMeasure(c)
			if ctx.Domain == gn.Curve {
				out := make([]float64, len(m.length))
				total := 0.0
				for k, l := range m.length {
					out[k] = total
					total += l
				}
				if factor && total > 0 {
					for k := range out {
						out[k] /= total
					}
				}
				return floats(out), nil
			}
			length, f := m.parameters()
			if factor {
				return floats(f), nil
			}
			return floats(length), nil
		}
	}
	for _, o := range []struct {
		out    string
		factor bool
	}{{"Factor", true}, {"Length", false}} {
		fn := param(o.factor)
		x.SetField(o.out, gn.FromInput(gn.TFloat, curveDomainInput{t: gn.TFloat, fn: fn}))
	}
	x.SetField("Index", gn.FromInput(gn.TInt, curveDomainInput{t: gn.TInt, fn: func(ctx *gn.Context, c *gn.Curves) (*gn.Array, error) {
		out := gn.NewArray(gn.TInt, ctx.N)
		if ctx.Domain != gn.Point {
			return out, nil
		}
		v := newView(c)
		for k := range v.curves() {
			lo, hi := v.span(k)
			for i := lo; i < hi; i++ {
				out.I[i] = int32(i - lo)
			}
		}
		return out, nil
	}}))
	return nil
}

// curveDomainInput is a curves field input that gives its own values on the curve domain and is computed on the point domain for every other.
type curveDomainInput struct {
	t  gn.Type
	fn func(ctx *gn.Context, c *gn.Curves) (*gn.Array, error)
}

func (in curveDomainInput) Eval(ctx *gn.Context) (*gn.Array, error) {
	c, ok := ctx.Comp.(*gn.Curves)
	if !ok {
		return gn.NewArray(in.t, ctx.N), nil
	}
	if ctx.Domain == gn.Curve {
		return in.fn(ctx, c)
	}
	a, err := in.fn(gn.NewContext(c, gn.Point), c)
	if err != nil {
		return nil, err
	}
	return c.Adapt(a, gn.Point, ctx.Domain)
}

// tangent gives each point the direction of its curve there.
func tangent(x *gn.Exec) error {
	setCurveInput(x, "Tangent", gn.TVector, gn.Point, func(_ *gn.Context, c *gn.Curves) (*gn.Array, error) {
		t := newMeasure(c).tangents()
		out := gn.NewArray(gn.TVector, len(t))
		for i, d := range t {
			out.SetVec(i, d.vec())
		}
		return out, nil
	})
	return nil
}

// curveLength gives the length of all the curves of its geometry together.
func curveLength(x *gn.Exec) error {
	g, err := x.Geometry("Curve")
	if err != nil {
		return err
	}
	total := 0.0
	if g.Curves != nil {
		for _, l := range newMeasure(g.Curves).length {
			total += l
		}
	}
	x.SetField("Length", gn.Single(gn.FloatValue(float32(total))))
	return nil
}
