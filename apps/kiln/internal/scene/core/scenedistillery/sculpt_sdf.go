package scenedistillery

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/sdfmesh"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func init() { sdfmesh.Register(PolygonizeSDF) }

// PolygonizeSDF meshes the solid whose signed distance is sdf (negative inside, changing by at most 1 per unit of distance) and which lies within lo..hi, with kiln sculpt's mesher at res voxels along the box's longest side, so a CAD remesh gets the same watertight Surface Nets extraction a sculpt does. The field stands in for a box primitive filling lo..hi, which sizes and pads the grid and bounds the bricks it samples.
func PolygonizeSDF(lo, hi [3]float64, res int, sdf func(x, y, z float64) float64) (render3d.Mesh, error) {
	if res < scenesculpt.SculptMinResolution || res > scenesculpt.SculptMaxResolution {
		return render3d.Mesh{}, fmt.Errorf("resolution must be %d to %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, res)
	}
	var pos, size [3]float64
	for c := range 3 {
		pos[c] = (lo[c] + hi[c]) / 2
		size[c] = hi[c] - lo[c]
	}
	k := 0.0
	doc := &scenesculpt.SculptDoc{Version: 1, Resolution: res, Primitives: []scenesculpt.SculptPrimitive{{Shape: "box", Pos: pos, Size: size, K: &k}}}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		return render3d.Mesh{}, err
	}
	f.Prims[0].Sdf = sdf
	m, _, err := f.Polygonize()
	return m, err
}
