package scenecore6

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

// rayTri returns where the ray o + t·d crosses triangle t, from either side (Möller-Trumbore).
func RayTri(o, d [3]float64, t *[3][3]float64) (float64, bool) {
	return scenecore5.RayTriSlack(o, d, t, 0)
}
