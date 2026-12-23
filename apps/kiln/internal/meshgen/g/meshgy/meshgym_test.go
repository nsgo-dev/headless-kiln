package meshgy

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

func TestMeshGymCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRack := filepath.Join(dir, "powerrack.glb")

	// JSON run for power-rack squat cage.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gym",
		"-preset", "powerrack",
		"-width", "1.50",
		"-depth", "1.60",
		"-height", "2.25",
		"-plates", "4",
		"-bench=true",
		"-segments", "24",
		"-frame-color", "#1f2329",
		"-chrome-color", "#d8dce2",
		"-rubber-color", "#181a1e",
		"-pad-color", "#8c1d22",
		"-accent-color", "#d62828",
		"-seed", "7",
		"-json",
		"-o", outRack,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gym powerrack exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgymResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRack ||
		doc.Preset != "powerrack" || doc.Plates != 4 || !doc.Bench ||
		doc.Segments != 24 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outRack)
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

	// Plain text run for cardio pair (with emissive LED console).
	outCardio := filepath.Join(dir, "cardio.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gym",
		"-preset", "cardio",
		"-bench=false",
		"-o", outCardio,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gym cardio exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCardio) || !strings.Contains(stdout.String(), "preset=cardio") || !strings.Contains(stdout.String(), "bench=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGymCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gym"},
		{"gen", "mesh", "gym", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gym", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "gym", "-width", "0", "-o", outPath},
		{"gen", "mesh", "gym", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "gym", "-height", "0", "-o", outPath},
		{"gen", "mesh", "gym", "-plates", "-1", "-o", outPath},
		{"gen", "mesh", "gym", "-plates", "9", "-o", outPath},
		{"gen", "mesh", "gym", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "gym", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "gym", "-frame-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad frame-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
