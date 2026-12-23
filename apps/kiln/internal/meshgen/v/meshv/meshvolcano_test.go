package meshv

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

func TestMeshVolcanoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outIsland := filepath.Join(dir, "island.glb")

	// JSON run for volcanic island preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "volcano",
		"-preset", "island",
		"-base-radius", "18",
		"-height", "11",
		"-crater-radius", "3.2",
		"-crater-depth", "2.4",
		"-lava-flows", "3",
		"-rings", "20",
		"-segments", "36",
		"-roughness-amp", "0.55",
		"-rock-color", "#262428",
		"-ash-color", "#4c484a",
		"-lava-color", "#ff5210",
		"-water-color", "#124e6b",
		"-seed", "7",
		"-json",
		"-o", outIsland,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh volcano island exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvlcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outIsland ||
		doc.Preset != "island" || doc.Rings != 20 || doc.Segments != 36 ||
		doc.LavaFlows != 3 || doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded volcano at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outIsland)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in island GLB, got %d", len(g.Materials))
	}

	// Plain text run for active erupting volcano.
	outActive := filepath.Join(dir, "active.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "volcano",
		"-preset", "active",
		"-lava-flows", "5",
		"-o", outActive,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh volcano active exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outActive) || !strings.Contains(stdout.String(), "preset=active") || !strings.Contains(stdout.String(), "flows=5") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshVolcanoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "volcano"},
		{"gen", "mesh", "volcano", "extra.glb", "-o", outPath},
		{"gen", "mesh", "volcano", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "volcano", "-base-radius", "0", "-o", outPath},
		{"gen", "mesh", "volcano", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "volcano", "-base-radius", "10", "-crater-radius", "10", "-o", outPath},
		{"gen", "mesh", "volcano", "-height", "10", "-crater-depth", "10", "-o", outPath},
		{"gen", "mesh", "volcano", "-lava-flows", "17", "-o", outPath},
		{"gen", "mesh", "volcano", "-rings", "5", "-o", outPath},
		{"gen", "mesh", "volcano", "-segments", "11", "-o", outPath},
		{"gen", "mesh", "volcano", "-roughness-amp", "-0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "volcano", "-lava-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad lava-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
