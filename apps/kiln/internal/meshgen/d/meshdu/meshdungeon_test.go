package meshdu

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

func TestMeshDungeonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHall := filepath.Join(dir, "boss_hall.glb")

	// JSON run for grand boss hall preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dungeon",
		"-preset", "hall",
		"-length", "10.0",
		"-width", "6.4",
		"-height", "4.8",
		"-bays", "4",
		"-torches=true",
		"-pillars=true",
		"-segments", "16",
		"-stone-color", "#5a5856",
		"-floor-color", "#3e3d3b",
		"-iron-color", "#26282c",
		"-glow-color", "#ff7824",
		"-seed", "11",
		"-json",
		"-o", outHall,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dungeon hall exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdngResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHall ||
		doc.Preset != "hall" || doc.Bays != 4 || doc.Segments != 16 || !doc.Torches || !doc.Pillars ||
		doc.Submeshes < 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-4.8) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outHall)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for flooded crypt room with custom water color.
	outFlooded := filepath.Join(dir, "flooded_crypt.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "dungeon",
		"-preset", "flooded",
		"-length", "8.5",
		"-width", "5.0",
		"-height", "3.8",
		"-water-color", "#1f3f3a",
		"-torches=false",
		"-o", outFlooded,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh dungeon flooded exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFlooded) || !strings.Contains(stdout.String(), "preset=flooded") || !strings.Contains(stdout.String(), "torches=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDungeonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dungeon"},
		{"gen", "mesh", "dungeon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dungeon", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "dungeon", "-length", "0", "-o", outPath},
		{"gen", "mesh", "dungeon", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "dungeon", "-height", "0", "-o", outPath},
		{"gen", "mesh", "dungeon", "-bays", "0", "-o", outPath},
		{"gen", "mesh", "dungeon", "-bays", "13", "-o", outPath},
		{"gen", "mesh", "dungeon", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "dungeon", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "dungeon", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
