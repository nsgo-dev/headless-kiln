package scenecore5

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func MakeTopoEdge(u, v int) scenecore3.TopoEdge {
	if u < v {
		return scenecore3.TopoEdge{A: u, B: v}
	}
	return scenecore3.TopoEdge{A: v, B: u}
}

func QuantizeWorld(p math3d.Vec3) scenecore3.QuantVert {
	return scenecore3.QuantVert{
		X: int64(math.Round(float64(p.X) * 1e5)),
		Y: int64(math.Round(float64(p.Y) * 1e5)),
		Z: int64(math.Round(float64(p.Z) * 1e5)),
	}
}
