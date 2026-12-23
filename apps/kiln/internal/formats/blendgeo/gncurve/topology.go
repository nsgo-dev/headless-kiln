package gncurve

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// lookupInput is a field input that reads fields ins wherever it is evaluated on a curves component and gives fn's value for each element; it is zero on other components.
type lookupInput struct {
	t   gn.Type
	ins []*gn.Field
	fn  func(ctx *gn.Context, c *gn.Curves, in []*gn.Array) (*gn.Array, error)
}

func (in lookupInput) Eval(ctx *gn.Context) (*gn.Array, error) {
	c, ok := ctx.Comp.(*gn.Curves)
	if !ok {
		return gn.NewArray(in.t, ctx.N), nil
	}
	arrays := make([]*gn.Array, len(in.ins))
	for k, f := range in.ins {
		a, err := ctx.Eval(f)
		if err != nil {
			return nil, err
		}
		arrays[k] = a
	}
	return in.fn(ctx, c, arrays)
}

func lookupFields(x *gn.Exec, keys ...string) ([]*gn.Field, error) {
	out := make([]*gn.Field, len(keys))
	for k, key := range keys {
		f, err := x.Field(key, gn.TInt)
		if err != nil {
			return nil, err
		}
		out[k] = f
	}
	return out, nil
}

// curveOf returns the curve point i is on, -1 for a point out of range.
func curveOf(c *gn.Curves, i int32) int {
	if i < 0 || int(i) >= c.Size(gn.Point) {
		return -1
	}
	k, _ := slices.BinarySearch(c.CurveOffsets, i+1)
	return k - 1
}

// curveOfPoint gives the curve each Point Index is on and the point's index in it, zero for a point out of range.
func curveOfPoint(x *gn.Exec) error {
	ins, err := lookupFields(x, "Point Index")
	if err != nil {
		return err
	}
	set := func(key string, inCurve bool) {
		x.SetField(key, gn.FromInput(gn.TInt, lookupInput{gn.TInt, ins, func(ctx *gn.Context, c *gn.Curves, in []*gn.Array) (*gn.Array, error) {
			out := gn.NewArray(gn.TInt, ctx.N)
			for e := range ctx.N {
				p := in[0].Int(e)
				k := curveOf(c, p)
				switch {
				case k < 0:
				case inCurve:
					out.I[e] = p - c.CurveOffsets[k]
				default:
					out.I[e] = int32(k)
				}
			}
			return out, nil
		}}))
	}
	set("Curve Index", false)
	set("Index in Curve", true)
	return nil
}

// pointsOfCurve gives the points of each Curve Index sorted stably by their Weights, lowest first, the one at Sort Index wrapped to their count, and the count; zero for a curve out of range.
func pointsOfCurve(x *gn.Exec) error {
	ins, err := lookupFields(x, "Curve Index", "Sort Index")
	if err != nil {
		return err
	}
	weights, err := x.Field("Weights", gn.TFloat)
	if err != nil {
		return err
	}
	set := func(key string, total bool) {
		x.SetField(key, gn.FromInput(gn.TInt, lookupInput{gn.TInt, ins, func(ctx *gn.Context, c *gn.Curves, in []*gn.Array) (*gn.Array, error) {
			var ws *gn.Array
			if !weights.IsSingle() {
				var err error
				if ws, err = ctx.On(gn.Point).Eval(weights); err != nil {
					return nil, err
				}
			}
			sorted := map[int32][]int32{}
			out := gn.NewArray(gn.TInt, ctx.N)
			for e := range ctx.N {
				k := in[0].Int(e)
				if k < 0 || int(k) >= c.Size(gn.Curve) {
					continue
				}
				lo, hi := c.CurveOffsets[k], c.CurveOffsets[k+1]
				if total {
					out.I[e] = hi - lo
					continue
				}
				if hi == lo {
					continue
				}
				s, ok := sorted[k]
				if !ok {
					for p := lo; p < hi; p++ {
						s = append(s, p)
					}
					if ws != nil {
						slices.SortStableFunc(s, func(a, b int32) int {
							wa, wb := ws.Float(int(a)), ws.Float(int(b))
							switch {
							case wa < wb:
								return -1
							case wa > wb:
								return 1
							}
							return 0
						})
					}
					sorted[k] = s
				}
				out.I[e] = s[wrap(in[1].Int(e), hi-lo)]
			}
			return out, nil
		}}))
	}
	set("Point Index", false)
	set("Total", true)
	return nil
}

// offsetPointInCurve gives the point Offset places after each Point Index along its curve, wrapping around a cyclic curve, and whether that is still on the curve; off it, or from a point out of range, the point Offset places after it among all points, clamped to them.
func offsetPointInCurve(x *gn.Exec) error {
	ins, err := lookupFields(x, "Point Index", "Offset")
	if err != nil {
		return err
	}
	place := func(c *gn.Curves, cyclic *gn.Array, p, off int32) (int32, bool) {
		n := int32(c.Size(gn.Point))
		if n == 0 {
			return 0, false
		}
		k := curveOf(c, p)
		if k < 0 {
			return min(max(min(max(p, 0), n-1)+off, 0), n-1), false
		}
		lo, hi := c.CurveOffsets[k], c.CurveOffsets[k+1]
		if cyclic != nil && cyclic.Bool(k) {
			return lo + wrap(p-lo+off, hi-lo), true
		}
		if q := p + off; q >= lo && q < hi {
			return q, true
		}
		return min(max(p+off, 0), n-1), false
	}
	fn := func(valid bool) func(ctx *gn.Context, c *gn.Curves, in []*gn.Array) (*gn.Array, error) {
		return func(ctx *gn.Context, c *gn.Curves, in []*gn.Array) (*gn.Array, error) {
			cyclic := newView(c).cyclic
			t := gn.TInt
			if valid {
				t = gn.TBool
			}
			out := gn.NewArray(t, ctx.N)
			for e := range ctx.N {
				q, ok := place(c, cyclic, in[0].Int(e), in[1].Int(e))
				if valid {
					out.SetBool(e, ok)
				} else {
					out.I[e] = q
				}
			}
			return out, nil
		}
	}
	x.SetField("Is Valid Offset", gn.FromInput(gn.TBool, lookupInput{gn.TBool, ins, fn(true)}))
	x.SetField("Point Index", gn.FromInput(gn.TInt, lookupInput{gn.TInt, ins, fn(false)}))
	return nil
}

// wrap is i modulo n, in [0, n).
func wrap(i, n int32) int32 {
	i %= n
	if i < 0 {
		i += n
	}
	return i
}
