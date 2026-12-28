package clitests6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestLODPackCLI_EndToEndBundle(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "relic_orb.glb")
	outDir := filepath.Join(dir, "bundle")

	clitest2.WriteTransformedTestGLB(t, inPath, "relic_orb", clitest2.MakeCLILODSphereMesh(16, 24, 1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lodpack", inPath,
		"-out-dir", outDir,
		"-name", "relic_orb",
		"-lods", "3",
		"-collider", "vhacd",
		"-max-hulls", "4",
		"-icon-size", "64",
		"-budget", "nsgo",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lodpack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.LodpackResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json stdout: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "lodpack" || doc.Asset == nil {
		t.Fatalf("unexpected result envelope: %+v", doc)
	}

	// Read and verify asset.json on disk.
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "asset.json"))
	if err != nil {
		t.Fatalf("read asset.json: %v", err)
	}
	var m cliuv.LodpackManifest
	if err := json.Unmarshal(manifestBytes, &m); err != nil {
		t.Fatalf("unmarshal asset.json: %v", err)
	}
	if m.Name != "relic_orb" {
		t.Errorf("name = %q, want relic_orb", m.Name)
	}
	if !strings.HasPrefix(m.SourceHash, "sha256:") || len(m.SourceHash) != len("sha256:")+64 {
		t.Errorf("unexpected sourceHash = %q", m.SourceHash)
	}
	if m.BoundingSphere.Radius <= 0 {
		t.Errorf("expected positive bounding sphere radius, got %v", m.BoundingSphere.Radius)
	}
	if m.Bounds.Size[0] <= 0 || m.Bounds.Size[1] <= 0 || m.Bounds.Size[2] <= 0 {
		t.Errorf("expected positive world bounds size, got %+v", m.Bounds)
	}
	if len(m.Materials) == 0 {
		t.Errorf("expected at least one material in asset.json")
	}
	if m.Repair == nil || !m.Repair.Enabled {
		t.Errorf("expected repair summary enabled, got %+v", m.Repair)
	}

	// Verify 3 LOD files with strictly decreasing triangle counts and screen-size thresholds.
	if len(m.LODs) != 3 {
		t.Fatalf("expected 3 LODs, got %d", len(m.LODs))
	}
	wantFiles := []string{"mesh_lod0.glb", "mesh_lod1.glb", "mesh_lod2.glb"}
	for i, lv := range m.LODs {
		if lv.File != wantFiles[i] {
			t.Errorf("LOD%d file = %q, want %q", i, lv.File, wantFiles[i])
		}
		p := filepath.Join(outDir, lv.File)
		sc, ds, err := climesh.LoadMeshInput(p)
		if err != nil || sc == nil || sc.Built == nil {
			t.Fatalf("reload %s failed: err=%v diags=%v", lv.File, err, ds)
		}
		if lv.Triangles <= 0 || lv.Vertices <= 0 || lv.Bytes <= 0 {
			t.Errorf("LOD%d has non-positive stats: %+v", i, lv)
		}
		if i > 0 {
			prev := m.LODs[i-1]
			if lv.Triangles >= prev.Triangles {
				t.Errorf("LOD%d tris (%d) >= LOD%d tris (%d)", i, lv.Triangles, i-1, prev.Triangles)
			}
			if lv.ScreenSize <= 0 || lv.ScreenSize >= prev.ScreenSize {
				t.Errorf("LOD%d screenSize (%g) not strictly < LOD%d (%g)", i, lv.ScreenSize, i-1, prev.ScreenSize)
			}
		}
	}

	// Verify collider.glb.
	if m.Collider == nil {
		t.Fatalf("expected collider info in asset.json")
	}
	if m.Collider.File != "collider.glb" || m.Collider.Mode != "vhacd" {
		t.Errorf("unexpected collider metadata: %+v", m.Collider)
	}
	if m.Collider.HullCount < 1 || m.Collider.HullCount > 4 || m.Collider.TotalVolume <= 0 {
		t.Errorf("unexpected collider stats: %+v", m.Collider)
	}
	csc, cds, err := climesh.LoadMeshInput(filepath.Join(outDir, "collider.glb"))
	if err != nil || csc == nil || csc.Built == nil {
		t.Fatalf("reload collider.glb failed: err=%v diags=%v", err, cds)
	}
	if len(csc.Built.Drawables) != m.Collider.HullCount {
		t.Errorf("collider.glb drawables = %d, want %d", len(csc.Built.Drawables), m.Collider.HullCount)
	}

	// Verify icon.png is a valid 64x64 PNG.
	if m.Icon == nil || m.Icon.File != "icon.png" || m.Icon.Size != 64 || m.Icon.PixelHash == "" {
		t.Fatalf("unexpected icon info: %+v", m.Icon)
	}
	iconBytes, err := os.ReadFile(filepath.Join(outDir, "icon.png"))
	if err != nil {
		t.Fatalf("read icon.png: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(iconBytes))
	if err != nil {
		t.Fatalf("decode icon.png: %v", err)
	}
	if cfg.Width != 64 || cfg.Height != 64 {
		t.Errorf("icon.png dimensions = %dx%d, want 64x64", cfg.Width, cfg.Height)
	}

	// Verify budget pass.
	if m.Budget.Profile != "nsgo" || !m.Budget.Passed || len(m.Budget.Violations) != 0 {
		t.Errorf("expected nsgo budget pass, got %+v", m.Budget)
	}
}

func TestLODPackCLI_BudgetPassAndFail(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dense_orb.glb")
	// 100*80*2 - 2*80 = 15840 triangles -> exceeds mobile (15000, as kiln check -budget mobile), passes nsgo (50000).
	clitest2.WriteTransformedTestGLB(t, inPath, "dense_orb", clitest2.MakeCLILODSphereMesh(100, 80, 1.0), math3d.TransformIdentity())

	// Mobile budget should fail.
	outMobile := filepath.Join(dir, "mobile")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lodpack", inPath,
		"-out-dir", outMobile,
		"-lods", "2",
		"-collider", "none",
		"-skip-icon",
		"-budget", "mobile",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("mobile lodpack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var mobileDoc cliuv.LodpackResult
	if err := json.Unmarshal(stdout.Bytes(), &mobileDoc); err != nil {
		t.Fatalf("unmarshal mobile json: %v", err)
	}
	if mobileDoc.Asset.Budget.Passed {
		t.Fatalf("expected mobile budget failure for %d tris, got pass", mobileDoc.Asset.Budget.ActualTriangles)
	}
	if len(mobileDoc.Asset.Budget.Violations) == 0 {
		t.Fatalf("expected non-empty budget violations")
	}
	if pb, _ := scenepreflight.PlatformBudgetFor(scenepreflight.PlatformMobile); mobileDoc.Asset.Budget.MaxTriangles != pb.MaxTriangles || mobileDoc.Asset.Budget.MaxMaterials != pb.MaxMaterials {
		t.Errorf("lodpack -budget mobile holds LOD0 to %d triangles and %d materials, kiln check -budget mobile to %d and %d", mobileDoc.Asset.Budget.MaxTriangles, mobileDoc.Asset.Budget.MaxMaterials, pb.MaxTriangles, pb.MaxMaterials)
	}

	// The nsgo budget should pass.
	outNSGo := filepath.Join(dir, "nsgo")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"lodpack", inPath,
		"-out-dir", outNSGo,
		"-lods", "2",
		"-collider", "none",
		"-skip-icon",
		"-budget", "nsgo",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("nsgo lodpack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var nsgoDoc cliuv.LodpackResult
	if err := json.Unmarshal(stdout.Bytes(), &nsgoDoc); err != nil {
		t.Fatalf("unmarshal nsgo json: %v", err)
	}
	if !nsgoDoc.Asset.Budget.Passed {
		t.Fatalf("expected nsgo budget pass, got violations: %v", nsgoDoc.Asset.Budget.Violations)
	}
}

// TestLODPackCLI_RetiredBudgetPointsAtProfile checks that a profile lodpack had of its own before it read the shared platform budget fails with the platform profile closest to it.
func TestLODPackCLI_RetiredBudgetPointsAtProfile(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "orb.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "orb", clitest2.MakeCLILODSphereMesh(8, 12, 1.0), math3d.TransformIdentity())
	for old, now := range map[string]string{"indie": "nsgo", "aaa": "desktop"} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"lodpack", inPath, "-out-dir", filepath.Join(dir, old), "-budget", old}, nil, &stdout, &stderr)
		if want := "-budget " + old + " is now -budget " + now; code != clicore.ExitUsage || !strings.Contains(stderr.String(), want) {
			t.Errorf("lodpack -budget %s: exit %d, stderr %q, want exit %d and %q", old, code, stderr.String(), clicore.ExitUsage, want)
		}
	}
}

