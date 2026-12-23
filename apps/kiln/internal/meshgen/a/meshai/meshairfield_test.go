package meshai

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

func TestMeshAirfieldCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outModern := filepath.Join(dir, "modern.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "airfield",
		"-preset", "modern",
		"-runway-length", "40",
		"-runway-width", "12",
		"-tower-height", "11",
		"-light-pairs", "8",
		"-windsock=true",
		"-segments", "20",
		"-asphalt-color", "#2d3138",
		"-marking-color", "#f0eee6",
		"-tower-color", "#a0a6ae",
		"-glass-color", "#4a7c9b",
		"-light-color", "#ffaa33",
		"-seed", "7",
		"-json",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh airfield modern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mafdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outModern ||
		doc.Preset != "modern" || doc.LightPairs != 8 || !doc.Windsock ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] < 10.95 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outModern)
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

	outBush := filepath.Join(dir, "bush.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "airfield",
		"-preset", "bush",
		"-windsock=false",
		"-light-pairs", "4",
		"-o", outBush,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh airfield bush exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBush) || !strings.Contains(stdout.String(), "preset=bush") || !strings.Contains(stdout.String(), "windsock=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshAirfieldCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "airfield"},
		{"gen", "mesh", "airfield", "extra.glb", "-o", outPath},
		{"gen", "mesh", "airfield", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "airfield", "-runway-length", "0", "-o", outPath},
		{"gen", "mesh", "airfield", "-runway-width", "-2", "-o", outPath},
		{"gen", "mesh", "airfield", "-tower-height", "0", "-o", outPath},
		{"gen", "mesh", "airfield", "-light-pairs", "-1", "-o", outPath},
		{"gen", "mesh", "airfield", "-light-pairs", "25", "-o", outPath},
		{"gen", "mesh", "airfield", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "airfield", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "airfield", "-asphalt-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad asphalt-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
