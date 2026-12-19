package scenecore8

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

func NewSurfaceBVH(tris [][3][3]float64) *scenecore7.SurfaceBVH {
	b := &scenecore7.SurfaceBVH{Tris: tris, Order: make([]int32, len(tris))}
	for i := range b.Order {
		b.Order[i] = int32(i)
	}
	if len(tris) > 0 {
		cent := make([][3]float64, len(tris))
		for i, t := range tris {
			for a := range 3 {
				cent[i][a] = (t[0][a] + t[1][a] + t[2][a]) / 3
			}
		}
		b.Nodes = make([]scenecore3.SurfaceNode, 0, 2*len(tris)/scenecore3.SurfaceLeafSize+1)
		b.Build(0, len(tris), cent)
	}
	return b
}
