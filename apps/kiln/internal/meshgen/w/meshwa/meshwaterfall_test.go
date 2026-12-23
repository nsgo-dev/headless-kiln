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

func TestMeshWaterfallCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCliff := filepath.Join(dir, "cliff.glb")

	// JSON run for cliff preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "waterfall",
		"-preset", "cliff",
		"-width", "5.0",
		"-height", "6.5",
		"-depth", "4.8",
		"-pool-radius", "2.2",
		"-foam-amount", "0.8",
		"-segments", "18",
		"-rock-color", "#454a4f",
		"-water-color", "#2b82a8",
		"-foam-color", "#edf6fb",
		"-moss-color", "#3b6e38",
		"-seed", "7",
		"-json",
		"-o", outCliff,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh waterfall cliff exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwflResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCliff ||
		doc.Preset != "cliff" || doc.Segments != 18 || doc.Submeshes != 4 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCliff)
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

	// Plain text run for arcane preset.
	outArcane := filepath.Join(dir, "arcane.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "waterfall",
		"-preset", "arcane",
		"-height", "7.0",
		"-tiers", "4",
		"-foam-amount", "0.6",
		"-o", outArcane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh waterfall arcane exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outArcane) || !strings.Contains(stdout.String(), "preset=arcane") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWaterfallCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "waterfall"},
		{"gen", "mesh", "waterfall", "extra.glb", "-o", outPath},
		{"gen", "mesh", "waterfall", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "waterfall", "-width", "0", "-o", outPath},
		{"gen", "mesh", "waterfall", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "waterfall", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "waterfall", "-tiers", "0", "-o", outPath},
		{"gen", "mesh", "waterfall", "-tiers", "9", "-o", outPath},
		{"gen", "mesh", "waterfall", "-pool-radius", "-2", "-o", outPath},
		{"gen", "mesh", "waterfall", "-foam-amount", "-0.1", "-o", outPath},
		{"gen", "mesh", "waterfall", "-foam-amount", "1.5", "-o", outPath},
		{"gen", "mesh", "waterfall", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "waterfall", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "waterfall", "-water-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad water-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
