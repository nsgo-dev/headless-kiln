package meshsh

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

func TestMeshShoppingCartPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
	}{
		{mshcPresetClassic, 3},
		{mshcPresetNested, 3},
		{mshcPresetFlatbed, 4},
		{mshcPresetSurvivor, 6},
		{mshcPresetBasket, 3},
		{mshcPresetFull, 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mshcBuild(mshcOptions{
				Preset: tc.name,
				Scale:  1.0,
				Items:  false,
				Count:  4,
				Color:  mshcColorRed,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mshcBuild(%s): %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected non-empty mesh, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: expected >= %d submeshes, got %d (%v)", tc.name, tc.minSubmeshes, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: mesh not grounded at Y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("%s: unexpected height, boundsMax=%v", tc.name, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid counts pos=%d idx=%d", tc.name, p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
							tc.name, p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, pos := range m.Positions {
						if !mshcIsFinite(float64(pos.X)) || !mshcIsFinite(float64(pos.Y)) || !mshcIsFinite(float64(pos.Z)) {
							t.Fatalf("%s part %s: non-finite position at %d: %v", tc.name, p.Material.Name, i, pos)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					maxIdx := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= maxIdx {
							t.Fatalf("%s part %s: index %d out of range (%d >= %d)", tc.name, p.Material.Name, i, idx, maxIdx)
						}
					}
				}
			}
		})
	}
}

func TestMeshShoppingCartFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mshcOptions{
		Preset: mshcPresetSurvivor,
		Scale:  1.0,
		Items:  true,
		Count:  4,
		Color:  mshcColorRusted,
		Seed:   99,
	}
	if _, err := mshcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mshcWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic GLB output, bytes differed (%d vs %d)", len(bytesA), len(bytesB))
	}

	// Items flag adds cargo geometry on classic preset.
	_, repEmpty, err := mshcBuild(mshcOptions{Preset: mshcPresetClassic, Scale: 1.0, Items: false, Count: 4, Color: mshcColorRed, Seed: 1})
	if err != nil {
		t.Fatalf("classic empty: %v", err)
	}
	_, repLoaded, err := mshcBuild(mshcOptions{Preset: mshcPresetClassic, Scale: 1.0, Items: true, Count: 4, Color: mshcColorRed, Seed: 1})
	if err != nil {
		t.Fatalf("classic loaded: %v", err)
	}
	if repLoaded.Triangles <= repEmpty.Triangles || repLoaded.Submeshes <= repEmpty.Submeshes {
		t.Fatalf("expected -items to add cargo geometry and materials: empty=(tris=%d,sub=%d) loaded=(tris=%d,sub=%d)",
			repEmpty.Triangles, repEmpty.Submeshes, repLoaded.Triangles, repLoaded.Submeshes)
	}

	// Count flag scales nested cart geometry.
	_, repNested2, err := mshcBuild(mshcOptions{Preset: mshcPresetNested, Scale: 1.0, Count: 2, Color: mshcColorBlue, Seed: 1})
	if err != nil {
		t.Fatalf("nested 2: %v", err)
	}
	_, repNested5, err := mshcBuild(mshcOptions{Preset: mshcPresetNested, Scale: 1.0, Count: 5, Color: mshcColorBlue, Seed: 1})
	if err != nil {
		t.Fatalf("nested 5: %v", err)
	}
	if repNested5.Triangles <= repNested2.Triangles {
		t.Fatalf("expected count=5 to have more triangles than count=2: %d vs %d", repNested5.Triangles, repNested2.Triangles)
	}

	// Scale flag scales height proportionally and remains grounded.
	_, repHalf, err := mshcBuild(mshcOptions{Preset: mshcPresetClassic, Scale: 0.5, Count: 4, Color: mshcColorGreen, Seed: 1})
	if err != nil {
		t.Fatalf("scale 0.5: %v", err)
	}
	_, repDouble, err := mshcBuild(mshcOptions{Preset: mshcPresetClassic, Scale: 2.0, Count: 4, Color: mshcColorYellow, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	ratio := repDouble.BoundsMax[1] / repHalf.BoundsMax[1]
	if math.Abs(ratio-4.0) > 1e-3 {
		t.Fatalf("expected 4x height ratio between scale 2.0 and 0.5, got %.4f", ratio)
	}
	if math.Abs(repHalf.BoundsMin[1]) > 1e-4 || math.Abs(repDouble.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled carts not grounded: half=%v double=%v", repHalf.BoundsMin, repDouble.BoundsMin)
	}
}

func TestMeshShoppingCartCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFull := filepath.Join(dir, "cart_full.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "shoppingcart",
		"-preset", "full",
		"-scale", "1.25",
		"-items=true",
		"-count", "3",
		"-color", "blue",
		"-seed", "7",
		"-json",
		"-out", outFull,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshoppingcart full exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFull ||
		doc.Preset != "full" || doc.Color != "blue" || !doc.Items ||
		doc.Count != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("cart not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outFull)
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

	// Plain text run for flatbed preset.
	outFlatbed := filepath.Join(dir, "flatbed.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "shoppingcart",
		"-preset", "flatbed",
		"-color", "yellow",
		"-items=true",
		"-out", outFlatbed,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshoppingcart flatbed exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFlatbed) ||
		!strings.Contains(stdout.String(), "preset=flatbed") ||
		!strings.Contains(stdout.String(), "color=yellow") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshShoppingCartCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "shoppingcart"},
		{"gen", "mesh", "shoppingcart", "extra.glb", "-out", outPath},
		{"gen", "mesh", "shoppingcart", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "shoppingcart", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "shoppingcart", "-scale", "20", "-out", outPath},
		{"gen", "mesh", "shoppingcart", "-count", "1", "-out", outPath},
		{"gen", "mesh", "shoppingcart", "-count", "6", "-out", outPath},
		{"gen", "mesh", "shoppingcart", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
