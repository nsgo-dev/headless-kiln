package clitests12

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// sceneSlots bounds the scenes built at once: each takes hundreds of megabytes.
var sceneSlots = make(chan struct{}, 4)

// buildScene runs the rest of a subtest beside the others, a few at a time.
func buildScene(t *testing.T) {
	t.Parallel()
	sceneSlots <- struct{}{}
	t.Cleanup(func() { <-sceneSlots })
}

// checkFramed holds both cameras of a generated scene to seeing everything in it.
func checkFramed(t *testing.T, scene string) {
	t.Helper()
	for _, camera := range []string{"vista_cam", "overview_cam"} {
		code, stdout, stderr := clitest1.RunCapture(t, "check", "-json", "-camera", camera, scene)
		var res clicore.JSONResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatalf("check -camera %s: %v\n%s%s", camera, err, stdout, stderr)
		}
		if code != clicore.ExitOK {
			t.Errorf("check -camera %s: exit %d", camera, code)
		}
		for _, d := range res.Diagnostics {
			// What stands in a level of a hundred metres is small in a picture of all of it.
			if d.Code != diag.CodeTooSmall && d.Severity != diag.Info {
				t.Errorf("check -camera %s: %s %s: %s", camera, d.Severity, d.Code, d.Message)
			}
		}
	}
}

func TestBiomeScenesPassCheck(t *testing.T) {
	for _, preset := range scenebiome.BiomePresets() {
		for _, size := range []int{16, 64, 100} {
			t.Run(fmt.Sprintf("%s/%d", preset, size), func(t *testing.T) {
				buildScene(t)
				dir := t.TempDir()
				if code, stdout, stderr := clitest1.RunCapture(t, "gen", "kit", "biome", "-biome", preset, "-size", fmt.Sprint(size), "-o", dir); code != clicore.ExitOK {
					t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
				}
				checkFramed(t, filepath.Join(dir, "biome.scene.yaml"))
			})
		}
	}
}

func TestEcosystemScenesPassCheck(t *testing.T) {
	dir := t.TempDir()
	if code, stdout, stderr := clitest1.RunCapture(t, "gen", "kit", "biome", "-biome", "swamp", "-o", dir); code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
	}
	for _, preset := range scenespline.EcosystemPresets() {
		t.Run(preset, func(t *testing.T) {
			buildScene(t)
			out := t.TempDir()
			if code, stdout, stderr := clitest1.RunCapture(t, "ecosystem", "-preset", preset, "-o", out, filepath.Join(dir, "terrain.glb")); code != clicore.ExitOK {
				t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
			}
			checkFramed(t, filepath.Join(out, "ecosystem.scene.yaml"))
		})
	}
}
