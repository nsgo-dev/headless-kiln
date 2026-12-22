package gnfunc

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The Compare node, on floats, integers, vectors in each of its modes, colours, strings and data-blocks.

func compareNodes() gn.Registry {
	return gn.Registry{"FunctionNodeCompare": {Exec: compare}}
}

// Compare operations (NodeFunctionCompare.operation) and vector modes (mode).
const (
	cmpLess = iota
	cmpLessEqual
	cmpGreater
	cmpGreaterEqual
	cmpEqual
	cmpNotEqual
	cmpBrighter
	cmpDarker
)

const (
	cmpElement = iota
	cmpLength
	cmpAverage
	cmpDot
	cmpDirection
)

// cmpFloat applies op to a and b, equality within eps.
func cmpFloat(op int64, a, b, eps float32) bool {
	switch op {
	case cmpLess:
		return a < b
	case cmpLessEqual:
		return a <= b
	case cmpGreater:
		return a > b
	case cmpGreaterEqual:
		return a >= b
	case cmpEqual:
		return float32(math.Abs(float64(a-b))) <= eps
	case cmpNotEqual:
		return float32(math.Abs(float64(a-b))) > eps
	}
	return false
}

func compare(x *gn.Exec) error {
	st := x.Storage()
	op, mode, dt := st.Int("operation"), st.Int("mode"), gn.Type(st.Int("data_type"))
	if dt.IsID() {
		a, err := x.In("A")
		if err != nil {
			return err
		}
		b, err := x.In("B")
		if err != nil {
			return err
		}
		same := a.ID.Block() == b.ID.Block()
		set(x, "Result", gn.Single(gn.BoolValue(same == (op == cmpEqual))))
		return nil
	}
	a, err := x.Field("A", dt)
	if err != nil {
		return err
	}
	b, err := x.Field("B", dt)
	if err != nil {
		return err
	}
	eps, err := opt(x, "Epsilon", gn.TFloat, gn.FloatValue(0))
	if err != nil {
		return err
	}
	fs := []*gn.Field{a, b, eps}
	var fn func(c *gn.Call, i int) bool
	switch dt {
	case gn.TFloat:
		fn = func(c *gn.Call, i int) bool { return cmpFloat(op, c.Float(0, i), c.Float(1, i), c.Float(2, i)) }
	case gn.TInt:
		fn = func(c *gn.Call, i int) bool {
			a, b := c.Int(0, i), c.Int(1, i)
			switch op {
			case cmpLess:
				return a < b
			case cmpLessEqual:
				return a <= b
			case cmpGreater:
				return a > b
			case cmpGreaterEqual:
				return a >= b
			case cmpEqual:
				return a == b
			case cmpNotEqual:
				return a != b
			}
			return false
		}
	case gn.TString:
		fn = func(c *gn.Call, i int) bool { return (c.Str(0, i) == c.Str(1, i)) == (op == cmpEqual) }
	case gn.TColor:
		fn = func(c *gn.Call, i int) bool {
			p, q, e := c.Color(0, i), c.Color(1, i), c.Float(2, i)
			switch op {
			case cmpEqual, cmpNotEqual:
				eq := cmpFloat(cmpEqual, p.R, q.R, e) && cmpFloat(cmpEqual, p.G, q.G, e) && cmpFloat(cmpEqual, p.B, q.B, e)
				return eq == (op == cmpEqual)
			case cmpBrighter:
				return luminance(p) > luminance(q)
			case cmpDarker:
				return luminance(p) < luminance(q)
			}
			return false
		}
	case gn.TVector:
		extra := "C"
		if mode == cmpDirection {
			extra = "Angle"
		}
		cf, err := opt(x, extra, gn.TFloat, gn.FloatValue(0))
		if err != nil {
			return err
		}
		fs = append(fs, cf)
		fn = func(c *gn.Call, i int) bool {
			p, q, e := c.Vec(0, i), c.Vec(1, i), c.Float(2, i)
			switch mode {
			case cmpLength:
				return cmpFloat(op, length(p), length(q), e)
			case cmpAverage:
				return cmpFloat(op, (p.X+p.Y+p.Z)/3, (q.X+q.Y+q.Z)/3, e)
			case cmpDot:
				if op == cmpNotEqual {
					// Blender counts a difference of exactly epsilon as not equal here, unlike its other modes.
					return float32(math.Abs(float64(dot(p, q)-c.Float(3, i)))) >= e
				}
				return cmpFloat(op, dot(p, q), c.Float(3, i), e)
			case cmpDirection:
				return cmpFloat(op, angle(p, q), c.Float(3, i), e)
			}
			if op == cmpNotEqual {
				return cmpFloat(op, p.X, q.X, e) || cmpFloat(op, p.Y, q.Y, e) || cmpFloat(op, p.Z, q.Z, e)
			}
			return cmpFloat(op, p.X, q.X, e) && cmpFloat(op, p.Y, q.Y, e) && cmpFloat(op, p.Z, q.Z, e)
		}
	default:
		return fmt.Errorf("it compares a %s, which kiln does not evaluate", dt)
	}
	set(x, "Result", gn.Map(name(x), fs, gn.TBool, func(c *gn.Call, i int) { c.Out(0).SetBool(i, fn(c, i)) }))
	return nil
}

// angle is the angle between a and b, zero when either is zero.
func angle(a, b vec3) float32 {
	la, lb := length(a), length(b)
	if la == 0 || lb == 0 {
		return 0
	}
	d := float64(dot(a, b) / (la * lb))
	return float32(math.Acos(max(-1, min(1, d))))
}

// luminance is a colour's luminance by the Rec. 709 weights implicit conversions use.
func luminance(c color) float32 {
	return float32(0.2126*c.R) + float32(0.7152*c.G) + float32(0.0722*c.B)
}
