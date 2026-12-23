package meshtr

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

func TestMeshTractorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFarm := filepath.Join(dir, "farm.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tractor",
		"-preset", "farm",
		"-length", "4.6",
		"-width", "2.4",
		"-height", "2.9",
		"-rear-wheel-radius", "0.88",
		"-front-wheel-radius", "0.54",
		"-cab=true",
		"-segments", "20",
		"-paint-color", "#2f6f2c",
		"-rim-color", "#e5b822",
		"-tire-color", "#1d1f22",
		"-glass-color", "#1a2c36",
		"-light-color", "#fff2c6",
		"-seed", "7",
		"-json",
		"-o", outFarm,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tractor farm exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrctResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFarm ||
		doc.Preset != "farm" || doc.Segments != 20 || !doc.Cab ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outFarm)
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

	// Plain text run for loader preset with custom lift.
	outLoader := filepath.Join(dir, "loader.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tractor",
		"-preset", "loader",
		"-loader-lift", "0.65",
		"-cab=false",
		"-o", outLoader,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tractor loader exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLoader) || !strings.Contains(stdout.String(), "preset=loader") || !strings.Contains(stdout.String(), "cab=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTractorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tractor"},
		{"gen", "mesh", "tractor", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tractor", "-preset", "combine", "-o", outPath},
		{"gen", "mesh", "tractor", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "tractor", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "tractor", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "tractor", "-rear-wheel-radius", "-0.5", "-o", outPath},
		{"gen", "mesh", "tractor", "-front-wheel-radius", "-0.5", "-o", outPath},
		{"gen", "mesh", "tractor", "-loader-lift", "-0.1", "-o", outPath},
		{"gen", "mesh", "tractor", "-loader-lift", "1.5", "-o", outPath},
		{"gen", "mesh", "tractor", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "tractor", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "tractor", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