func TestLODPackCLI_SkipIconColliderNoneAndNoRepair(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outDir := filepath.Join(dir, "bundle")

	clitest2.WriteTransformedTestGLB(t, inPath, "prop", clitest2.MakeCLILODSphereMesh(12, 16, 0.5), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lodpack", inPath,
		"-out-dir", outDir,
		"-ratios", "1.0,0.5,0.25,0.1",
		"-collider", "none",
		"-repair=false",
		"-skip-icon",
		"-budget", "desktop",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("lodpack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.LodpackResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if len(doc.Asset.LODs) != 4 {
		t.Fatalf("expected 4 LODs from custom -ratios, got %d", len(doc.Asset.LODs))
	}
	if doc.Asset.Icon != nil {
		t.Errorf("expected nil icon with -skip-icon, got %+v", doc.Asset.Icon)
	}
	if _, err := os.Stat(filepath.Join(outDir, "icon.png")); !os.IsNotExist(err) {
		t.Errorf("icon.png should not exist when -skip-icon is set")
	}
	if doc.Asset.Collider != nil {
		t.Errorf("expected nil collider with -collider none, got %+v", doc.Asset.Collider)
	}
	if _, err := os.Stat(filepath.Join(outDir, "collider.glb")); !os.IsNotExist(err) {
		t.Errorf("collider.glb should not exist when -collider none is set")
	}
	if doc.Asset.Repair != nil {
		t.Errorf("expected nil repair summary with -repair=false, got %+v", doc.Asset.Repair)
	}
}

func TestLODPackCLI_Determinism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "det_orb.glb")
	outA := filepath.Join(dir, "bundleA")
	outB := filepath.Join(dir, "bundleB")

	clitest2.WriteTransformedTestGLB(t, inPath, "det_orb", clitest2.MakeCLILODSphereMesh(14, 20, 0.8), math3d.TransformIdentity())

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"lodpack", inPath,
			"-out-dir", out,
			"-lods", "3",
			"-collider", "boxes",
			"-max-hulls", "4",
			"-icon-size", "48",
			"-budget", "nsgo",
		}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("lodpack %s failed (exit=%d): stderr=%s", out, code, stderr.String())
		}
	}

	files := []string{"mesh_lod0.glb", "mesh_lod1.glb", "mesh_lod2.glb", "collider.glb", "icon.png", "asset.json"}
	for _, f := range files {
		a, err := os.ReadFile(filepath.Join(outA, f))
		if err != nil {
			t.Fatalf("read A/%s: %v", f, err)
		}
		b, err := os.ReadFile(filepath.Join(outB, f))
		if err != nil {
			t.Fatalf("read B/%s: %v", f, err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("file %s is not deterministic across runs (%d vs %d bytes)", f, len(a), len(b))
		}
	}
}

