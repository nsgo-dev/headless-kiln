package scenecore6

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// filePoint maps a world point (metres, Y up) into the coordinates of a mesh file in frame f, and fileDir a direction.
func (f ModelFrame) FilePoint(p math3d.Vec3) [3]float64 {
	if f.ZUp {
		return scenecore1.ZUp(p, 1/f.Scale)
	}
	return scenecore4.YUp(p, 1/f.Scale)
}

func (f ModelFrame) FileDir(n math3d.Vec3) [3]float64 {
	if f.ZUp {
		return scenecore1.ZUp(n, 1)
	}
	return scenecore4.YUp(n, 1)
}
