package scenepiece

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// flag is a square plate .2 wide lying flat at pos, turned by turn.
func flag(t *testing.T, pos [3]float64, turn float64, edge bool) scenesculpt.CompiledPrim {
	t.Helper()
	pn, err := scenesculpt.CompilePanel(func(...any) string { return "" }, &scenesculpt.SculptPrimitive{Shape: "panel", Thickness: .02, Outline: [][]float64{{-.1, -.1}, {.1, -.1}, {.1, .1}, {-.1, .1}}})
	if err != nil {
		t.Fatal(err)
	}
	return scenesculpt.CompiledPrim{Shape: "panel", Op: "union", Plate: true, Edge: edge, Pos: pos, Panel: pn, Rotated: true, Rot: scenesculpt.SculptRotation([3]float64{0, 0, turn})}
}

// TestCutJoints checks that two plates that run into each other part along a straight, even joint in the middle of what they shared, whichever comes first, and that the plates of a cover with overlapping rows, those that meet none and those of another layer or group stay as they are.
func TestCutJoints(t *testing.T) {
	for _, turn := range []float64{0, .3} {
		// The second lies a little higher, as plates on a rounded body do, and the third far above.
		prims := []scenesculpt.CompiledPrim{flag(t, [3]float64{}, 0, true), flag(t, [3]float64{.15, 0, .003}, turn, true), flag(t, [3]float64{.05, 0, .2}, 0, true), flag(t, [3]float64{.07, .05, 0}, 0, false), flag(t, [3]float64{.07, -.05, 0}, 0, true)}
		prims[4].Group = 1
		CutJoints(prims)
		for _, i := range []int{2, 3, 4} {
			if len(prims[i].Panel.Poly) != 4 {
				t.Errorf("turn %v: plate %d, which should stay whole, has %d corners", turn, i, len(prims[i].Panel.Poly))
			}
		}
		if n := len(prims[0].Panel.Poly); n < 4 || n > 8 {
			t.Errorf("turn %v: the cut outline has %d corners, want a few", turn, n)
		}
		was := flag(t, [3]float64{}, 0, true)
		both, lost := 0, 0
		var last [3]float64
		for i := range 200 {
			for j := range 200 {
				p := [3]float64{-.12 + .002*float64(i), -.15 + .0015*float64(j), 0}
				a, _ := prims[0].Inset(p)
				b, _ := prims[1].Inset(p)
				if a > 0 && b > 0 {
					both++
				}
				if w, _ := was.Inset(p); w > .008 && a < -.004 && b < -.004 {
					lost++
					last = p
				}
			}
		}
		// The joint runs on a little past the strip it parts, so that no hook of a corner is left beyond the other plate: a hundredth of a plate at most.
		if both > 0 || lost > 133 {
			t.Errorf("turn %v: %d places lie in both plates and %d of what one held in neither: %.4f and %.4f, last %v", turn, both, lost, prims[0].Panel.Poly, prims[1].Panel.Poly, last)
		}
		if turn == 0 {
			// The plates share x from .05 to .1, so they meet at .075.
			a, _ := prims[0].Inset([3]float64{})
			if in := prims[0].Inradius(); math.Abs(a-.074) > .002 || in < a-1e-9 {
				t.Errorf("the middle lies %v in from the joint, and the inradius is %v", a, in)
			}
		}
	}
}

// TestInset checks that the inset grows from 0 at the rim to 1 in the middle, its slope with it, on a plate and on its reflection, and that a plate whose material asks for none has none.
func TestInset(t *testing.T) {
	cp := flag(t, [3]float64{.3, 0, 0}, 0, true)
	cp.MirrorAxis = "x"
	s := New([]scenesculpt.CompiledPrim{cp})
	if s.Inset(0, cp.Pos).Wide != 0 {
		t.Error("a plate nobody measured has an inset")
	}
	s.Measure(func(int) bool { return true })
	for _, side := range []float64{1, -1} {
		in := s.Inset(0, [3]float64{side * .37, 0, .01})
		if math.Abs(in.Wide-.1) > 1e-6 || math.Abs(in.At-.3) > 1e-6 || math.Abs(in.Toward[0]+side*10) > 1e-3 {
			t.Errorf("side %v: inset %+v, want .3 of .1 and a slope of %v to the side", side, in, -side*10)
		}
	}
	(*Set)(nil).Measure(nil)
}
