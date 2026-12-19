package clitests3

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestCameraListTextAndJSON(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "camera", "-list")
	if code != clicore.ExitOK {
		t.Fatalf("camera -list exit %d: %s", code, stderr)
	}
	for _, preset := range []string{
		"third-person", "first-person", "isometric", "top-down",
		"side-scroller", "dialogue-ots", "boss-arena", "racing-chase",
	} {
		if !strings.Contains(stdout, preset) {
			t.Errorf("camera -list output missing %q:\n%s", preset, stdout)
		}
	}

	code, stdout, stderr = clitest1.RunCapture(t, "camera", "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("camera -list -json exit %d: %s", code, stderr)
	}
	var doc cliassemble2.CameraListResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal camera -list -json: %v\n%s", err, stdout)
	}
	if !doc.OK || doc.Command != "camera" || len(doc.Presets) != 8 {
		t.Errorf("unexpected camera list json: ok=%v cmd=%q count=%d", doc.OK, doc.Command, len(doc.Presets))
	}

	code, _, _ = clitest1.RunCapture(t, "camera", "-list", "extra.glb")
	if code != clicore.ExitUsage {
		t.Errorf("camera -list with positional arg exited %d, want %d", code, clicore.ExitUsage)
	}
}

func TestCameraFromGLBAssetAndSpecManifest(t *testing.T) {
	dir := t.TempDir()
	glbIn := filepath.Join("..", "..", "examples", "modelview", "assets", "goggles.glb")
	outPath := filepath.Join(dir, "goggles-third-person.scene.yaml")
	specPath := filepath.Join(dir, "camera_rig.json")

	code, stdout, stderr := clitest1.RunCapture(t,
		"camera", glbIn,
		"-preset", "third-person",
		"-o", outPath,
		"-spec", specPath,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("camera glb exit %d: %s", code, stderr)
	}

	var res cliassemble2.CameraApplyResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal camera json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Command != "camera" || res.InputKind != "asset" || res.Output != outPath || res.SpecFile != specPath {
		t.Fatalf("unexpected camera result: %+v", res)
	}
	if res.Report.Spec.Preset != "third-person" || res.Report.Spec.FOVDeg != 60 {
		t.Errorf("unexpected camera spec: %+v", res.Report.Spec)
	}
	if !res.Report.Spec.Framing.BoundsContained {
		t.Errorf("expected goggles AABB to be contained in third-person frustum")
	}

	// Verify output YAML parses and passes sceneformat.Validate.
	rawYAML, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output yaml: %v", err)
	}
	parsed, err := sceneformat.Parse(rawYAML)
	if err != nil {
		t.Fatalf("parse output yaml: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("validate output yaml: %v", err)
	}

	// Verify -spec JSON manifest parses cleanly and matches report.Spec.
	rawSpec, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read spec json: %v", err)
	}
	var spec scenelighting.CameraRigSpec
	if err := json.Unmarshal(rawSpec, &spec); err != nil {
		t.Fatalf("unmarshal spec json: %v\n%s", err, string(rawSpec))
	}
	if spec.Preset != "third-person" || spec.Controller.PitchMinDeg != -35 || spec.Controller.PitchMaxDeg != 65 {
		t.Errorf("unexpected spec manifest controller: %+v", spec.Controller)
	}
	if len(spec.Frustum.Corners) != 8 {
		t.Errorf("expected 8 frustum corners, got %d", len(spec.Frustum.Corners))
	}
	if spec.Framing.ScreenFillArea <= 0 || spec.Framing.ScreenFillArea > 1 {
		t.Errorf("unexpected screen fill area: %v", spec.Framing.ScreenFillArea)
	}
}

func TestCameraAllEightPresetsOnSceneYAML(t *testing.T) {
	dir := t.TempDir()
	pelicanIn := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")

	for _, preset := range scenelighting.CameraPresetNames() {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, "pelican-"+preset+".scene.yaml")
			code, stdout, stderr := clitest1.RunCapture(t, "camera", pelicanIn, "-preset", preset, "-o", outPath, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("camera %s exit %d: %s", preset, code, stderr)
			}
			var res cliassemble2.CameraApplyResult
			if err := json.Unmarshal([]byte(stdout), &res); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout)
			}
			if !res.OK || res.InputKind != "scene" || res.Report.Spec.Preset != preset {
				t.Fatalf("unexpected result: %+v", res)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("parse %s: %v", outPath, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("validate %s: %v", outPath, err)
			}
		})
	}
}

func TestCameraCustomOverridesAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	glbIn := filepath.Join("..", "..", "examples", "modelview", "assets", "goggles.glb")
	out1 := filepath.Join(dir, "run1.scene.yaml")
	out2 := filepath.Join(dir, "run2.scene.yaml")
	spec1 := filepath.Join(dir, "spec1.json")
	spec2 := filepath.Join(dir, "spec2.json")

	args1 := []string{
		"camera", glbIn,
		"-preset", "boss-arena",
		"-fov", "75",
		"-distance", "6.5",
		"-yaw", "30",
		"-pitch", "-15",
		"-shoulder", "0.4",
		"-aspect", "2.0",
		"-o", out1,
		"-spec", spec1,
		"-json",
	}
	code, stdout1, stderr := clitest1.RunCapture(t, args1...)
	if code != clicore.ExitOK {
		t.Fatalf("run1 exit %d: %s", code, stderr)
	}
	var res1 cliassemble2.CameraApplyResult
	if err := json.Unmarshal([]byte(stdout1), &res1); err != nil {
		t.Fatalf("unmarshal run1: %v", err)
	}
	sp := res1.Report.Spec
	if sp.FOVDeg != 75 || sp.Controller.BoomLength != 6.5 || sp.YawDeg != 30 || sp.PitchDeg != -15 || sp.Controller.ShoulderOffset != 0.4 || math.Abs(sp.Aspect-2.0) > 1e-4 {
		t.Errorf("overrides not applied cleanly: %+v", sp)
	}

	args2 := []string{
		"camera", glbIn,
		"-preset", "boss-arena",
		"-fov", "75",
		"-distance", "6.5",
		"-yaw", "30",
		"-pitch", "-15",
		"-shoulder", "0.4",
		"-aspect", "2.0",
		"-o", out2,
		"-spec", spec2,
	}
	code, _, stderr = clitest1.RunCapture(t, args2...)
	if code != clicore.ExitOK {
		t.Fatalf("run2 exit %d: %s", code, stderr)
	}

	y1, _ := os.ReadFile(out1)
	y2, _ := os.ReadFile(out2)
	if !bytes.Equal(y1, y2) {
		t.Errorf("camera YAML output is not deterministic")
	}
	s1, _ := os.ReadFile(spec1)
	s2, _ := os.ReadFile(spec2)
	if !bytes.Equal(s1, s2) {
		t.Errorf("camera spec JSON output is not deterministic")
	}
}

func TestCameraUsageErrors(t *testing.T) {
	pelicanIn := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	cases := [][]string{
		{"camera"},
		{"camera", pelicanIn, "-preset", "bogus"},
		{"camera", pelicanIn, "-fov", "200"},
		{"camera", pelicanIn, "-distance", "-1"},
		{"camera", pelicanIn, "-aspect", "0"},
		{"camera", pelicanIn, "-o", "-", "-json"},
		{"camera", "file.txt"},
	}
	for _, args := range cases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("args %v exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
