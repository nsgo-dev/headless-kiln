package clitests7

import (
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestMotionPathCLI covers #26: flag validation, pedal example determinism & golden, loop vs non-loop closing segment, moving camera projection parity with WorldToScreen, behind-camera safety, -ss line-width parity, and JSON/manifest fields.
func TestMotionPathCLI(t *testing.T) {
	pedalScene := filepath.Join("..", "anim", "animconstraints", "testdata", "sweep.scene.yaml")
	pedalCut := filepath.Join("..", "anim", "animconstraints", "testdata", "sweep.cutscene.yaml")

	// Validation: without -anim, unknown object id, and with -panorama.
	if code, _, stderr := clitest1.RunCapture(t, "render", pedalScene, "-motion-path", "pedal_r_foot", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "-anim") {
		t.Errorf("without -anim: exit %d, stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "render", pedalScene, "-anim", pedalCut, "-motion-path", "no_such_id", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "no_such_id") {
		t.Errorf("unknown id: exit %d, stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "render", pedalScene, "-anim", pedalCut, "-motion-path", "pedal_r_foot", "-panorama", "equirect", "-size", "64x32", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "-panorama") {
		t.Errorf("with -panorama: exit %d, stderr=%s", code, stderr)
	}

	// Pedal example at 240x135 with -motion-path pedal_r_foot: deterministic pixelSha256 across two runs, differs from plain render, records motionPath in JSON.
	outPlain := filepath.Join(t.TempDir(), "plain.png")
	outPath1 := filepath.Join(t.TempDir(), "path1.png")
	outPath2 := filepath.Join(t.TempDir(), "path2.png")
	code, stPlain, stderr := clitest1.RunCapture(t, "render", pedalScene, "-anim", pedalCut, "-loop", "-frame", "7", "-size", "240x135", "-device", "cpu", "-o", outPlain, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pedal plain: exit %d, stderr=%s", code, stderr)
	}
	code, stPath1, stderr := clitest1.RunCapture(t, "render", pedalScene, "-anim", pedalCut, "-loop", "-frame", "7", "-motion-path", "pedal_r_foot", "-size", "240x135", "-device", "cpu", "-o", outPath1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pedal path1: exit %d, stderr=%s", code, stderr)
	}
	code, stPath2, stderr := clitest1.RunCapture(t, "render", pedalScene, "-anim", pedalCut, "-loop", "-frame", "7", "-motion-path", "pedal_r_foot", "-size", "240x135", "-device", "cpu", "-o", outPath2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pedal path2: exit %d, stderr=%s", code, stderr)
	}
	var dp, d1, d2 climesh.RenderResult
	clitest1.DecodeOne(t, stPlain, &dp)
	clitest1.DecodeOne(t, stPath1, &d1)
	clitest1.DecodeOne(t, stPath2, &d2)
	if !slices.Equal(d1.MotionPath, []string{"pedal_r_foot"}) {
		t.Errorf("MotionPath = %v, want [pedal_r_foot]", d1.MotionPath)
	}
	if d1.PixelSHA256 == dp.PixelSHA256 {
		t.Error("-motion-path did not change rendered pixels")
	}
	if d1.PixelSHA256 != d2.PixelSHA256 {
		t.Errorf("-motion-path not deterministic: %s != %s", d1.PixelSHA256, d2.PixelSHA256)
	}

	// Tiny golden at 64x36 for cross-arch regression check.
	outGold := filepath.Join(t.TempDir(), "gold.png")
	code, _, stderr = clitest1.RunCapture(t, "render", pedalScene, "-anim", pedalCut, "-loop", "-frame", "7", "-motion-path", "pedal_r_foot", "-size", "64x36", "-device", "cpu", "-o", outGold)
	if code != clicore.ExitOK {
		t.Fatalf("pedal gold: exit %d, stderr=%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "motion-path.png"), clitest2.DecodePNGFile(t, outGold), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})

	// Loop vs non-loop closing segment check on a linear slide from left to right.
	slideDir := t.TempDir()
	slideScene := filepath.Join(slideDir, "slide.scene.yaml")
	slideAnim := filepath.Join(slideDir, "slide.animation.yaml")
	slideCut := filepath.Join(slideDir, "slide.cutscene.yaml")
	clitest2.WriteFile(t, slideScene, `version: 4
name: Slide
layers:
  - name: main
    objects:
      - id: cam
        posZ: 4
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 4
        rotX: -0.8
        light:
          kind: directional
      - id: floor
        "y": -1.4
        scaleX: 6
        scaleZ: 6
        mesh: plane
      - id: mover
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
        mesh: box
`)
	// Moves around 3 sides of a rectangle: bottom-left -> top-left -> top-right -> bottom-right, so the closing bottom edge midpoint (0, -0.8) is far from the 3 open edges and frame 1's label.
	clitest2.WriteFile(t, slideAnim, `type: animation
version: 1
length: 1
tracks:
  - property: x
    keys: [{time: 0, value: -1.2}, {time: 0.25, value: -1.2}, {time: 0.5, value: 1.2}, {time: 0.75, value: 1.2}, {time: 1, value: -1.2}]
  - property: "y"
    keys: [{time: 0, value: -0.8}, {time: 0.25, value: 0.8}, {time: 0.5, value: 0.8}, {time: 0.75, value: -0.8}, {time: 1, value: -0.8}]
`)
	clitest2.WriteFile(t, slideCut, `version: 2
kind: timeline
scene: slide.scene.yaml
length: 1s
tracks:
  - id: move
    kind: animation
    target: mover
    clips:
      - start: 0s
        duration: 1s
        animation: slide.animation.yaml
`)
	// At fps=4 on 1s: frames 1..4 are at t=0, 0.25, 0.5, 0.75.
	outOpen := filepath.Join(t.TempDir(), "open.png")
	outClosed := filepath.Join(t.TempDir(), "closed.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", slideScene, "-anim", slideCut, "-fps", "4", "-frame", "2", "-motion-path", "mover", "-size", "120x90", "-device", "cpu", "-o", outOpen); code != clicore.ExitOK {
		t.Fatalf("slide open: exit %d, stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "render", slideScene, "-anim", slideCut, "-fps", "4", "-loop", "-frame", "2", "-motion-path", "mover", "-size", "120x90", "-device", "cpu", "-o", outClosed); code != clicore.ExitOK {
		t.Fatalf("slide closed: exit %d, stderr=%s", code, stderr)
	}
	imgOpen := clitest2.DecodePNGFile(t, outOpen)
	imgClosed := clitest2.DecodePNGFile(t, outClosed)
	col0 := mediacore.MotionPathColor(0)
	// Load scene camera to find exact midpoint of closing segment between frame 1 and last frame.
	scSlide, _, err := sceneclothedit1.Load(slideScene, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	clipSlide, _, err := animimport.Load(slideCut, scSlide, animimport.Options{FPS: 4, Loop: true, Aspect: 120.0 / 90.0})
	if err != nil {
		t.Fatal(err)
	}
	an, _ := animimport.Sweep(clipSlide, []string{"mover"})
	pts := an.Tracks["mover"]
	camSlide, _ := scSlide.Built.ActiveCamera(120.0 / 90.0)
	pFirst := math3d.Vec3{X: pts[0][0], Y: pts[0][1], Z: pts[0][2]}
	pLast := math3d.Vec3{X: pts[len(pts)-1][0], Y: pts[len(pts)-1][1], Z: pts[len(pts)-1][2]}
	sFirst, _, _ := camSlide.WorldToScreen(pFirst, 120, 90)
	sLast, _, _ := camSlide.WorldToScreen(pLast, 120, 90)
	midX := int(math.Round(float64((sFirst.X + sLast.X) * 0.5)))
	midY := int(math.Round(float64((sFirst.Y + sLast.Y) * 0.5)))
	if imgOpen.RGBAAt(midX, midY) == col0 {
		t.Errorf("non-loop image drew closing segment at (%d,%d)", midX, midY)
	}
	if imgClosed.RGBAAt(midX, midY) != col0 {
		t.Errorf("loop image missed closing segment at (%d,%d): got %v want %v", midX, midY, imgClosed.RGBAAt(midX, midY), col0)
	}

	// -ss 2 vs -ss 1: identical overlay line width (same count of col0 pixels on the closing segment strip).
	outSS2 := filepath.Join(t.TempDir(), "closed_ss2.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", slideScene, "-anim", slideCut, "-fps", "4", "-loop", "-frame", "2", "-motion-path", "mover", "-size", "120x90", "-ss", "2", "-device", "cpu", "-o", outSS2); code != clicore.ExitOK {
		t.Fatalf("slide ss2: exit %d, stderr=%s", code, stderr)
	}
	imgSS2 := clitest2.DecodePNGFile(t, outSS2)
	countCol := func(im *image.RGBA) int {
		n := 0
		for y := midY - 3; y <= midY+3; y++ {
			for x := midX - 4; x <= midX+4; x++ {
				if im.RGBAAt(x, y) == col0 {
					n++
				}
			}
		}
		return n
	}
	if c1, c2 := countCol(imgClosed), countCol(imgSS2); c1 == 0 || c1 != c2 {
		t.Errorf("overlay thickness changed between -ss 1 (%d px) and -ss 2 (%d px)", c1, c2)
	}

	// Moving cutscene camera: overlay of frame n projects through frame n's camera (compare with WorldToScreen).
	camCut := filepath.Join(slideDir, "cam.cutscene.yaml")
	clitest2.WriteFile(t, camCut, `version: 2
kind: timeline
scene: slide.scene.yaml
length: 500ms
tracks:
  - id: move
    kind: animation
    target: mover
    clips:
      - start: 0s
        duration: 500ms
        animation: slide.animation.yaml
  - id: pan
    kind: camera
    clips:
      - start: 0s
        duration: 500ms
        action: move
        fov: 50
        fromPos: [-1, 0, 4]
        toPos: [1, 0, 4]
        fromLookAt: [0, 0, 0]
        toLookAt: [0, 0, 0]
`)
	fdir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "frames", slideScene, "-anim", camCut, "-fps", "6", "-motion-path", "mover", "-size", "80x60", "-device", "cpu", "-o", fdir); code != clicore.ExitOK {
		t.Fatalf("frames moving cam: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(man.MotionPath, []string{"mover"}) {
		t.Errorf("manifest motionPath = %v, want [mover]", man.MotionPath)
	}
	// Verify frame 3's projected point for frame 2 matches WorldToScreen on frame 3's cutscene camera.
	scCam, _, _ := sceneclothedit1.Load(slideScene, scenecore2.LoadOptions{})
	clipCam, _, _ := animimport.Load(camCut, scCam, animimport.Options{FPS: 6, Aspect: 80.0 / 60.0})
	anCam, _ := animimport.Sweep(clipCam, []string{"mover"})
	t3 := clipCam.Time(3)
	clipCam.Pose(t3)
	cam3, _ := cliassemble3.CutsceneCamera(clipCam, t3)
	wp2 := anCam.Tracks["mover"][1]
	sc2, _, _ := cam3.WorldToScreen(math3d.Vec3{X: wp2[0], Y: wp2[1], Z: wp2[2]}, 80, 60)
	f3Img := clitest2.DecodePNGFile(t, filepath.Join(fdir, mediaexr.FrameName(3)))
	if got := f3Img.RGBAAt(int(math.Round(float64(sc2.X))), int(math.Round(float64(sc2.Y)))); got != col0 {
		t.Errorf("frame 3 moving-camera projection at (%v,%v) = %v, want %v", sc2.X, sc2.Y, got, col0)
	}

	// Behind-camera object produces no panic and no stray overlay pixels.
	behindAnim := filepath.Join(slideDir, "behind.animation.yaml")
	behindCut := filepath.Join(slideDir, "behind.cutscene.yaml")
	clitest2.WriteFile(t, behindAnim, `type: animation
version: 1
length: 1
tracks:
  - property: posZ
    keys: [{time: 0, value: 6}, {time: 1, value: 8}]
`)
	clitest2.WriteFile(t, behindCut, `version: 2
kind: timeline
scene: slide.scene.yaml
length: 500ms
tracks:
  - id: back
    kind: animation
    target: mover
    clips:
      - start: 0s
        duration: 500ms
        animation: behind.animation.yaml
`)
	outBehind := filepath.Join(t.TempDir(), "behind.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", slideScene, "-anim", behindCut, "-fps", "6", "-frame", "1", "-motion-path", "mover", "-size", "32x18", "-device", "cpu", "-o", outBehind); code != clicore.ExitOK {
		t.Fatalf("behind camera: exit %d, stderr=%s", code, stderr)
	}
	imgBehind := clitest2.DecodePNGFile(t, outBehind)
	for y := range 18 {
		for x := range 32 {
			if imgBehind.RGBAAt(x, y) == col0 {
				t.Fatalf("behind-camera path painted overlay pixel at (%d,%d)", x, y)
			}
		}
	}
}
