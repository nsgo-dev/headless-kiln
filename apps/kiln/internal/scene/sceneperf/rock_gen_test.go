package sceneperf

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestRockGenPresets(t *testing.T) {
	moss := true
	for _, preset := range RockPresets() {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildRock(RockSpec{
				Preset:     preset,
				Seed:       1,
				Subdiv:     3,
				MossVColor: &moss,
			})
			if err != nil {
				t.Fatalf("BuildRock(%s): %v", preset, err)
			}
			if stats.Preset != preset {
				t.Fatalf("preset = %q, want %q", stats.Preset, preset)
			}
			if stats.Triangles != 1280 {
				t.Fatalf("triangles = %d, want 1280 for subdiv 3", stats.Triangles)
			}
			if !stats.HasUVs {
				t.Fatal("expected UV0 coordinates")
			}
			if !stats.HasTangents {
				t.Fatal("expected glTF tangents")
			}
			if !stats.HasMossVColor {
				t.Fatal("expected moss/AO/height COLOR_0")
			}
			if stats.UVCharts < 1 || stats.UVCoverage <= 0 {
				t.Fatalf("unexpected UV stats: charts=%d coverage=%v", stats.UVCharts, stats.UVCoverage)
			}

			part := sc.Built.Drawables[0].Parts[0]
			m := part.Mesh
			if len(m.Normals) != len(m.Positions) {
				t.Fatalf("normals count = %d, want %d", len(m.Normals), len(m.Positions))
			}
			if len(m.UVs) != len(m.Positions) {
				t.Fatalf("uv count = %d, want %d", len(m.UVs), len(m.Positions))
			}
			if len(m.Tangents) != len(m.Positions) {
				t.Fatalf("tangent count = %d, want %d", len(m.Tangents), len(m.Positions))
			}
			if len(part.VertexColors) != len(m.Positions) {
				t.Fatalf("vertex colors count = %d, want %d", len(part.VertexColors), len(m.Positions))
			}

			var minR, maxR, minG, maxG, minB, maxB float32 = 1, 0, 1, 0, 1, 0
			flatCount := 0
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) {
					t.Fatalf("NaN position at vertex %d", i)
				}
				if math.Abs(float64(p.Y)) < 1e-4 {
					flatCount++
				}
				n := m.Normals[i]
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nl-1.0) > 1e-2 {
					t.Fatalf("non-unit normal at %d: len=%v", i, nl)
				}
				uv := m.UVs[i]
				if uv.X < -1e-4 || uv.X > 1+1e-4 || uv.Y < -1e-4 || uv.Y > 1+1e-4 {
					t.Fatalf("UV out of [0,1] at %d: (%v, %v)", i, uv.X, uv.Y)
				}
				vc := part.VertexColors[i]
				if vc.X < 0 || vc.X > 1 || vc.Y < 0 || vc.Y > 1 || vc.Z < 0 || vc.Z > 1 || math.Abs(float64(vc.W)-1.0) > 1e-4 {
					t.Fatalf("COLOR_0 out of range at %d: %+v", i, vc)
				}
				minR, maxR = min(minR, vc.X), max(maxR, vc.X)
				minG, maxG = min(minG, vc.Y), max(maxG, vc.Y)
				minB, maxB = min(minB, vc.Z), max(maxB, vc.Z)
			}

			if maxR-minR < 0.2 {
				t.Errorf("R (slope) lacks variation: [%v, %v]", minR, maxR)
			}
			if maxB-minB < 0.8 {
				t.Errorf("B (height) lacks full [0,1] span: [%v, %v]", minB, maxB)
			}
			if maxG <= 0 {
				t.Errorf("G (AO) invalid: [%v, %v]", minG, maxG)
			}

			if preset == RockPresetAsteroid {
				if stats.FlatBottom {
					t.Error("asteroid should default to flatBottom=false")
				}
				if stats.Bounds.Min[1] >= 0 {
					t.Errorf("asteroid should be centered around Y=0, got minY=%v", stats.Bounds.Min[1])
				}
			} else {
				if !stats.FlatBottom {
					t.Errorf("%s should default to flatBottom=true", preset)
				}
				if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
					t.Errorf("%s should rest on Y=0, got minY=%v", preset, stats.Bounds.Min[1])
				}
				if flatCount < 10 {
					t.Errorf("%s flat bottom expected >= 10 base vertices near Y=0, got %d", preset, flatCount)
				}
			}

			glb, rep, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) == 0 || rep.Meshes != 1 || rep.Materials != 1 {
				t.Fatalf("unexpected GLB export: bytes=%d meshes=%d mats=%d", len(glb), rep.Meshes, rep.Materials)
			}
		})
	}
}

