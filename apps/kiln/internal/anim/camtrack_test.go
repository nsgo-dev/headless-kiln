package anim

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// loadPelicanForCamTrack loads a copy of the pelican example made in a temporary directory. A cutscene names its scene by a path relative to its own directory, which cannot cross volumes, and the tests write their cutscenes to temporary directories: on Windows runners the checkout and the temporary directory are on different drives.
func loadPelicanForCamTrack(t *testing.T) (*scene.Scene, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pelican")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "examples", "pelican"))); err != nil {
		t.Fatalf("copy the pelican example: %v", err)
	}
	scenePath := filepath.Join(dir, "pelican.scene.yaml")
	sc, ds, err := scene.Load(scenePath, scene.LoadOptions{})
	if err != nil {
		t.Fatalf("scene.Load: %v", err)
	}
	if diag.HasErrors(ds) {
		t.Fatalf("scene.Load diagnostics: %+v", ds)
	}
	return sc, scenePath
}

func TestCamTrackAllPresetsLoadOnPelican(t *testing.T) {
	sc, scenePath := loadPelicanForCamTrack(t)
	bounds, ok, err := scene.SubjectBounds(sc.Built, "")
	if err != nil || !ok {
		t.Fatalf("SubjectBounds: ok=%v err=%v", ok, err)
	}

	tmpDir := t.TempDir()
	absScene, err := filepath.Abs(scenePath)
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}
	relScene, err := filepath.Rel(tmpDir, absScene)
	if err != nil {
		t.Fatalf("filepath.Rel: %v", err)
	}
	relScene = filepath.ToSlash(relScene)

	for _, preset := range AllCamPresets {
		t.Run(preset, func(t *testing.T) {
			res, err := BuildCameraTrack(CameraTrackOptions{
				Preset:   preset,
				Scene:    relScene,
				Camera:   "cam",
				Duration: 2.0,
				FPS:      12,
				Ease:     "quad-in-out",
				Bounds:   &bounds,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("BuildCameraTrack(%s): %v", preset, err)
			}
			if res.Report.Preset != preset {
				t.Fatalf("preset = %q, want %q", res.Report.Preset, preset)
			}
			if res.Report.Camera != "cam" {
				t.Fatalf("camera = %q, want cam", res.Report.Camera)
			}
			if res.Report.Keyframes != 25 {
				t.Fatalf("keyframes = %d, want 25", res.Report.Keyframes)
			}
			if res.Report.Radius <= 0 {
				t.Fatalf("radius = %v, want > 0", res.Report.Radius)
			}

			// Verify canonical parse round-trip.
			if _, err := cutscene.Parse(res.YAML); err != nil {
				t.Fatalf("cutscene.Parse(%s): %v", preset, err)
			}

			outPath := filepath.Join(tmpDir, preset+".cutscene.yaml")
			if err := os.WriteFile(outPath, res.YAML, 0o644); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}

			clip, ds, err := Load(outPath, sc, Options{FPS: 12})
			if err != nil {
				t.Fatalf("anim.Load(%s): %v", preset, err)
			}
			if len(ds) != 0 {
				t.Fatalf("anim.Load(%s) expected 0 diagnostics (no errors or warnings), got: %+v", preset, ds)
			}
			if clip == nil {
				t.Fatalf("anim.Load(%s) returned nil clip", preset)
			}

			// Pose start, middle, and end frames and confirm cutscene camera activates cleanly.
			for _, frame := range []int{1, clip.Frames / 2, clip.Frames} {
				ts := clip.Time(frame)
				clip.Pose(ts)
				cam, active := clip.Camera(ts)
				if !active || cam == nil {
					t.Fatalf("preset %s frame %d: expected active cutscene camera", preset, frame)
				}
			}
			clip.Reset()
		})
	}
}

func TestCamTrackDeterminismAndLoop(t *testing.T) {
	sc, scenePath := loadPelicanForCamTrack(t)
	bounds, _, _ := scene.SubjectBounds(sc.Built, "")
	tmpDir := t.TempDir()
	absScene, _ := filepath.Abs(scenePath)
	relScene, _ := filepath.Rel(tmpDir, absScene)
	relScene = filepath.ToSlash(relScene)

	for _, preset := range AllCamPresets {
		opts := CameraTrackOptions{
			Preset:   preset,
			Scene:    relScene,
			Camera:   "cam",
			Duration: 2.0,
			FPS:      12,
			Ease:     "cubic-in-out",
			Bounds:   &bounds,
			Shake:    0.03,
			Seed:     7,
			Loop:     true,
		}
		a, err := BuildCameraTrack(opts)
		if err != nil {
			t.Fatalf("BuildCameraTrack(%s) first: %v", preset, err)
		}
		b, err := BuildCameraTrack(opts)
		if err != nil {
			t.Fatalf("BuildCameraTrack(%s) second: %v", preset, err)
		}
		if !bytes.Equal(a.YAML, b.YAML) {
			t.Fatalf("preset %s: output is not deterministic", preset)
		}

		first := a.Keyframes[0]
		last := a.Keyframes[len(a.Keyframes)-1]
		if first.Pos != last.Pos || first.LookAt != last.LookAt || first.FOV != last.FOV {
			t.Fatalf("preset %s loop seam mismatch: first=%+v last=%+v", preset, first, last)
		}

		// Verify anim.Load with Loop: true and FramesExact.
		outPath := filepath.Join(tmpDir, preset+"-loop.cutscene.yaml")
		if err := os.WriteFile(outPath, a.YAML, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		clip, ds, err := Load(outPath, sc, Options{FPS: 12, Loop: true})
		if err != nil || len(ds) != 0 || clip == nil {
			t.Fatalf("anim.Load loop (%s): clip=%v ds=%+v err=%v", preset, clip != nil, ds, err)
		}
		if !clip.FramesExact() {
			t.Fatalf("preset %s loop: expected FramesExact() == true", preset)
		}
	}
}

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
	d0 := vec3Len(subVec3(first.Pos, [3]float64{0, 1, 0}))
	d1 := vec3Len(subVec3(last.Pos, [3]float64{0, 1, 0}))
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
		{"too high fps", CameraTrackOptions{FPS: MaxFPS + 1}},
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
