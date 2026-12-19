package animbvh

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestCamTrackFlythroughCustomPoints(t *testing.T) {
	pts := [][3]float64{
		{0, 1, 5},
		{3, 2, 2},
		{0, 3, -3},
		{-3, 1.5, 1},
	}

	// Tangent look-ahead mode (no explicit target).
	tanRes, err := BuildCameraTrack(CameraTrackOptions{
		Preset:   CamPresetFlythrough,
		Duration: 2.0,
		FPS:      10,
		Ease:     "linear",
		Points:   pts,
	})
	if err != nil {
		t.Fatalf("flythrough tangent: %v", err)
	}
	if tanRes.Keyframes[0].Pos != pts[0] {
		t.Fatalf("start pos = %v, want %v", tanRes.Keyframes[0].Pos, pts[0])
	}
	if tanRes.Keyframes[len(tanRes.Keyframes)-1].Pos != pts[len(pts)-1] {
		t.Fatalf("end pos = %v, want %v", tanRes.Keyframes[len(tanRes.Keyframes)-1].Pos, pts[len(pts)-1])
	}
	if tanRes.Keyframes[0].LookAt == tanRes.Keyframes[len(tanRes.Keyframes)-1].LookAt {
		t.Fatalf("expected tangent look-ahead to change lookAt along the spline")
	}

	// Fixed target tracking mode.
	target := [3]float64{0, 1, 0}
	trackRes, err := BuildCameraTrack(CameraTrackOptions{
		Preset:    CamPresetFlythrough,
		Duration:  2.0,
		FPS:       10,
		Ease:      "linear",
		Points:    pts,
		Target:    target,
		HasTarget: true,
	})
	if err != nil {
		t.Fatalf("flythrough target: %v", err)
	}
	for i, kf := range trackRes.Keyframes {
		if kf.LookAt != target {
			t.Fatalf("keyframe %d lookAt = %v, want %v", i, kf.LookAt, target)
		}
	}
}

func TestCamTrackZoomRevealFOVAndDistance(t *testing.T) {
	res, err := BuildCameraTrack(CameraTrackOptions{
		Preset:    CamPresetZoomReveal,
		Duration:  3.0,
		FPS:       10,
		Ease:      "sine-in-out",
		Target:    [3]float64{0, 1, 0},
		HasTarget: true,
		Radius:    4.0,
		FOV:       45.0,
	})
	if err != nil {
		t.Fatalf("zoom-reveal: %v", err)
	}
	first := res.Keyframes[0]
	last := res.Keyframes[len(res.Keyframes)-1]
	d0 := Vec3Len(SubVec3(first.Pos, [3]float64{0, 1, 0}))
	d1 := Vec3Len(SubVec3(last.Pos, [3]float64{0, 1, 0}))
	if d1 <= d0 {
		t.Fatalf("expected pullback distance to increase: d0=%g d1=%g", d0, d1)
	}
	if last.FOV <= first.FOV {
		t.Fatalf("expected FOV to widen on zoom-reveal: first=%g last=%g", first.FOV, last.FOV)
	}
}

func TestCamTrackHandheldSeedVariation(t *testing.T) {
	a, err := BuildCameraTrack(CameraTrackOptions{
		Preset:   CamPresetHandheld,
		Duration: 2.0,
		FPS:      12,
		Shake:    0.1,
		Seed:     1,
		Bounds:   &math3d.AABB{Min: math3d.Vec3{X: -1, Y: 0, Z: -1}, Max: math3d.Vec3{X: 1, Y: 2, Z: 1}},
	})
	if err != nil {
		t.Fatalf("handheld seed 1: %v", err)
	}
	b, err := BuildCameraTrack(CameraTrackOptions{
		Preset:   CamPresetHandheld,
		Duration: 2.0,
		FPS:      12,
		Shake:    0.1,
		Seed:     99,
		Bounds:   &math3d.AABB{Min: math3d.Vec3{X: -1, Y: 0, Z: -1}, Max: math3d.Vec3{X: 1, Y: 2, Z: 1}},
	})
	if err != nil {
		t.Fatalf("handheld seed 99: %v", err)
	}
	if bytes.Equal(a.YAML, b.YAML) {
		t.Fatalf("expected different seeds to produce different handheld motion")
	}
}

func TestCamTrackValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CameraTrackOptions
	}{
		{"unknown preset", CameraTrackOptions{Preset: "warp"}},
		{"negative duration", CameraTrackOptions{Duration: -1}},
		{"too high fps", CameraTrackOptions{FPS: animcore.MaxFPS + 1}},
		{"bad ease", CameraTrackOptions{Ease: "not-a-curve"}},
		{"bad fov", CameraTrackOptions{FOV: 180}},
		{"negative shake", CameraTrackOptions{Shake: -0.1}},
		{"negative radius", CameraTrackOptions{Radius: -2}},
		{"bad elevation", CameraTrackOptions{ElevationDeg: 95, HasElevation: true}},
		{"single flythrough point", CameraTrackOptions{Preset: CamPresetFlythrough, Points: [][3]float64{{0, 0, 0}}}},
		{"nan target", CameraTrackOptions{Target: [3]float64{math.NaN(), 0, 0}, HasTarget: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildCameraTrack(tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := ParseVec3("1,2"); err == nil {
		t.Fatalf("expected error for 2-element vec3")
	}
	if _, err := ParsePoints("1,2,3"); err == nil {
		t.Fatalf("expected error for single point in ParsePoints")
	}
	pts, err := ParsePoints("0,1,2; 3,4,5; -1,0.5,2")
	if err != nil || len(pts) != 3 {
		t.Fatalf("ParsePoints valid: len=%d err=%v", len(pts), err)
	}
}
