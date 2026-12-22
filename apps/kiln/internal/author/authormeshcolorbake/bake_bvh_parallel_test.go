package authormeshcolorbake

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
)

// The triangle has the edge y = 1 of its box's y = 1 face; the ray starts on that face, runs parallel to it and meets the edge at t = 1.
var (
	parallelFaceA, parallelFaceB, parallelFaceC = [3]float64{1, 1, -1}, [3]float64{1, 1, 1}, [3]float64{1, 0, 0}
	parallelFaceMin, parallelFaceMax            = [3]float64{1, 0, -1}, [3]float64{1, 1, 1}
	parallelFaceCent                            = [3]float64{1, 2.0 / 3, 0}
	parallelFaceOrig, parallelFaceDir           = [3]float64{0, 1, 0.5}, [3]float64{1, 0, 0}
)

// The lightmap baker's occlusion BVH finds a triangle on the face of its box that the ray starts on and runs parallel to.
func TestBakeBVHRayOnAParallelFace(t *testing.T) {
	o, d := parallelFaceOrig, parallelFaceDir
	lb := authormeshbook.BuildLBBVH([]authormeshbook.LbTri{{
		P0: parallelFaceA, P1: parallelFaceB, P2: parallelFaceC,
		E1:   [3]float64{0, 0, 2},
		E2:   [3]float64{0, -1, 1},
		Bmin: parallelFaceMin, Bmax: parallelFaceMax, Centroid: parallelFaceCent,
		Id: 1,
	}})
	if !lb.AnyHit(o, d, 1e-6, 10, -1) {
		t.Error("lbBVH.anyHit missed the triangle")
	}
}
