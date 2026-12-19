package scenecore4

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

func Vec3Len(v [3]float64) float64 {
	return math.Sqrt(scenecore3.Dot3(v, v))
}
