package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

const bakeRoomScene = `version: 4
name: Room
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.2
        posZ: 3
        rotX: -0.2
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 3
        rotX: -0.9
        rotY: 0.4
        light:
          kind: directional
          bake: static
      - id: floor
        scaleX: 4
        scaleZ: 4
        mesh: plane
        lightmap:
          static: true
      - id: block
        "y": 0.5
        mesh: box
        lightmap:
          static: true
`

// TestBakeLightmapsEndToEnd covers #17: kiln bake outputs, determinism, -json, bake-no-static, auto-loading sidecar in render/inspect/check, broken sidecar diagnostic, room golden, and emissive area-light golden.
func TestBakeLightmapsEndToEnd(t *testing.T) {
	// Help lists bake flags.
	code, stdout, _ := runCapture(t, "help", "bake")
	if code != ExitOK {
		t.Fatalf("help bake exit %d", code)
	}
	for _, flagName := range []string{"-res", "-texels-per-unit", "-samples", "-bounces", "-padding", "-format", "-directional", "-denoise", "-seed", "-no-probes", "-out", "-json"} {
		if !strings.Contains(stdout, flagName) {
			t.Errorf("help bake missing %s:\n%s", flagName, stdout)
		}
	}

	dir := t.TempDir()
	scenePath := filepath.Join(dir, "room.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(bakeRoomScene), 0o644); err != nil {
		t.Fatal(err)
	}

	// Render before bake.
	outBefore := filepath.Join(t.TempDir(), "before.png")
	code, stdout, stderr := runCapture(t, "render", scenePath, "-size", "64x36", "-device", "cpu", "-o", outBefore, "-json")
	if code != ExitOK {
		t.Fatalf("render before bake: exit %d, stderr=%s", code, stderr)
	}
	var docBefore renderResult
	decodeOne(t, stdout, &docBefore)

	// Bake with fast test parameters (low res + samples for speed, deterministic seed).
	code, stdout, stderr = runCapture(t, "bake", scenePath, "-res", "64", "-texels-per-unit", "4", "-samples", "8", "-bounces", "2", "-seed", "1", "-json")
	if code != ExitOK {
		t.Fatalf("kiln bake: exit %d, stderr=%s, stdout=%s", code, stderr, stdout)
	}
	var bdoc bakeResult
	decodeOne(t, stdout, &bdoc)
	if !bdoc.OK || bdoc.Command != "bake" || bdoc.Stats == nil || bdoc.Stats.Atlases < 1 || bdoc.Stats.Objects < 2 {
		t.Fatalf("bake result = %+v", bdoc)
	}
	if !strings.HasSuffix(bdoc.Sidecar, "room.lightmaps.yaml") {
		t.Errorf("sidecar = %q, want room.lightmaps.yaml", bdoc.Sidecar)
	}
	hasAtlas, hasProbes := false, false
	firstBytes := map[string][]byte{}
	for _, f := range bdoc.Files {
		data, err := os.ReadFile(filepath.FromSlash(f))
		if err != nil {
			t.Fatalf("baked file %s missing: %v", f, err)
		}
		firstBytes[f] = data
		if strings.HasSuffix(f, ".png") {
			hasAtlas = true
		}
		if strings.HasSuffix(f, ".probes.yaml") {
			hasProbes = true
		}
	}
	if !hasAtlas || !hasProbes {
		t.Errorf("baked files = %v: want atlas .png and .probes.yaml", bdoc.Files)
	}

	// Determinism: second run writes byte-identical files.
	code, _, stderr = runCapture(t, "bake", scenePath, "-res", "64", "-texels-per-unit", "4", "-samples", "8", "-bounces", "2", "-seed", "1")
	if code != ExitOK {
		t.Fatalf("second bake: exit %d, stderr=%s", code, stderr)
	}
	for f, want := range firstBytes {
		got, err := os.ReadFile(filepath.FromSlash(f))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("file %s differs between two identical bakes", f)
		}
	}

	// Render after bake: auto-loads room.lightmaps.yaml beside room.scene.yaml without lightmaps: field!
	outAfter := filepath.Join(t.TempDir(), "after.png")
	code, stdout, stderr = runCapture(t, "render", scenePath, "-size", "64x36", "-device", "cpu", "-o", outAfter, "-json")
	if code != ExitOK {
		t.Fatalf("render after bake: exit %d, stderr=%s", code, stderr)
	}
	var docAfter renderResult
	decodeOne(t, stdout, &docAfter)
	if docAfter.PixelSHA256 == docBefore.PixelSHA256 {
		t.Fatal("baked render is identical to unbaked render; sidecar was not loaded")
	}
	imgAfter := readPNG(t, outAfter)
	goldenRoom := filepath.Join("testdata", "golden", "bake-room.png")
	if *update {
		if err := gametest.WritePNG(goldenRoom, imgAfter); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, goldenRoom, imgAfter, pixelTolerance)

	// kiln inspect reports loaded lightmaps and probe grid.
	code, stdout, stderr = runCapture(t, "inspect", scenePath, "-json")
	if code != ExitOK {
		t.Fatalf("inspect baked: exit %d, stderr=%s", code, stderr)
	}
	var idoc inspectResult
	decodeOne(t, stdout, &idoc)
	if idoc.Lightmaps == nil || idoc.Lightmaps.Atlases < 1 || !idoc.Lightmaps.ProbeGrid {
		t.Fatalf("inspect lightmaps = %+v, want atlases>=1 and probeGrid=true", idoc.Lightmaps)
	}
	if !slices.Contains(idoc.Lightmaps.LightmappedObjects, "floor") || !slices.Contains(idoc.Lightmaps.LightmappedObjects, "block") {
		t.Errorf("lightmappedObjects = %v, want floor and block", idoc.Lightmaps.LightmappedObjects)
	}

	// kiln check also loads the sidecar cleanly.
	code, _, stderr = runCapture(t, "check", scenePath)
	if code != ExitOK {
		t.Fatalf("check baked: exit %d, stderr=%s", code, stderr)
	}

	// -no-probes skips probe grid.
	dirNoProbe := t.TempDir()
	sceneNoProbe := filepath.Join(dirNoProbe, "room.scene.yaml")
	if err := os.WriteFile(sceneNoProbe, []byte(bakeRoomScene), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCapture(t, "bake", sceneNoProbe, "-res", "64", "-texels-per-unit", "4", "-samples", "4", "-no-probes", "-json")
	if code != ExitOK {
		t.Fatalf("bake -no-probes: exit %d, stderr=%s", code, stderr)
	}
	var bnp bakeResult
	decodeOne(t, stdout, &bnp)
	for _, f := range bnp.Files {
		if strings.HasSuffix(f, ".probes.yaml") {
			t.Errorf("-no-probes still wrote %s", f)
		}
	}

	// Malformed sidecar is reported as an error diagnostic when loading.
	if err := os.WriteFile(filepath.Join(dir, "room.lightmaps.yaml"), []byte("version: [broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = runCapture(t, "check", scenePath, "-json")
	var cdoc checkResult
	decodeOne(t, stdout, &cdoc)
	if code != ExitFailed || cdoc.OK || !diag.HasErrors(cdoc.Diagnostics) {
		t.Errorf("malformed sidecar: exit %d, ok %v, diags=%+v", code, cdoc.OK, cdoc.Diagnostics)
	}

	// Scene with no lightmap.static: true fails with bake-no-static and a fix naming lightmap: {static: true}.
	noStatic := filepath.Join(t.TempDir(), "nostatic.scene.yaml")
	if err := os.WriteFile(noStatic, []byte(strings.ReplaceAll(bakeRoomScene, "static: true", "static: false")), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = runCapture(t, "bake", noStatic, "-json")
	var bfail bakeResult
	decodeOne(t, stdout, &bfail)
	if code != ExitFailed || bfail.OK {
		t.Fatalf("no-static bake: exit %d, ok %v", code, bfail.OK)
	}
	foundNoStatic := false
	for _, d := range bfail.Diagnostics {
		if d.Code == diag.CodeBakeNoStatic && strings.Contains(d.Fix, "lightmap: {static: true}") {
			foundNoStatic = true
		}
	}
	if !foundNoStatic {
		t.Errorf("missing %s diagnostic with fix in %+v", diag.CodeBakeNoStatic, bfail.Diagnostics)
	}
}

// TestBakeEmissiveAreaLight covers #17: an emissive panel with no real-time lights lights the floor via baked GI.
func TestBakeEmissiveAreaLight(t *testing.T) {
	dir := t.TempDir()
	matDir := filepath.Join(dir, "materials")
	if err := os.MkdirAll(matDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(matDir, "panel.material.yaml"), []byte("type: material\nversion: 1\nbaseColor: '#ffffff'\nemissive: '#ffd8a0'\nroughness: 0.9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(matDir, "matte.material.yaml"), []byte("type: material\nversion: 1\nbaseColor: '#cccccc'\nroughness: 0.9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	emissiveScene := `version: 4
name: EmissiveArea
environment:
  ambientIntensity: 0
  tonemapping: aces
  exposure: 1
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.2
        posZ: 3.5
        rotX: -0.25
        camera:
          fov: 50
          current: true
      - id: floor
        scaleX: 4
        scaleZ: 4
        mesh: plane
        material: materials/matte.material.yaml
        lightmap:
          static: true
      - id: panel
        "y": 1.5
        scaleX: 1.5
        scaleY: 0.1
        scaleZ: 1.5
        mesh: box
        material: materials/panel.material.yaml
        lightmap:
          static: true
`
	scenePath := filepath.Join(dir, "emissive.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(emissiveScene), 0o644); err != nil {
		t.Fatal(err)
	}

	outBefore := filepath.Join(t.TempDir(), "before.png")
	code, _, stderr := runCapture(t, "render", scenePath, "-size", "64x36", "-device", "cpu", "-o", outBefore)
	if code != ExitOK {
		t.Fatalf("render before: %s", stderr)
	}
	imgBefore := readPNG(t, outBefore)

	code, _, stderr = runCapture(t, "bake", scenePath, "-res", "64", "-texels-per-unit", "4", "-samples", "16", "-bounces", "2", "-seed", "1")
	if code != ExitOK {
		t.Fatalf("bake emissive: %s", stderr)
	}

	outAfter := filepath.Join(t.TempDir(), "after.png")
	code, _, stderr = runCapture(t, "render", scenePath, "-size", "64x36", "-device", "cpu", "-o", outAfter)
	if code != ExitOK {
		t.Fatalf("render after: %s", stderr)
	}
	imgAfter := readPNG(t, outAfter)

	// Floor pixels in lower half must be brighter after baking the emissive panel.
	var sumBefore, sumAfter int
	for y := 22; y < 34; y++ {
		for x := 20; x < 44; x++ {
			b, a := imgBefore.RGBAAt(x, y), imgAfter.RGBAAt(x, y)
			sumBefore += int(b.R) + int(b.G) + int(b.B)
			sumAfter += int(a.R) + int(a.G) + int(a.B)
		}
	}
	if sumAfter <= sumBefore {
		t.Errorf("emissive area light did not brighten floor: before=%d after=%d", sumBefore, sumAfter)
	}
	goldenPath := filepath.Join("testdata", "golden", "bake-emissive.png")
	if *update {
		if err := gametest.WritePNG(goldenPath, imgAfter); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, goldenPath, imgAfter, pixelTolerance)
}
