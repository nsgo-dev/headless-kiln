package animimport

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
)

// loadPelicanForCamTrack loads a copy of the pelican example made in a temporary directory. A cutscene names its scene by a path relative to its own directory, which cannot cross volumes, and the tests write their cutscenes to temporary directories: on Windows runners the checkout and the temporary directory are on different drives.
func loadPelicanForCamTrack(t *testing.T) (*sceneclothedit1.Scene, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pelican")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("../..", "..", "examples", "pelican"))); err != nil {
		t.Fatalf("copy the pelican example: %v", err)
	}
	scenePath := filepath.Join(dir, "pelican.scene.yaml")
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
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
	bounds, ok, err := scenescatter.SubjectBounds(sc.Built, "")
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

	for _, preset := range animbvh.AllCamPresets {
		t.Run(preset, func(t *testing.T) {
			res, err := animbvh.BuildCameraTrack(animbvh.CameraTrackOptions{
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
	bounds, _, _ := scenescatter.SubjectBounds(sc.Built, "")
	tmpDir := t.TempDir()
	absScene, _ := filepath.Abs(scenePath)
	relScene, _ := filepath.Rel(tmpDir, absScene)
	relScene = filepath.ToSlash(relScene)

	for _, preset := range animbvh.AllCamPresets {
		opts := animbvh.CameraTrackOptions{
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
		a, err := animbvh.BuildCameraTrack(opts)
		if err != nil {
			t.Fatalf("BuildCameraTrack(%s) first: %v", preset, err)
		}
		b, err := animbvh.BuildCameraTrack(opts)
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
