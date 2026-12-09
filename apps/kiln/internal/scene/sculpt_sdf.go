package scene

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/render3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/sdfmesh"
)

func init() { sdfmesh.Register(PolygonizeSDF) }

// PolygonizeSDF meshes the solid whose signed distance is sdf (negative inside, changing by at most 1 per unit of distance) and which lies within lo..hi, with kiln sculpt's mesher at res voxels along the box's longest side, so a CAD remesh gets the same watertight Surface Nets extraction a sculpt does. The field stands in for a box primitive filling lo..hi, which sizes and pads the grid and bounds the bricks it samples.
func PolygonizeSDF(lo, hi [3]float64, res int, sdf func(x, y, z float64) float64) (render3d.Mesh, error) {
	if res < SculptMinResolution || res > SculptMaxResolution {
		return render3d.Mesh{}, fmt.Errorf("resolution must be %d to %d, got %d", SculptMinResolution, SculptMaxResolution, res)
	}
	var pos, size [3]float64
	for c := range 3 {
		pos[c] = (lo[c] + hi[c]) / 2
		size[c] = hi[c] - lo[c]
	}
	k := 0.0
	doc := &SculptDoc{Version: 1, Resolution: res, Primitives: []SculptPrimitive{{Shape: "box", Pos: pos, Size: size, K: &k}}}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		return render3d.Mesh{}, err
	}
	f.prims[0].sdf = sdf
	m, _, err := f.Polygonize()
	return m, err
}
