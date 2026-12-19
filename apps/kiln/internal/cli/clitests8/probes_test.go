package clitests8

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestProbesAutoBakeCacheAndEquivalence covers #16 acceptance criteria end to end.
func TestProbesAutoBakeCacheAndEquivalence(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest2.WriteProbesFixture(t, dir)
	cacheDir := t.TempDir()

	// 1. Render with -probes off.
	outOff := filepath.Join(t.TempDir(), "off.png")
	code, stdout, stderr := clitest2.RunWithProbeOpts(t, &scenelighting.ProbeBakeOptions{CacheDir: cacheDir},
		"render", scenePath, "-size", "64x36", "-probes", "off", "-device", "cpu", "-o", outOff, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("probes off: exit %d, stderr=%s", code, stderr)
	}
	var docOff climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docOff)

	// 2. Render with -probes auto (cache miss -> bake).
	reflCalls, gridCalls := 0, 0
	pOpts := &scenelighting.ProbeBakeOptions{
		CacheDir: cacheDir,
		BakeReflection: func(b *scenemodel.Built, rp *scenemodel.ReflectionProbe, o scenemodel.ProbeBakeOptions) (*render3d.HDRCubemap, error) {
			reflCalls++
			return scenemodel.BakeReflectionProbe(b, rp, o)
		},
		BakeLightGrid: func(b *scenemodel.Built, g *scenemodel.LightProbeGrid, o scenemodel.ProbeBakeOptions) (*render3d.LightProbeGrid, error) {
			gridCalls++
			return scenemodel.BakeLightProbeGrid(b, g, o)
		},
	}
	outAuto1 := filepath.Join(t.TempDir(), "auto1.png")
	code, stdout, stderr = clitest2.RunWithProbeOpts(t, pOpts,
		"render", scenePath, "-size", "64x36", "-device", "cpu", "-o", outAuto1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("probes auto 1: exit %d, stderr=%s", code, stderr)
	}
	var docAuto1 climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docAuto1)
	if reflCalls != 1 || gridCalls != 1 {
		t.Fatalf("bake calls = (%d, %d), want (1, 1)", reflCalls, gridCalls)
	}
	if docAuto1.PixelSHA256 == docOff.PixelSHA256 {
		t.Fatal("-probes auto rendered identical to -probes off")
	}
	if !clitest2.HasCode(docAuto1.Diagnostics, diag.CodeProbesBaked) {
		t.Errorf("missing %s diagnostic in %+v", diag.CodeProbesBaked, docAuto1.Diagnostics)
	}

	// Check red on +X (right side of chrome sphere) and blue on -X (left side of chrome sphere).
	imgAuto := clitest1.ReadPNG(t, outAuto1)
	rightPx := imgAuto.RGBAAt(38, 18)
	leftPx := imgAuto.RGBAAt(26, 18)
	if rightPx.R <= rightPx.B {
		t.Errorf("+X side of chrome sphere %v is not redder than blue", rightPx)
	}
	if leftPx.B <= leftPx.R {
		t.Errorf("-X side of chrome sphere %v is not bluer than red", leftPx)
	}
	// Golden check.
	goldenPath := filepath.Join("testdata", "golden", "probes.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(goldenPath, imgAuto); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, goldenPath, imgAuto, clitest1.PixelTolerance)

	// 3. Second run: cache hit, identical pixel hash, zero new bake calls, diagnostic reports cache hit.
	outAuto2 := filepath.Join(t.TempDir(), "auto2.png")
	code, stdout, stderr = clitest2.RunWithProbeOpts(t, pOpts,
		"render", scenePath, "-size", "64x36", "-device", "cpu", "-o", outAuto2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("probes auto 2: exit %d, stderr=%s", code, stderr)
	}
	var docAuto2 climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docAuto2)
	if reflCalls != 1 || gridCalls != 1 {
		t.Errorf("second run re-baked: calls = (%d, %d), want (1, 1)", reflCalls, gridCalls)
	}
	if docAuto2.PixelSHA256 != docAuto1.PixelSHA256 {
		t.Errorf("cache hit hash %s != first run %s", docAuto2.PixelSHA256, docAuto1.PixelSHA256)
	}
	foundHit := false
	for _, d := range docAuto2.Diagnostics {
		if d.Code == diag.CodeProbesBaked && strings.Contains(d.Message, "cache hit") {
			foundHit = true
		}
	}
	if !foundHit {
		t.Errorf("second run diagnostic does not say cache hit: %+v", docAuto2.Diagnostics)
	}

	// 4. Corrupt cache file is treated as a miss and re-baked, not an error.
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache dir entries = %v, err = %v", entries, err)
	}
	entryDir := filepath.Join(cacheDir, entries[0].Name())
	if err := os.WriteFile(filepath.Join(entryDir, "refl_probe.hdr"), []byte("corrupt!"), 0o644); err != nil {
		t.Fatal(err)
	}
	outCorrupt := filepath.Join(t.TempDir(), "corrupt.png")
	code, stdout, stderr = clitest2.RunWithProbeOpts(t, pOpts,
		"render", scenePath, "-size", "64x36", "-device", "cpu", "-o", outCorrupt, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("corrupt cache recovery failed: exit %d, stderr=%s", code, stderr)
	}
	var docCorrupt climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docCorrupt)
	if reflCalls != 2 || gridCalls != 1 {
		t.Errorf("corrupt refl cache should re-bake only refl_probe: calls=(%d,%d), want (2,1)", reflCalls, gridCalls)
	}
	if docCorrupt.PixelSHA256 != docAuto1.PixelSHA256 {
		t.Errorf("recovered hash %s != original %s", docCorrupt.PixelSHA256, docAuto1.PixelSHA256)
	}

	// 5. Equivalence with file-backed cubemap:/data: probes (and pre-baked probes are not re-baked).
	if err := os.Rename(filepath.Join(entryDir, "refl_probe.hdr"), filepath.Join(dir, "baked_refl.hdr")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(entryDir, "light_grid.probes.yaml"), filepath.Join(dir, "baked_grid.probes.yaml")); err != nil {
		t.Fatal(err)
	}
	origBytes, _ := os.ReadFile(scenePath)
	fileBacked := strings.Replace(string(origBytes), "resolution: 32", "resolution: 32\n          cubemap: baked_refl.hdr", 1)
	fileBacked = strings.Replace(fileBacked, "counts: [2, 1, 2]", "counts: [2, 1, 2]\n          data: baked_grid.probes.yaml", 1)
	fileBackedPath := filepath.Join(dir, "filebacked.scene.yaml")
	if err := os.WriteFile(fileBackedPath, []byte(fileBacked), 0o644); err != nil {
		t.Fatal(err)
	}
	reflCalls, gridCalls = 0, 0
	outFileBacked := filepath.Join(t.TempDir(), "filebacked.png")
	code, stdout, stderr = clitest2.RunWithProbeOpts(t, pOpts,
		"render", fileBackedPath, "-size", "64x36", "-device", "cpu", "-o", outFileBacked, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("file-backed probes: exit %d, stderr=%s", code, stderr)
	}
	var docFileBacked climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docFileBacked)
	if reflCalls != 0 || gridCalls != 0 {
		t.Errorf("pre-baked probes were re-baked: calls=(%d,%d)", reflCalls, gridCalls)
	}
	if docFileBacked.PixelSHA256 != docAuto1.PixelSHA256 {
		t.Errorf("in-memory bake hash %s != file-backed hash %s", docAuto1.PixelSHA256, docFileBacked.PixelSHA256)
	}

	// 6. Forced bake failure yields warning probe-bake-failed and render still completes.
	failOpts := &scenelighting.ProbeBakeOptions{
		CacheDir: "-",
		BakeReflection: func(*scenemodel.Built, *scenemodel.ReflectionProbe, scenemodel.ProbeBakeOptions) (*render3d.HDRCubemap, error) {
			return nil, errors.New("boom")
		},
	}
	outFail := filepath.Join(t.TempDir(), "fail.png")
	code, stdout, stderr = clitest2.RunWithProbeOpts(t, failOpts,
		"render", scenePath, "-size", "32x18", "-device", "cpu", "-o", outFail, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("forced bake failure should still complete: exit %d, stderr=%s", code, stderr)
	}
	var docFail climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docFail)
	foundFail := false
	for _, d := range docFail.Diagnostics {
		if d.Code == diag.CodeProbeBakeFailed && d.Severity == diag.Warning && d.Object == "refl_probe" {
			foundFail = true
		}
	}
	if !foundFail {
		t.Errorf("missing warning probe-bake-failed on refl_probe in %+v", docFail.Diagnostics)
	}

	// 7. frames bakes once per run (not once per frame) and render -anim -t bakes at authored pose.
	animYAML := "type: animation\nversion: 1\nlength: 0.25\ntracks:\n  - target: chrome_orb\n    property: y\n    keys: [{time: 0, value: 1}, {time: 0.25, value: 1.5}]\n"
	csYAML := "version: 2\nkind: timeline\nscene: probes.scene.yaml\nlength: 250ms\ntracks:\n  - id: lift\n    kind: animation\n    target: chrome_orb\n    clips:\n      - start: 0s\n        duration: 250ms\n        animation: lift.animation.yaml\n"
	if err := os.WriteFile(filepath.Join(dir, "lift.animation.yaml"), []byte(animYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	csPath := filepath.Join(dir, "lift.cutscene.yaml")
	if err := os.WriteFile(csPath, []byte(csYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	reflCalls, gridCalls = 0, 0
	pOpts.CacheDir = "-" // force real bake to count calls
	framesDir := filepath.Join(t.TempDir(), "frames")
	code, _, stderr = clitest2.RunWithProbeOpts(t, pOpts,
		"frames", scenePath, "-anim", csPath, "-size", "32x18", "-sheet=false", "-device", "cpu", "-o", framesDir)
	if code != clicore.ExitOK {
		t.Fatalf("frames with probes: exit %d, stderr=%s", code, stderr)
	}
	if reflCalls != 1 || gridCalls != 1 {
		t.Errorf("frames baked probes %d/%d times across 3 frames, want 1/1", reflCalls, gridCalls)
	}

	// render -anim -t 0.2 should hit the exact same cache key as -t 0 (baked at authored pose).
	animCache := t.TempDir()
	reflCalls, gridCalls = 0, 0
	pOpts.CacheDir = animCache
	code, _, stderr = clitest2.RunWithProbeOpts(t, pOpts, "render", scenePath, "-anim", csPath, "-t", "0", "-size", "32x18", "-device", "cpu", "-o", filepath.Join(t.TempDir(), "t0.png"))
	if code != clicore.ExitOK {
		t.Fatalf("render -t 0: %s", stderr)
	}
	code, _, stderr = clitest2.RunWithProbeOpts(t, pOpts, "render", scenePath, "-anim", csPath, "-t", "0.2", "-size", "32x18", "-device", "cpu", "-o", filepath.Join(t.TempDir(), "t2.png"))
	if code != clicore.ExitOK {
		t.Fatalf("render -t 0.2: %s", stderr)
	}
	if reflCalls != 1 || gridCalls != 1 {
		t.Errorf("render at two -t times baked %d/%d times, want 1/1 (authored pose)", reflCalls, gridCalls)
	}
	_ = renderanime.PixelHash
}

// TestProbeCacheKeySensitivity checks that changing a probe field, a referenced asset's bytes, or the game module version changes the cache key.
func TestProbeCacheKeySensitivity(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest2.WriteProbesFixture(t, dir)
	s, _, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fsys := os.DirFS(dir)
	k0, err := scenelighting.ProbeCacheKey(s.Doc, fsys, scenemodel.ProbeBakeOptions{}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	kVer, err := scenelighting.ProbeCacheKey(s.Doc, fsys, scenemodel.ProbeBakeOptions{}, "v2")
	if err != nil {
		t.Fatal(err)
	}
	if k0 == kVer {
		t.Error("changing game module version did not change cache key")
	}
	kOpt, err := scenelighting.ProbeCacheKey(s.Doc, fsys, scenemodel.ProbeBakeOptions{Size: 16}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if k0 == kOpt {
		t.Error("changing bake options did not change cache key")
	}
	docCopy := s.Doc.Clone()
	intensity := float32(2.0)
	docCopy.Layers[0].Objects[4].ReflectionProbe.Intensity = &intensity
	kField, err := scenelighting.ProbeCacheKey(docCopy, fsys, scenemodel.ProbeBakeOptions{}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if k0 == kField {
		t.Error("changing reflectionProbe.intensity did not change cache key")
	}
	// Mutate a referenced material file's bytes.
	redPath := filepath.Join(dir, "materials", "red.material.yaml")
	if err := os.WriteFile(redPath, []byte("version: 1\ntype: material\nbaseColor: '#00ff00'\nemissive: '#00ff00'\nroughness: 0.9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kAsset, err := scenelighting.ProbeCacheKey(s.Doc, fsys, scenemodel.ProbeBakeOptions{}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if k0 == kAsset {
		t.Error("changing referenced material bytes did not change cache key")
	}
}
