package meshbo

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

func TestMeshBowlingCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLane := filepath.Join(dir, "lane.glb")

	// JSON run for classic maple bowling alley lane.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bowling",
		"-preset", "lane",
		"-length", "14.0",
		"-width", "1.6",
		"-pins", "10",
		"-balls", "4",
		"-gutters=true",
		"-segments", "16",
		"-wood-color", "#d8a45c",
		"-gutter-color", "#1e2026",
		"-pin-color", "#f2efe8",
		"-stripe-color", "#cc2229",
		"-ball-color", "#1b4fd8",
		"-neon-color", "#00e5ff",
		"-seed", "7",
		"-json",
		"-o", outLane,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bowling lane exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbwlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLane ||
		doc.Preset != "lane" || doc.Pins != 10 || doc.Balls != 4 || !doc.Gutters ||
		doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("unexpected ground bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outLane)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for skittles preset without gutters.
	outSkittles := filepath.Join(dir, "skittles.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bowling",
		"-preset", "skittles",
		"-pins", "9",
		"-balls", "3",
		"-gutters=false",
		"-o", outSkittles,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bowling skittles exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSkittles) || !strings.Contains(stdout.String(), "preset=skittles") || !strings.Contains(stdout.String(), "gutters=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBowlingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bowling"},
		{"gen", "mesh", "bowling", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bowling", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "bowling", "-length", "0", "-o", outPath},
		{"gen", "mesh", "bowling", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "bowling", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bowling", "-pins", "-1", "-o", outPath},
		{"gen", "mesh", "bowling", "-pins", "11", "-o", outPath},
		{"gen", "mesh", "bowling", "-balls", "-1", "-o", outPath},
		{"gen", "mesh", "bowling", "-balls", "13", "-o", outPath},
		{"gen", "mesh", "bowling", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "bowling", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "bowling", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
