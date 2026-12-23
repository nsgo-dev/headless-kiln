package meshhy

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

func TestMeshHydrantCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAmerican := filepath.Join(dir, "american.glb")

	// JSON run for classic American fire hydrant.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hydrant",
		"-style", "american",
		"-height", "0.90",
		"-segments", "24",
		"-bolts=true",
		"-body-color", "#c42820",
		"-cap-color", "#d4a838",
		"-seed", "7",
		"-json",
		"-o", outAmerican,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hydrant american exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhydResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAmerican ||
		doc.Style != "american" || doc.Segments != 24 || !doc.Bolts ||
		doc.Submeshes != 2 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-0.90) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outAmerican)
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

	// Plain text run for bollard without bolts.
	outBollard := filepath.Join(dir, "bollard.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hydrant",
		"-style", "bollard",
		"-height", "0.95",
		"-bolts=false",
		"-o", outBollard,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hydrant bollard exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBollard) || !strings.Contains(stdout.String(), "style=bollard") || !strings.Contains(stdout.String(), "bolts=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHydrantCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hydrant"},
		{"gen", "mesh", "hydrant", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hydrant", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "hydrant", "-height", "0", "-o", outPath},
		{"gen", "mesh", "hydrant", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "hydrant", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "hydrant", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "hydrant", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
