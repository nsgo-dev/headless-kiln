package gn

// Implicit conversions, which Blender applies where a link joins sockets of different types, and the Implicit Conversion node makes explicit. Written from the Blender manual (Geometry Nodes > Fields and Attributes, Implicit Conversions) and from the values Blender evaluates for testdata/func/core_b52.blend, without reference to Blender's source.

// lum are the luminance weights a colour turns into a number with, those of Blender's default scene linear space (Linear Rec.709).
var lum = [3]float32{0.2126, 0.7152, 0.0722}

// CanConvert reports whether a value of type from converts to type to.
func CanConvert(from, to Type) bool {
	if from == to {
		return true
	}
	_, ok := conversion(from, to)
	return ok
}

// Convert returns field f converted to type to, false when the types do not convert. A single value converts at once.
func Convert(f *Field, to Type) (*Field, bool) {
	if f.Type == to {
		return f, true
	}
	fn, ok := conversion(f.Type, to)
	if !ok {
		return nil, false
	}
	return Map("conversion", []*Field{f}, to, fn), true
}

func conversion(from, to Type) (func(c *Call, i int), bool) {
	num := func(get func(c *Call, i int) float32) (func(c *Call, i int), bool) {
		if to == TRotation && from != TFloat {
			return nil, false
		}
		switch to {
		case TFloat:
			return func(c *Call, i int) { c.out[0].F[i] = get(c, i) }, true
		case TInt:
			return func(c *Call, i int) { c.out[0].I[i] = floatToInt(get(c, i)) }, true
		case TBool:
			return func(c *Call, i int) { c.out[0].B[i] = get(c, i) > 0 }, true
		case TVector:
			return func(c *Call, i int) { v := get(c, i); c.out[0].SetVec(i, Vec3{X: v, Y: v, Z: v}) }, true
		case TColor:
			return func(c *Call, i int) { v := get(c, i); c.out[0].SetColor(i, Col{R: v, G: v, B: v, A: 1}) }, true
		case TIntVector:
			return func(c *Call, i int) { v := floatToInt(get(c, i)); c.out[0].SetIVec(i, IVec3{v, v, v}) }, true
		case TRotation:
			return func(c *Call, i int) { v := get(c, i); c.out[0].SetQuat(i, EulerToQuat(Vec3{X: v, Y: v, Z: v})) }, true
		}
		return nil, false
	}
	switch from {
	case TFloat:
		return num(func(c *Call, i int) float32 { return c.Float(0, i) })
	case TInt:
		if to == TBool {
			return func(c *Call, i int) { c.out[0].B[i] = c.Int(0, i) > 0 }, true
		}
		if to == TIntVector {
			return func(c *Call, i int) { v := c.Int(0, i); c.out[0].SetIVec(i, IVec3{v, v, v}) }, true
		}
		return num(func(c *Call, i int) float32 { return float32(c.Int(0, i)) })
	case TBool:
		return num(func(c *Call, i int) float32 {
			if c.Bool(0, i) {
				return 1
			}
			return 0
		})
	case TVector:
		switch to {
		case TColor:
			return func(c *Call, i int) { v := c.Vec(0, i); c.out[0].SetColor(i, Col{R: v.X, G: v.Y, B: v.Z, A: 1}) }, true
		case TRotation:
			return func(c *Call, i int) { c.out[0].SetQuat(i, EulerToQuat(c.Vec(0, i))) }, true
		case TIntVector:
			return func(c *Call, i int) {
				v := c.Vec(0, i)
				c.out[0].SetIVec(i, IVec3{floatToInt(v.X), floatToInt(v.Y), floatToInt(v.Z)})
			}, true
		case TBool:
			return func(c *Call, i int) { v := c.Vec(0, i); c.out[0].B[i] = v.X != 0 || v.Y != 0 || v.Z != 0 }, true
		}
		return num(func(c *Call, i int) float32 { v := c.Vec(0, i); return (v.X + v.Y + v.Z) / 3 })
	case TColor:
		if to == TVector {
			return func(c *Call, i int) { v := c.Color(0, i); c.out[0].SetVec(i, Vec3{X: v.R, Y: v.G, Z: v.B}) }, true
		}
		if to == TRotation || to == TIntVector {
			return nil, false
		}
		return num(func(c *Call, i int) float32 {
			v := c.Color(0, i)
			return float32(v.R*lum[0]) + float32(v.G*lum[1]) + float32(v.B*lum[2])
		})
	case TRotation:
		switch to {
		case TVector:
			return func(c *Call, i int) { c.out[0].SetVec(i, QuatToEuler(c.Quat(0, i))) }, true
		case TMatrix:
			return func(c *Call, i int) { c.out[0].SetMat(i, QuatToMat4(c.Quat(0, i))) }, true
		}
	case TMatrix:
		if to == TRotation {
			return func(c *Call, i int) {
				_, r, _ := Decompose(c.Mat(0, i))
				c.out[0].SetQuat(i, EulerToQuat(Mat3ToEuler(r)))
			}, true
		}
	case TIntVector:
		switch to {
		case TVector:
			return func(c *Call, i int) {
				v := c.IVec(0, i)
				c.out[0].SetVec(i, Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
			}, true
		case TColor:
			return func(c *Call, i int) {
				v := c.IVec(0, i)
				c.out[0].SetColor(i, Col{R: float32(v[0]), G: float32(v[1]), B: float32(v[2]), A: 1})
			}, true
		}
		return num(func(c *Call, i int) float32 { v := c.IVec(0, i); return float32(v[0]+v[1]+v[2]) / 3 })
	}
	return nil, false
}

// floatToInt converts a float to an integer as Blender's implicit conversion does: truncated toward zero, saturating at the int32 range.
func floatToInt(f float32) int32 {
	switch {
	case f != f:
		return 0
	case f >= 2147483647:
		return 2147483647
	case f <= -2147483648:
		return -2147483648
	}
	return int32(f)
}
