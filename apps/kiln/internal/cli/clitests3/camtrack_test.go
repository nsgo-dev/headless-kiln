package clitests3

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
)

func TestCamTrackCLIAllPresetsAndCheck(t *testing.T) {
	scenePath := copyPelicanScene(t)
	tmpDir := t.TempDir()

	for _, preset := range animbvh.AllCamPresets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(tmpDir, preset+".cutscene.yaml")
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run([]string{
				"camtrack", scenePath,
				"-o", outPath,
				"-preset", preset,
				"-duration", "2",
				"-fps", "12",
				"-ease", "quad-in-out",
				"-seed", "7",
				"-json",
			}, bytes.NewReader(nil), &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln camtrack %s exited %d: stdout=%s stderr=%s", preset, code, stdout.String(), stderr.String())
			}

			var rep cliuv.CamTrackResult
			if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !rep.OK {
				t.Fatalf("expected ok=true, got %+v", rep)
			}
			if rep.Preset != preset {
				t.Fatalf("preset = %q, want %q", rep.Preset, preset)
			}
			if rep.Camera != "cam" {
				t.Fatalf("camera = %q, want auto-detected active camera %q", rep.Camera, "cam")
			}
			if rep.Duration != 2 {
				t.Fatalf("duration = %g, want 2", rep.Duration)
			}
			if rep.Keyframes != 25 {
				t.Fatalf("keyframes = %d, want 25", rep.Keyframes)
			}
			if rep.Radius <= 0 {
				t.Fatalf("radius = %g, want > 0", rep.Radius)
			}
			if len(rep.Diagnostics) != 0 {
				t.Fatalf("expected 0 diagnostics, got %+v", rep.Diagnostics)
			}

			// Verify kiln check loads the generated cutscene with zero errors.
			var checkOut, checkErr bytes.Buffer
			checkCode := cliassetgraph.Run([]string{
				"check", scenePath,
				"-anim", outPath,
				"-fps", "12",
				"-json",
			}, bytes.NewReader(nil), &checkOut, &checkErr)
			if checkCode != clicore.ExitOK {
				t.Fatalf("kiln check -anim %s exited %d: stdout=%s stderr=%s", preset, checkCode, checkOut.String(), checkErr.String())
			}
		})
	}
}

func TestCamTrackCLILoopAndShake(t *testing.T) {
	scenePath := copyPelicanScene(t)
	outPath := filepath.Join(t.TempDir(), "orbit-loop.cutscene.yaml")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"camtrack", scenePath,
		"-o", outPath,
		"-preset", "orbit",
		"-duration", "2",
		"-fps", "12",
		"-angle-deg", "360",
		"-shake", "0.02",
		"-seed", "42",
		"-loop",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln camtrack loop exited %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}

	var rep cliuv.CamTrackResult
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !rep.OK || !rep.Loop || rep.Shake != 0.02 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Verify kiln check with -loop passes cleanly.
	var checkOut, checkErr bytes.Buffer
	checkCode := cliassetgraph.Run([]string{
		"check", scenePath,
		"-anim", outPath,
		"-fps", "12",
		"-loop",
		"-json",
	}, bytes.NewReader(nil), &checkOut, &checkErr)
	if checkCode != clicore.ExitOK {
		t.Fatalf("kiln check -loop exited %d: stdout=%s stderr=%s", checkCode, checkOut.String(), checkErr.String())
	}
}

func TestCamTrackCLIStandaloneExplicitTargetAndPoints(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "fly.cutscene.yaml")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"camtrack",
		"-o", outPath,
		"-preset", "flythrough",
		"-points", "0,1,5; 3,2,2; 0,3,-3",
		"-target", "0,1,0",
		"-radius", "4",
		"-duration", "3",
		"-fps", "10",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln camtrack standalone exited %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}

	var rep cliuv.CamTrackResult
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !rep.OK || rep.Camera != animbvh.DefaultCameraID || rep.Target != [3]float64{0, 1, 0} || rep.Radius != 4 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	cs, err := cutscene.Parse(raw)
	if err != nil {
		t.Fatalf("cutscene.Parse: %v", err)
	}
	if len(cs.Tracks) != 1 || cs.Tracks[0].Kind != cutscene.TrackCamera {
		t.Fatalf("expected 1 camera track, got %+v", cs.Tracks)
	}
}

func TestCamTrackCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"camtrack", "-preset", "orbit", "-json"}},
		{"unknown preset", []string{"camtrack", "-o", filepath.Join(t.TempDir(), "x.cutscene.yaml"), "-preset", "bogus", "-json"}},
		{"bad target", []string{"camtrack", "-o", filepath.Join(t.TempDir(), "x.cutscene.yaml"), "-target", "1,2", "-json"}},
		{"bad points", []string{"camtrack", "-o", filepath.Join(t.TempDir(), "x.cutscene.yaml"), "-preset", "flythrough", "-points", "1,2,3", "-json"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, bytes.NewReader(nil), &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("expected ExitUsage (2), got %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
			}
			var rep clicore.JSONResult
			if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
				t.Fatalf("expected valid failure JSON on stdout: %v\nraw: %s", err, stdout.String())
			}
			if rep.OK {
				t.Fatalf("expected ok=false on usage error")
			}
		})
	}
}

// copyPelicanScene copies the pelican example into a temporary directory and returns its scene. A cutscene names its scene by a path relative to its own directory, which cannot cross volumes, and these tests write their cutscenes to temporary directories: on Windows runners the checkout and the temporary directory are on different drives.
func copyPelicanScene(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pelican")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "examples", "pelican"))); err != nil {
		t.Fatalf("copy the pelican example: %v", err)
	}
	return filepath.Join(dir, "pelican.scene.yaml")
}
