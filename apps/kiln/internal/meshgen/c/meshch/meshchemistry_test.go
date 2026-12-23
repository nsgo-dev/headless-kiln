package meshch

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

func TestMeshChemistryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDistill := filepath.Join(dir, "distillation.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chemistry",
		"-preset", "distillation",
		"-scale", "1.2",
		"-width", "0.80",
		"-height", "0.60",
		"-tubes", "6",
		"-flasks", "2",
		"-segments", "20",
		"-stand-color", "#2b3038",
		"-glass-color", "#d8f0f8",
		"-fluid-a-color", "#18e090",
		"-fluid-b-color", "#38b8ff",
		"-flame-color", "#2c8cff",
		"-seed", "7",
		"-json",
		"-o", outDistill,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chemistry distillation exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDistill ||
		doc.Preset != "distillation" || doc.Tubes != 6 || doc.Flasks != 2 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	wantH := 0.60 * 1.2
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-wantH) > 1e-2 {
		t.Fatalf("unexpected bounds: min=%v max=%v wantH=%v", doc.BoundsMin, doc.BoundsMax, wantH)
	}

	data, err := os.ReadFile(outDistill)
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

	// Plain text run for alchemist preset with preset default colors.
	outAlch := filepath.Join(dir, "alchemist.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chemistry",
		"-preset", "alchemist",
		"-tubes", "5",
		"-flasks", "3",
		"-o", outAlch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chemistry alchemist exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAlch) || !strings.Contains(stdout.String(), "preset=alchemist") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshChemistryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "chemistry"},
		{"gen", "mesh", "chemistry", "extra.glb", "-o", outPath},
		{"gen", "mesh", "chemistry", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "chemistry", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "chemistry", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "chemistry", "-height", "0", "-o", outPath},
		{"gen", "mesh", "chemistry", "-tubes", "1", "-o", outPath},
		{"gen", "mesh", "chemistry", "-tubes", "17", "-o", outPath},
		{"gen", "mesh", "chemistry", "-flasks", "0", "-o", outPath},
		{"gen", "mesh", "chemistry", "-flasks", "7", "-o", outPath},
		{"gen", "mesh", "chemistry", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "chemistry", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "chemistry", "-fluid-a-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad fluid-a-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
