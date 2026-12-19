package scenetemple

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildTempleAllPresets(t *testing.T) {
	presets := TempleTypes()
	if len(presets) != 7 {
		t.Fatalf("expected 7 temple presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildTemple(TempleSpec{
				Type:  preset,
				Style: TempleStyleSandstone,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildTemple(%s): %v", preset, err)
			}
			if stats.Type != preset {
				t.Errorf("stats.Type = %q, want %q", stats.Type, preset)
			}
			if stats.Style != TempleStyleSandstone {
				t.Errorf("stats.Style = %q, want %q", stats.Style, TempleStyleSandstone)
			}
			if stats.Tiers != DefaultTempleTiers {
				t.Errorf("stats.Tiers = %d, want %d", stats.Tiers, DefaultTempleTiers)
			}
			if stats.Vertices < 48 || stats.Triangles < 24 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", preset, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs {
				t.Errorf("%s: expected HasUVs=true", preset)
			}
			if !stats.HasTangents {
				t.Errorf("%s: expected HasTangents=true", preset)
			}
			if len(stats.Materials) < 4 {
				t.Errorf("%s: expected >= 4 distinct PBR materials, got %v", preset, stats.Materials)
			}

			// Verify outward unit normals, finite attributes, and emissive glow material.
			hasGlow := false
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s is empty", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", preset, part.Material.Name)
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", preset, part.Material.Name, l)
						}
					}
					if part.Material.Name == "brazier_glow" && (part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0) {
						hasGlow = true
					}
				}
			}
			if !hasGlow {
				t.Errorf("%s: expected emissive brazier_glow material", preset)
			}

			// Verify flush y = 0 grounding.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 1.0 {
				t.Errorf("%s maxY = %v, want > 1.0", preset, stats.Bounds.Max[1])
			}

			// Export GLB and verify gltf.Load round-trip.
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", preset)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", preset, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty meshes", preset)
			}

			// Build, parse, and validate companion NSGo Game v4 .scene.yaml.
			sceneYAML, err := BuildTempleSceneYAML(preset+".glb", stats)
			if err != nil {
				t.Fatalf("BuildTempleSceneYAML(%s): %v", preset, err)
			}
			parsed, err := sceneformat.ParseWith(sceneYAML, sceneformat.ParseOptions{File: preset + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", preset, err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", preset, err)
			}
		})
	}
}

func TestBuildTempleAllStyles(t *testing.T) {
	styles := TempleStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 temple styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[string][]byte, len(styles))
	for _, st := range styles {
		sc, stats, err := BuildTemple(TempleSpec{
			Type:  TempleTypeColonnade,
			Style: st,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildTemple(style=%s): %v", st, err)
		}
		if stats.Style != st {
			t.Errorf("stats.Style = %q, want %q", stats.Style, st)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(style=%s): %v", st, err)
		}
		for prevStyle, prevBytes := range seen {
			if bytes.Equal(glb, prevBytes) {
				t.Errorf("styles %q and %q produced identical GLB", prevStyle, st)
			}
		}
		seen[st] = glb
	}
}

func TestBuildTempleTiersVariation(t *testing.T) {
	for _, preset := range []string{TempleTypeStepPyramid, TempleTypePagoda} {
		t.Run(preset, func(t *testing.T) {
			_, stLow, err := BuildTemple(TempleSpec{
				Type:          preset,
				Tiers:         2,
				TiersExplicit: true,
				Seed:          5,
			})
			if err != nil {
				t.Fatalf("BuildTemple(%s tiers=2): %v", preset, err)
			}
			_, stHigh, err := BuildTemple(TempleSpec{
				Type:          preset,
				Tiers:         6,
				TiersExplicit: true,
				Seed:          5,
			})
			if err != nil {
				t.Fatalf("BuildTemple(%s tiers=6): %v", preset, err)
			}
			if stHigh.Tiers != 6 || stLow.Tiers != 2 {
				t.Fatalf("unexpected tiers stats: low=%d high=%d", stLow.Tiers, stHigh.Tiers)
			}
			if stHigh.Triangles <= stLow.Triangles {
				t.Errorf("%s: expected 6 tiers (%d tris) > 2 tiers (%d tris)", preset, stHigh.Triangles, stLow.Triangles)
			}
			if stHigh.Bounds.Max[1] <= stLow.Bounds.Max[1] {
				t.Errorf("%s: expected 6 tiers height (%v) > 2 tiers height (%v)", preset, stHigh.Bounds.Max[1], stLow.Bounds.Max[1])
			}
			if math.Abs(stLow.Bounds.Min[1]) > 1e-3 || math.Abs(stHigh.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s: expected minY=0 for both tier counts, got %v and %v", preset, stLow.Bounds.Min[1], stHigh.Bounds.Min[1])
			}
		})
	}
}

