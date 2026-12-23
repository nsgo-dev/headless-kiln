package meshlo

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

func TestMeshLongshipAllStyles(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{name: "drakkar", minSubmeshes: 9},
		{name: "knarr", minSubmeshes: 9},
		{name: "snekkja", minSubmeshes: 9},
	}
	dir := t.TempDir()

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "longship",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh longship %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlngsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("expected non-empty >=%d-submesh asset, got verts=%d tris=%d submeshes=%d",
					tc.minSubmeshes, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < 9.0 {
				t.Fatalf("expected mast height >= 9.0m, got %v", doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			built, _, err := mlngsBuild(mlngsOptions{
				Style:   tc.name,
				Width:   mlngsDefaultWidth,
				Depth:   mlngsDefaultDepth,
				Height:  mlngsDefaultHeight,
				Shields: mlngsDefaultShields,
				Sail:    mlngsDefaultSail,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mlngsBuild: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh counts in %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					for i, pos := range m.Positions {
						if !mlngsVec3Finite(pos.X, pos.Y, pos.Z) {
							t.Fatalf("non-finite position at %d in %s", i, p.Material.Name)
						}
					}
					for i, n := range m.Normals {
						if !mlngsVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("non-finite normal at %d in %s", i, p.Material.Name)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal length %v at %d in %s", l, i, p.Material.Name)
						}
					}
					for i, uv := range m.UVs {
						if !mlngsVec2Finite(uv.X, uv.Y) {
							t.Fatalf("non-finite uv at %d in %s", i, p.Material.Name)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range %d in %s", idx, len(m.Positions), p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshLongshipOptionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Toggle -shields=false reduces geometry compared to -shields=true.
	_, repWithShields, err := mlngsBuild(mlngsOptions{
		Style:   "drakkar",
		Width:   mlngsDefaultWidth,
		Depth:   mlngsDefaultDepth,
		Height:  mlngsDefaultHeight,
		Shields: true,
		Sail:    0.8,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("build with shields: %v", err)
	}
	_, repNoShields, err := mlngsBuild(mlngsOptions{
		Style:   "drakkar",
		Width:   mlngsDefaultWidth,
		Depth:   mlngsDefaultDepth,
		Height:  mlngsDefaultHeight,
		Shields: false,
		Sail:    0.8,
		Seed:    7,
	})
	if err != nil {
		t.Fatalf("build without shields: %v", err)
	}
	if repWithShields.Triangles <= repNoShields.Triangles {
		t.Fatalf("expected shields=true (%d tris) to have more triangles than shields=false (%d tris)",
			repWithShields.Triangles, repNoShields.Triangles)
	}

	// Sail factor 0.0 (furled) vs 1.0 (full billow) both build cleanly and differ.
	_, repFurled, err := mlngsBuild(mlngsOptions{
		Style:   "knarr",
		Width:   5.0,
		Depth:   16.0,
		Height:  10.0,
		Shields: true,
		Sail:    0.0,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("build furled sail: %v", err)
	}
	_, repFullSail, err := mlngsBuild(mlngsOptions{
		Style:   "knarr",
		Width:   5.0,
		Depth:   16.0,
		Height:  10.0,
		Shields: true,
		Sail:    1.0,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("build full sail: %v", err)
	}
	if repFurled.Triangles == repFullSail.Triangles {
		t.Fatalf("expected sail=0 and sail=1 to differ in geometry, both had tris=%d", repFurled.Triangles)
	}
	if math.Abs(repFurled.BoundsMin[1]) > 1e-4 || math.Abs(repFullSail.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded knarr for both sail settings: furled=%v full=%v", repFurled.BoundsMin[1], repFullSail.BoundsMin[1])
	}

	// Custom dimensions scale footprint and height as expected.
	_, repCustom, err := mlngsBuild(mlngsOptions{
		Style:   "snekkja",
		Width:   5.6,
		Depth:   24.0,
		Height:  14.5,
		Shields: true,
		Sail:    0.65,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("build custom snekkja: %v", err)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom minY not grounded: %v", repCustom.BoundsMin[1])
	}
	spanZ := repCustom.BoundsMax[2] - repCustom.BoundsMin[2]
	if spanZ < 20.0 {
		t.Fatalf("expected custom length near 24m, got spanZ=%.2f", spanZ)
	}
	if repCustom.BoundsMax[1] < 13.0 {
		t.Fatalf("expected custom mast height near 14.5m, got %.2f", repCustom.BoundsMax[1])
	}

	// Byte-identical determinism across repeated runs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "longship",
			"-style", "drakkar",
			"-width", "4.5",
			"-depth", "19.0",
			"-height", "12.0",
			"-shields=true",
			"-sail", "0.85",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s exit %d: %s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=drakkar") ||
			!strings.Contains(stdout.String(), "shields=true") ||
			!strings.Contains(stdout.String(), "sail=0.85") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshLongshipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "longship"},
		{"gen", "mesh", "longship", "extra.glb", "-o", outPath},
		{"gen", "mesh", "longship", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "longship", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "longship", "-width", "0", "-o", outPath},
		{"gen", "mesh", "longship", "-depth", "-5", "-o", outPath},
		{"gen", "mesh", "longship", "-height", "0", "-o", outPath},
		{"gen", "mesh", "longship", "-sail", "-0.1", "-o", outPath},
		{"gen", "mesh", "longship", "-sail", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mlngsVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}

func mlngsVec2Finite(x, y float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0)
}
