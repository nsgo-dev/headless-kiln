package scenecore2

import (
	"math"
)

// MaskType selects the spatial function used to compute per-vertex weights in [0, 1].
type MaskType string

func FiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
