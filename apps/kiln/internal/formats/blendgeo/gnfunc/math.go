package gnfunc

import (
	"math"
	"math/bits"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The math nodes: Math, Vector Math, Clamp and Map Range through blendfunc, as Cycles evaluates them; Integer Math, Boolean Math, Bit Math and Float to Integer, and Combine and Separate XYZ.

func mathNodes() gn.Registry {
	return gn.Registry{
		"ShaderNodeMath":          {Exec: mathNode},
		"ShaderNodeVectorMath":    {Exec: vectorMath},
		"ShaderNodeClamp":         {Exec: clampNode},
		"ShaderNodeMapRange":      {Exec: mapRange},
		"ShaderNodeCombineXYZ":    {Exec: combineXYZ},
		"ShaderNodeSeparateXYZ":   {Exec: separateXYZ},
		"FunctionNodeIntegerMath": {Exec: integerMath},
		"FunctionNodeBooleanMath": {Exec: booleanMath},
		"FunctionNodeBitMath":     {Exec: bitMath},
		"FunctionNodeFloatToInt":  {Exec: floatToInt},
	}
}

func mathNode(x *gn.Exec) error {
	op := blendfunc.MathOp(x.Prop("custom1"))
	clamp := x.Prop("custom2") != 0
	fs, err := ins(x, gn.TFloat, "Value", "Value_001", "Value_002")
	if err != nil {
		return err
	}
	set(x, "Value", gn.Map(name(x), fs, gn.TFloat, func(c *gn.Call, i int) {
		if clamp {
			c.Out(0).SetFloat(i, blendfunc.MathClamped(op, c.Float(0, i), c.Float(1, i), c.Float(2, i)))
			return
		}
		c.Out(0).SetFloat(i, blendfunc.Math(op, c.Float(0, i), c.Float(1, i), c.Float(2, i)))
	}))
	return nil
}

func vectorMath(x *gn.Exec) error {
	op := blendfunc.VectorMathOp(x.Prop("custom1"))
	vs, err := ins(x, gn.TVector, "Vector", "Vector_001", "Vector_002")
	if err != nil {
		return err
	}
	s, err := x.Field("Scale", gn.TFloat)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), append(vs, s), []gn.Type{gn.TVector, gn.TFloat}, func(c *gn.Call, i int) {
		v, f := blendfunc.VectorMath(op, c.Vec(0, i), c.Vec(1, i), c.Vec(2, i), c.Float(3, i))
		c.Out(0).SetVec(i, v)
		c.Out(1).SetFloat(i, f)
	})
	setAll(x, out, "Vector", "Value")
	return nil
}

func clampNode(x *gn.Exec) error {
	t := blendfunc.ClampType(x.Prop("custom1"))
	fs, err := ins(x, gn.TFloat, "Value", "Min", "Max")
	if err != nil {
		return err
	}
	set(x, "Result", gn.Map(name(x), fs, gn.TFloat, func(c *gn.Call, i int) {
		c.Out(0).SetFloat(i, blendfunc.Clamp(t, c.Float(0, i), c.Float(1, i), c.Float(2, i)))
	}))
	return nil
}

// mapRange maps a float, or a vector per component, as its data type sets.
func mapRange(x *gn.Exec) error {
	st := x.Storage()
	interp := blendfunc.MapRangeInterpolation(st.Int("interpolation_type"))
	clamp := st.Int("clamp") != 0
	if s := x.Node.In("Vector"); s != nil && s.Available {
		vs, err := ins(x, gn.TVector, "Vector", "From_Min_FLOAT3", "From_Max_FLOAT3", "To_Min_FLOAT3", "To_Max_FLOAT3", "Steps_FLOAT3")
		if err != nil {
			return err
		}
		set(x, "Vector", gn.Map(name(x), vs, gn.TVector, func(c *gn.Call, i int) {
			v, a, b, p, q, s := c.Vec(0, i), c.Vec(1, i), c.Vec(2, i), c.Vec(3, i), c.Vec(4, i), c.Vec(5, i)
			if interp != blendfunc.MapRangeStepped || (s.X > 0 && s.Y > 0 && s.Z > 0) {
				c.Out(0).SetVec(i, blendfunc.MapRangeVector(interp, v, a, b, p, q, s, clamp))
				return
			}
			c.Out(0).SetVec(i, vec3{
				X: mapRangeFloat(interp, v.X, a.X, b.X, p.X, q.X, s.X, clamp),
				Y: mapRangeFloat(interp, v.Y, a.Y, b.Y, p.Y, q.Y, s.Y, clamp),
				Z: mapRangeFloat(interp, v.Z, a.Z, b.Z, p.Z, q.Z, s.Z, clamp),
			})
		}))
		return nil
	}
	fs, err := ins(x, gn.TFloat, "Value", "From Min", "From Max", "To Min", "To Max", "Steps")
	if err != nil {
		return err
	}
	set(x, "Result", gn.Map(name(x), fs, gn.TFloat, func(c *gn.Call, i int) {
		c.Out(0).SetFloat(i, mapRangeFloat(interp, c.Float(0, i), c.Float(1, i), c.Float(2, i), c.Float(3, i), c.Float(4, i), c.Float(5, i), clamp))
	}))
	return nil
}

