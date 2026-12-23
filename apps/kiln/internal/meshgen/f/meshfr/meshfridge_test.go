package meshfr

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

func TestMeshFridgeAllPresetsValidAndGrounded(t *testing.T) {
	presets := []struct {
		name         string
		defaultColor string
		wantEmissive bool
		wantGlass    bool
	}{
		{"retro", "mint", false, false},
		{"modern", "steel", true, false},
		{"store", "black", true, true},
		{"commercial", "steel", true, false},
		{"mini", "black", false, false},
		{"abandoned", "rusted", true, true},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mfrgBuild(mfrgOptions{
				Preset: tc.name,
				Scale:  1.0,
				Open:   false,
				Lit:    true,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mfrgBuild(%s): %v", tc.name, err)
			}
			if rep.Color != tc.defaultColor {
				t.Fatalf("preset %s: got default color %q, want %q", tc.name, rep.Color, tc.defaultColor)
			}
			if rep.HasEmissive != tc.wantEmissive {
				t.Fatalf("preset %s: got HasEmissive=%t, want %t", tc.name, rep.HasEmissive, tc.wantEmissive)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("preset %s: unexpected geometry counts: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded boundsMin.Y=0, got %v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s: expected realistic height > 0.5m, got %v", tc.name, rep.BoundsMax)
			}

			hasGlass := false
			for _, m := range rep.Materials {
				if m == "fridge_glass" {
					hasGlass = true
				}
			}
			if hasGlass != tc.wantGlass {
				t.Fatalf("preset %s: hasGlass=%t, want %t (materials=%v)", tc.name, hasGlass, tc.wantGlass, rep.Materials)
			}

			// Validate every mesh part for finite positions, unit normals, and in-range indices.
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("preset %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite vertex %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s: non-unit normal %d (len=%v): %+v", tc.name, p.Material.Name, i, l, n)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s part %s: index %d out of range (%d >= %d)", tc.name, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshFridgeOpenLitScaleColorFlags(t *testing.T) {
	// Opening retro reveals interior shelves, stocked items, and warm lamp when lit=true.
	_, closedRep, err := mfrgBuild(mfrgOptions{Preset: "retro", Scale: 1.0, Open: false, Lit: true, Seed: 42})
	if err != nil {
		t.Fatalf("closed retro: %v", err)
	}
	_, openRep, err := mfrgBuild(mfrgOptions{Preset: "retro", Scale: 1.0, Open: true, Lit: true, Seed: 42})
	if err != nil {
		t.Fatalf("open retro: %v", err)
	}
	if openRep.Triangles <= closedRep.Triangles {
		t.Fatalf("expected open retro to have more triangles than closed (%d <= %d)", openRep.Triangles, closedRep.Triangles)
	}
	if !openRep.HasEmissive {
		t.Fatalf("expected open+lit retro to have emissive interior lamp")
	}

	// Turning lit=false disables emissive materials on all presets.
	for _, preset := range []string{"retro", "modern", "store", "commercial", "mini", "abandoned"} {
		_, rep, err := mfrgBuild(mfrgOptions{Preset: preset, Scale: 1.0, Open: true, Lit: false, Seed: 3})
		if err != nil {
			t.Fatalf("unlit %s: %v", preset, err)
		}
		if rep.HasEmissive {
			t.Fatalf("expected -lit=false %s to have HasEmissive=false", preset)
		}
	}

	// Scale factor scales height proportionally while keeping grounding at y=0.
	_, s1, err := mfrgBuild(mfrgOptions{Preset: "mini", Scale: 1.0, Open: false, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("mini scale 1: %v", err)
	}
	_, s2, err := mfrgBuild(mfrgOptions{Preset: "mini", Scale: 2.0, Open: false, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("mini scale 2: %v", err)
	}
	if math.Abs(s2.BoundsMax[1]-2.0*s1.BoundsMax[1]) > 1e-3 {
		t.Fatalf("expected 2x scale height %.4f, got %.4f", 2.0*s1.BoundsMax[1], s2.BoundsMax[1])
	}
	if math.Abs(s2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled mini grounded at y=0, got %v", s2.BoundsMin)
	}

	// All color overrides succeed.
	for _, col := range []string{"steel", "mint", "red", "cream", "black", "rusted"} {
		_, rep, err := mfrgBuild(mfrgOptions{Preset: "retro", Color: col, Scale: 1.0, Open: false, Lit: false, Seed: 1})
		if err != nil {
			t.Fatalf("color %s: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("expected color %q, got %q", col, rep.Color)
		}
	}
}

func TestMeshFridgeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "store_a.glb")
	outB := filepath.Join(dir, "store_b.glb")

	opts := mfrgOptions{
		Preset: "store",
		Color:  "red",
		Scale:  1.15,
		Open:   true,
		Lit:    true,
		Seed:   99,
	}
	if _, err := mfrgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mfrgWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic identical GLB output for same seed and options (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshFridgeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStore := filepath.Join(dir, "store.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "fridge",
		"-preset", "store",
		"-color", "black",
		"-scale", "1.0",
		"-open", "1",
		"-lit",
		"-seed", "7",
		"-json",
		"-o", outStore,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fridge store exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfrgFridgeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStore ||
		doc.Preset != "store" || doc.Color != "black" || !doc.Open || !doc.Lit ||
		!doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outStore)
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

	// Plain text run for commercial preset.
	outCommercial := filepath.Join(dir, "commercial.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fridge",
		"-preset", "commercial",
		"-open", "1",
		"-o", outCommercial,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fridge commercial exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCommercial) || !strings.Contains(stdout.String(), "preset=commercial") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFridgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fridge"},
		{"gen", "mesh", "fridge", "extra.glb", "-o", outPath},
		{"gen", "mesh", "fridge", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "fridge", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "fridge", "-scale", "-1.5", "-o", outPath},
		{"gen", "mesh", "fridge", "-color", "neon", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
