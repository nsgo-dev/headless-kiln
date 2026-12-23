package meshma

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

func TestMeshMausoleumCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassical := filepath.Join(dir, "classical.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mausoleum",
		"-preset", "classical",
		"-width", "6.0",
		"-depth", "7.5",
		"-height", "5.8",
		"-steps", "4",
		"-columns", "6",
		"-door-open", "0.5",
		"-segments", "18",
		"-stone-color", "#e8e3db",
		"-roof-color", "#525860",
		"-metal-color", "#705336",
		"-accent-color", "#8f8b84",
		"-glow-color", "#ffbc64",
		"-seed", "7",
		"-json",
		"-o", outClassical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mausoleum classical exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmslResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassical ||
		doc.Preset != "classical" || doc.Steps != 4 || doc.Columns != 6 ||
		doc.Segments != 18 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-5.8) > 0.25 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outClassical)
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

	// Plain text run for rotunda preset.
	outRotunda := filepath.Join(dir, "rotunda.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mausoleum",
		"-preset", "rotunda",
		"-columns", "8",
		"-o", outRotunda,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mausoleum rotunda exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRotunda) || !strings.Contains(stdout.String(), "preset=rotunda") || !strings.Contains(stdout.String(), "columns=8") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMausoleumCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mausoleum"},
		{"gen", "mesh", "mausoleum", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-width", "0", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-height", "0", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-steps", "0", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-steps", "9", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-columns", "1", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-columns", "17", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-door-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-door-open", "1.2", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "mausoleum", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "mausoleum", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
