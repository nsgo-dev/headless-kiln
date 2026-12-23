package blendfunc

import "math"

// float32 versions of the C maths library calls Blender makes, computed in float64 and rounded once.

func floorf(x float32) float32    { return float32(math.Floor(float64(x))) }
func ceilf(x float32) float32     { return float32(math.Ceil(float64(x))) }
func truncf(x float32) float32    { return float32(math.Trunc(float64(x))) }
func fabsf(x float32) float32     { return float32(math.Abs(float64(x))) }
func sqrtf(x float32) float32     { return float32(math.Sqrt(float64(x))) }
func sinf(x float32) float32      { return float32(math.Sin(float64(x))) }
func cosf(x float32) float32      { return float32(math.Cos(float64(x))) }
func tanf(x float32) float32      { return float32(math.Tan(float64(x))) }
func asinf(x float32) float32     { return float32(math.Asin(float64(x))) }
func acosf(x float32) float32     { return float32(math.Acos(float64(x))) }
func atanf(x float32) float32     { return float32(math.Atan(float64(x))) }
func sinhf(x float32) float32     { return float32(math.Sinh(float64(x))) }
func coshf(x float32) float32     { return float32(math.Cosh(float64(x))) }
func tanhf(x float32) float32     { return float32(math.Tanh(float64(x))) }
func expf(x float32) float32      { return float32(math.Exp(float64(x))) }
func logf(x float32) float32      { return float32(math.Log(float64(x))) }
func atan2f(y, x float32) float32 { return float32(math.Atan2(float64(y), float64(x))) }
func powf(x, y float32) float32   { return float32(math.Pow(float64(x), float64(y))) }

// fmodf is C's fmodf: the remainder truncated toward zero, with the dividend's sign.
func fmodf(x, y float32) float32 { return float32(math.Mod(float64(x), float64(y))) }

// fmaf is a*b+c with one rounding of the exact product's sum (the float64 product of two float32 values is exact), so it is the same on every GOARCH.
func fmaf(a, b, c float32) float32 { return float32(float64(a)*float64(b) + float64(c)) }

// fminf and fmaxf return the other operand when one is NaN, like C.
func fminf(a, b float32) float32 {
	if a != a {
		return b
	}
	if b < a {
		return b
	}
	return a
}

func fmaxf(a, b float32) float32 {
	if a != a {
		return b
	}
	if b > a {
		return b
	}
	return a
}

// minf and maxf are Cycles' min and max: (a < b) ? a : b and (a > b) ? a : b.
func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func clampf(a, lo, hi float32) float32 { return minf(maxf(a, lo), hi) }

func saturatef(a float32) float32 { return clampf(a, 0, 1) }

// mixf is Cycles' mix: a + t*(b-a).
func mixf(a, b, t float32) float32 { return a + float32(t*(b-a)) }

func smoothstep(edge0, edge1, x float32) float32 {
	if x < edge0 {
		return 0
	}
	if x >= edge1 {
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	return (3 - float32(2*t)) * (t * t)
}

func fractf(x float32) float32 { return x - floorf(x) }

// floorfrac returns x's fraction above its floor and that floor as an int, truncating like a C cast.
func floorfrac(x float32) (float32, int32) {
	f := floorf(x)
	return x - f, int32(f)
}

func signf(f float32) float32 {
	if f < 0 {
		return -1
	}
	return 1
}

func compatibleSignf(f float32) float32 {
	if f == 0 {
		return 0
	}
	return signf(f)
}

func compatibleAtan2(y, x float32) float32 {
	if x == 0 && y == 0 {
		return 0
	}
	return atan2f(y, x)
}

func safeDivide(a, b float32) float32 {
	if b != 0 {
		return a / b
	}
	return 0
}

func safeSqrtf(f float32) float32 { return sqrtf(maxf(f, 0)) }

const (
	piF    = float32(math.Pi)
	twoPiF = float32(2 * math.Pi)
	halfPi = float32(math.Pi / 2)
)
