package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestLightmapUVCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube_uv2.glb")
	outWide := filepath.Join(dir, "cube_wide.glb")

	clitest2.WriteMergeTestCubeGLB(t, inPath, "cube", math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1})

	// 1. Default run with -json.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"lightmapuv", inPath, "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("lightmapuv -json exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.LightmapuvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("expected ok=true, got %+v", doc)
	}
	if doc.Charts != 6 {
		t.Fatalf("charts = %d, want 6", doc.Charts)
	}
	if doc.Resolution != 1024 || doc.MarginPx != 4 || doc.AngleDeg != 66 {
		t.Fatalf("unexpected defaults: %+v", doc.LightmapUVReport)
	}
	if doc.OutOfBoundsVerts != 0 {
		t.Fatalf("outOfBoundsVerts = %d, want 0", doc.OutOfBoundsVerts)
	}
	if doc.Coverage <= 0.5 {
		t.Fatalf("coverage = %.4f, want > 0.5", doc.Coverage)
	}
	if doc.MinChartTexelGapPx < 3.9 {
		t.Fatalf("minChartTexelGapPx = %.2f, want >= 3.9", doc.MinChartTexelGapPx)
	}

	// Reload exported GLB and verify TEXCOORD_1 is present on every primitive.
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gd, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output GLB: %v", err)
	}
	if len(gd.Meshes) == 0 || len(gd.Meshes[0].Primitives) == 0 {
		t.Fatalf("output GLB has no mesh primitives")
	}
	prim := gd.Meshes[0].Primitives[0]
	if len(prim.TexCoords1) != len(prim.Positions) {
		t.Fatalf("TEXCOORD_1 len = %d, want %d", len(prim.TexCoords1), len(prim.Positions))
	}
	if len(prim.TexCoords0) != len(prim.Positions) {
		t.Fatalf("TEXCOORD_0 len = %d, want %d", len(prim.TexCoords0), len(prim.Positions))
	}

	// 2. Non-JSON output with custom resolution/margin/angle.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"lightmapuv", inPath, "-resolution", "256", "-margin", "16", "-angle", "45", "-o", outWide}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("lightmapuv custom flags exited %d: stderr=%s", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected non-empty stdout summary")
	}

	// 3. Invalid resolution / margin / angle / missing -o errors.
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"lightmapuv", inPath}},
		{"bad ext", []string{"lightmapuv", inPath, "-o", filepath.Join(dir, "out.obj")}},
		{"resolution zero", []string{"lightmapuv", inPath, "-resolution", "0", "-o", outPath}},
		{"resolution negative", []string{"lightmapuv", inPath, "-resolution", "-128", "-o", outPath}},
		{"margin negative", []string{"lightmapuv", inPath, "-margin", "-1", "-o", outPath}},
		{"margin too large", []string{"lightmapuv", inPath, "-resolution", "64", "-margin", "32", "-o", outPath}},
		{"angle zero", []string{"lightmapuv", inPath, "-angle", "0", "-o", outPath}},
		{"angle 90", []string{"lightmapuv", inPath, "-angle", "90", "-o", outPath}},
		{"angle negative", []string{"lightmapuv", inPath, "-angle", "-10", "-o", outPath}},
		{"no input", []string{"lightmapuv", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var outBuf, errBuf bytes.Buffer
			got := cliassetgraph.Run(tc.args, nil, &outBuf, &errBuf)
			if got != clicore.ExitUsage {
				t.Fatalf("args %v exited %d, want ExitUsage (%d); stderr=%s", tc.args, got, clicore.ExitUsage, errBuf.String())
			}
		})
	}
}
