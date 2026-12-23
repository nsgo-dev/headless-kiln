package meshfa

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

func TestMeshFactoryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBrick := filepath.Join(dir, "brick.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "factory",
		"-preset", "brick",
		"-length", "26",
		"-width", "15",
		"-height", "10",
		"-stacks", "2",
		"-stack-height", "24",
		"-bays", "6",
		"-segments", "16",
		"-wall-color", "#923d2e",
		"-roof-color", "#384048",
		"-metal-color", "#303438",
		"-glass-color", "#6a90a6",
		"-accent-color", "#f04820",
		"-seed", "7",
		"-json",
		"-o", outBrick,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh factory brick exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfctResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBrick ||
		doc.Preset != "brick" || doc.Stacks != 2 || doc.Bays != 6 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] < 24.0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outBrick)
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

	// Plain text run for foundry preset.
	outFoundry := filepath.Join(dir, "foundry.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "factory",
		"-preset", "foundry",
		"-stacks", "3",
		"-o", outFoundry,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh factory foundry exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFoundry) || !strings.Contains(stdout.String(), "preset=foundry") || !strings.Contains(stdout.String(), "stacks=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFactoryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "factory"},
		{"gen", "mesh", "factory", "extra.glb", "-o", outPath},
		{"gen", "mesh", "factory", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "factory", "-length", "0", "-o", outPath},
		{"gen", "mesh", "factory", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "factory", "-height", "0", "-o", outPath},
		{"gen", "mesh", "factory", "-stacks", "-1", "-o", outPath},
		{"gen", "mesh", "factory", "-stacks", "9", "-o", outPath},
		{"gen", "mesh", "factory", "-stack-height", "0", "-o", outPath},
		{"gen", "mesh", "factory", "-bays", "1", "-o", outPath},
		{"gen", "mesh", "factory", "-bays", "13", "-o", outPath},
		{"gen", "mesh", "factory", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "factory", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "factory", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