func TestRockGenPresetProportions(t *testing.T) {
	span := func(preset string) [3]float64 {
		t.Helper()
		_, st, err := BuildRock(RockSpec{Preset: preset, Seed: 7, Subdiv: 2})
		if err != nil {
			t.Fatalf("BuildRock(%s): %v", preset, err)
		}
		return [3]float64{
			st.Bounds.Max[0] - st.Bounds.Min[0],
			st.Bounds.Max[1] - st.Bounds.Min[1],
			st.Bounds.Max[2] - st.Bounds.Min[2],
		}
	}

	cliff := span(RockPresetCliff)
	if cliff[1] <= cliff[0] || cliff[1] <= cliff[2] {
		t.Errorf("cliff should be taller than wide, got spans %v", cliff)
	}
	crystal := span(RockPresetCrystal)
	if crystal[1] <= crystal[0]*1.5 {
		t.Errorf("crystal spire should be significantly taller than wide, got spans %v", crystal)
	}
	pebble := span(RockPresetPebble)
	if pebble[1] >= pebble[0] {
		t.Errorf("pebble should be flattened, got spans %v", pebble)
	}
	slab := span(RockPresetSlab)
	if slab[1] >= slab[0]*0.4 {
		t.Errorf("slab should be flat, got spans %v", slab)
	}
}

func TestRockGenDeterminismAndSeedVariation(t *testing.T) {
	sc1, _, err := BuildRock(RockSpec{Preset: RockPresetBoulder, Seed: 42, Subdiv: 2})
	if err != nil {
		t.Fatal(err)
	}
	sc2, _, err := BuildRock(RockSpec{Preset: RockPresetBoulder, Seed: 42, Subdiv: 2})
	if err != nil {
		t.Fatal(err)
	}
	sc3, _, err := BuildRock(RockSpec{Preset: RockPresetBoulder, Seed: 43, Subdiv: 2})
	if err != nil {
		t.Fatal(err)
	}

	b1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	b2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	b3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(b1, b2) {
		t.Fatal("same seed produced non-identical GLB bytes")
	}
	if bytes.Equal(b1, b3) {
		t.Fatal("different seeds produced identical GLB bytes")
	}
}

func TestRockGenSubdivAndOptions(t *testing.T) {
	wantTris := map[int]int{2: 320, 3: 1280, 4: 5120}
	for subdiv, want := range wantTris {
		_, st, err := BuildRock(RockSpec{Preset: RockPresetBoulder, Seed: 3, Subdiv: subdiv})
		if err != nil {
			t.Fatalf("subdiv %d: %v", subdiv, err)
		}
		if st.Triangles != want {
			t.Errorf("subdiv %d triangles = %d, want %d", subdiv, st.Triangles, want)
		}
	}

	flat := true
	facets := 20
	rough := 0.25
	strata := 0.5
	scale := [3]float64{2.0, 1.0, 1.5}
	sc, st, err := BuildRock(RockSpec{
		Preset:       RockPresetAsteroid,
		Seed:         9,
		Subdiv:       2,
		Facets:       &facets,
		RoughnessGeo: &rough,
		Strata:       &strata,
		Scale:        &scale,
		FlatBottom:   &flat,
		Color:        "#556677",
	})
	if err != nil {
		t.Fatalf("custom options: %v", err)
	}
	if st.HasMossVColor || len(sc.Built.Drawables[0].Parts[0].VertexColors) != 0 {
		t.Error("expected no vertex colors by default")
	}
	if !st.FlatBottom || math.Abs(st.Bounds.Min[1]) > 1e-4 {
		t.Errorf("expected forced flatBottom on asteroid to ground at Y=0, got %+v", st.Bounds)
	}
	if st.Facets != facets || st.Scale != scale {
		t.Errorf("stats mismatch: facets=%d scale=%v", st.Facets, st.Scale)
	}
}

func TestRockGenValidationErrors(t *testing.T) {
	badFacets := -1
	badRough := -0.1
	badStrata := 5.0
	badScale := [3]float64{1, 0, 1}
	cases := []struct {
		name string
		spec RockSpec
	}{
		{"unknown preset", RockSpec{Preset: "volcano"}},
		{"subdiv too low", RockSpec{Subdiv: 1}},
		{"subdiv too high", RockSpec{Subdiv: 6}},
		{"negative facets", RockSpec{Facets: &badFacets}},
		{"negative roughness", RockSpec{RoughnessGeo: &badRough}},
		{"strata too high", RockSpec{Strata: &badStrata}},
		{"zero scale", RockSpec{Scale: &badScale}},
		{"bad color", RockSpec{Color: "notacolor"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildRock(tc.spec); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

// TestRockRadiusScalesEveryType checks that a radius sizes a rock and leaves its form alone.
func TestRockRadiusScalesEveryType(t *testing.T) {
	for _, preset := range RockPresets() {
		_, one, err := BuildRock(RockSpec{Preset: preset, Seed: 5, Subdiv: 2})
		if err != nil {
			t.Fatal(err)
		}
		_, half, err := BuildRock(RockSpec{Preset: preset, Seed: 5, Subdiv: 2, Radius: 0.5})
		if err != nil {
			t.Fatal(err)
		}
		for k := range 3 {
			a, b := one.Bounds.Max[k]-one.Bounds.Min[k], half.Bounds.Max[k]-half.Bounds.Min[k]
			if math.Abs(b-a/2) > 1e-3*a {
				t.Errorf("%s: side %d is %g at radius 0.5 and %g at 1", preset, k, b, a)
			}
		}
	}
	if _, _, err := BuildRock(RockSpec{Radius: -1}); err == nil {
		t.Error("a radius below 0 is accepted")
	}
}
