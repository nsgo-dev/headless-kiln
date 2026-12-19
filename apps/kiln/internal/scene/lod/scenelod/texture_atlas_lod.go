package scenelod

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// lodSeamUVTolSq is the squared source-UV distance within which the nearest fine triangle counts as the vertex's own island.
const lodSeamUVTolSq = 1e-6

// lodUVTransfer carries the UV0 of a part's finest level onto its coarser levels, which share its space.
type LodUVTransfer struct {
	Fine *render3d.Mesh `json:"-" yaml:"-" xml:"-"`
	Tris [][3]int       `json:"-" yaml:"-" xml:"-"`
	Bvh  *scenecore7.SurfaceBVH
	// srcUVs holds each fine triangle's corner UVs from before the fine level was re-unwrapped, which tell a seam's sides apart; nil when the triangles no longer line up with the old ones.
	SrcUVs [][3]math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	// slack is how much farther than the nearest triangle a vertex may reach to land on the side of a seam its own source UV belongs to.
	Slack float64 `json:"-" yaml:"-" xml:"-"`
}

// transfer returns a UV0 for each vertex of coarse: the fine level's UV at the closest point of its surface. Where a seam puts triangles of several UV islands about equally close, it takes the one whose source UV there is nearest the vertex's own source UV, so the vertex stays on its island.
func (t *LodUVTransfer) Transfer(coarse render3d.Mesh) []math3d.Vec2 {
	uvs := make([]math3d.Vec2, len(coarse.Positions))
	if len(t.Tris) == 0 || len(t.Fine.UVs) != len(t.Fine.Positions) {
		return uvs
	}
	withSrc := t.SrcUVs != nil && len(coarse.UVs) == len(coarse.Positions)
	for vi, pos := range coarse.Positions {
		p := V3(pos)
		best, dist := t.Bvh.Closest(p, nil)
		if best < 0 {
			continue
		}
		bu, bv := t.bary(best, p)
		if withSrc {
			want := coarse.UVs[vi]
			bestMiss := scenecore2.UvDistSq(LerpTriUV(t.SrcUVs[best], bu, bv), want)
			bestDist := dist
			if bestMiss > lodSeamUVTolSq {
				limit := dist + t.Slack
				// The walk visits every triangle within limit and keeps the best match itself, so it refuses them all to the BVH.
				t.Bvh.ClosestWithin(p, func(ti int32) bool {
					tri := &t.Bvh.Tris[ti]
					q, u, v := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
					d := math.Sqrt(scenecore3.Dot3(scenecore3.Sub3(p, q), scenecore3.Sub3(p, q)))
					if d > limit {
						return false
					}
					miss := scenecore2.UvDistSq(LerpTriUV(t.SrcUVs[ti], u, v), want)
					if miss < bestMiss || miss == bestMiss && (d < bestDist || d == bestDist && ti < best) {
						best, bestMiss, bestDist, bu, bv = ti, miss, d, u, v
					}
					return false
				}, limit)
			}
		}
		tri := t.Tris[best]
		uvs[vi] = LerpTriUV([3]math3d.Vec2{t.Fine.UVs[tri[0]], t.Fine.UVs[tri[1]], t.Fine.UVs[tri[2]]}, bu, bv)
	}
	return uvs
}

// bary returns the barycentric (u, v) of the closest point to p on fine triangle ti.
func (t *LodUVTransfer) bary(ti int32, p [3]float64) (float64, float64) {
	tri := &t.Bvh.Tris[ti]
	_, u, v := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
	return u, v
}

// lerpTriUV interpolates corner UVs c at barycentric (u, v), weighting c[0] by 1-u-v, c[1] by u and c[2] by v.
func LerpTriUV(c [3]math3d.Vec2, u, v float64) math3d.Vec2 {
	w := 1 - u - v
	return math3d.Vec2{
		X: float32(w*float64(c[0].X) + u*float64(c[1].X) + v*float64(c[2].X)),
		Y: float32(w*float64(c[0].Y) + u*float64(c[1].Y) + v*float64(c[2].Y)),
	}
}
