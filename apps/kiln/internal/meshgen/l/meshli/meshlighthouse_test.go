package meshli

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

func TestMeshLighthouseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCoastal := filepath.Join(dir, "coastal.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "lighthouse",
		"-preset", "coastal",
		"-height", "26.0",
		"-base-radius", "3.4",
		"-top-radius", "1.9",
		"-stripes", "6",
		"-gallery-radius", "2.6",
		"-segments", "24",
		"-tower-color", "#f0eee8",
		"-stripe-color", "#c42820",
		"-roof-color", "#2d5c4e",
		"-light-color", "#ffe28a",
		"-stone-color", "#7a7872",
		"-seed", "7",
		"-json",
		"-o", outCoastal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lighthouse coastal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlthResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCoastal ||
		doc.Preset != "coastal" || doc.Stripes != 6 || doc.Segments != 24 ||
		doc.Submeshes != 5 || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-26.0) > 1e-2 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCoastal)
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

	// Plain text run for pharos preset.
	outPharos := filepath.Join(dir, "pharos.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "lighthouse",
		"-preset", "pharos",
		"-height", "32.0",
		"-o", outPharos,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh lighthouse pharos exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPharos) || !strings.Contains(stdout.String(), "preset=pharos") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLighthouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "lighthouse"},
		{"gen", "mesh", "lighthouse", "extra.glb", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-height", "0", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-base-radius", "0", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-top-radius", "-1", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-gallery-radius", "0", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-stripes", "-1", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-stripes", "25", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "lighthouse", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "lighthouse", "-tower-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad tower-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
