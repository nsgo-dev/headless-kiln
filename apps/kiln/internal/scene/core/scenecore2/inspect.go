package scenecore2

import (
	"math"
)

// Vec is a 3D vector rounded to 4 decimals.
type Vec [3]float64

// r4 rounds v to 4 decimals, without a negative zero.
func R4[T float32 | float64](v T) float64 {
	r := math.Round(float64(v)*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
