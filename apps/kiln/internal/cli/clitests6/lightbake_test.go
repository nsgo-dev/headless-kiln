package clitests6

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeLightbakeTestGLB(t *testing.T, path string, withUV2 bool) {
	t.Helper()
	floorUV := []math3d.Vec2{
		{X: 0.1, Y: 0.1},
		{X: 0.9, Y: 0.1},
		{X: 0.9, Y: 0.9},
		{X: 0.1, Y: 0.9},
	}
	floor := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -5, Y: 0, Z: -5},
			{X: 5, Y: 0, Z: -5},
			{X: 5, Y: 0, Z: 5},
			{X: -5, Y: 0, Z: 5},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		UVs:     floorUV,
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	if withUV2 {
		floor.UV2s = floorUV
	}

	// Floating blocker quad directly above the floor center at y=2.
	blockerUV := []math3d.Vec2{
		{X: 0.01, Y: 0.01},
		{X: 0.05, Y: 0.01},
		{X: 0.05, Y: 0.05},
		{X: 0.01, Y: 0.05},
	}
	blocker := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: 2, Z: -1},
			{X: 1, Y: 2, Z: -1},
			{X: 1, Y: 2, Z: 1},
			{X: -1, Y: 2, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		UVs:     blockerUV,
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	if withUV2 {
		blocker.UV2s = blockerUV
	}

	node := scene3d.NewNode("stage")
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "stage",
				Node:   node,
				Parts: []scenemodel.Part{
					{MeshID: 0, Mesh: floor},
					{MeshID: 1, Mesh: blocker},
				},
			},
		},
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB failed: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test GLB failed: %v", err)
	}
}

func TestCLILightbakeEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "stage.glb")
	writeLightbakeTestGLB(t, inGLB, true)

	outLM := filepath.Join(dir, "lightmap.png")
	outAO := filepath.Join(dir, "ao.png")
	outDirect := filepath.Join(dir, "direct.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lightbake", inGLB,
		"-o", outLM,
		"-ao", outAO,
		"-direct", outDirect,
		"-size", "64",
		"-sun-dir", "0,1,0",
		"-sun-color", "#ffffff",
		"-sun-intensity", "1.0",
		"-sun-angle", "0",
		"-samples", "4",
		"-ao-samples", "16",
		"-dilate", "4",
		"-seed", "99",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lightbake exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc climatops.LightbakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "lightbake" {
		t.Fatalf("unexpected envelope: ok=%v command=%q error=%q", doc.OK, doc.Command, doc.Error)
	}
	if doc.UVChannel != "TEXCOORD_1" {
		t.Fatalf("expected TEXCOORD_1, got %q", doc.UVChannel)
	}
	if doc.Size != 64 || doc.TriangleCount != 4 || doc.RayCount <= 0 || doc.DilatedPixels <= 0 {
		t.Fatalf("unexpected report metrics: %+v", doc.LightmapBakeReport)
	}
	if doc.TexelCoveragePct <= 0 || doc.MinLuminance > doc.MeanLuminance || doc.MeanLuminance > doc.MaxLuminance {
		t.Fatalf("invalid coverage/luminance stats: %+v", doc.LightmapBakeReport)
	}

	// Verify all three PNGs exist and have 64x64 dimensions.
	for _, p := range []string{outLM, outAO, outDirect} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: expected 64x64, got %v", p, img.Bounds())
		}
		if p == outDirect {
			rShadow, _, _, _ := img.At(32, 32).RGBA()
			rLit, _, _, _ := img.At(54, 54).RGBA()
			if rShadow >= rLit {
				t.Fatalf("expected direct shadow center (%d) darker than lit corner (%d); doc=%+v", rShadow, rLit, doc.LightmapBakeReport)
			}
		}
	}
}

func TestCLILightbakeAutoUV2AndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "uv0only.glb")
	writeLightbakeTestGLB(t, inGLB, false)

	outLM := filepath.Join(dir, "auto_uv2.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lightbake", inGLB,
		"-auto-uv2",
		"-size", "32",
		"-samples", "2",
		"-ao-samples", "4",
		"-o", outLM,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lightbake -auto-uv2 exited %d: stderr=%s", code, stderr.String())
	}
	var doc climatops.LightbakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if !doc.OK || !doc.AutoUV2 || doc.UVChannel != "TEXCOORD_1" {
		t.Fatalf("expected autoUV2 TEXCOORD_1 report, got %+v", doc)
	}

	// Usage error checks.
	for _, args := range [][]string{
		{"lightbake"},
		{"lightbake", inGLB, "-size", "4"},
		{"lightbake", inGLB, "-sun-dir", "0,0,0"},
		{"lightbake", inGLB, "-o", filepath.Join(dir, "bad.jpg")},
	} {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); got != clicore.ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, got, stderr.String())
		}
	}
}
