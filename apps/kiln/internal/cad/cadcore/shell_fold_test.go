package cadcore

import (
	"testing"
)

// TestSelfIntersectionsSeesOverlappingShells checks the detector on two overlapping cubes in one mesh, which cross along a loop, and on a single cube, which never crosses itself.
func TestSelfIntersectionsSeesOverlappingShells(t *testing.T) {
	a, _ := Box(1, 1, 1)
	if n, _ := a.SelfIntersections(); n != 0 {
		t.Fatalf("cube: %d self-intersections", n)
	}
	b, _ := Box(1, 1, 1)
	b.Transform(Mat4Translate(Vec3{0.5, 0.3, 0.2}))
	a.Merge(b)
	n, at := a.SelfIntersections()
	if n == 0 {
		t.Fatal("overlapping cubes: no self-intersection")
	}
	if at.X < 0 || at.X > 0.5 {
		t.Fatalf("crossing at %v, want inside the overlap", at)
	}
}
