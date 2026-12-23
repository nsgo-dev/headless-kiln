package meshgr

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

func TestMeshGramophoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVictorian := filepath.Join(dir, "victorian.glb")

	// JSON run for classic Victorian brass morning-glory gramophone.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gramophone",
		"-preset", "victorian",
		"-base-width", "0.38",
		"-base-height", "0.19",
		"-horn-length", "0.52",
		"-horn-radius", "0.24",
		"-horn-flutes", "10",
		"-crank-angle", "45",
		"-segments", "24",
		"-wood-color", "#5c2e16",
		"-brass-color", "#d4a63a",
		"-vinyl-color", "#141418",
		"-felt-color", "#1d5e3a",
		"-label-color", "#b82028",
		"-seed", "7",
		"-json",
		"-o", outVictorian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gramophone victorian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVictorian ||
		doc.Preset != "victorian" || doc.HornFlutes != 10 || doc.Segments != 24 ||
		doc.Submeshes != 5 || doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outVictorian)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in victorian GLB, got %d", len(g.Materials))
	}

	// Plain text run for steampunk preset with emissive vacuum tubes.
	outSteampunk := filepath.Join(dir, "steampunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gramophone",
		"-preset", "steampunk",
		"-o", outSteampunk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gramophone steampunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSteampunk) || !strings.Contains(stdout.String(), "preset=steampunk") || !strings.Contains(stdout.String(), "submeshes=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGramophoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gramophone"},
		{"gen", "mesh", "gramophone", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gramophone", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "gramophone", "-base-width", "0", "-o", outPath},
		{"gen", "mesh", "gramophone", "-base-height", "-0.2", "-o", outPath},
		{"gen", "mesh", "gramophone", "-horn-length", "0", "-o", outPath},
		{"gen", "mesh", "gramophone", "-horn-radius", "-0.1", "-o", outPath},
		{"gen", "mesh", "gramophone", "-horn-flutes", "-1", "-o", outPath},
		{"gen", "mesh", "gramophone", "-horn-flutes", "25", "-o", outPath},
		{"gen", "mesh", "gramophone", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "gramophone", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "gramophone", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
