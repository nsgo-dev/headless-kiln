package meshpi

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

func TestMeshPillarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDoric := filepath.Join(dir, "doric.glb")

	// JSON run for fluted doric column.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pillar",
		"-style", "doric",
		"-height", "4.5",
		"-radius", "0.4",
		"-sides", "24",
		"-flutes", "16",
		"-taper", "0.85",
		"-shaft-color", "#d8d0c4",
		"-trim-color", "#9a9288",
		"-json",
		"-o", outDoric,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pillar doric exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mplrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDoric ||
		doc.Style != "doric" || doc.Sides != 24 || doc.Flutes != 16 ||
		doc.Submeshes != 2 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-4.5) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outDoric)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for broken pillar with seed.
	outBroken := filepath.Join(dir, "broken.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pillar",
		"-style", "broken",
		"-height", "3.6",
		"-seed", "17",
		"-o", outBroken,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pillar broken exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBroken) || !strings.Contains(stdout.String(), "style=broken") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPillarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pillar"},
		{"gen", "mesh", "pillar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pillar", "-style", "corinthian", "-o", outPath},
		{"gen", "mesh", "pillar", "-height", "0", "-o", outPath},
		{"gen", "mesh", "pillar", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "pillar", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "pillar", "-sides", "3", "-o", outPath},
		{"gen", "mesh", "pillar", "-sides", "65", "-o", outPath},
		{"gen", "mesh", "pillar", "-flutes", "-1", "-o", outPath},
		{"gen", "mesh", "pillar", "-flutes", "33", "-o", outPath},
		{"gen", "mesh", "pillar", "-taper", "0.2", "-o", outPath},
		{"gen", "mesh", "pillar", "-taper", "1.6", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "pillar", "-shaft-color", "bad", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