// mapRangeFloat is blendfunc.MapRange, but for Stepped with a negative step count, which geometry nodes divide by as they do a positive one where Cycles maps it to the target's start; zero steps map to the start in both.
func mapRangeFloat(interp blendfunc.MapRangeInterpolation, v, fromMin, fromMax, toMin, toMax, steps float32, clamp bool) float32 {
	if interp != blendfunc.MapRangeStepped || steps > 0 {
		return blendfunc.MapRange(interp, v, fromMin, fromMax, toMin, toMax, steps, clamp)
	}
	var f float32
	if d := fromMax - fromMin; d != 0 {
		f = (v - fromMin) / d
	}
	if steps == 0 {
		f = 0
	} else {
		f = float32(math.Floor(float64(f*(steps+1)))) / steps
	}
	r := toMin + f*(toMax-toMin)
	if clamp {
		r = min(max(r, min(toMin, toMax)), max(toMin, toMax))
	}
	return r
}

func combineXYZ(x *gn.Exec) error {
	fs, err := ins(x, gn.TFloat, "X", "Y", "Z")
	if err != nil {
		return err
	}
	set(x, "Vector", gn.Map(name(x), fs, gn.TVector, func(c *gn.Call, i int) {
		c.Out(0).SetVec(i, vec3{X: c.Float(0, i), Y: c.Float(1, i), Z: c.Float(2, i)})
	}))
	return nil
}

func separateXYZ(x *gn.Exec) error {
	v, err := x.Field("Vector", gn.TVector)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{v}, []gn.Type{gn.TFloat, gn.TFloat, gn.TFloat}, func(c *gn.Call, i int) {
		p := c.Vec(0, i)
		c.Out(0).SetFloat(i, p.X)
		c.Out(1).SetFloat(i, p.Y)
		c.Out(2).SetFloat(i, p.Z)
	})
	setAll(x, out, "X", "Y", "Z")
	return nil
}

// Integer Math operations, as the node stores them (custom1).
const (
	intAdd = iota
	intSubtract
	intMultiply
	intDivide
	intMultiplyAdd
	intPower
	intFlooredModulo
	intAbsolute
	intMinimum
	intMaximum
	intGCD
	intLCM
	intNegate
	intSign
	intDivideFloor
	intDivideCeil
	intDivideRound
	intModulo
)

// integerMath works on 32-bit integers that wrap on overflow; a division or modulo by zero gives zero.
func integerMath(x *gn.Exec) error {
	op := x.Prop("custom1")
	fs, err := ins(x, gn.TInt, "Value", "Value_001", "Value_002")
	if err != nil {
		return err
	}
	set(x, "Value", gn.Map(name(x), fs, gn.TInt, func(c *gn.Call, i int) {
		c.Out(0).SetInt(i, intMath(op, c.Int(0, i), c.Int(1, i), c.Int(2, i)))
	}))
	return nil
}

func intMath(op int64, a, b, cc int32) int32 {
	switch op {
	case intAdd:
		return a + b
	case intSubtract:
		return a - b
	case intMultiply:
		return a * b
	case intDivide:
		if b == 0 {
			return 0
		}
		if b == -1 {
			return -a
		}
		return a / b
	case intMultiplyAdd:
		return a*b + cc
	case intPower:
		// The power in double precision, converted to a 64-bit integer that saturates and then wrapped to 32 bits, as Blender's results show.
		return int32(sat64(math.Pow(float64(a), float64(b))))
	case intFlooredModulo:
		if b == 0 {
			return 0
		}
		if b == -1 {
			return 0
		}
		m := a % b
		if m != 0 && (m < 0) != (b < 0) {
			m += b
		}
		return m
	case intModulo:
		if b == 0 || b == -1 {
			return 0
		}
		return a % b
	case intAbsolute:
		if a < 0 {
			return -a
		}
		return a
	case intMinimum:
		return min(a, b)
	case intMaximum:
		return max(a, b)
	case intGCD:
		return gcd(a, b)
	case intLCM:
		// A multiple too large for 32 bits gives zero.
		g := int64(gcd(a, b))
		if g == 0 {
			return 0
		}
		l := int64(a) / g * int64(b)
		if l < 0 {
			l = -l
		}
		if l > math.MaxInt32 {
			return 0
		}
		return int32(l)
	case intNegate:
		return -a
	case intSign:
		switch {
		case a > 0:
			return 1
		case a < 0:
			return -1
		}
		return 0
	case intDivideFloor:
		if b == 0 {
			return 0
		}
		return int32(int64(math.Floor(float64(a) / float64(b))))
	case intDivideCeil:
		if b == 0 {
			return 0
		}
		return int32(int64(math.Ceil(float64(a) / float64(b))))
	case intDivideRound:
		if b == 0 {
			return 0
		}
		// Halves round away from zero; a quotient too large for 32 bits gives zero.
		q := math.Round(float64(a) / float64(b))
		if q > math.MaxInt32 || q < math.MinInt32 {
			return 0
		}
		return int32(q)
	}
	return 0
}

