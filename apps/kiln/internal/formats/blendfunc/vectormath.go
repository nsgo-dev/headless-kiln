package blendfunc

// The Vector Math node, ported from Cycles' svm/math_util.h.

// VectorMathOp is the Vector Math node's operation, numbered as Blender stores it (NODE_VECTOR_MATH_*).
type VectorMathOp int

// The Vector Math node's operations.
const (
	VectorMathAdd          VectorMathOp = 0
	VectorMathSubtract     VectorMathOp = 1
	VectorMathMultiply     VectorMathOp = 2
	VectorMathDivide       VectorMathOp = 3
	VectorMathCrossProduct VectorMathOp = 4
	VectorMathProject      VectorMathOp = 5
	VectorMathReflect      VectorMathOp = 6
	VectorMathDotProduct   VectorMathOp = 7
	VectorMathDistance     VectorMathOp = 8
	VectorMathLength       VectorMathOp = 9
	VectorMathScale        VectorMathOp = 10
	VectorMathNormalize    VectorMathOp = 11
	VectorMathSnap         VectorMathOp = 12
	VectorMathFloor        VectorMathOp = 13
	VectorMathCeil         VectorMathOp = 14
	VectorMathModulo       VectorMathOp = 15
	VectorMathFraction     VectorMathOp = 16
	VectorMathAbsolute     VectorMathOp = 17
	VectorMathMinimum      VectorMathOp = 18
	VectorMathMaximum      VectorMathOp = 19
	VectorMathWrap         VectorMathOp = 20
	VectorMathSine         VectorMathOp = 21
	VectorMathCosine       VectorMathOp = 22
	VectorMathTangent      VectorMathOp = 23
	VectorMathRefract      VectorMathOp = 24
	VectorMathFaceforward  VectorMathOp = 25
	VectorMathMultiplyAdd  VectorMathOp = 26
	VectorMathPower        VectorMathOp = 27
	VectorMathSign         VectorMathOp = 28
	VectorMathRound        VectorMathOp = 29
)

// HasValueOutput reports whether the operation writes the node's Value output rather than its Vector output.
func (op VectorMathOp) HasValueOutput() bool {
	return op == VectorMathDotProduct || op == VectorMathDistance || op == VectorMathLength
}

func vmZip(a, b Vec3, f func(x, y float32) float32) Vec3 {
	return Vec3{f(a.X, b.X), f(a.Y, b.Y), f(a.Z, b.Z)}
}

// VectorMath evaluates the Vector Math node on inputs a, b, c and scale (Refract's IOR), returning the Vector and Value outputs; the one an operation does not write is zero.
func VectorMath(op VectorMathOp, a, b, c Vec3, scale float32) (Vec3, float32) {
	switch op {
	case VectorMathAdd:
		return a.Add(b), 0
	case VectorMathSubtract:
		return a.Sub(b), 0
	case VectorMathMultiply:
		return mulR3(a, b), 0
	case VectorMathDivide:
		return vmZip(a, b, safeDivide), 0
	case VectorMathCrossProduct:
		return Vec3{float32(a.Y*b.Z) - float32(a.Z*b.Y), float32(a.Z*b.X) - float32(a.X*b.Z), float32(a.X*b.Y) - float32(a.Y*b.X)}, 0
	case VectorMathProject:
		l := b.Dot(b)
		if l != 0 {
			return scaleR3(b, a.Dot(b)/l), 0
		}
		return Vec3{}, 0
	case VectorMathReflect:
		n := b.SafeNormalize()
		return a.Sub(scaleR3(scaleR3(n, 2), a.Dot(n))), 0
	case VectorMathRefract:
		n := b.SafeNormalize()
		d := n.Dot(a)
		k := 1 - float32(scale*scale*(1-float32(d*d)))
		if k < 0 {
			return Vec3{}, 0
		}
		return scaleR3(a, scale).Sub(scaleR3(n, float32(scale*d)+sqrtf(k))), 0
	case VectorMathFaceforward:
		if c.Dot(b) < 0 {
			return a, 0
		}
		return a.Neg(), 0
	case VectorMathMultiplyAdd:
		return mulR3(a, b).Add(c), 0
	case VectorMathDotProduct:
		return Vec3{}, a.Dot(b)
	case VectorMathDistance:
		return Vec3{}, a.Sub(b).Len()
	case VectorMathLength:
		return Vec3{}, a.Len()
	case VectorMathScale:
		return scaleR3(a, scale), 0
	case VectorMathNormalize:
		return a.SafeNormalize(), 0
	case VectorMathSnap:
		return vmZip(a, b, func(x, y float32) float32 { return floorf(safeDivide(x, y)) * y }), 0
	case VectorMathRound:
		return a.Map(func(x float32) float32 { return floorf(x + 0.5) }), 0
	case VectorMathFloor:
		return a.Map(floorf), 0
	case VectorMathCeil:
		return a.Map(ceilf), 0
	case VectorMathModulo:
		return vmZip(a, b, safeModulo), 0
	case VectorMathWrap:
		return Vec3{wrapf(a.X, b.X, c.X), wrapf(a.Y, b.Y, c.Y), wrapf(a.Z, b.Z, c.Z)}, 0
	case VectorMathFraction:
		return a.Map(fractf), 0
	case VectorMathAbsolute:
		return a.Abs(), 0
	case VectorMathPower:
		return vmZip(a, b, safePowf), 0
	case VectorMathSign:
		return a.Map(compatibleSignf), 0
	case VectorMathMinimum:
		return vmZip(a, b, minf), 0
	case VectorMathMaximum:
		return vmZip(a, b, maxf), 0
	case VectorMathSine:
		return a.Map(sinf), 0
	case VectorMathCosine:
		return a.Map(cosf), 0
	case VectorMathTangent:
		return a.Map(tanf), 0
	}
	return Vec3{}, 0
}
