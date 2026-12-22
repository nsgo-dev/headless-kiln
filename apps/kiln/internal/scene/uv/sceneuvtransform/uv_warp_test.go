package sceneuvtransform

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func translate(x, y, z float64) *[16]float64 {
	return &[16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, x, y, z, 1}
}

func near(t *testing.T, got math3d.Vec2, u, v float64) {
	t.Helper()
	if math.Abs(float64(got.X)-u) > 1e-6 || math.Abs(float64(got.Y)-v) > 1e-6 {
		t.Fatalf("got %v, want (%v, %v)", got, u, v)
	}
}

// TestWarpUVsOrder checks the order Blender's UV Warp applies its settings in: offset, then rotation, then scale, about the centre.
func TestWarpUVsOrder(t *testing.T) {
	uvs := []math3d.Vec2{{X: 1, Y: 0.5}}
	if err := WarpUVs(uvs, UVWarpOptions{Offset: [2]float64{0.1, 0}, RotateDeg: 90, Scale: [2]float64{2, 3}}, nil); err != nil {
		t.Fatal(err)
	}
	// (1, 0.5) - centre + offset = (0.6, 0); turned a quarter is (0, 0.6); scaled (0, 1.8); plus the centre.
	near(t, uvs[0], 0.5, 2.3)
}

// TestWarpUVsFrames moves the UVs by the transform from the from frame to the to frame, read on the chosen axes, and blends them by weight.
func TestWarpUVsFrames(t *testing.T) {
	uvs := []math3d.Vec2{{X: 0.2, Y: 0.4}, {X: 0.2, Y: 0.4}}
	opts := UVWarpOptions{From: translate(0, 0, 0), To: translate(0.1, 0.3, -0.25), AxisU: 2, AxisV: 1}
	if err := WarpUVs(uvs, opts, []float64{1, 0.5}); err != nil {
		t.Fatal(err)
	}
	// The to frame's inverse moves by (-0.1, -0.3, 0.25); U reads Z and V reads Y.
	near(t, uvs[0], 0.45, 0.1)
	near(t, uvs[1], 0.325, 0.25)
}

// TestWarpUVsRotatedFrame turns the UVs by a to frame turned about Z, its inverse turning them back.
func TestWarpUVsRotatedFrame(t *testing.T) {
	to := &[16]float64{0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	uvs := []math3d.Vec2{{X: 1, Y: 0.5}}
	if err := WarpUVs(uvs, UVWarpOptions{From: translate(0, 0, 0), To: to, AxisV: 1}, nil); err != nil {
		t.Fatal(err)
	}
	near(t, uvs[0], 0.5, 0)
}

func TestWarpUVsErrors(t *testing.T) {
	for name, opts := range map[string]UVWarpOptions{
		"one frame":     {From: translate(0, 0, 0)},
		"same axes":     {From: translate(0, 0, 0), To: translate(0, 0, 0), AxisU: 1, AxisV: 1},
		"singular to":   {From: translate(0, 0, 0), To: &[16]float64{}, AxisV: 1},
		"non-finite":    {RotateDeg: math.Inf(1), AxisV: 1},
		"axis too high": {From: translate(0, 0, 0), To: translate(0, 0, 0), AxisU: 3, AxisV: 1},
	} {
		if err := WarpUVs([]math3d.Vec2{{}}, opts, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := WarpUVs([]math3d.Vec2{{}}, UVWarpOptions{AxisV: 1}, []float64{1, 1}); err == nil {
		t.Error("mismatched weights: no error")
	}
}
