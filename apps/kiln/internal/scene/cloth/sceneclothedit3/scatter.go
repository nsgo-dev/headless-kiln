package sceneclothedit3

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// ScatterPointsFromScene extracts all visible world-space triangles from sc and runs ScatterPoints.
func ScatterPointsFromScene(sc *sceneclothedit1.Scene, opts scenescatter.ScatterOptions) ([]scenescatter.ScatterPoint, scenescatter.ScatterStats, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenescatter.ScatterStats{}, errors.New("scene: nil built surface scene")
	}
	if opts.DensityAttr != nil {
		verts, tris, field, err := sceneclothedit1.ScatterSurfaceWithDensity(sc, *opts.DensityAttr)
		if err != nil {
			return nil, scenescatter.ScatterStats{}, err
		}
		opts.DensityField = field
		return scenescatter.ScatterPoints(verts, tris, opts)
	}
	var verts [][3]float64
	var tris [][3]int32
	for _, wm := range WorldMeshes(sc) {
		base := int32(len(verts))
		verts = append(verts, wm.Verts...)
		for _, t := range wm.Tris {
			tris = append(tris, [3]int32{t[0] + base, t[1] + base, t[2] + base})
		}
	}
	return scenescatter.ScatterPoints(verts, tris, opts)
}
