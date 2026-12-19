package clitests11

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestStudioLightingCLI(t *testing.T) {
	dir := t.TempDir()
	// Scene with NO lights and NO environment section.
	darkScene := filepath.Join(dir, "dark.scene.yaml")
	sceneYAML := `version: 4
name: DarkBox
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.4
        posZ: 3.0
        rotX: -0.35
        camera:
          fov: 45
          current: true
      - id: cube
        mesh: box
`
	if err := os.WriteFile(darkScene, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	outDark := filepath.Join(dir, "dark.png")
	outStudio := filepath.Join(dir, "studio.png")

	code, _, stderr := clitest1.RunCapture(t, "render", darkScene, "-size", "32x18", "-o", outDark, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("dark render: exit %d, stderr=%s", code, stderr)
	}
	code, _, stderr = clitest1.RunCapture(t, "render", darkScene, "-size", "32x18", "-studio", "-o", outStudio, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("studio render: exit %d, stderr=%s", code, stderr)
	}

	avgRGB := func(path string) float64 {
		im := clitest2.DecodePNGFile(t, path)
		var sum float64
		n := im.Bounds().Dx() * im.Bounds().Dy()
		for y := range im.Bounds().Dy() {
			for x := range im.Bounds().Dx() {
				c := im.RGBAAt(x, y)
				sum += float64(c.R) + float64(c.G) + float64(c.B)
			}
		}
		return sum / float64(n*3)
	}
	darkMean := avgRGB(outDark)
	studioMean := avgRGB(outStudio)
	if studioMean <= darkMean+10 {
		t.Errorf("expected -studio lighting to significantly brighten unlit scene: dark=%.2f studio=%.2f", darkMean, studioMean)
	}

	// Verify views -studio works cleanly too.
	viewsOut := filepath.Join(dir, "views.png")
	code, _, stderr = clitest1.RunCapture(t, "views", darkScene, "-size", "24x18", "-views", "front,iso", "-studio", "-o", viewsOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("views -studio: exit %d, stderr=%s", code, stderr)
	}
}

func TestMultiLayerEXRPassesCLI(t *testing.T) {
	dir := t.TempDir()
	// Bright scene so beauty linear HDR exceeds 1.0.
	brightScene := filepath.Join(dir, "bright.scene.yaml")
	sceneYAML := `version: 4
name: Bright
environment:
  ambientIntensity: 0.4
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.2
        posZ: 3.0
        rotX: -0.3
        camera:
          fov: 45
          current: true
      - id: sun
        "y": 5
        rotX: -0.7
        rotY: 0.5
        light:
          kind: directional
          intensity: 10
      - id: cube
        mesh: box
`
	if err := os.WriteFile(brightScene, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	outEXR := filepath.Join(dir, "shot.exr")
	code, stdout, stderr := clitest1.RunCapture(t, "render", brightScene, "-size", "24x16", "-format", "exr", "-passes", "all", "-o", outEXR, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("multilayer exr: exit %d, stderr=%s", code, stderr)
	}
	var doc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.File != outEXR {
		t.Errorf("doc.File=%q, want %q", doc.File, outEXR)
	}
	if len(doc.IDMap) == 0 {
		t.Errorf("expected non-empty idMap for -passes all")
	}
	for _, p := range []string{"beauty", "unlit", "depth", "normal", "id", "ao"} {
		if doc.Passes[p] != outEXR {
			t.Errorf("pass %q mapped to %q, want single file %q", p, doc.Passes[p], outEXR)
		}
	}
	// Ensure no stray sidecar PNGs were created.
	if _, err := os.Stat(filepath.Join(dir, "shot.depth.png")); err == nil {
		t.Errorf("unexpected sidecar PNG shot.depth.png for multi-layer EXR")
	}

	f, err := os.Open(outEXR)
	if err != nil {
		t.Fatalf("open exr: %v", err)
	}
	defer f.Close()
	w, h, chans, err := mediaexr.DecodeMultiLayerEXR(f)
	if err != nil {
		t.Fatalf("DecodeMultiLayerEXR: %v", err)
	}
	if w != 24 || h != 16 {
		t.Fatalf("exr size=%dx%d, want 24x16", w, h)
	}
	wantChans := []string{"R", "G", "B", "A", "depth.Z", "normal.X", "normal.Y", "normal.Z", "unlit.R", "unlit.G", "unlit.B", "id.R", "id.G", "id.B", "ao.Y"}
	for _, name := range wantChans {
		if _, ok := chans[name]; !ok {
			t.Errorf("multi-layer EXR missing channel %q", name)
		}
	}
	// Verify beauty channels preserve unclamped HDR radiance > 1.0.
	var maxR float32
	for _, v := range chans["R"] {
		if v > maxR {
			maxR = v
		}
	}
	if maxR <= 1.0 {
		t.Errorf("expected unclamped HDR beauty R > 1.0, got max %.3f", maxR)
	}
}

func TestInspectTopologyCLI(t *testing.T) {
	dir := t.TempDir()
	topoScene := filepath.Join(dir, "topo.scene.yaml")
	sceneYAML := `version: 4
name: Topo
layers:
  - name: main
    objects:
      - id: cam
        "y": 2
        posZ: 5
        camera:
          fov: 45
          current: true
      - id: unit_box
        mesh: box
      - id: open_plane
        x: 3
        scaleX: 2
        scaleZ: 2
        mesh: plane
      - id: inverted_box
        x: -3
        scaleX: -1
        mesh: box
`
	if err := os.WriteFile(topoScene, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := clitest1.RunCapture(t, "inspect", topoScene, "-topology", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect -topology: exit %d, stderr=%s", code, stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	if len(doc.Topology) != 3 {
		t.Fatalf("expected 3 topology entries, got %d: %+v", len(doc.Topology), doc.Topology)
	}

	box := doc.Topology["unit_box"]
	if !box.Watertight || box.InvertedWinding || box.BoundaryEdges != 0 || box.NonManifoldEdges != 0 {
		t.Errorf("unit_box topology wrong: %+v", box)
	}
	if box.GameTopology == nil || box.GameTopology.Quads != 6 || box.GameTopology.QuadRatio != 1 || box.GameTopology.ACMR <= 0 {
		t.Errorf("unit_box gameTopology wrong: %+v", box.GameTopology)
	}
	if math.Abs(box.SurfaceArea-6.0) > 1e-2 || math.Abs(box.Volume-1.0) > 1e-2 {
		t.Errorf("unit_box area/volume wrong: area=%g vol=%g (want 6, 1)", box.SurfaceArea, box.Volume)
	}

	plane := doc.Topology["open_plane"]
	if plane.Watertight || plane.BoundaryEdges != 4 {
		t.Errorf("open_plane topology wrong: %+v", plane)
	}
	if math.Abs(plane.SurfaceArea-4.0) > 1e-2 {
		t.Errorf("open_plane area=%g, want 4", plane.SurfaceArea)
	}

	inv := doc.Topology["inverted_box"]
	if !inv.Watertight || !inv.InvertedWinding || math.Abs(inv.Volume+1.0) > 1e-2 {
		t.Errorf("inverted_box topology wrong: %+v", inv)
	}
}

func TestAllCamerasAndBatchCLI(t *testing.T) {
	spinScene, err := filepath.Abs(filepath.Join("testdata", "spin.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	spinAnim, err := filepath.Abs(filepath.Join("testdata", "spin.cutscene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	// Validation: -all-cameras excludes -camera and -view.
	code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-all-cameras", "-camera", "cam", "-o", filepath.Join(dir, "bad1"))
	if code != clicore.ExitUsage {
		t.Errorf("-all-cameras -camera: want exit %d, got %d", clicore.ExitUsage, code)
	}
	code, _, _ = clitest1.RunCapture(t, "render", spinScene, "-all-cameras", "-view", "iso", "-o", filepath.Join(dir, "bad2"))
	if code != clicore.ExitUsage {
		t.Errorf("-all-cameras -view: want exit %d, got %d", clicore.ExitUsage, code)
	}

	// Two-camera scene where both cameras see the box from different angles.
	twoCamScene := filepath.Join(dir, "two-cam.scene.yaml")
	twoCamYAML := `version: 4
name: TwoCam
environment:
  ambientIntensity: 0.4
layers:
  - name: main
    objects:
      - id: cam_front
        "y": 1.2
        posZ: 3.2
        rotX: -0.35
        camera:
          fov: 45
          current: true
      - id: cam_side
        x: 3.2
        "y": 1.2
        rotY: 1.5708
        rotX: -0.35
        camera:
          fov: 45
      - id: sun
        "y": 5
        rotX: -0.7
        rotY: 0.5
        light:
          kind: directional
      - id: cube
        scaleX: 1.4
        mesh: box
`
	if err := os.WriteFile(twoCamScene, []byte(twoCamYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// Render all cameras in two-cam.scene.yaml (cam_front and cam_side).
	camsDir := filepath.Join(dir, "all-cams")
	code, stAll, stderr := clitest1.RunCapture(t, "render", twoCamScene, "-all-cameras", "-size", "32x18", "-o", camsDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -all-cameras: exit %d, stdout=%s stderr=%s", code, stAll, stderr)
	}
	var allDoc climesh.RenderResult
	clitest1.DecodeOne(t, stAll, &allDoc)
	if len(allDoc.Cameras) != 2 {
		t.Fatalf("expected 2 cameras rendered, got %d: %+v", len(allDoc.Cameras), allDoc.Cameras)
	}
	if allDoc.Cameras[0].PixelSHA256 == allDoc.Cameras[1].PixelSHA256 {
		t.Errorf("expected cam and cam_up to render distinct pixels")
	}
	for _, cr := range allDoc.Cameras {
		if _, err := os.Stat(cr.File); err != nil {
			t.Errorf("missing camera render file %q: %v", cr.File, err)
		}
	}

	// Batch render queue YAML.
	outDir := filepath.Join(dir, "batch-out")
	jobsPath := filepath.Join(dir, "jobs.yaml")
	jobsYAML := fmt.Sprintf(`scene: %s
anim: %s
size: 32x18
fps: 30
jobs:
  - name: hero
    camera: cam
    o: %s
  - name: top_clay
    view: top
    shading: clay
    wireframe: true
    o: %s
  - name: posed_studio
    camera: cam
    frame: 5
    studio: true
    isolate: [crate]
    o: %s
  - name: aov_exr
    camera: cam
    format: exr
    passes: [beauty, depth]
    o: %s
`, spinScene, spinAnim,
		filepath.Join(outDir, "hero.png"),
		filepath.Join(outDir, "top_clay.png"),
		filepath.Join(outDir, "posed_studio.png"),
		filepath.Join(outDir, "aov.exr"),
	)
	if err := os.WriteFile(jobsPath, []byte(jobsYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stBatch, stderr := clitest1.RunCapture(t, "batch", jobsPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("batch: exit %d, stderr=%s", code, stderr)
	}
	var bDoc clidraw.BatchResult
	clitest1.DecodeOne(t, stBatch, &bDoc)
	if !bDoc.OK || len(bDoc.Jobs) != 4 {
		t.Fatalf("batch result unexpected: %+v", bDoc)
	}
	for _, jr := range bDoc.Jobs {
		if jr.Error != "" || jr.PixelSHA256 == "" {
			t.Errorf("job %q failed or empty hash: %+v", jr.Name, jr)
		}
		if _, err := os.Stat(jr.File); err != nil {
			t.Errorf("job %q output missing %q: %v", jr.Name, jr.File, err)
		}
	}
	if bDoc.Jobs[0].PixelSHA256 == bDoc.Jobs[2].PixelSHA256 {
		t.Errorf("expected hero and posed_studio to differ")
	}

	// Verify batch -continue continues past a failed job.
	badJobsPath := filepath.Join(dir, "bad-jobs.yaml")
	badJobsYAML := fmt.Sprintf(`scene: %s
size: 24x16
jobs:
  - name: bad_cam
    camera: nonexistent_cam
    o: %s
  - name: good_iso
    view: iso
    o: %s
`, spinScene, filepath.Join(outDir, "bad.png"), filepath.Join(outDir, "good_iso.png"))
	if err := os.WriteFile(badJobsPath, []byte(badJobsYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stCont, _ := clitest1.RunCapture(t, "batch", "-continue", badJobsPath, "-json")
	if code != clicore.ExitFailed {
		t.Errorf("batch -continue with failing job: want exit %d, got %d", clicore.ExitFailed, code)
	}
	var cDoc clidraw.BatchResult
	clitest1.DecodeOne(t, stCont, &cDoc)
	if len(cDoc.Jobs) != 2 || cDoc.Jobs[0].Error == "" || cDoc.Jobs[1].Error != "" {
		t.Errorf("batch -continue jobs wrong: %+v", cDoc.Jobs)
	}
}
