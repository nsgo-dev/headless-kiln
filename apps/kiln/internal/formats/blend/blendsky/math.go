package blendsky

import "math"

// Cycles' single-precision constants (util/math_base.h and third_party/sky/source/sky_math.h).
const (
	piF     = float32(3.1415926535897932)
	pi2F    = float32(1.5707963267948966) // pi/2
	twoPiF  = float32(6.2831853071795864) // 2*pi
	invPiF  = float32(0.3183098861837067) // 1/pi
	inv4PiF = float32(0.0795774715459476) // 1/(4*pi)
	twoOvPi = float32(0.6366197723675813) // 2/pi
	inv2PiF = float32(0.1591549430918953) // 1/(2*pi)
)

// Explicit float32 conversions keep products from fusing into the following addition (Go fuses x*y+z on arm64): Blender's Cycles rounds each operation, and the ray-sphere intersections of the Nishita skies cancel so badly near the ground that a fused product moved texels below the horizon by 0.5%.

// The float32 functions below round the float64 result of Go's math package, which matches C's single-precision libm calls to within an ulp.

func sinf(x float32) float32      { return float32(math.Sin(float64(x))) }
func cosf(x float32) float32      { return float32(math.Cos(float64(x))) }
func tanf(x float32) float32      { return float32(math.Tan(float64(x))) }
func expf(x float32) float32      { return float32(math.Exp(float64(x))) }
func logf(x float32) float32      { return float32(math.Log(float64(x))) }
func sqrtf(x float32) float32     { return float32(math.Sqrt(float64(x))) }
func acosf(x float32) float32     { return float32(math.Acos(float64(x))) }
func asinf(x float32) float32     { return float32(math.Asin(float64(x))) }
func atan2f(y, x float32) float32 { return float32(math.Atan2(float64(y), float64(x))) }
func powf(x, y float32) float32   { return float32(math.Pow(float64(x), float64(y))) }
func floorf(x float32) float32    { return float32(math.Floor(float64(x))) }
func fmodf(x, y float32) float32  { return float32(math.Mod(float64(x), float64(y))) }
func fabsf(x float32) float32     { return float32(math.Abs(float64(x))) }
func sqr(x float32) float32       { return float32(x * x) }

func copysignf(x, sign float32) float32 {
	return float32(math.Copysign(float64(x), float64(sign)))
}

func clampf(x, lo, hi float32) float32 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

// safeAcosf is Cycles' safe_acosf.
func safeAcosf(a float32) float32 { return acosf(clampf(a, -1, 1)) }

// safeSqrtf is sky_math.h's safe_sqrtf.
func safeSqrtf(f float32) float32 { return sqrtf(max(f, 0)) }

type vec3 [3]float32

func (a vec3) add(b vec3) vec3      { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3      { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) mul(b vec3) vec3      { return vec3{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }
func (a vec3) scale(s float32) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }
func (a vec3) dot(b vec3) float32 {
	return float32(a[0]*b[0]) + float32(a[1]*b[1]) + float32(a[2]*b[2])
}
func (a vec3) lenSq() float32             { return a.dot(a) }
func (a vec3) length() float32            { return sqrtf(a.lenSq()) }
func (a vec3) reduceAdd() float32         { return a[0] + a[1] + a[2] }
func (a vec3) mix(b vec3, t float32) vec3 { return a.add(b.sub(a).scale(t)) }

type vec4 [4]float32

func (a vec4) add(b vec4) vec4      { return vec4{a[0] + b[0], a[1] + b[1], a[2] + b[2], a[3] + b[3]} }
func (a vec4) sub(b vec4) vec4      { return vec4{a[0] - b[0], a[1] - b[1], a[2] - b[2], a[3] - b[3]} }
func (a vec4) mul(b vec4) vec4      { return vec4{a[0] * b[0], a[1] * b[1], a[2] * b[2], a[3] * b[3]} }
func (a vec4) div(b vec4) vec4      { return vec4{a[0] / b[0], a[1] / b[1], a[2] / b[2], a[3] / b[3]} }
func (a vec4) scale(s float32) vec4 { return vec4{a[0] * s, a[1] * s, a[2] * s, a[3] * s} }
func (a vec4) divs(s float32) vec4  { return vec4{a[0] / s, a[1] / s, a[2] / s, a[3] / s} }
func (a vec4) mix(b vec4, t float32) vec4 {
	return a.add(b.sub(a).scale(t))
}
func (a vec4) exp() vec4 { return vec4{expf(a[0]), expf(a[1]), expf(a[2]), expf(a[3])} }
func (a vec4) maxf(b float32) vec4 {
	return vec4{max(a[0], b), max(a[1], b), max(a[2], b), max(a[3], b)}
}

// directionToSpherical is util/projection.h's direction_to_spherical: (theta from +Z, phi from +X towards +Y).
func directionToSpherical(d vec3) (theta, phi float32) {
	return safeAcosf(d[2]), atan2f(d[1], d[0])
}

// sphericalToDirection is util/projection.h's spherical_to_direction.
func sphericalToDirection(theta, phi float32) vec3 {
	return vec3{sinf(theta) * cosf(phi), sinf(theta) * sinf(phi), cosf(theta)}
}

// preciseAngle is util/math_float3.h's precise_angle.
func preciseAngle(a, b vec3) float32 {
	return 2 * atan2f(a.sub(b).length(), a.add(b).length())
}
