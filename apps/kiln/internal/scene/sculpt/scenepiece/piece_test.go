package scenepiece

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// slab is a piece of a cover lying flat with its face up at pos.
func slab(x, y float64, mirror string) scenesculpt.CompiledPrim {
	return scenesculpt.CompiledPrim{Shape: "box", Op: "union", Plate: true, Pos: [3]float64{x, y, 0}, HalfSize: [3]float64{.1, .1, .02}, MirrorAxis: mirror}
}

// TestPieces checks that a point close to another piece lies in their joint, rolling down into it, that one in the middle of a face lies in none, and that every piece and every reflection has a frame of its own.
func TestPieces(t *testing.T) {
	if New([]scenesculpt.CompiledPrim{{Shape: "sphere", R1: 1}}) != nil || (*Set)(nil).Has(0) {
		t.Error("a sculpt without a cover has pieces")
	}
	s := New([]scenesculpt.CompiledPrim{{Shape: "sphere", R1: 1}, slab(.1, 0, ""), slab(.3, 0, ""), slab(.6, 0, "x")})
	// The second stands prouder, as every other plate of a row does.
	s.prims[2].Pos[2] = .02
	if s.Has(0) || !s.Has(1) || !s.Has(3) {
		t.Fatal("the pieces are not the plates of the cover")
	}
	up := [3]float64{0, 0, 1}
	mid, edge := s.At(1, [3]float64{.1, 0, .02}, up, .001), s.At(1, [3]float64{.199, 0, .02}, up, .001)
	if mid.Joint != 0 || mid.Slope != ([3]float64{}) || edge.Joint < .8 {
		t.Errorf("the joint is %.2f deep in the middle of a face and %.2f beside the next piece", mid.Joint, edge.Joint)
	}
	// The normal tilts away from the height's slope, so towards the joint it must lean to +x.
	if edge.Slope[0] >= 0 || math.Abs(edge.Slope[2]) > 1e-9 {
		t.Errorf("beside the piece at +x the surface rises by %v, want it to fall that way", edge.Slope)
	}
	if side := s.At(1, [3]float64{.1, .1, 0}, [3]float64{0, 1, 0}, .001); mid.Lean > 1e-9 || side.Lean < .99 {
		t.Errorf("the face leans by %.2f and the side by %.2f", mid.Lean, side.Lean)
	}
	under := New([]scenesculpt.CompiledPrim{slab(0, 0, ""), {Shape: "box", Op: "union", Plate: true, Pos: [3]float64{0, 0, -.005}, HalfSize: [3]float64{.05, .05, .02}}})
	for k := range 40 {
		if m := under.At(0, [3]float64{.002 * float64(k), 0, .02}, up, .001); m.Joint > .2 {
			t.Errorf("a piece hidden under the face makes a joint of %.2f in it", m.Joint)
		}
	}
	right, left := s.At(3, [3]float64{.6, 0, .02}, up, .001), s.At(3, [3]float64{-.6, 0, .02}, up, .001)
	frames := []any{*mid.Frame, *s.At(2, [3]float64{.3, 0, .02}, up, .001).Frame, *right.Frame, *left.Frame}
	for i := range frames {
		for j := range i {
			if frames[i] == frames[j] {
				t.Errorf("pieces %d and %d draw in one frame", j, i)
			}
		}
	}
}
