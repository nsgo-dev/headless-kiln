package renderlookdev

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

func TestClampCameraImage_DisabledReturnsSamePointer(t *testing.T) {
	ci := &lightbake.CameraImage{
		Width:  2,
		Height: 1,
		Pix:    []math3d.Vec3{{X: 100, Y: 50, Z: 25}, {X: 0.5, Y: 0.5, Z: 0.5}},
	}
	if got := ClampCameraImage(ci, 0); got != ci {
		t.Fatal("expected ClampCameraImage(ci, 0) to return ci unchanged")
	}
	if got := ClampCameraImage(ci, -5); got != ci {
		t.Fatal("expected ClampCameraImage(ci, -5) to return ci unchanged")
	}
	if got := ClampCameraImage(nil, 10); got != nil {
		t.Fatal("expected ClampCameraImage(nil, 10) to return nil")
	}
}

func TestClampCameraImage_PreservesHueAndUnclampedPixels(t *testing.T) {
	normal := math3d.Vec3{X: 0.4, Y: 0.8, Z: 0.2}
	firefly := math3d.Vec3{X: 40.0, Y: 20.0, Z: 10.0}
	nanPix := math3d.Vec3{X: float32(math.NaN()), Y: float32(math.Inf(1)), Z: 1.0}
	ci := &lightbake.CameraImage{
		Width:                3,
		Height:               1,
		HardwareReadbacks:    2,
		HardwareLightSamples: 42,
		Pix:                  []math3d.Vec3{normal, firefly, nanPix},
	}

	got := ClampCameraImage(ci, 5.0)
	if got == ci {
		t.Fatal("expected clamped copy, got original pointer")
	}
	if got.HardwareReadbacks != 2 || got.HardwareLightSamples != 42 {
		t.Fatalf("metadata not preserved: %+v", got)
	}
	// Normal pixel must be bit-exact unchanged.
	if got.Pix[0] != normal {
		t.Fatalf("unclamped pixel changed: got %v, want %v", got.Pix[0], normal)
	}
	// Input must not be mutated.
	if ci.Pix[1] != firefly {
		t.Fatalf("input pixel was mutated: got %v, want %v", ci.Pix[1], firefly)
	}
	// Firefly pixel must be clamped to luminance 5.0 while preserving 4:2:1 hue ratio.
	clamped := got.Pix[1]
	luma := Vec3Luma(clamped)
	if math.Abs(luma-5.0) > 1e-4 {
		t.Fatalf("clamped luminance = %v, want 5.0", luma)
	}
	if math.Abs(float64(clamped.X/clamped.Y)-2.0) > 1e-4 || math.Abs(float64(clamped.Y/clamped.Z)-2.0) > 1e-4 {
		t.Fatalf("hue ratio not preserved: %v", clamped)
	}
	// NaN/Inf pixel must be finite and within luminance bound.
	san := got.Pix[2]
	if math.IsNaN(float64(san.X)) || math.IsInf(float64(san.Y), 0) || Vec3Luma(san) > 5.001 {
		t.Fatalf("non-finite pixel not sanitized: %v", san)
	}
}
