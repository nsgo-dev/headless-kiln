package cadcore

import (
	"math"
	"testing"
)

// A ray parallel to a slab of a box and starting exactly on that face lies in the slab for every t, so the box test must not reject it, and one beside the slab must still miss.
func TestRayHitsBoxOnAParallelFace(t *testing.T) {
	negZero := math.Copysign(0, -1)
	bb := BBox{Min: Vec3{X: 1}, Max: Vec3{X: 2, Y: 1, Z: 1}}
	cases := []struct {
		name string
		o, d Vec3
		want bool
	}{
		{"on the high face", Vec3{Y: 1, Z: 0.5}, Vec3{X: 1}, true},
		{"on the low face, negative zero", Vec3{Z: 0.5}, Vec3{X: 1, Y: negZero}, true},
		{"beside the slab", Vec3{Y: 1.5, Z: 0.5}, Vec3{X: 1}, false},
	}
	for _, c := range cases {
		inv := Vec3{X: safeInv(c.d.X), Y: safeInv(c.d.Y), Z: safeInv(c.d.Z)}
		if got := rayHitsBox(c.o, inv, bb, 1e-9, 10); got != c.want {
			t.Errorf("%s: rayHitsBox = %v, want %v", c.name, got, c.want)
		}
	}
}

// Raycast finds a triangle whose edge lies on the face of its box that the ray starts on and runs parallel to.
func TestTriBVHRaycastOnAParallelFace(t *testing.T) {
	v := [3]Vec3{{X: 1, Y: 1, Z: -1}, {X: 1, Y: 1, Z: 1}, {X: 1}}
	b := NewTriBVH([]BVHTri{{V: v, Normal: Vec3{X: 1}, Bounds: BBox{Min: Vec3{X: 1, Z: -1}, Max: Vec3{X: 1, Y: 1, Z: 1}}}})
	hit := b.Raycast(Vec3{Y: 1, Z: 0.5}, Vec3{X: 1}, 1e-9, 10)
	if !hit.Hit || math.Abs(hit.Dist-1) > 1e-12 {
		t.Errorf("Raycast = hit %v at %v, want a hit at 1", hit.Hit, hit.Dist)
	}
}
