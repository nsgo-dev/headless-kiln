package scenecore7

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// closestHit finds the nearest triangle intersected by ray o + t*d for t in (tmin, tmax], skipping skip.
func (b *SurfaceBVH) ClosestHit(o, d [3]float64, tmin, tmax float64, skip int32) (int32, float64, bool) {
	if len(b.Nodes) == 0 {
		return -1, 0, false
	}
	inv := scenecore3.Reciprocal(d)
	bestT := tmax
	bestTri := int32(-1)
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.Nodes[stack[sp]]
		if !scenecore3.SurfaceRayBox(o, inv, n.Lo, n.Hi, tmin, bestT) {
			continue
		}
		if n.Left < 0 {
			for _, ti := range b.Order[n.Start : n.Start+n.Count] {
				if ti == skip {
					continue
				}
				if t, ok := scenecore6.RayTri(o, d, &b.Tris[ti]); ok && t > tmin && t < bestT {
					bestT = t
					bestTri = ti
				}
			}
			continue
		}
		stack[sp], stack[sp+1] = n.Right, n.Left
		sp += 2
	}
	return bestTri, bestT, bestTri >= 0
}
