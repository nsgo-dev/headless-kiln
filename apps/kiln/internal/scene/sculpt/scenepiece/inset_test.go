package scenepiece

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestInset checks that the inset grows from 0 at the rim to 1 where the plate started to grow, above its middle, its slope with it, on a plate and on its reflection, and that a plate whose material asks for none has none.
func TestInset(t *testing.T) {
	cp := flag(t, [3]float64{.3, 0, 0}, 0, true)
	cp.MirrorAxis = "x"
	s := New([]scenesculpt.CompiledPrim{cp})
	if s.Inset(0, cp.Pos).Mid != 0 {
		t.Error("a plate nobody measured has an inset")
	}
	s.Measure(func(int) bool { return true })
	for _, side := range []float64{1, -1} {
		in := s.Inset(0, [3]float64{side * .37, 0, .01})
		if math.Abs(in.Mid-.1) > 1e-6 || math.Abs(in.At-.3) > 1e-6 || math.Abs(in.Toward[0]+side*10) > 1e-3 {
			t.Errorf("side %v: inset %+v, want .3 of .1 and a slope of %v to the side", side, in, -side*10)
		}
	}
	if low, high := s.Inset(0, [3]float64{.3, -.05, 0}).At, s.Inset(0, [3]float64{.3, .05, 0}).At; low > high-.2 {
		t.Errorf("%.2f of the way in below the middle and %.2f above, want the rings closer together above", low, high)
	}
	(*Set)(nil).Measure(nil)
}
