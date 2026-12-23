package meshsu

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

func TestMeshSupercomputerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCray := filepath.Join(dir, "cray.glb")

	// JSON run for iconic 1976 Cray-1 preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "supercomputer",
		"-preset", "cray",
		"-radius", "1.45",
		"-height", "2.10",
		"-columns", "12",
		"-stages", "5",
		"-cables", "12",
		"-segments", "24",
		"-chassis-color", "#232830",
		"-accent-color", "#b8252a",
		"-gold-color", "#d4a63a",
		"-bench-color", "#3a2c26",
		"-glow-color", "#2ef2ff",
		"-seed", "7",
		"-json",
		"-o", outCray,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh supercomputer cray exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mspcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCray ||
		doc.Preset != "cray" || doc.Columns != 12 || doc.Stages != 5 || doc.Cables != 12 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-2.10) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCray)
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

	// Plain text run for quantum chandelier preset.
	outQuantum := filepath.Join(dir, "quantum.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "supercomputer",
		"-preset", "quantum",
		"-height", "2.40",
		"-stages", "6",
		"-cables", "20",
		"-o", outQuantum,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh supercomputer quantum exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outQuantum) ||
		!strings.Contains(stdout.String(), "preset=quantum") ||
		!strings.Contains(stdout.String(), "stages=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSupercomputerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "supercomputer"},
		{"gen", "mesh", "supercomputer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-columns", "3", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-columns", "25", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-stages", "1", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-stages", "11", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-cables", "-1", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-cables", "49", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "supercomputer", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "supercomputer", "-glow-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glow-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
