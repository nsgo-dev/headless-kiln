package legacytex

import "math"

// float32 versions of the C maths calls Blender makes, computed in float64 and rounded once.

func floorf(x float32) float32    { return float32(math.Floor(float64(x))) }
func fabsf(x float32) float32     { return float32(math.Abs(float64(x))) }
func sqrtf(x float32) float32     { return float32(math.Sqrt(float64(x))) }
func sinf(x float32) float32      { return float32(math.Sin(float64(x))) }
func cosf(x float32) float32      { return float32(math.Cos(float64(x))) }
func powf(x, y float32) float32   { return float32(math.Pow(float64(x), float64(y))) }
func atan2f(y, x float32) float32 { return float32(math.Atan2(float64(y), float64(x))) }

// lerp is a + t*(b-a), the order Blender's legacy noise interpolates in.
func lerp(t, a, b float32) float32 { return a + float32(t*(b-a)) }

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
