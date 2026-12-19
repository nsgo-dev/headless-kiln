package scenecore4

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// yUp is zUp without the turn: p scaled, in the shortest decimals of its float32 coordinates.
func YUp(p math3d.Vec3, scale float64) [3]float64 {
	return scenecore1.ZUp(math3d.Vec3{X: p.X, Y: p.Z, Z: -p.Y}, scale)
}
