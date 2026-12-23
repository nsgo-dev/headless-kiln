package meshcol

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

func TestMeshColosseumCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRoman := filepath.Join(dir, "roman.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "colosseum",
		"-preset", "roman",
		"-radius-x", "30",
		"-radius-z", "24",
		"-height", "18",
		"-tiers", "3",
		"-bays", "24",
		"-seat-rows", "8",
		"-stone-color", "#d4c5a9",
		"-sand-color", "#c9ab7a",
		"-trim-color", "#bfb094",
		"-accent-color", "#9e2a2b",
		"-seed", "7",
		"-json",
		"-o", outRoman,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh colosseum roman exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mclsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRoman ||
		doc.Preset != "roman" || doc.Tiers != 3 || doc.Bays != 24 || doc.SeatRows != 8 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || math.Abs(doc.BoundsMax[1]-18.0) > 0.5 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outRoman)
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

	// Plain text run for sci-fi preset.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "colosseum",
		"-preset", "scifi",
		"-radius-x", "26",
		"-radius-z", "26",
		"-height", "15",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh colosseum scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshColosseumCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "colosseum"},
		{"gen", "mesh", "colosseum", "extra.glb", "-o", outPath},
		{"gen", "mesh", "colosseum", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "colosseum", "-radius-x", "0", "-o", outPath},
		{"gen", "mesh", "colosseum", "-radius-z", "-2", "-o", outPath},
		{"gen", "mesh", "colosseum", "-height", "0", "-o", outPath},
		{"gen", "mesh", "colosseum", "-tiers", "0", "-o", outPath},
		{"gen", "mesh", "colosseum", "-tiers", "6", "-o", outPath},
		{"gen", "mesh", "colosseum", "-bays", "7", "-o", outPath},
		{"gen", "mesh", "colosseum", "-bays", "65", "-o", outPath},
		{"gen", "mesh", "colosseum", "-seat-rows", "2", "-o", outPath},
		{"gen", "mesh", "colosseum", "-seat-rows", "25", "-o", outPath},
		{"gen", "mesh", "colosseum", "-damage", "-0.1", "-o", outPath},
		{"gen", "mesh", "colosseum", "-damage", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "colosseum", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
