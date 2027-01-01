package sceneassembly

import (
	"math"
	"testing"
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
			b := &BakeBVH{Tris: []BakeTri{{V0: c.tri[0], V1: c.tri[1], V2: c.tri[2], Extra: -1}}, TriIndices: []int{0}}
			if !b.AnyHit(c.o, c.d, 0, math.Inf(1)) {
				t.Error("anyHit missed the triangle")
			}
			if h, ok := b.intersectRay(c.o, c.d, 0, math.Inf(1), false, [3]float64{}); !ok || h.TriIdx != 0 || h.T != c.wantT {
				t.Errorf("intersectRay = %+v, %v, want triangle 0 at %v", h, ok, c.wantT)
			}
		})
	}
}