func TestBuildTempleDeterminismWeatheredAndOverrides(t *testing.T) {
	spec := TempleSpec{
		Type:              TempleTypeStepPyramid,
		Style:             TempleStyleJadeStone,
		Tiers:             4,
		TiersExplicit:     true,
		Weathered:         0.45,
		WeatheredExplicit: true,
		Seed:              42,
	}
	sc1, _, err := BuildTemple(spec)
	if err != nil {
		t.Fatalf("BuildTemple 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	sc2, _, err := BuildTemple(spec)
	if err != nil {
		t.Fatalf("BuildTemple 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildTemple/ExportGLB is not deterministic for identical spec")
	}

	// Different seed varies geometry.
	specSeed := spec
	specSeed.Seed = 99
	sc3, _, err := BuildTemple(specSeed)
	if err != nil {
		t.Fatalf("BuildTemple seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("different seeds produced identical GLB")
	}

	// Explicit weathered=0 vs weathered=1 varies materials/roughness.
	specClean := spec
	specClean.Weathered = 0
	scClean, stClean, err := BuildTemple(specClean)
	if err != nil {
		t.Fatalf("BuildTemple clean: %v", err)
	}
	if stClean.Weathered != 0 {
		t.Fatalf("expected weathered=0, got %v", stClean.Weathered)
	}
	glbClean, _, err := sceneexportglb.ExportGLB(scClean.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB clean: %v", err)
	}
	if bytes.Equal(glb1, glbClean) {
		t.Errorf("weathered=0 and weathered=0.45 produced identical GLB")
	}

	// Dimension overrides scale bounds while staying flush on y=0.
	_, stScaled, err := BuildTemple(TempleSpec{
		Type:   TempleTypePylonGate,
		Style:  TempleStyleObsidian,
		Width:  18.0,
		Depth:  5.0,
		Height: 11.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("BuildTemple scaled: %v", err)
	}
	if math.Abs(stScaled.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled minY = %v, want 0", stScaled.Bounds.Min[1])
	}
	if stScaled.Width != 18.0 || stScaled.Depth != 5.0 || stScaled.Height != 11.0 {
		t.Errorf("unexpected scaled dims: %+v", stScaled)
	}
}

func TestBuildTempleValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec TempleSpec
	}{
		{"bad type", TempleSpec{Type: "bunker"}},
		{"bad style", TempleSpec{Style: "plastic"}},
		{"tiers too low", TempleSpec{Tiers: 0, TiersExplicit: true}},
		{"tiers negative", TempleSpec{Tiers: -2, TiersExplicit: true}},
		{"tiers too high", TempleSpec{Tiers: 20, TiersExplicit: true}},
		{"weathered negative", TempleSpec{Weathered: -0.1, WeatheredExplicit: true}},
		{"weathered > 1", TempleSpec{Weathered: 1.2, WeatheredExplicit: true}},
		{"weathered NaN", TempleSpec{Weathered: math.NaN(), WeatheredExplicit: true}},
		{"negative width", TempleSpec{Width: -4}},
		{"negative depth", TempleSpec{Depth: -4}},
		{"negative height", TempleSpec{Height: -4}},
		{"NaN height", TempleSpec{Height: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildTemple(tc.spec); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
