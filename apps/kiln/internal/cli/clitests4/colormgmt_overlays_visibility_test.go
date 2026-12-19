package clitests4

import (
	"image/color"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

func TestColorOverlaysVisibilityCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")

	// Step 1: Color management overrides (-exposure, -tonemap agx, -tonemap falsecolor, -gamma).
	outBase := filepath.Join(t.TempDir(), "base.png")
	outBright := filepath.Join(t.TempDir(), "bright.png")
	outAgX := filepath.Join(t.TempDir(), "agx.png")
	outFC := filepath.Join(t.TempDir(), "fc.png")

	code, stBase, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-o", outBase, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("base: exit %d, stderr=%s", code, stderr)
	}
	code, stBright, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-exposure", "2.0", "-o", outBright, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exposure +2: exit %d, stderr=%s", code, stderr)
	}
	code, stAgX, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-tonemap", "agx", "-gamma", "2.2", "-o", outAgX, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tonemap agx: exit %d, stderr=%s", code, stderr)
	}
	code, stFC, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-tonemap", "falsecolor", "-o", outFC, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tonemap falsecolor: exit %d, stderr=%s", code, stderr)
	}
	var dBase, dBright, dAgX, dFC climesh.RenderResult
	clitest1.DecodeOne(t, stBase, &dBase)
	clitest1.DecodeOne(t, stBright, &dBright)
	clitest1.DecodeOne(t, stAgX, &dAgX)
	clitest1.DecodeOne(t, stFC, &dFC)
	if dBright.ExposureEV == nil || *dBright.ExposureEV != 2.0 || dBright.PixelSHA256 == dBase.PixelSHA256 {
		t.Errorf("exposure override ineffective: %+v", dBright)
	}
	if dAgX.ToneMap != "agx" || dAgX.Gamma != 2.2 || dAgX.PixelSHA256 == dBase.PixelSHA256 {
		t.Errorf("agx+gamma override ineffective: %+v", dAgX)
	}
	if dFC.ToneMap != "falsecolor" || dFC.PixelSHA256 == dBase.PixelSHA256 {
		t.Errorf("falsecolor ineffective: %+v", dFC)
	}
	// Verify +2 EV actually made the image brighter on average.
	avgLuma := func(path string) int64 {
		im := clitest2.DecodePNGFile(t, path)
		var sum int64
		for y := range im.Bounds().Dy() {
			for x := range im.Bounds().Dx() {
				c := im.RGBAAt(x, y)
				sum += int64(c.R) + int64(c.G) + int64(c.B)
			}
		}
		return sum
	}
	if avgLuma(outBright) <= avgLuma(outBase) {
		t.Errorf("+2 EV image was not brighter than base: %d <= %d", avgLuma(outBright), avgLuma(outBase))
	}

	// Step 2: Face orientation, grid, bounds, guides, stamp.
	outFO := filepath.Join(t.TempDir(), "fo.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-shading", "face-orientation", "-o", outFO); code != clicore.ExitOK {
		t.Fatalf("face-orientation: exit %d, stderr=%s", code, stderr)
	}
	foImg := clitest2.DecodePNGFile(t, outFO)
	bluePx := 0
	for y := range 27 {
		for x := range 48 {
			c := foImg.RGBAAt(x, y)
			if c.B > c.R+40 && c.B > 80 {
				bluePx++
			}
		}
	}
	if bluePx < 30 {
		t.Errorf("face-orientation painted only %d blue front-face pixels, want >= 30", bluePx)
	}

	outOv := filepath.Join(t.TempDir(), "overlays.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "64x36", "-grid", "-bounds", "-guides", "-stamp", "-o", outOv); code != clicore.ExitOK {
		t.Fatalf("overlays: exit %d, stderr=%s", code, stderr)
	}
	ovImg := clitest2.DecodePNGFile(t, outOv)
	// Bottom row should be darkened by the -stamp burn-in strip (#0c0e12).
	bot := ovImg.RGBAAt(0, 35)
	if bot != (color.RGBA{R: 12, G: 14, B: 18, A: 255}) {
		t.Errorf("bottom-left pixel = %v, want stamp bar background #0c0e12", bot)
	}

	// Step 3: -isolate and -hide visibility overrides.
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-isolate", "no_such", "-o", filepath.Join(t.TempDir(), "x.png")); code != clicore.ExitUsage {
		t.Errorf("-isolate unknown: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-hide", "no_such", "-o", filepath.Join(t.TempDir(), "x.png")); code != clicore.ExitUsage {
		t.Errorf("-hide unknown: exit %d, want ExitUsage", code)
	}
	outIso := filepath.Join(t.TempDir(), "iso_crate.png")
	code, stIso, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-isolate", "crate", "-o", outIso, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-isolate crate: exit %d, stderr=%s", code, stderr)
	}
	var dIso climesh.RenderResult
	clitest1.DecodeOne(t, stIso, &dIso)
	if dIso.PixelSHA256 == dBase.PixelSHA256 {
		t.Error("-isolate crate produced identical pixels to full scene (ground should be hidden)")
	}
	outHide := filepath.Join(t.TempDir(), "hide_ground.png")
	code, stHide, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-hide", "ground", "-o", outHide, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-hide ground: exit %d, stderr=%s", code, stderr)
	}
	var dHide climesh.RenderResult
	clitest1.DecodeOne(t, stHide, &dHide)
	// In spin.scene.yaml, hiding ground leaves only crate, so pixels must match -isolate crate!
	if dHide.PixelSHA256 != dIso.PixelSHA256 {
		t.Errorf("-hide ground (%s) != -isolate crate (%s)", dHide.PixelSHA256, dIso.PixelSHA256)
	}
}

// TestModelCameraIDs loads a model carrying two cameras: kiln.Scene.CameraIDs lists the IDs NSGo Game gives them ("<object>/<node name>"), and scene.SetActiveCamera selects each by that ID and by no longer path.
func TestModelCameraIDs(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "export", filepath.Join("testdata", "spin.scene.yaml"), "-o", filepath.Join(dir, "cams.glb")); code != clicore.ExitOK {
		t.Fatalf("export: exit %d, stderr %s", code, stderr)
	}
	scenePath := filepath.Join(dir, "cams.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Model cameras
layers:
  - name: main
    objects:
      - id: rig
        model: cams.glb
`)
	sc, _, err := kiln.LoadScene(scenePath, kiln.SceneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ids := sc.CameraIDs()
	if want := []string{"rig/cam", "rig/cam_up"}; !slices.Equal(ids, want) {
		t.Fatalf("CameraIDs = %v, want %v", ids, want)
	}
	in, err := cliassemble2.LoadRenderInputs(scenePath, &clicore.Common{Size: clicore.Size{W: 32, H: 18}, Ss: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		restore, ok := scenecore5.SetActiveCamera(in.Sc.Built, id)
		if !ok {
			t.Errorf("SetActiveCamera(%q) found no camera", id)
			continue
		}
		restore()
	}
	if _, ok := scenecore5.SetActiveCamera(in.Sc.Built, "rig/cam_up/cam_up"); ok {
		t.Error("SetActiveCamera accepted the object and node name joined onto the camera ID")
	}
}
