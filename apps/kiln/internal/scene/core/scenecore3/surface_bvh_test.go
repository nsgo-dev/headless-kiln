package scenecore3

import (
	"math"
	"testing"
)

// A ray parallel to a slab and outside it never meets the box, however far it reaches.
func TestSurfaceBVHRayBesideAParallelSlab(t *testing.T) {
	inv := Reciprocal([3]float64{1, 0, 0})
	if SurfaceRayBox([3]float64{0, 1.5, 0.5}, inv, [3]float64{1, 0, 0}, [3]float64{2, 1, 1}, math.Inf(-1), math.Inf(1)) {
		t.Error("surfaceRayBox met a box whose slab the ray runs beside")
	}
}
