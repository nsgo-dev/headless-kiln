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

func TestMeshPinballCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outArcade := filepath.Join(dir, "arcade.glb")

	// JSON run for classic 1980s neon arcade pinball machine.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pinball",
		"-preset", "arcade",
		"-length", "1.35",
		"-width", "0.70",
		"-height", "1.90",
		"-playfield-slope", "7.0",
		"-bumpers", "4",
		"-ramps", "2",
		"-segments", "16",
		"-cabinet-color", "#1a2250",
		"-chrome-color", "#dce0e8",
		"-playfield-color", "#14223a",
		"-neon-a", "#ff2a8a",
		"-neon-b", "#22e6ff",
		"-seed", "11",
		"-json",
		"-o", outArcade,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pinball arcade exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpnbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outArcade ||
		doc.Preset != "arcade" || doc.Bumpers != 4 || doc.Ramps != 2 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-1.90) > 5e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outArcade)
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

	// Plain text run for tabletop bagatelle preset.
	outTabletop := filepath.Join(dir, "tabletop.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pinball",
		"-preset", "tabletop",
		"-ramps", "0",
		"-o", outTabletop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pinball tabletop exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTabletop) || !strings.Contains(stdout.String(), "preset=tabletop") || !strings.Contains(stdout.String(), "ramps=0") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPinballCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pinball"},
		{"gen", "mesh", "pinball", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pinball", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "pinball", "-length", "0.1", "-o", outPath},
		{"gen", "mesh", "pinball", "-width", "3.5", "-o", outPath},
		{"gen", "mesh", "pinball", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "pinball", "-playfield-slope", "30", "-o", outPath},
		{"gen", "mesh", "pinball", "-bumpers", "0", "-o", outPath},
		{"gen", "mesh", "pinball", "-bumpers", "9", "-o", outPath},
		{"gen", "mesh", "pinball", "-ramps", "-1", "-o", outPath},
		{"gen", "mesh", "pinball", "-ramps", "4", "-o", outPath},
		{"gen", "mesh", "pinball", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "pinball", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "pinball", "-cabinet-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad cabinet-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
