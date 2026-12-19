package clitests7

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// TestMotionBlurCLI covers #23: flag validation, static-scene equality, spinning-object golden smear + determinism, moving camera pan blur, partial-empty not failing, and manifest/JSON fields.
func TestMotionBlurCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")

	// Usage validation.
	badCases := [][]string{
		{"render", spinScene, "-motion-blur", "4", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-shutter", "0.5", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-motion-blur", "4", "-shutter", "0.5", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-anim", spinCut, "-motion-blur", "0", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-anim", spinCut, "-motion-blur", "65", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-anim", spinCut, "-motion-blur", "4", "-shutter", "0", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-anim", spinCut, "-motion-blur", "4", "-shutter", "1.5", "-o", filepath.Join(t.TempDir(), "a.png")},
	}
	for _, args := range badCases {
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (stderr=%s)", args, code, stderr)
		}
	}

	// Render spinning crate at t=0.1s with -motion-blur 1 vs -motion-blur 8 -shutter 1.0.
	out1 := filepath.Join(t.TempDir(), "mb1.png")
	code, stdout1, stderr := clitest1.RunCapture(t, "render", spinScene, "-anim", spinCut, "-t", "0.1", "-fps", "12", "-size", "64x36", "-motion-blur", "1", "-device", "cpu", "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mb1: exit %d, stderr=%s", code, stderr)
	}
	var doc1 climesh.RenderResult
	clitest1.DecodeOne(t, stdout1, &doc1)
	if doc1.MotionBlur != 0 {
		t.Errorf("mb1 MotionBlur = %d, want 0 (omitted)", doc1.MotionBlur)
	}

	out8 := filepath.Join(t.TempDir(), "mb8.png")
	code, stdout8, stderr := clitest1.RunCapture(t, "render", spinScene, "-anim", spinCut, "-t", "0.1", "-fps", "12", "-size", "64x36", "-motion-blur", "8", "-shutter", "1.0", "-device", "cpu", "-o", out8, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mb8: exit %d, stderr=%s", code, stderr)
	}
	var doc8 climesh.RenderResult
	clitest1.DecodeOne(t, stdout8, &doc8)
	if doc8.MotionBlur != 8 || doc8.Shutter != 1.0 {
		t.Errorf("mb8 result = (%d, %v), want (8, 1.0)", doc8.MotionBlur, doc8.Shutter)
	}
	if doc8.PixelSHA256 == doc1.PixelSHA256 {
		t.Error("spinning crate with -motion-blur 8 matched -motion-blur 1; expected visible motion smear")
	}

	// Determinism check across two runs.
	out8b := filepath.Join(t.TempDir(), "mb8b.png")
	code, stdout8b, stderr := clitest1.RunCapture(t, "render", spinScene, "-anim", spinCut, "-t", "0.1", "-fps", "12", "-size", "64x36", "-motion-blur", "8", "-shutter", "1.0", "-device", "cpu", "-o", out8b, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mb8b: exit %d, stderr=%s", code, stderr)
	}
	var doc8b climesh.RenderResult
	clitest1.DecodeOne(t, stdout8b, &doc8b)
	if doc8.PixelSHA256 != doc8b.PixelSHA256 {
		t.Errorf("motion blur not deterministic: %s != %s", doc8.PixelSHA256, doc8b.PixelSHA256)
	}

	// Golden check on the smeared frame.
	f8, err := os.Open(out8)
	if err != nil {
		t.Fatal(err)
	}
	img8, err := png.Decode(f8)
	_ = f8.Close()
	if err != nil {
		t.Fatal(err)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "motion-blur.png"), img8, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})

	// Frames with -motion-blur records motionBlur and shutter in manifest.json.
	fdir := t.TempDir()
	code, _, stderr = clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-fps", "8", "-size", "32x18", "-motion-blur", "4", "-shutter", "0.75", "-device", "cpu", "-o", fdir)
	if code != clicore.ExitOK {
		t.Fatalf("frames mb: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.MotionBlur != 4 || man.Shutter != 0.75 {
		t.Errorf("manifest motionBlur/shutter = (%d, %v), want (4, 0.75)", man.MotionBlur, man.Shutter)
	}

	// Static scene under -anim: -motion-blur 8 matches -motion-blur 1 pixel-for-pixel.
	staticDir := t.TempDir()
	staticScene := filepath.Join(staticDir, "s.scene.yaml")
	staticAnim := filepath.Join(staticDir, "still.animation.yaml")
	staticCut := filepath.Join(staticDir, "still.cutscene.yaml")
	clitest2.WriteFile(t, staticScene, `version: 4
name: Static
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 3
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 4
        rotX: -0.9
        light:
          kind: directional
      - id: box
        mesh: box
`)
	clitest2.WriteFile(t, staticAnim, `type: animation
version: 1
length: 1
tracks:
  - property: x
    keys: [{time: 0, value: 0}, {time: 1, value: 0}]
`)
	clitest2.WriteFile(t, staticCut, `version: 2
kind: timeline
scene: s.scene.yaml
length: 500ms
tracks:
  - id: hold
    kind: animation
    target: box
    clips:
      - start: 0s
        duration: 500ms
        animation: still.animation.yaml
`)
	outS1 := filepath.Join(t.TempDir(), "s1.png")
	outS8 := filepath.Join(t.TempDir(), "s8.png")
	code, st1, stderr := clitest1.RunCapture(t, "render", staticScene, "-anim", staticCut, "-t", "0.25", "-fps", "10", "-size", "32x18", "-motion-blur", "1", "-device", "cpu", "-o", outS1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("static mb1: exit %d, stderr=%s", code, stderr)
	}
	code, st8, stderr := clitest1.RunCapture(t, "render", staticScene, "-anim", staticCut, "-t", "0.25", "-fps", "10", "-size", "32x18", "-motion-blur", "8", "-device", "cpu", "-o", outS8, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("static mb8: exit %d, stderr=%s", code, stderr)
	}
	var ds1, ds8 climesh.RenderResult
	clitest1.DecodeOne(t, st1, &ds1)
	clitest1.DecodeOne(t, st8, &ds8)
	if ds1.PixelSHA256 != ds8.PixelSHA256 {
		t.Errorf("static scene mb8 (%s) != mb1 (%s)", ds8.PixelSHA256, ds1.PixelSHA256)
	}

	// Moving camera track blurs a static object and reports cameraTrack at frame time t.
	panCut := filepath.Join(staticDir, "pan.cutscene.yaml")
	clitest2.WriteFile(t, panCut, `version: 2
kind: timeline
scene: s.scene.yaml
length: 500ms
tracks:
  - id: pan_cam
    kind: camera
    clips:
      - start: 0s
        duration: 500ms
        action: move
        fov: 50
        fromPos: [-1.5, 1, 3]
        toPos: [1.5, 1, 3]
        fromLookAt: [0, 0, 0]
        toLookAt: [0, 0, 0]
`)
	outP1 := filepath.Join(t.TempDir(), "p1.png")
	outP6 := filepath.Join(t.TempDir(), "p6.png")
	code, sp1, stderr := clitest1.RunCapture(t, "render", staticScene, "-anim", panCut, "-t", "0.25", "-fps", "6", "-size", "32x18", "-motion-blur", "1", "-device", "cpu", "-o", outP1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pan mb1: exit %d, stderr=%s", code, stderr)
	}
	code, sp6, stderr := clitest1.RunCapture(t, "render", staticScene, "-anim", panCut, "-t", "0.25", "-fps", "6", "-size", "32x18", "-motion-blur", "6", "-shutter", "1.0", "-device", "cpu", "-o", outP6, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pan mb6: exit %d, stderr=%s", code, stderr)
	}
	var dp1, dp6 climesh.RenderResult
	clitest1.DecodeOne(t, sp1, &dp1)
	clitest1.DecodeOne(t, sp6, &dp6)
	if dp1.PixelSHA256 == dp6.PixelSHA256 {
		t.Error("panning camera with -motion-blur 6 matched -motion-blur 1; expected camera motion blur")
	}
	if dp6.CameraTrack != "pan_cam" {
		t.Errorf("cameraTrack = %q, want pan_cam", dp6.CameraTrack)
	}
}

