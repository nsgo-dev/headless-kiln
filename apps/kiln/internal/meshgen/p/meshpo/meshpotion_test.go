package meshpo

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

func TestMeshPotionCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "elixir.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "potion",
		"-style", "elixir",
		"-height", "0.30",
		"-fill", "0.80",
		"-glow=true",
		"-cork=true",
		"-liquid-color", "#2888ff",
		"-glass-color", "#d8eef8",
		"-cork-color", "#8b5a2b",
		"-seed", "42",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh potion exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mptnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "elixir" || !doc.Glow || !doc.Cork || doc.Submeshes != 4 || doc.Triangles <= 50 {
		t.Fatalf("unexpected elixir report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 || math.Abs(doc.BoundsMax[1]-0.30) > 1e-4 {
		t.Fatalf("unexpected Y bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", outPath, err)
	}
	if len(gdoc.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text output for empty uncorked round bottle.
	emptyOut := filepath.Join(dir, "empty_round.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "potion",
		"-style", "round",
		"-fill", "0",
		"-cork=false",
		"-o", emptyOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh potion empty round exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=round") || !strings.Contains(stdout.String(), "1 submeshes") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshPotionCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "potion", "-style", "round"}},
		{"extra positional arg", []string{"gen", "mesh", "potion", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "potion", "-style", "cauldron", "-o", outPath}},
		{"non-positive height", []string{"gen", "mesh", "potion", "-height", "0", "-o", outPath}},
		{"fill above 1", []string{"gen", "mesh", "potion", "-fill", "1.5", "-o", outPath}},
		{"fill below 0", []string{"gen", "mesh", "potion", "-fill", "-0.1", "-o", outPath}},
		{"bad liquid color", []string{"gen", "mesh", "potion", "-liquid-color", "crimson", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
