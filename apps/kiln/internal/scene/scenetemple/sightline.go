package scenetemple

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// Sightlines answers line-of-sight queries against a scene's visible geometry at rest, for placing gameplay markers out of each other's view.
type Sightlines struct {
	bvh *scenecore7.SurfaceBVH
}

// NewSightlines builds the ray structure over sc's visible triangles at their rest world positions.
func NewSightlines(sc *sceneclothedit1.Scene) *Sightlines {
	var tris [][3][3]float64
	if sc != nil && sc.Built != nil {
		tris = scenemesh.RestWorldTriangles(sc.Built)
	}
	return &Sightlines{bvh: scenecore8.NewSurfaceBVH(tris)}
}

// Clear reports whether the segment from a to b crosses no triangle.
func (s *Sightlines) Clear(a, b [3]float64) bool {
	d := scenecore3.Sub3(b, a)
	l := math.Sqrt(scenecore3.Dot3(d, d))
	if l < 1e-9 {
		return true
	}
	dir := [3]float64{d[0] / l, d[1] / l, d[2] / l}
	return !s.bvh.AnyHit(a, dir, 1e-4, l-1e-4, -1)
}
