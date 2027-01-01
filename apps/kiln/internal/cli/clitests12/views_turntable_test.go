package clitests12

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

func TestViewFramingViewsAndTurntableCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")

	// Validation errors for -view and -frame-object.
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-view", "diagonal", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage {
		t.Errorf("-view diagonal: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-view", "front", "-camera", "cam", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage {
		t.Errorf("-view + -camera: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-frame-object", "no_such_obj", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage {
		t.Errorf("-frame-object unknown: exit %d, want ExitUsage", code)
	}

	// Render a scene with NO camera using -view iso and -frame-object!
	dir := t.TempDir()
	noCamScene := filepath.Join(dir, "nocam.scene.yaml")
	clitest2.WriteFile(t, noCamScene, `version: 4
name: NoCam
layers:
  - name: main
    objects:
      - id: sun
        "y": 4
        rotX: -0.9
        rotY: 0.4
        light:
          kind: directional
      - id: hero
        "y": 0.5
        mesh: box
`)
	outIso := filepath.Join(t.TempDir(), "iso.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", noCamScene, "-view", "iso", "-frame-object", "hero", "-size", "48x36", "-o", outIso); code != clicore.ExitOK {
		t.Fatalf("render no-cam -view iso: exit %d, stderr=%s", code, stderr)
	}
	if _, err := os.Stat(outIso); err != nil {
		t.Fatalf("iso output missing: %v", err)
	}

	// -frame-object with scene camera changes framing vs default render.
	outDefault := filepath.Join(t.TempDir(), "def.png")
	outFramed := filepath.Join(t.TempDir(), "framed.png")
	code, stDef, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-o", outDefault, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("default: exit %d, stderr=%s", code, stderr)
	}
	code, stFr, stderr := clitest1.RunCapture(t, "render", spinScene, "-frame-object", "crate", "-size", "48x27", "-o", outFramed, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("framed: exit %d, stderr=%s", code, stderr)
	}
	var dDef, dFr climesh.RenderResult
	clitest1.DecodeOne(t, stDef, &dDef)
	clitest1.DecodeOne(t, stFr, &dFr)
	if dDef.PixelSHA256 == dFr.PixelSHA256 {
		t.Error("-frame-object crate produced identical pixels to unframed render")
	}

	// kiln views: 6-angle turnaround sheet + individual tile directory + clay + wireframe.
	vSheet := filepath.Join(t.TempDir(), "views.png")
	vTileDir := filepath.Join(t.TempDir(), "tiles")
	code, stV, stderr := clitest1.RunCapture(t, "views", spinScene, "-target", "crate", "-size", "48x36", "-shading", "clay", "-wireframe", "-o", vSheet, "-tiles-dir", vTileDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln views: exit %d, stderr=%s", code, stderr)
	}
	var dV clitexpack.ViewsResult
	clitest1.DecodeOne(t, stV, &dV)
	if !dV.OK || dV.Command != "views" || len(dV.Views) != 6 || dV.PixelSHA256 == "" {
		t.Fatalf("views result = %+v", dV)
	}
	sheetImg := clitest2.DecodePNGFile(t, vSheet)
	// 3 cols x 2 rows of 48x36 with 2px gaps -> (3*48+4) x (2*36+2) = 148 x 74.
	if sheetImg.Bounds().Dx() != 148 || sheetImg.Bounds().Dy() != 74 {
		t.Errorf("views sheet size = %dx%d, want 148x74", sheetImg.Bounds().Dx(), sheetImg.Bounds().Dy())
	}
	for _, vt := range dV.Views {
		if _, err := os.Stat(vt.File); err != nil {
			t.Errorf("tile %s file %q missing: %v", vt.View, vt.File, err)
		}
	}

	// kiln turntable: 6 frames + contact sheet + looping GIF + manifest.
	if code, _, _ := clitest1.RunCapture(t, "turntable", spinScene, "-frames", "1", "-o", t.TempDir()); code != clicore.ExitUsage {
		t.Errorf("turntable -frames 1: exit %d, want ExitUsage", code)
	}
	ttDir := t.TempDir()
	code, stTT, stderr := clitest1.RunCapture(t, "turntable", spinScene, "-target", "crate", "-frames", "6", "-fps", "12", "-elevation", "25", "-size", "32x18", "-gif", "-o", ttDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln turntable: exit %d, stderr=%s", code, stderr)
	}
	if strings.Contains(stderr, "kiln turntable: frame-") {
		t.Errorf("-json printed per-frame progress on stderr: %q", stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "turntable", spinScene, "-target", "crate", "-frames", "2", "-size", "32x18", "-o", t.TempDir()); code != clicore.ExitOK || strings.Contains(stderr, "kiln turntable: frame-") {
		t.Errorf("off a terminal: exit %d, stderr %q, want no line for each frame", code, stderr)
	}
	var dTT cliassemble3.TurntableResult
	clitest1.DecodeOne(t, stTT, &dTT)
	if !dTT.OK || dTT.Command != "turntable" || dTT.Manifest == nil || !dTT.Manifest.Loop || len(dTT.Manifest.Rendered) != 6 {
		t.Fatalf("turntable result = %+v", dTT)
	}
	mdata, err := os.ReadFile(filepath.Join(ttDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.GIF == "" || man.ContactSheet == "" || len(man.Rendered) != 6 {
		t.Errorf("turntable manifest = %+v", man)
	}
	// Orbit frames 1 and 4 (180 degrees apart) must differ.
	if man.Rendered[0].PixelSHA256 == man.Rendered[3].PixelSHA256 {
		t.Error("turntable frame 1 and frame 4 (180 deg apart) had identical pixel hashes")
	}
}

func TestTurntableFitAndMargin(t *testing.T) {
	for _, args := range [][]string{{"-fit", "cone"}, {"-margin", "0.2"}, {"-margin", "5"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"turntable", clitest1.SpinScene, "-o", t.TempDir()}, args...)...); code != clicore.ExitUsage {
			t.Errorf("turntable %v: exit %d, want ExitUsage", args, code)
		}
	}
	firstFrame := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"turntable", clitest1.SpinScene, "-target", "crate", "-frames", "2", "-size", "32x18", "-sheet=false", "-o", t.TempDir(), "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("turntable %v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc cliassemble3.TurntableResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc.Manifest.Rendered[0].PixelSHA256
	}
	def := firstFrame()
	if got := firstFrame("-fit", "model", "-margin", "1.15"); got != def {
		t.Errorf("-fit model -margin 1.15 differs from the default framing")
	}
	if firstFrame("-fit", "box") == def {
		t.Errorf("-fit box rendered the default framing")
	}
	if firstFrame("-fit", "sphere", "-margin", "1") == def {
		t.Errorf("-fit sphere -margin 1 rendered the default framing")
	}
}

func TestTurntableFramesTheSubjectNotTheFloor(t *testing.T) {
	// spinScene stands its spinner on a 4 m ground plane: orbiting the scene frames the spinner as -target does.
	firstFrame := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"turntable", clitest1.SpinScene, "-frames", "2", "-size", "32x18", "-sheet=false", "-device", "cpu", "-o", t.TempDir(), "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("turntable %v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc cliassemble3.TurntableResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc.Manifest.Rendered[0].PixelSHA256
	}
	for _, fit := range []string{"sphere", "box", "model"} {
		if scene, spinner := firstFrame("-fit", fit), firstFrame("-fit", fit, "-target", "spinner"); scene != spinner {
			t.Errorf("-fit %s: the scene's framing differs from -target spinner's, so the ground plane counted", fit)
		}
	}
	if firstFrame("-target", "ground") == firstFrame("-target", "spinner") {
		t.Errorf("-target ground framed the spinner")
	}
}
