package meshha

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

func TestMeshHarvesterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCombine := filepath.Join(dir, "combine.glb")

	// JSON run for modern grain combine harvester.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "harvester",
		"-preset", "combine",
		"-length", "9.0",
		"-width", "3.5",
		"-height", "4.0",
		"-header-width", "7.6",
		"-auger-angle", "45",
		"-reel-angle", "30",
		"-segments", "20",
		"-seed", "7",
		"-paint-color", "#267332",
		"-header-color", "#e2b620",
		"-steel-color", "#8a929a",
		"-tire-color", "#1e2125",
		"-glass-color", "#15242e",
		"-light-color", "#ffaa24",
		"-json",
		"-o", outCombine,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harvester combine exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhrvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCombine ||
		doc.Preset != "combine" || doc.Segments != 20 || doc.Submeshes != 6 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("harvester not grounded at Y=0: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCombine)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for Dune-style desert spice crawler harvester.
	outSpice := filepath.Join(dir, "spice.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "harvester",
		"-preset", "spice",
		"-header-width", "8.4",
		"-o", outSpice,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harvester spice exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSpice) || !strings.Contains(stdout.String(), "preset=spice") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHarvesterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "harvester"},
		{"gen", "mesh", "harvester", "extra.glb", "-o", outPath},
		{"gen", "mesh", "harvester", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "harvester", "-length", "0", "-o", outPath},
		{"gen", "mesh", "harvester", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "harvester", "-height", "0", "-o", outPath},
		{"gen", "mesh", "harvester", "-header-width", "0", "-o", outPath},
		{"gen", "mesh", "harvester", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "harvester", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "harvester", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
