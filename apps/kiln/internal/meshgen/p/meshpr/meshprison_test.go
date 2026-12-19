package meshpr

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

func TestMeshPrisonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCompound := filepath.Join(dir, "compound.glb")

	// JSON run for maximum-security penitentiary compound.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshprison",
		"-preset", "compound",
		"-length", "26",
		"-width", "20",
		"-height", "9.0",
		"-cells", "6",
		"-tiers", "2",
		"-towers", "4",
		"-segments", "16",
		"-concrete-color", "#848782",
		"-steel-color", "#2f343a",
		"-wire-color", "#929aa2",
		"-glass-color", "#2c495b",
		"-light-color", "#ffd072",
		"-seed", "7",
		"-json",
		"-o", outCompound,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshprison compound exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mprsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshprison" || doc.Output != outCompound ||
		doc.Preset != "compound" || doc.Cells != 6 || doc.Tiers != 2 || doc.Towers != 4 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-9.0) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCompound)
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

	// Plain text run for sci-fi orbital detention block.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshprison",
		"-preset", "scifi",
		"-cells", "5",
		"-tiers", "2",
		"-light-color", "#ff3b24",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshprison scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPrisonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshprison"},
		{"meshprison", "extra.glb", "-o", outPath},
		{"meshprison", "-preset", "unknown", "-o", outPath},
		{"meshprison", "-length", "0", "-o", outPath},
		{"meshprison", "-width", "-2", "-o", outPath},
		{"meshprison", "-height", "0", "-o", outPath},
		{"meshprison", "-cells", "0", "-o", outPath},
		{"meshprison", "-cells", "25", "-o", outPath},
		{"meshprison", "-tiers", "0", "-o", outPath},
		{"meshprison", "-tiers", "5", "-o", outPath},
		{"meshprison", "-towers", "-1", "-o", outPath},
		{"meshprison", "-towers", "9", "-o", outPath},
		{"meshprison", "-segments", "5", "-o", outPath},
		{"meshprison", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshprison", "-concrete-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad concrete-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
