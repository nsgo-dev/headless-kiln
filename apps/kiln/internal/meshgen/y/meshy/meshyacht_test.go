package meshy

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

func TestMeshYachtCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSuper := filepath.Join(dir, "superyacht.glb")

	// JSON run for multi-deck superyacht.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "yacht",
		"-preset", "superyacht",
		"-length", "52",
		"-beam", "10",
		"-height", "12.5",
		"-decks", "3",
		"-mast-height", "7",
		"-segments", "24",
		"-hull-color", "#f4f6f8",
		"-deck-color", "#b8844e",
		"-glass-color", "#0d1826",
		"-trim-color", "#d8dfe6",
		"-accent-color", "#38c8e8",
		"-seed", "7",
		"-json",
		"-o", outSuper,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh yacht superyacht exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mychResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSuper ||
		doc.Preset != "superyacht" || doc.Decks != 3 || doc.Segments != 24 ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded yacht, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSuper)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >= 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for sailing yacht with default sails enabled.
	outSailing := filepath.Join(dir, "sailing.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "yacht",
		"-preset", "sailing",
		"-o", outSailing,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh yacht sailing exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSailing) ||
		!strings.Contains(stdout.String(), "preset=sailing") ||
		!strings.Contains(stdout.String(), "sails=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshYachtCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "yacht"},
		{"gen", "mesh", "yacht", "extra.glb", "-o", outPath},
		{"gen", "mesh", "yacht", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "yacht", "-length", "0", "-o", outPath},
		{"gen", "mesh", "yacht", "-length", "-5", "-o", outPath},
		{"gen", "mesh", "yacht", "-beam", "-2", "-o", outPath},
		{"gen", "mesh", "yacht", "-height", "0", "-o", outPath},
		{"gen", "mesh", "yacht", "-decks", "0", "-o", outPath},
		{"gen", "mesh", "yacht", "-decks", "6", "-o", outPath},
		{"gen", "mesh", "yacht", "-mast-height", "-1", "-o", outPath},
		{"gen", "mesh", "yacht", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "yacht", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "yacht", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
