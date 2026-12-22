package blendfunc

// The Map Range node, ported from Cycles' svm/map_range.h.

// MapRangeInterpolation is the Map Range node's interpolation, numbered as Blender stores it.
type MapRangeInterpolation int

// The Map Range interpolations.
const (
	MapRangeLinear       MapRangeInterpolation = 0
	MapRangeStepped      MapRangeInterpolation = 1
	MapRangeSmoothStep   MapRangeInterpolation = 2
	MapRangeSmootherStep MapRangeInterpolation = 3
)

// smoothstepSafe is smoothstep through a safe division, so an empty range gives 0.
func smoothstepSafe(edge0, edge1, x float32) float32 {
	x = clampf(safeDivide(x-edge0, edge1-edge0), 0, 1)
	return float32((3 - float32(2*x)) * (x * x))
}

func smootherstep(edge0, edge1, x float32) float32 {
	x = clampf(safeDivide(x-edge0, edge1-edge0), 0, 1)
	return float32(x * x * x * (float32(x*(float32(x*6)-15)) + 10))
}

// MapRange is the Map Range node in Float mode. clamp limits Linear and Stepped results to the target range.
func MapRange(interp MapRangeInterpolation, value, fromMin, fromMax, toMin, toMax, steps float32, clamp bool) float32 {
	var factor float32
	switch interp {
	case MapRangeStepped:
		factor = safeDivide(value-fromMin, fromMax-fromMin)
		if steps > 0 {
			factor = floorf(factor*(steps+1)) / steps
		} else {
			factor = 0
		}
	case MapRangeSmoothStep:
		if fromMin > fromMax {
			factor = 1 - smoothstepSafe(fromMax, fromMin, value)
		} else {
			factor = smoothstepSafe(fromMin, fromMax, value)
		}
	case MapRangeSmootherStep:
		if fromMin > fromMax {
			factor = 1 - smootherstep(fromMax, fromMin, value)
		} else {
			factor = smootherstep(fromMin, fromMax, value)
		}
	default:
		factor = safeDivide(value-fromMin, fromMax-fromMin)
	}
	result := toMin + float32(factor*(toMax-toMin))
	if clamp && (interp == MapRangeLinear || interp == MapRangeStepped) {
		result = clampRange(result, toMin, toMax)
	}
	return result
}

func clampRange(v, a, b float32) float32 {
	if a > b {
		return clampf(v, b, a)
	}
	return clampf(v, a, b)
}

// MapRangeVector is the Map Range node in Vector mode, mapping each axis with its own ranges and steps.
func MapRangeVector(interp MapRangeInterpolation, value, fromMin, fromMax, toMin, toMax, steps Vec3, clamp bool) Vec3 {
	axis := func(v, fmin, fmax, tmin, tmax, st float32) float32 {
		factor := safeDivide(v-fmin, fmax-fmin)
		switch interp {
		case MapRangeStepped:
			if st > 0 {
				factor = floorf(factor*(st+1)) / st
			} else {
				factor = 0
			}
		case MapRangeSmoothStep:
			factor = clampf(factor, 0, 1)
			factor = (3 - float32(2*factor)) * (factor * factor)
		case MapRangeSmootherStep:
			factor = clampf(factor, 0, 1)
			factor = factor * factor * factor * (float32(factor*(float32(factor*6)-15)) + 10)
		}
		r := tmin + float32(factor*(tmax-tmin))
		if clamp {
			r = clampRange(r, tmin, tmax)
		}
		return r
	}
	return Vec3{
		axis(value.X, fromMin.X, fromMax.X, toMin.X, toMax.X, steps.X),
		axis(value.Y, fromMin.Y, fromMax.Y, toMin.Y, toMax.Y, steps.Y),
		axis(value.Z, fromMin.Z, fromMax.Z, toMin.Z, toMax.Z, steps.Z),
	}
}
