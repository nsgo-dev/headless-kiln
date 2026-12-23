package meshe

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

func TestMeshExcavatorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCrawler := filepath.Join(dir, "crawler.glb")

	// JSON run for classic crawler excavator with custom articulation & colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "excavator",
		"-preset", "crawler",
		"-length", "4.6",
		"-width", "2.9",
		"-height", "3.2",
		"-boom-angle", "48",
		"-stick-angle", "-70",
		"-bucket-angle", "-50",
		"-cab-yaw", "30",
		"-segments", "20",
		"-paint-color", "#e8a814",
		"-track-color", "#25282d",
		"-steel-color", "#d2d8df",
		"-glass-color", "#1a3040",
		"-light-color", "#ff9d1a",
		"-seed", "7",
		"-json",
		"-o", outCrawler,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh excavator crawler exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mexcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCrawler ||
		doc.Preset != "crawler" || doc.Segments != 20 || doc.CabYaw != 30 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCrawler)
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

	// Plain text run for wheeled municipal excavator.
	outWheeled := filepath.Join(dir, "wheeled.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "excavator",
		"-preset", "wheeled",
		"-o", outWheeled,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh excavator wheeled exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWheeled) || !strings.Contains(stdout.String(), "preset=wheeled") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshExcavatorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "excavator"},
		{"gen", "mesh", "excavator", "extra.glb", "-o", outPath},
		{"gen", "mesh", "excavator", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "excavator", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "excavator", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "excavator", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "excavator", "-boom-angle", "120", "-o", outPath},
		{"gen", "mesh", "excavator", "-stick-angle", "-200", "-o", outPath},
		{"gen", "mesh", "excavator", "-bucket-angle", "90", "-o", outPath},
		{"gen", "mesh", "excavator", "-cab-yaw", "400", "-o", outPath},
		{"gen", "mesh", "excavator", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "excavator", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "excavator", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
