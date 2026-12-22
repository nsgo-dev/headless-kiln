package scenesurfacequery

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SurfaceQuery answers nearest-point and ray queries against a fixed set of triangles, so packages outside scene (the shrinkwrap constraint of `kiln clip constrain`) share the BVH mesh cleanup and LOD measurement use.
type SurfaceQuery struct {
	b *scenecore7.SurfaceBVH
}

// NewSurfaceQuery indexes tris; the query answers in the space the triangles are given in.
func NewSurfaceQuery(tris [][3][3]float64) *SurfaceQuery {
	return &SurfaceQuery{b: scenecore8.NewSurfaceBVH(tris)}
}

// Nearest returns the point of the surface closest to p and the unit normal of the triangle it lies on (zero for a degenerate triangle); ok is false for an empty surface.
func (q *SurfaceQuery) Nearest(p [3]float64) (point, normal [3]float64, ok bool) {
	ti, _ := q.b.Closest(p, nil)
	if ti < 0 {
		return point, normal, false
	}
	t := &q.b.Tris[ti]
	point, _, _ = scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	return point, triUnitNormal(t), true
}

// Raycast returns the smallest t in [0, maxT] at which o + t·d meets the surface from either side, and the unit normal of the triangle it meets; ok is false when the ray meets none.
func (q *SurfaceQuery) Raycast(o, d [3]float64, maxT float64) (t float64, normal [3]float64, ok bool) {
	best, bestTri := math.Inf(1), int32(-1)
	q.b.Walk(o, d, 0, maxT, func(ti int32) bool {
		if h, hit := scenecore6.RayTri(o, d, &q.b.Tris[ti]); hit && h >= 0 && h <= maxT && (h < best || (h == best && ti < bestTri)) {
			best, bestTri = h, ti
		}
		return true
	})
	if bestTri < 0 {
		return 0, normal, false
	}
	return best, triUnitNormal(&q.b.Tris[bestTri]), true
}

// Hits calls hit for each triangle, by its index in the triangles the query was made from, that o + t·d meets from either side at t in [0, maxT], in no particular order, until hit returns false.
func (q *SurfaceQuery) Hits(o, d [3]float64, maxT float64, hit func(tri int, t float64) bool) {
	q.b.Walk(o, d, 0, maxT, func(ti int32) bool {
		if h, ok := scenecore6.RayTri(o, d, &q.b.Tris[ti]); ok && h >= 0 && h <= maxT {
			return hit(int(ti), h)
		}
		return true
	})
}

func triUnitNormal(t *[3][3]float64) [3]float64 {
	n := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
	l := scenesculpt.Norm3(n)
	if l < 1e-30 {
		return [3]float64{}
	}
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}
}
