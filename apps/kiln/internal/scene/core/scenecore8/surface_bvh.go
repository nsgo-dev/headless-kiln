package scenecore8

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

func NewSurfaceBVH(tris [][3][3]float64) *scenecore7.SurfaceBVH {
	b := &scenecore7.SurfaceBVH{Tris: tris}
	if len(tris) > 0 {
		cent := make([][3]float64, len(tris))
		for i, t := range tris {
			for a := range 3 {
				cent[i][a] = (t[0][a] + t[1][a] + t[2][a]) / 3
			}
		}
		b.Build(cent)
	}
	return b
}
