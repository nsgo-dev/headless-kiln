package scenecore1

import (
	"math"
)

func Unit8(x float64) uint8 { return uint8(math.Round(255 * min(1, max(0, x)))) }
