package scenecore4

import (
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore1"
)

// yUp is zUp without the turn: p scaled, in the shortest decimals of its float32 coordinates.
func YUp(p math3d.Vec3, scale float64) [3]float64 {
	return scenecore1.ZUp(math3d.Vec3{X: p.X, Y: p.Z, Z: -p.Y}, scale)
}
