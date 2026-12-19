package sceneprop

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// addOpenBox emits a box's four sides, and its top and bottom when asked.
func (b *ArchMeshBuilder) AddOpenBox(x0, x1, y0, y1, z0, z1 float64, top, bottom bool) {
	if x1 <= x0+1e-9 || y1 <= y0+1e-9 || z1 <= z0+1e-9 {
		return
	}
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	if top {
		b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	}
	if bottom {
		b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	}
}

func (b *ArchMeshBuilder) AddFloorRect(r scenecore2.FpRect, y float64) {
	b.AddQuad([3]float64{r.X0, y, r.Z1}, [3]float64{r.X1, y, r.Z1}, [3]float64{r.X1, y, r.Z0}, [3]float64{r.X0, y, r.Z0}, [3]float64{0, 1, 0})
}
