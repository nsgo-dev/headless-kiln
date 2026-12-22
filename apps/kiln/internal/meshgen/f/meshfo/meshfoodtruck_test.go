package meshfo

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

func TestMeshFoodTruckPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"taco", "coffee", "ramen", "icecream", "burger", "cyber"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mfdtBuildFoodTruck(mfdtOptions{
				Preset: preset,
				Scale:  1.0,
				Open:   true,
				Lit:    true,
				Sign:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mfdtBuildFoodTruck(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("preset=%q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("expected at least 5 material submeshes for %s, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true when lit=true for %s", preset)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded BoundsMin.Y=0 for %s, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("expected truck height > 1.5m for %s, got %v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh buffers in %s part %s", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("mismatched attribute counts in %s part %s", preset, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position at %d in %s", i, preset)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s: len=%v", i, preset, l)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, len(m.Positions), preset)
						}
					}
				}
			}
		})
	}
}

func TestMeshFoodTruckFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical options produce byte-identical GLBs.
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mfdtOptions{
		Preset: "ramen",
		Scale:  1.25,
		Open:   true,
		Lit:    true,
		Sign:   true,
		Color:  "mint",
		Seed:   99,
	}
	repA, err := mfdtWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("mfdtWriteGLB A: %v", err)
	}
	repB, err := mfdtWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("mfdtWriteGLB B: %v", err)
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
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}

	// -lit=false disables emissive materials.
	_, repUnlit, err := mfdtBuildFoodTruck(mfdtOptions{
		Preset: "cyber",
		Scale:  1.0,
		Open:   true,
		Lit:    false,
		Sign:   true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	// -open=false and -sign=false reduce geometry compared to full open+sign truck.
	_, repFull, err := mfdtBuildFoodTruck(mfdtOptions{
		Preset: "taco",
		Scale:  1.0,
		Open:   true,
		Lit:    true,
		Sign:   true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("full taco build: %v", err)
	}
	_, repClosedNoSign, err := mfdtBuildFoodTruck(mfdtOptions{
		Preset: "taco",
		Scale:  1.0,
		Open:   false,
		Lit:    true,
		Sign:   false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("closed no-sign taco build: %v", err)
	}
	if repClosedNoSign.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles when open=false and sign=false (%d >= %d)", repClosedNoSign.Triangles, repFull.Triangles)
	}

	// -scale scales height proportionally while staying grounded on y=0.
	_, repDouble, err := mfdtBuildFoodTruck(mfdtOptions{
		Preset: "taco",
		Scale:  2.0,
		Open:   true,
		Lit:    true,
		Sign:   true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("scaled taco build: %v", err)
	}
	if math.Abs(repDouble.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded scaled BoundsMin.Y=0, got %v", repDouble.BoundsMin)
	}
	if math.Abs(repDouble.BoundsMax[1]-repFull.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x height, got %.4f vs %.4f", repDouble.BoundsMax[1], repFull.BoundsMax[1]*2.0)
	}
}

func TestMeshFoodTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTaco := filepath.Join(dir, "taco.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "foodtruck",
		"-preset", "taco",
		"-scale", "1.1",
		"-open=true",
		"-lit=true",
		"-sign=true",
		"-color", "yellow",
		"-seed", "12",
		"-json",
		"-out", outTaco,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfoodtruck taco exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfdtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTaco ||
		doc.Preset != "taco" || doc.Color != "yellow" || !doc.Open || !doc.Lit || !doc.Sign ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTaco)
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

	// Plain text run for coffee preset with color override.
	outCoffee := filepath.Join(dir, "coffee.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "foodtruck",
		"-preset", "coffee",
		"-color", "mint",
		"-out", outCoffee,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshfoodtruck coffee exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCoffee) || !strings.Contains(stdout.String(), "preset=coffee") || !strings.Contains(stdout.String(), "color=mint") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFoodTruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "foodtruck"},
		{"gen", "mesh", "foodtruck", "extra.glb", "-out", outPath},
		{"gen", "mesh", "foodtruck", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "foodtruck", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "foodtruck", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "foodtruck", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
