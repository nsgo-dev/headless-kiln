package scenefbx

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestFBXWeld(t *testing.T) {
	// Points a float rounding apart weld, -0 with 0, and distinct corners do not.
	got := fbxWeld([]math3d.Vec3{{X: 1}, {Y: 1}, {X: 1 + 1e-7}, {X: float32(math.Copysign(0, -1)), Y: 1}, {X: 1, Y: 1}})
	if want := []int32{0, 1, 0, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("weld %v, want %v", got, want)
	}
}
