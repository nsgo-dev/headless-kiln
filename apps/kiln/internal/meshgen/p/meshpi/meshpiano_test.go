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

func TestMeshPianoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGrand := filepath.Join(dir, "grand.glb")

	// JSON run for concert grand piano.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "piano",
		"-preset", "grand",
		"-lid-angle", "40",
		"-bench=true",
		"-octaves", "7",
		"-segments", "24",
		"-body-color", "#121216",
		"-brass-color", "#d4a842",
		"-felt-color", "#8b1c24",
		"-seed", "7",
		"-json",
		"-o", outGrand,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh piano grand exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpnoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGrand ||
		doc.Preset != "grand" || doc.Segments != 24 || !doc.Bench || doc.Octaves != 7 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outGrand)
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

	// Plain text run for synth preset without bench.
	outSynth := filepath.Join(dir, "synth.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "piano",
		"-preset", "synth",
		"-bench=false",
		"-o", outSynth,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh piano synth exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSynth) || !strings.Contains(stdout.String(), "preset=synth") || !strings.Contains(stdout.String(), "bench=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPianoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "piano"},
		{"gen", "mesh", "piano", "extra.glb", "-o", outPath},
		{"gen", "mesh", "piano", "-preset", "organ", "-o", outPath},
		{"gen", "mesh", "piano", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "piano", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "piano", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "piano", "-lid-angle", "-1", "-o", outPath},
		{"gen", "mesh", "piano", "-lid-angle", "80", "-o", outPath},
		{"gen", "mesh", "piano", "-octaves", "1", "-o", outPath},
		{"gen", "mesh", "piano", "-octaves", "9", "-o", outPath},
		{"gen", "mesh", "piano", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "piano", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "piano", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
