package meshci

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

func TestMeshCircusCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBigTop := filepath.Join(dir, "bigtop.glb")

	// JSON run for classic big-top circus tent.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "circus",
		"-preset", "bigtop",
		"-radius", "6.5",
		"-wall-height", "3.4",
		"-peak-height", "9.0",
		"-stripes", "16",
		"-poles", "12",
		"-guy-ropes=true",
		"-segments", "24",
		"-seed", "7",
		"-stripe-a-color", "#c82222",
		"-stripe-b-color", "#f2ede4",
		"-json",
		"-o", outBigTop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh circus bigtop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBigTop ||
		doc.Preset != "bigtop" || doc.Stripes != 16 || doc.Poles != 12 || !doc.GuyRopes ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] <= 9.0 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outBigTop)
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

	// Plain text run for royal pavilion without guy-ropes.
	outRoyal := filepath.Join(dir, "royal.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "circus",
		"-preset", "royal",
		"-guy-ropes=false",
		"-o", outRoyal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh circus royal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRoyal) || !strings.Contains(stdout.String(), "preset=royal") || !strings.Contains(stdout.String(), "guyRopes=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCircusCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "circus"},
		{"gen", "mesh", "circus", "extra.glb", "-o", outPath},
		{"gen", "mesh", "circus", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "circus", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "circus", "-wall-height", "-1", "-o", outPath},
		{"gen", "mesh", "circus", "-wall-height", "4", "-peak-height", "4", "-o", outPath},
		{"gen", "mesh", "circus", "-stripes", "3", "-o", outPath},
		{"gen", "mesh", "circus", "-stripes", "65", "-o", outPath},
		{"gen", "mesh", "circus", "-poles", "3", "-o", outPath},
		{"gen", "mesh", "circus", "-poles", "33", "-o", outPath},
		{"gen", "mesh", "circus", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "circus", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "circus", "-stripe-a-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stripe-a-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
