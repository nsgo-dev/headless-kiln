package sceneassembly

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// The bake BVH's slab test must hold a ray on a parallel box face as the surface BVH's does.
func TestBakeBVHRayOnAParallelBoxFace(t *testing.T) {
	negZero := math.Copysign(0, -1)
	cases := []struct {
		name  string
		tri   [3][3]float64
		o, d  [3]float64
		wantT float64
	}{
		{"on the high face", [3][3]float64{{1, 1, -1}, {1, 1, 1}, {1, 0, 0}}, [3]float64{0, 1, 0.5}, [3]float64{1, 0, 0}, 1},
		{"on the low face, negative zero", [3][3]float64{{1, 0, -1}, {1, 0, 1}, {1, 1, 0}}, [3]float64{0, 0, 0.5}, [3]float64{1, negZero, 0}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := BakeTri{V0: c.tri[0], V1: c.tri[1], V2: c.tri[2], E1: scenecore3.Sub3(c.tri[1], c.tri[0]), E2: scenecore3.Sub3(c.tri[2], c.tri[0]), Extra: -1}
			for k := range 3 {
				tr.MinB[k] = min(c.tri[0][k], c.tri[1][k], c.tri[2][k])
				tr.MaxB[k] = max(c.tri[0][k], c.tri[1][k], c.tri[2][k])
				tr.Centroid[k] = (c.tri[0][k] + c.tri[1][k] + c.tri[2][k]) / 3
			}
			b := &BakeBVH{Tris: []BakeTri{tr}, TriIndices: []int{0}}
			b.BuildNode(0, 1)
			if !b.AnyHit(c.o, c.d, 0, math.Inf(1)) {
				t.Error("anyHit missed the triangle")
			}
			if h, ok := b.intersectRay(c.o, c.d, 0, math.Inf(1), false, [3]float64{}); !ok || h.TriIdx != 0 || h.T != c.wantT {
				t.Errorf("intersectRay = %+v, %v, want triangle 0 at %v", h, ok, c.wantT)
			}
		})
	}
	if _, ok := rayAABB([3]float64{0, 1.5, 0.5}, safeInvDir([3]float64{1, 0, 0}), [3]float64{1, 0, 0}, [3]float64{2, 1, 1}, math.Inf(-1), math.Inf(1)); ok {
		t.Error("rayAABB met a box whose slab the ray runs beside")
	}
}
