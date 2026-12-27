package blendvol

import (
	"math"
	"slices"
	"testing"
)

// TestSignedDistanceDegenerate checks that a triangle with no area gives the band around the segment it is, whichever corners coincide, and that triangles with a corner that is not a finite number are left out.
func TestSignedDistanceDegenerate(t *testing.T) {
	a, b := vec3{0.2, 0.3, 0.1}, vec3{3.2, 0.3, 0.1}
	nan, inf := vec3{math.NaN(), 0, 0}, vec3{0, math.Inf(1), 0}
	want, wantActive, err := SignedDistance([][3]vec3{{a, b, b}}, 3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(wantActive, true) {
		t.Fatal("a segment has no active voxels")
	}
	for _, v := range want.Values {
		if !(v >= 0 && v <= 3) {
			t.Fatalf("a segment has a voxel at distance %v", v)
		}
	}
	for _, tris := range [][][3]vec3{{{a, a, b}}, {{a, b, a}}, {{b, a, a}}, {{nan, a, b}, {a, b, b}, {a, inf, b}}} {
		g, _, err := SignedDistance(tris, 3, 1)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.EqualFunc(g.Values, want.Values, func(v, w float32) bool { return math.Abs(float64(v-w)) < 1e-5 }) {
			t.Errorf("%v does not give the grid of its segment", tris)
		}
	}
	if _, active, err := SignedDistance([][3]vec3{{nan, a, b}}, 3, 1); err != nil || len(active) != 0 {
		t.Errorf("a triangle that is not finite gives %d voxels, error %v", len(active), err)
	}
}
