package scenemesh

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestImportanceWarpInverts holds the warp to being invertible, so a decimation run on warped positions loses nothing when they come back, and to stretching the protected sphere by its weight.
func TestImportanceWarpInverts(t *testing.T) {
	w := NewImportanceWarp([]ProtectRegion{
		{Center: math3d.Vec3{Y: 1.5}, Radius: 0.2, Weight: 4},
		{Center: math3d.Vec3{X: 0.3, Y: 0.4}, Radius: 0.1, Weight: 2.5},
	})
	for _, p := range []math3d.Vec3{{}, {Y: 1.55}, {X: 0.31, Y: 0.41}, {X: -2, Y: 3, Z: 1}, {Y: 1.5}, {X: 0.1, Y: 1.45, Z: -0.05}} {
		back := w.Inverse(w.Forward(p))
		if back.Sub(p).Len() > 1e-5 {
			t.Errorf("inverse(forward(%v)) = %v", p, back)
		}
	}
	one := NewImportanceWarp([]ProtectRegion{{Center: math3d.Vec3{Y: 1.5}, Radius: 0.2, Weight: 4}})
	a, b := math3d.Vec3{Y: 1.5}, math3d.Vec3{X: 0.05, Y: 1.5}
	if got := one.Forward(b).Sub(one.Forward(a)).Len(); got < 0.19 || got > 0.21 {
		t.Errorf("a 5 cm step inside the weight-4 sphere warps to %.3f m, want 0.2", got)
	}
}
