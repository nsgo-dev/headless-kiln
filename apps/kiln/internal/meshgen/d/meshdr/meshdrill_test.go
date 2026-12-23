package meshdr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDrillCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTBM := filepath.Join(dir, "tbm.glb")

	// JSON run for TBM preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "drill",
		"-preset", "tbm",
		"-radius", "3.0",
		"-length", "12.0",
		"-flutes", "6",
		"-bit-twist", "3.0",
		"-segments", "24",
		"-paint-color", "#e0a818",
		"-steel-color", "#c8d0d8",
		"-brass-color", "#c89238",
		"-rubber-color", "#1c1e22",
		"-light-color", "#ffcf48",
		"-seed", "7",
		"-json",
		"-o", outTBM,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh drill tbm exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdrlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTBM ||
		doc.Preset != "tbm" || doc.Flutes != 6 || doc.Segments != 24 ||
		doc.Submeshes != 5 || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTBM)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for handheld cordless power drill.
	outHandheld := filepath.Join(dir, "handheld.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "drill",
		"-preset", "handheld",
		"-flutes", "2",
		"-bit-twist", "4.0",
		"-o", outHandheld,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh drill handheld exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHandheld) || !strings.Contains(stdout.String(), "preset=handheld") || !strings.Contains(stdout.String(), "flutes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDrillCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "drill"},
		{"gen", "mesh", "drill", "extra.glb", "-o", outPath},
		{"gen", "mesh", "drill", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "drill", "-radius", "-1", "-o", outPath},
		{"gen", "mesh", "drill", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "drill", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "drill", "-flutes", "1", "-o", outPath},
		{"gen", "mesh", "drill", "-flutes", "13", "-o", outPath},
		{"gen", "mesh", "drill", "-bit-twist", "0.1", "-o", outPath},
		{"gen", "mesh", "drill", "-bit-twist", "9.0", "-o", outPath},
		{"gen", "mesh", "drill", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "drill", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "drill", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