func TestLODPackCLI_UsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"missing arg", []string{"lodpack"}},
		{"bad budget", []string{"lodpack", "a.glb", "-budget", "ultra"}},
		{"bad collider", []string{"lodpack", "a.glb", "-collider", "mesh"}},
		{"lods ratios mismatch", []string{"lodpack", "a.glb", "-lods", "2", "-ratios", "1.0,0.5,0.25"}},
		{"bad lods", []string{"lodpack", "a.glb", "-lods", "0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != clicore.ExitUsage {
				t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

// TestLODPackCLI_PropOfManyPieces packs the crate, whose pieces hold its levels above their targets: LOD0 keeps the model's triangles with -repair on, and each level that missed says so.
func TestLODPackCLI_PropOfManyPieces(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s%s", args, code, stdout.String(), stderr.String())
		}
		return stdout.String()
	}
	run("gen", "mesh", "crate", "-o", in)
	for _, flags := range [][]string{nil, {"-fill-holes"}, {"-repair=false"}} {
		var doc cliuv.LodpackResult
		if err := json.Unmarshal([]byte(run(append([]string{"lodpack", in, "-out-dir", filepath.Join(dir, "kit"), "-skip-icon", "-collider", "none", "-json"}, flags...)...)), &doc); err != nil {
			t.Fatal(err)
		}
		lods := doc.Asset.LODs
		if lods[0].Triangles != 204 || lods[0].TargetTriangles != 204 || lods[0].RatioReached != 1 {
			t.Errorf("%v: LOD0 %+v, want the model's 204 triangles", flags, lods[0])
		}
		missed := map[string]bool{}
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeLODTargetMissed {
				missed[d.Message[:4]] = true
				if strings.Contains(d.Fix, "-free-seams") {
					t.Errorf("%v: the fix names a flag lodpack does not have: %s", flags, d.Fix)
				}
			}
		}
		for _, lv := range lods[1:] {
			if over := float64(lv.Triangles) > 1.1*float64(lv.TargetTriangles); over != missed[fmt.Sprintf("LOD%d", lv.Level)] {
				t.Errorf("%v: LOD%d kept %d triangles of %d, warnings %v", flags, lv.Level, lv.Triangles, lv.TargetTriangles, missed)
			}
		}
		if len(missed) == 0 {
			t.Errorf("%v: no level of the crate missed its target", flags)
		}
	}
	if s := run("lodpack", in, "-out-dir", filepath.Join(dir, "kit"), "-skip-icon", "-collider", "none"); !strings.Contains(s, "(ratio 0.25, reached 0.") {
		t.Errorf("text does not say what the last level reached:\n%s", s)
	}
}
