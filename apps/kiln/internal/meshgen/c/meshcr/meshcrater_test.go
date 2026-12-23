package meshcr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCraterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLunar := filepath.Join(dir, "lunar.glb")

	// JSON run for lunar impact crater.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "crater",
		"-preset", "lunar",
		"-radius", "5.0",
		"-depth", "1.5",
		"-rim-height", "0.65",
		"-central-peak", "0.45",
		"-ejecta", "20",
		"-rings", "20",
		"-segments", "36",
		"-noise", "0.3",
		"-seed", "7",
		"-ground-color", "#8a8b8e",
		"-rim-color", "#6e7075",
		"-floor-color", "#5e6066",
		"-accent-color", "#9b9ca2",
		"-json",
		"-o", outLunar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crater lunar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLunar ||
		doc.Preset != "lunar" || doc.Rings != 20 || doc.Segments != 36 || doc.EjectaCount != 20 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] >= 0 || doc.BoundsMax[1] <= 0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outLunar)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for alien crystal crater.
	outAlien := filepath.Join(dir, "alien.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "crater",
		"-preset", "alien",
		"-radius", "3.5",
		"-ejecta", "12",
		"-o", outAlien,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crater alien exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAlien) || !strings.Contains(stdout.String(), "preset=alien") || !strings.Contains(stdout.String(), "ejecta=12") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCraterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "crater"},
		{"gen", "mesh", "crater", "extra.glb", "-o", outPath},
		{"gen", "mesh", "crater", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "crater", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "crater", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "crater", "-rim-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "crater", "-central-peak", "1.5", "-o", outPath},
		{"gen", "mesh", "crater", "-ejecta", "201", "-o", outPath},
		{"gen", "mesh", "crater", "-rings", "7", "-o", outPath},
		{"gen", "mesh", "crater", "-segments", "11", "-o", outPath},
		{"gen", "mesh", "crater", "-noise", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "crater", "-ground-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad ground-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