// TestPanoramaCLI covers #24: flag validation, ortho error, explicit-FOV warning, deterministic render & frames, and manifest/JSON recording.
func TestPanoramaCLI(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "pano.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Pano
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        camera:
          fov: 60
          current: true
      - id: sun
        "y": 4
        rotX: -0.9
        light:
          kind: directional
      - id: box
        "y": 1
        posZ: -3
        mesh: box
`)
	// Validation errors.
	for _, args := range [][]string{
		{"render", scenePath, "-panorama", "cube", "-size", "64x32", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", scenePath, "-panorama", "equirect", "-size", "64x36", "-o", filepath.Join(t.TempDir(), "a.png")},
	} {
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (stderr=%s)", args, code, stderr)
		}
	}

	// Explicit fov emits panorama-fov-ignored warning and renders deterministically.
	out1 := filepath.Join(t.TempDir(), "p1.png")
	out2 := filepath.Join(t.TempDir(), "p2.png")
	code, stdout1, stderr := clitest1.RunCapture(t, "render", scenePath, "-panorama", "equirect", "-size", "64x32", "-device", "cpu", "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pano render: exit %d, stderr=%s", code, stderr)
	}
	var doc1 climesh.RenderResult
	clitest1.DecodeOne(t, stdout1, &doc1)
	if doc1.Panorama != "equirect" {
		t.Errorf("doc1.Panorama = %q, want equirect", doc1.Panorama)
	}
	if !clitest2.HasDiagCode(doc1.Diagnostics, diag.CodePanoramaFOVIgnored) {
		t.Errorf("expected %s warning, got %+v", diag.CodePanoramaFOVIgnored, doc1.Diagnostics)
	}
	code, stdout2, _ := clitest1.RunCapture(t, "render", scenePath, "-panorama", "equirect", "-size", "64x32", "-device", "cpu", "-o", out2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pano render 2: exit %d", code)
	}
	var doc2 climesh.RenderResult
	clitest1.DecodeOne(t, stdout2, &doc2)
	if doc1.PixelSHA256 != doc2.PixelSHA256 {
		t.Errorf("panorama not deterministic: %s != %s", doc1.PixelSHA256, doc2.PixelSHA256)
	}

	// Orthographic camera fails with panorama-ortho error and writes no output file.
	orthoScene := filepath.Join(dir, "ortho.scene.yaml")
	clitest2.WriteFile(t, orthoScene, `version: 4
name: Ortho
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 3
        camera:
          projection: orthographic
          orthoHeight: 4
          current: true
      - id: box
        mesh: box
`)
	orthoOut := filepath.Join(t.TempDir(), "ortho.png")
	code, stdoutO, _ := clitest1.RunCapture(t, "render", orthoScene, "-panorama", "equirect", "-size", "64x32", "-device", "cpu", "-o", orthoOut, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("ortho panorama exit %d, want ExitFailed", code)
	}
	var docO climesh.RenderResult
	clitest1.DecodeOne(t, stdoutO, &docO)
	if !clitest2.HasDiagCode(docO.Diagnostics, diag.CodePanoramaOrtho) {
		t.Errorf("expected %s error, got %+v", diag.CodePanoramaOrtho, docO.Diagnostics)
	}
	if _, err := os.Stat(orthoOut); !os.IsNotExist(err) {
		t.Error("ortho panorama must not write output image")
	}

	// frames -anim -panorama equirect records panorama in manifest.json.
	fdir := t.TempDir()
	code, _, stderr = clitest1.RunCapture(t, "frames", filepath.Join("testdata", "spin.scene.yaml"), "-anim", filepath.Join("testdata", "spin.cutscene.yaml"), "-fps", "4", "-size", "64x32", "-panorama", "equirect", "-device", "cpu", "-o", fdir)
	if code != clicore.ExitOK {
		t.Fatalf("frames panorama: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.Panorama != "equirect" || man.Frames == 0 {
		t.Errorf("frames panorama manifest = %+v", man)
	}
}

// TestRenderFlagsCLI covers CLI surfaces for #18 (-fog-shadow-samples), #19 (-transparent), #22 (-fxaa), and #25 (-format png16).
func TestRenderFlagsCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")

	// #18: -fog-shadow-samples out of range and absent from check.
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-fog-shadow-samples", "-1", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage {
		t.Errorf("-fog-shadow-samples -1: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-fog-shadow-samples", "9", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage {
		t.Errorf("-fog-shadow-samples 9: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "check", spinScene, "-fog-shadow-samples", "4"); code != clicore.ExitUsage {
		t.Errorf("check -fog-shadow-samples: exit %d, want ExitUsage", code)
	}

	// #22: -fxaa invalid refused, on/off recorded in JSON.
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-fxaa", "yes", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage {
		t.Errorf("-fxaa yes: exit %d, want ExitUsage", code)
	}
	outFX := filepath.Join(t.TempDir(), "fx.png")
	code, stdoutFX, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-fxaa", "on", "-fog-shadow-samples", "6", "-transparent", "-device", "cpu", "-o", outFX, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render fx+transparent: exit %d, stderr=%s", code, stderr)
	}
	var docFX climesh.RenderResult
	clitest1.DecodeOne(t, stdoutFX, &docFX)
	if !docFX.FXAA || docFX.FogShadowSamples != 6 || !docFX.Transparent {
		t.Errorf("docFX = %+v, want FXAA=true FogShadowSamples=6 Transparent=true", docFX)
	}

	// #19: -transparent refused with -gif and -mp4, and on fog-volume scenes.
	if code, _, stderr := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-transparent", "-gif", "-o", t.TempDir()); code != clicore.ExitUsage || !strings.Contains(stderr, "-transparent") {
		t.Errorf("frames -transparent -gif: exit %d, stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-transparent", "-mp4", "-o", t.TempDir()); code != clicore.ExitUsage || !strings.Contains(stderr, "-transparent") {
		t.Errorf("frames -transparent -mp4: exit %d, stderr=%s", code, stderr)
	}
	fogDir := t.TempDir()
	fogScene := filepath.Join(fogDir, "fog.scene.yaml")
	clitest2.WriteFile(t, fogScene, `version: 4
name: Fog
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 3
        camera:
          fov: 50
          current: true
      - id: fog
        "y": 1
        scaleX: 2
        scaleY: 2
        scaleZ: 2
        fogVolume:
          shape: box
          density: 0.5
`)
	if code, _, stderr := clitest1.RunCapture(t, "render", fogScene, "-transparent", "-size", "16x9", "-o", filepath.Join(t.TempDir(), "f.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "fog") {
		t.Errorf("render fog -transparent: exit %d, stderr=%s", code, stderr)
	}

	// #25: frames -format png16 -gif writes 16-bit PNGs and GIF, recording format: png16 in manifest.json.
	p16dir := t.TempDir()
	code, _, stderr = clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-fps", "4", "-size", "32x18", "-format", "png16", "-gif", "-device", "cpu", "-o", p16dir)
	if code != clicore.ExitOK {
		t.Fatalf("frames png16 -gif: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(p16dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.Format != "png16" || man.GIF == "" {
		t.Errorf("manifest png16 = %+v", man)
	}
}