// sat64 converts v to a 64-bit integer, saturating at its limits and zero for NaN.
func sat64(v float64) int64 {
	switch {
	case math.IsNaN(v):
		return 0
	case v >= math.MaxInt64:
		return math.MaxInt64
	case v <= math.MinInt64:
		return math.MinInt64
	}
	return int64(v)
}

func gcd(a, b int32) int32 {
	x, y := int64(a), int64(b)
	if x < 0 {
		x = -x
	}
	if y < 0 {
		y = -y
	}
	for y != 0 {
		x, y = y, x%y
	}
	return int32(x)
}

// Boolean Math operations (custom1).
const (
	boolAnd = iota
	boolOr
	boolNot
	boolNand
	boolNor
	boolXnor
	boolXor
	boolImply
	boolNimply
)

func booleanMath(x *gn.Exec) error {
	op := x.Prop("custom1")
	// Not has only its first input.
	a, err := inputsAt(x, gn.TBool, 0)
	if err != nil {
		return err
	}
	fs := append(a, gn.Single(gn.BoolValue(false)))
	if len(x.Node.Inputs) > 1 {
		if fs, err = inputsAt(x, gn.TBool, 0, 1); err != nil {
			return err
		}
	}
	set(x, "Boolean", gn.Map(name(x), fs, gn.TBool, func(c *gn.Call, i int) {
		a, b := c.Bool(0, i), c.Bool(1, i)
		var r bool
		switch op {
		case boolAnd:
			r = a && b
		case boolOr:
			r = a || b
		case boolNot:
			r = !a
		case boolNand:
			r = !(a && b)
		case boolNor:
			r = !(a || b)
		case boolXnor:
			r = a == b
		case boolXor:
			r = a != b
		case boolImply:
			r = !a || b
		case boolNimply:
			r = a && !b
		}
		c.Out(0).SetBool(i, r)
	}))
	return nil
}

// Bit Math operations (custom1).
const (
	bitAnd = iota
	bitOr
	bitXor
	bitNot
	bitShift
	bitRotate
)

// bitMath shifts left by a positive Shift and right, logically, by a negative one, a shift of 32 bits or more giving zero, and rotates left or right the same way, by the shift modulo 32.
func bitMath(x *gn.Exec) error {
	op := x.Prop("custom1")
	fs, err := ins(x, gn.TInt, "A", "B", "Shift")
	if err != nil {
		return err
	}
	set(x, "Value", gn.Map(name(x), fs, gn.TInt, func(c *gn.Call, i int) {
		a, b, s := c.Int(0, i), c.Int(1, i), c.Int(2, i)
		var r int32
		switch op {
		case bitAnd:
			r = a & b
		case bitOr:
			r = a | b
		case bitXor:
			r = a ^ b
		case bitNot:
			r = ^a
		case bitShift:
			switch {
			case s >= 32 || s <= -32:
			case s >= 0:
				r = a << s
			default:
				r = int32(uint32(a) >> -s)
			}
		case bitRotate:
			r = int32(bits.RotateLeft32(uint32(a), int(s%32)))
		}
		c.Out(0).SetInt(i, r)
	}))
	return nil
}

// Float to Integer rounding modes (custom1).
const (
	roundNearest = iota
	roundFloor
	roundCeil
	roundTruncate
)

func floatToInt(x *gn.Exec) error {
	mode := x.Prop("custom1")
	f, err := x.Field("Float", gn.TFloat)
	if err != nil {
		return err
	}
	set(x, "Integer", gn.Map(name(x), []*gn.Field{f}, gn.TInt, func(c *gn.Call, i int) {
		v := float64(c.Float(0, i))
		switch mode {
		case roundNearest:
			v = math.Round(v)
		case roundFloor:
			v = math.Floor(v)
		case roundCeil:
			v = math.Ceil(v)
		default:
			v = math.Trunc(v)
		}
		c.Out(0).SetInt(i, toInt32(v))
	}))
	return nil
}

// toInt32 converts v to the nearest representable 32-bit integer, zero for NaN.
func toInt32(v float64) int32 {
	switch {
	case math.IsNaN(v):
		return 0
	case v >= math.MaxInt32:
		return math.MaxInt32
	case v <= math.MinInt32:
		return math.MinInt32
	}
	return int32(v)
}
