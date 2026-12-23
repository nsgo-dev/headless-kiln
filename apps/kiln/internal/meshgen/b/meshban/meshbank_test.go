package meshban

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

func TestMeshBankCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassical := filepath.Join(dir, "classical.glb")

	// JSON run for neoclassical grand bank.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bank",
		"-preset", "classical",
		"-width", "16",
		"-depth", "12",
		"-height", "10.5",
		"-columns", "6",
		"-steps", "5",
		"-segments", "24",
		"-stone-color", "#d8d2c6",
		"-metal-color", "#4a3c2e",
		"-gold-color", "#d4af46",
		"-glass-color", "#243542",
		"-accent-color", "#8c867c",
		"-seed", "7",
		"-json",
		"-o", outClassical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bank classical exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbankResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassical ||
		doc.Preset != "classical" || doc.Columns != 6 || doc.Steps != 5 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outClassical)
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

	// Plain text run for heist vault with open circular door.
	outVault := filepath.Join(dir, "vault.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bank",
		"-preset", "vault",
		"-vault-open", "0.75",
		"-o", outVault,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bank vault exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outVault) || !strings.Contains(stdout.String(), "preset=vault") || !strings.Contains(stdout.String(), "vaultOpen=0.75") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBankCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bank"},
		{"gen", "mesh", "bank", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bank", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "bank", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bank", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "bank", "-height", "0", "-o", outPath},
		{"gen", "mesh", "bank", "-columns", "1", "-o", outPath},
		{"gen", "mesh", "bank", "-columns", "17", "-o", outPath},
		{"gen", "mesh", "bank", "-steps", "0", "-o", outPath},
		{"gen", "mesh", "bank", "-steps", "13", "-o", outPath},
		{"gen", "mesh", "bank", "-vault-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "bank", "-vault-open", "1.5", "-o", outPath},
		{"gen", "mesh", "bank", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "bank", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bank", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
