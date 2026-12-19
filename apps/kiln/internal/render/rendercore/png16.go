package rendercore

import (
	"math"
)

func SanitizeF32(v float32) float32 {
	if math.IsNaN(float64(v)) || v < 0 {
		return 0
	}
	if math.IsInf(float64(v), 0) || v > 65504 {
		return 65504
	}
	return v
}

func Clamp01f32(v float32) float32 {
	if math.IsNaN(float64(v)) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func Clamp01f64(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func Quant16(v float64) uint16 {
	return uint16(math.Round(Clamp01f64(v) * 65535.0))
}

func Quant8(v float64) uint8 {
	return uint8(math.Round(Clamp01f64(v) * 255.0))
}
