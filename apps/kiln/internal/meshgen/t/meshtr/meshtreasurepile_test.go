package meshtr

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

func TestMeshTreasurePileAllPresets(t *testing.T) {
	presets := []string{"hoard", "pirate", "bullion", "relics", "small", "cursed"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "treasurepile",
				"-preset", preset,
				"-gems", "12",
				"-chalices", "3",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d: stderr=%s stdout=%s", preset, code, stderr.String(), stdout.String())
			}

			var doc mtspResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s unmarshal json: %v\n%s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != preset {
				t.Fatalf("preset %s unexpected doc: %+v", preset, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 3 {
				t.Fatalf("preset %s insufficient geometry: verts=%d tris=%d submeshes=%d", preset, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded at y=0: boundsMin=%v", preset, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s invalid height bounds: min=%v max=%v", preset, doc.BoundsMin, doc.BoundsMax)
			}
			if preset == "cursed" && !doc.HasEmissive {
				t.Fatalf("cursed preset should have emissive emerald material")
			}
			if preset != "cursed" && doc.HasEmissive {
				t.Fatalf("preset %s should not have emissive material", preset)
			}

			// Verify GLB loads cleanly and every vertex/normal is finite.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("preset %s read glb: %v", preset, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("preset %s gltf.Load failed: %v", preset, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s material count mismatch: glb=%d report=%d", preset, len(g.Materials), doc.Submeshes)
			}
			for _, mesh := range g.Meshes {
				for _, prim := range mesh.Primitives {
					for i, p := range prim.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s non-finite position at %d: %v", preset, i, p)
						}
					}
					for i, n := range prim.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("preset %s invalid normal at %d: %v (len=%v)", preset, i, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshTreasurePileDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "hoard1.glb")
	out2 := filepath.Join(dir, "hoard2.glb")

	args := func(out string) []string {
		return []string{
			"gen", "mesh", "treasurepile",
			"-preset", "hoard",
			"-scale", "1.25",
			"-radius", "2.4",
			"-gems", "16",
			"-chalices", "4",
			"-chest",
			"-seed", "99",
			"-out", out,
		}
	}

	var stdout1, stderr1, stdout2, stderr2 bytes.Buffer
	if code := Run(args(out1), nil, &stdout1, &stderr1); code != ExitOK {
		t.Fatalf("run 1 exit %d: %s", code, stderr1.String())
	}
	if code := Run(args(out2), nil, &stdout2, &stderr2); code != ExitOK {
		t.Fatalf("run 2 exit %d: %s", code, stderr2.String())
	}
	if !strings.Contains(stdout1.String(), out1) || !strings.Contains(stdout1.String(), "preset=hoard") || !strings.Contains(stdout1.String(), "chest=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout1.String())
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical deterministic GLB output for identical seed and flags")
	}

	// Verify -chest adds geometry on hoard preset.
	_, repNoChest, err := mtspBuild(mtspOptions{Preset: "hoard", Scale: 1, Gems: 12, Chalices: 3, Chest: false, Seed: 7})
	if err != nil {
		t.Fatalf("mtspBuild without chest: %v", err)
	}
	_, repWithChest, err := mtspBuild(mtspOptions{Preset: "hoard", Scale: 1, Gems: 12, Chalices: 3, Chest: true, Seed: 7})
	if err != nil {
		t.Fatalf("mtspBuild with chest: %v", err)
	}
	if repWithChest.Triangles <= repNoChest.Triangles {
		t.Fatalf("expected -chest to add triangles: without=%d with=%d", repNoChest.Triangles, repWithChest.Triangles)
	}

	// Verify -scale doubles bounding box height.
	_, repS1, err := mtspBuild(mtspOptions{Preset: "small", Scale: 1.0, Gems: 8, Chalices: 1, Seed: 3})
	if err != nil {
		t.Fatalf("mtspBuild scale 1: %v", err)
	}
	_, repS2, err := mtspBuild(mtspOptions{Preset: "small", Scale: 2.0, Gems: 8, Chalices: 1, Seed: 3})
	if err != nil {
		t.Fatalf("mtspBuild scale 2: %v", err)
	}
	if math.Abs(repS2.BoundsMax[1]-repS1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scale 2 to double height: s1=%v s2=%v", repS1.BoundsMax[1], repS2.BoundsMax[1])
	}
}

func TestMeshTreasurePileCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "treasurepile"},
		{"gen", "mesh", "treasurepile", "extra.glb", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-radius", "-0.5", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-gems", "3", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-gems", "25", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-chalices", "-1", "-out", outPath},
		{"gen", "mesh", "treasurepile", "-chalices", "7", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
