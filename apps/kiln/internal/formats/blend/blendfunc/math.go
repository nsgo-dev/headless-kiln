package blendfunc

import "math"

// The Math and Clamp nodes, ported from Cycles' svm/math_util.h.

// MathOp is the Math node's operation, numbered as Blender stores it (NODE_MATH_*).
type MathOp int

// The Math node's operations.
const (
	MathAdd           MathOp = 0
	MathSubtract      MathOp = 1
	MathMultiply      MathOp = 2
	MathDivide        MathOp = 3
	MathSine          MathOp = 4
	MathCosine        MathOp = 5
	MathTangent       MathOp = 6
	MathArcsine       MathOp = 7
	MathArccosine     MathOp = 8
	MathArctangent    MathOp = 9
	MathPower         MathOp = 10
	MathLogarithm     MathOp = 11
	MathMinimum       MathOp = 12
	MathMaximum       MathOp = 13
	MathRound         MathOp = 14
	MathLessThan      MathOp = 15
	MathGreaterThan   MathOp = 16
	MathModulo        MathOp = 17
	MathAbsolute      MathOp = 18
	MathArctan2       MathOp = 19
	MathFloor         MathOp = 20
	MathCeil          MathOp = 21
	MathFraction      MathOp = 22
	MathSqrt          MathOp = 23
	MathInverseSqrt   MathOp = 24
	MathSign          MathOp = 25
	MathExponent      MathOp = 26
	MathRadians       MathOp = 27
	MathDegrees       MathOp = 28
	MathSinh          MathOp = 29
	MathCosh          MathOp = 30
	MathTanh          MathOp = 31
	MathTrunc         MathOp = 32
	MathSnap          MathOp = 33
	MathWrap          MathOp = 34
	MathCompare       MathOp = 35
	MathMultiplyAdd   MathOp = 36
	MathPingPong      MathOp = 37
	MathSmoothMin     MathOp = 38
	MathSmoothMax     MathOp = 39
	MathFlooredModulo MathOp = 40
)

const fltEpsilon = float32(1.1920928955078125e-07)

func safePowf(a, b float32) float32 {
	if a < 0 && b != float32(int32(b)) {
		return 0
	}
	return powf(a, b)
}

func safeLogf(a, b float32) float32 {
	if a <= 0 || b <= 0 {
		return 0
	}
	return safeDivide(logf(a), logf(b))
}

func safeModulo(a, b float32) float32 {
	if b != 0 {
		return fmodf(a, b)
	}
	return 0
}

func safeFlooredModulo(a, b float32) float32 {
	if b != 0 {
		return a - float32(floorf(a/b)*b)
	}
	return 0
}

func inverseSqrtf(f float32) float32 {
	if f > 0 {
		return 1 / sqrtf(f)
	}
	return 0
}

func wrapf(value, max, min float32) float32 {
	r := max - min
	if r != 0 {
		return value - float32(r*floorf((value-min)/r))
	}
	return min
}

func pingpongf(a, b float32) float32 {
	if b != 0 {
		return fabsf(float32(float32(fractf((a-b)/(b*2))*b)*2) - b)
	}
	return 0
}

func smoothminf(a, b, k float32) float32 {
	if k != 0 {
		h := fmaxf(k-fabsf(a-b), 0) / k
		return fminf(a, b) - float32(h*h*h*k*(1.0/6.0))
	}
	return fminf(a, b)
}

func boolf(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// Math evaluates the Math node's operation on its three inputs, without the node's clamp option (see MathClamped).
func Math(op MathOp, a, b, c float32) float32 {
	switch op {
	case MathAdd:
		return a + b
	case MathSubtract:
		return a - b
	case MathMultiply:
		return a * b
	case MathDivide:
		return safeDivide(a, b)
	case MathPower:
		return safePowf(a, b)
	case MathLogarithm:
		return safeLogf(a, b)
	case MathSqrt:
		return safeSqrtf(a)
	case MathInverseSqrt:
		return inverseSqrtf(a)
	case MathAbsolute:
		return fabsf(a)
	case MathRadians:
		return a * float32(math.Pi/180)
	case MathDegrees:
		return a * float32(180/math.Pi)
	case MathMinimum:
		return fminf(a, b)
	case MathMaximum:
		return fmaxf(a, b)
	case MathLessThan:
		return boolf(a < b)
	case MathGreaterThan:
		return boolf(a > b)
	case MathRound:
		return floorf(a + 0.5)
	case MathFloor:
		return floorf(a)
	case MathCeil:
		return ceilf(a)
	case MathFraction:
		return a - floorf(a)
	case MathModulo:
		return safeModulo(a, b)
	case MathFlooredModulo:
		return safeFlooredModulo(a, b)
	case MathTrunc:
		if a >= 0 {
			return floorf(a)
		}
		return ceilf(a)
	case MathSnap:
		return floorf(safeDivide(a, b)) * b
	case MathWrap:
		return wrapf(a, b, c)
	case MathPingPong:
		return pingpongf(a, b)
	case MathSine:
		return sinf(a)
	case MathCosine:
		return cosf(a)
	case MathTangent:
		return tanf(a)
	case MathSinh:
		return sinhf(a)
	case MathCosh:
		return coshf(a)
	case MathTanh:
		return tanhf(a)
	case MathArcsine:
		return asinf(clampf(a, -1, 1))
	case MathArccosine:
		return acosf(clampf(a, -1, 1))
	case MathArctangent:
		return atanf(a)
	case MathArctan2:
		return compatibleAtan2(a, b)
	case MathSign:
		return compatibleSignf(a)
	case MathExponent:
		return expf(a)
	case MathCompare:
		return boolf(a == b || fabsf(a-b) <= fmaxf(c, fltEpsilon))
	case MathMultiplyAdd:
		return float32(a*b) + c
	case MathSmoothMin:
		return smoothminf(a, b, c)
	case MathSmoothMax:
		return -smoothminf(-a, -b, c)
	}
	return 0
}

// MathClamped is Math with the node's Clamp option, which limits the result to [0, 1].
func MathClamped(op MathOp, a, b, c float32) float32 { return saturatef(Math(op, a, b, c)) }

// ClampType is the Clamp node's mode.
type ClampType int

// The Clamp node's modes: Min Max clamps to [min, max] as given, Range swaps them when min > max.
const (
	ClampMinMax ClampType = 0
	ClampRange  ClampType = 1
)

// Clamp evaluates the Clamp node.
func Clamp(t ClampType, value, min, max float32) float32 {
	if t == ClampRange && min > max {
		return clampf(value, max, min)
	}
	return clampf(value, min, max)
}
