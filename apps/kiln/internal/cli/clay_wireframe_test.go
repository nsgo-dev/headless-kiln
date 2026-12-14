package cli

import (
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
)

func TestClayAndWireframeCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")

	// Validation.
	if code, _, _ := runCapture(t, "render", spinScene, "-wireframe-color", "#00ff00", "-o", filepath.Join(t.TempDir(), "a.png")); code != ExitUsage {
		t.Errorf("-wireframe-color without -wireframe: exit %d, want ExitUsage", code)
	}
	if code, _, _ := runCapture(t, "render", spinScene, "-wireframe-quads", "-o", filepath.Join(t.TempDir(), "a.png")); code != ExitUsage {
		t.Errorf("-wireframe-quads without -wireframe: exit %d, want ExitUsage", code)
	}
	if code, _, _ := runCapture(t, "render", spinScene, "-wireframe", "-wireframe-color", "nope", "-o", filepath.Join(t.TempDir(), "a.png")); code != ExitUsage {
		t.Errorf("bad -wireframe-color: exit %d, want ExitUsage", code)
	}

	// Clay removes red colour from crate while keeping lighting & shadows.
	outLit := filepath.Join(t.TempDir(), "lit.png")
	outClay := filepath.Join(t.TempDir(), "clay.png")
	outClayWire := filepath.Join(t.TempDir(), "clay_wire.png")
	if code, _, stderr := runCapture(t, "render", spinScene, "-size", "64x36", "-device", "cpu", "-o", outLit); code != ExitOK {
		t.Fatalf("lit: exit %d, stderr=%s", code, stderr)
	}
	code, stClay, stderr := runCapture(t, "render", spinScene, "-size", "64x36", "-shading", "clay", "-device", "cpu", "-o", outClay, "-json")
	if code != ExitOK {
		t.Fatalf("clay: exit %d, stderr=%s", code, stderr)
	}
	var dClay renderResult
	decodeOne(t, stClay, &dClay)
	if dClay.Shading != "clay" {
		t.Errorf("dClay.Shading = %q, want clay", dClay.Shading)
	}
	imgLit := decodePNGFile(t, outLit)
	imgClay := decodePNGFile(t, outClay)
	// Red crate in lit has strong R-B chroma; in clay every scene pixel on the crate should be near-neutral.
	maxRedChromaLit, maxRedChromaClay := 0, 0
	for y := 10; y < 30; y++ {
		for x := 25; x < 55; x++ {
			cl := imgLit.RGBAAt(x, y)
			cc := imgClay.RGBAAt(x, y)
			if d := int(cl.R) - int(cl.B); d > maxRedChromaLit {
				maxRedChromaLit = d
			}
			if d := int(cc.R) - int(cc.B); d > maxRedChromaClay {
				maxRedChromaClay = d
			}
		}
	}
	if maxRedChromaLit < 40 {
		t.Errorf("expected red crate chroma in lit >= 40, got %d", maxRedChromaLit)
	}
	if maxRedChromaClay > 25 {
		t.Errorf("clay render still had high red chroma %d (want neutral grey)", maxRedChromaClay)
	}

	// Clay + wireframe with custom colour paints crisp wireframe pixels and matches golden.
	code, stCW, stderr := runCapture(t, "render", spinScene, "-size", "64x36", "-shading", "clay", "-wireframe", "-wireframe-color", "#00ff88", "-device", "cpu", "-o", outClayWire, "-json")
	if code != ExitOK {
		t.Fatalf("clay+wireframe: exit %d, stderr=%s", code, stderr)
	}
	var dCW renderResult
	decodeOne(t, stCW, &dCW)
	if !dCW.Wireframe || dCW.Shading != "clay" {
		t.Errorf("dCW = %+v", dCW)
	}
	imgCW := decodePNGFile(t, outClayWire)
	wantWire := color.RGBA{R: 0, G: 255, B: 136, A: 255}
	wirePx := 0
	for y := range 36 {
		for x := range 64 {
			if imgCW.RGBAAt(x, y) == wantWire {
				wirePx++
			}
		}
	}
	if wirePx < 20 {
		t.Errorf("wireframe painted only %d pixels, want >= 20", wirePx)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "clay-wireframe.png"), imgCW, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})

	// Depth-test check: a small box completely behind a large front wall must NOT bleed wireframe edges onto the wall center.
	dir := t.TempDir()
	occScene := filepath.Join(dir, "occ.scene.yaml")
	writeFile(t, occScene, `version: 4
name: Occlusion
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
        rotX: -0.6
        light:
          kind: directional
      - id: wall
        posZ: 1.5
        scaleX: 4
        scaleY: 4
        scaleZ: 0.1
        mesh: box
      - id: hidden
        posZ: -1.5
        scaleX: 0.6
        scaleY: 0.6
        scaleZ: 0.6
        mesh: sphere
`)
	outOcc := filepath.Join(t.TempDir(), "occ.png")
	if code, _, stderr := runCapture(t, "render", occScene, "-size", "64x64", "-wireframe", "-wireframe-color", "#ff00ff", "-device", "cpu", "-o", outOcc); code != ExitOK {
		t.Fatalf("occ wireframe: exit %d, stderr=%s", code, stderr)
	}
	imgOcc := decodePNGFile(t, outOcc)
	mag := color.RGBA{R: 255, G: 0, B: 255, A: 255}
	// The front wall has only 2 triangles (one diagonal across the center); a sphere behind it would fill the entire central region with hundreds of edges if depth testing were broken.
	centerWire := 0
	for y := 22; y <= 42; y++ {
		for x := 22; x <= 42; x++ {
			if imgOcc.RGBAAt(x, y) == mag {
				centerWire++
			}
		}
	}
	// Wall's single diagonal crosses a 21x21 box in at most ~25 pixels; an unoccluded sphere would exceed 120 pixels.
	if centerWire > 40 {
		t.Errorf("hidden sphere edges bled through front wall (%d center pixels painted, want <= 40)", centerWire)
	}

	// With -wireframe-quads, the front wall's interior diagonal is hidden so the central 21x21 box has 0 wireframe pixels.
	outOccQuads := filepath.Join(t.TempDir(), "occ_quads.png")
	if code, _, stderr := runCapture(t, "render", occScene, "-size", "64x64", "-wireframe", "-wireframe-quads", "-wireframe-color", "#ff00ff", "-device", "cpu", "-o", outOccQuads); code != ExitOK {
		t.Fatalf("occ wireframe-quads: exit %d, stderr=%s", code, stderr)
	}
	imgOccQ := decodePNGFile(t, outOccQuads)
	centerQuadWire := 0
	for y := 22; y <= 42; y++ {
		for x := 22; x <= 42; x++ {
			if imgOccQ.RGBAAt(x, y) == mag {
				centerQuadWire++
			}
		}
	}
	if centerQuadWire != 0 {
		t.Errorf("-wireframe-quads drew %d center pixels on front wall, want 0 (diagonal should be hidden)", centerQuadWire)
	}
}
