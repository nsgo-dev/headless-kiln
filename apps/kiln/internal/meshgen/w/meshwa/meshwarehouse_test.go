package meshwa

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

func TestMeshWarehouseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLogistics := filepath.Join(dir, "logistics.glb")

	// JSON run for logistics warehouse preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "warehouse",
		"-preset", "logistics",
		"-length", "26",
		"-width", "15",
		"-height", "7.5",
		"-dock-bays", "4",
		"-door-open", "0.35",
		"-segments", "20",
		"-seed", "7",
		"-wall-color", "#b8bfc6",
		"-roof-color", "#58626c",
		"-door-color", "#d6dce0",
		"-trim-color", "#6c737a",
		"-accent-color", "#eab308",
		"-json",
		"-o", outLogistics,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh warehouse logistics exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwrhResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLogistics ||
		doc.Preset != "logistics" || doc.DockBays != 4 || doc.Segments != 20 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded warehouse (boundsMin[1]==0), got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLogistics)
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

	// Plain text run for scifi cargo bay preset.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "warehouse",
		"-preset", "scifi",
		"-dock-bays", "2",
		"-door-open", "0.5",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh warehouse scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "bays=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWarehouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "warehouse"},
		{"gen", "mesh", "warehouse", "extra.glb", "-o", outPath},
		{"gen", "mesh", "warehouse", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "warehouse", "-length", "0", "-o", outPath},
		{"gen", "mesh", "warehouse", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "warehouse", "-height", "0", "-o", outPath},
		{"gen", "mesh", "warehouse", "-dock-bays", "0", "-o", outPath},
		{"gen", "mesh", "warehouse", "-dock-bays", "13", "-o", outPath},
		{"gen", "mesh", "warehouse", "-roof-pitch", "4", "-o", outPath},
		{"gen", "mesh", "warehouse", "-roof-pitch", "61", "-o", outPath},
		{"gen", "mesh", "warehouse", "-door-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "warehouse", "-door-open", "1.1", "-o", outPath},
		{"gen", "mesh", "warehouse", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "warehouse", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "warehouse", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
