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
	if doc.Channel != 1 || doc.TexelDensity <= 0 {
		t.Fatalf("channel = %d, texelDensity = %v, want TEXCOORD_1 and a positive density", doc.Channel, doc.TexelDensity)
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

	// 2b. -channel 0 (from the former kiln meshlightmap -uv-channel 0) packs into TEXCOORD_0 and keeps the TEXCOORD_1 step 1 wrote.
	outUV0 := filepath.Join(dir, "cube_uv0.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"lightmapuv", outPath, "-channel", "0", "-o", outUV0, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("lightmapuv -channel 0 exited %d: stderr=%s", code, stderr.String())
	}
	var uv0Doc climatops.LightmapuvResult
	if err := json.Unmarshal(stdout.Bytes(), &uv0Doc); err != nil {
		t.Fatalf("unmarshal -channel 0 JSON: %v", err)
	}
	if uv0Doc.Channel != 0 || uv0Doc.OutOfBoundsVerts != 0 {
		t.Fatalf("-channel 0 report = %+v", uv0Doc.LightmapUVReport)
	}
	raw, err = os.ReadFile(outUV0)
	if err != nil {
		t.Fatal(err)
	}
	if gd, err = gltf.Load(raw, nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range gd.Meshes[0].Primitives {
		if len(p.TexCoords0) != len(p.Positions) || len(p.TexCoords1) != len(p.Positions) {
			t.Fatalf("-channel 0 primitive has %d TEXCOORD_0 and %d TEXCOORD_1 for %d vertices", len(p.TexCoords0), len(p.TexCoords1), len(p.Positions))
		}
		for _, uv := range p.TexCoords0 {
			if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
				t.Fatalf("-channel 0 TEXCOORD_0 %v lies outside the atlas", uv)
			}
		}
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
		{"bad channel", []string{"lightmapuv", inPath, "-channel", "2", "-o", outPath}},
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
