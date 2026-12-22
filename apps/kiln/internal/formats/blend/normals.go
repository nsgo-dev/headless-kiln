package blend

import "math"
func sub3(a, b [3]float64) [3]float64           { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add3(a, b [3]float64) [3]float64           { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale3(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }
func dot3(a, b [3]float64) float64              { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// norm3 normalises a, returning zero for a zero vector as Blender's normalize does, so a degenerate face or edge weighs nothing.
func norm3(a [3]float64) [3]float64 {
	// Blender's single-precision normalize gives zero below this squared length.
	d := dot3(a, a)
	if d <= 1e-35 {
		return [3]float64{}
	}
	return scale3(a, 1/math.Sqrt(d))
}
