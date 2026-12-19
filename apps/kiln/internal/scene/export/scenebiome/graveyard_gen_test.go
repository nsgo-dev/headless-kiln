package scenebiome

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildGraveyardAllPresets(t *testing.T) {
	presets := GraveyardTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 graveyard presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildGraveyard(GraveyardSpec{
				Type: preset,
				Seed: 7,
			})
			if err != nil {
				t.Fatalf("BuildGraveyard(%s): %v", preset, err)
			}
			if stats.Type != preset {
				t.Errorf("stats.Type = %q, want %q", stats.Type, preset)
			}
			if stats.Vertices < 24 || stats.Triangles < 12 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", preset, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs {
				t.Errorf("%s: expected HasUVs=true", preset)
			}
			if !stats.HasTangents {
				t.Errorf("%s: expected HasTangents=true", preset)
			}
			if len(stats.Materials) == 0 {
				t.Errorf("%s: expected at least 1 material", preset)
			}

			// Verify unit normals, finite attributes, and matching lengths on all parts.
			hasLanternGlow := false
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
					if part.Material.Name == "lantern_glow" && (part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0) {
						hasLanternGlow = true
					}
				}
			}
			if (preset == GraveyardTypeCemeteryGate || preset == GraveyardTypeCemeteryPlot) && !hasLanternGlow {
				t.Errorf("%s: expected emissive lantern_glow material", preset)
			}

			// Verify flush y = 0 grounding.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s maxY = %v, want > 0.5", preset, stats.Bounds.Max[1])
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

			// Build and validate companion NSGo Game v4 .scene.yaml.
			sceneYAML, err := BuildGraveyardSceneYAML(preset+".glb", stats)
			if err != nil {
				t.Fatalf("BuildGraveyardSceneYAML(%s): %v", preset, err)
			}
			parsed, err := sceneformat.ParseWith(sceneYAML, sceneformat.ParseOptions{File: preset + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", preset, err)
			}
			if parsed.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version = %d, want %d", preset, parsed.Version, sceneformat.CurrentVersion)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", preset, err)
			}
			if parsed.Environment == nil || parsed.Environment.Fog == nil || parsed.Environment.Sky == nil {
				t.Errorf("%s scene missing moonlit sky or fog environment", preset)
			}
		})
	}
}

func TestBuildGraveyardWeatheringVariation(t *testing.T) {
	scClean, stClean, err := BuildGraveyard(GraveyardSpec{
		Type:              GraveyardTypeHeadstone,
		Weathered:         0.0,
		WeatheredExplicit: true,
		Seed:              11,
	})
	if err != nil {
		t.Fatalf("BuildGraveyard clean: %v", err)
	}
	scAged, stAged, err := BuildGraveyard(GraveyardSpec{
		Type:              GraveyardTypeHeadstone,
		Weathered:         1.0,
		WeatheredExplicit: true,
		Seed:              11,
	})
	if err != nil {
		t.Fatalf("BuildGraveyard weathered: %v", err)
	}

	if stClean.Weathered != 0 || stAged.Weathered != 1 {
		t.Fatalf("unexpected weathered stats: clean=%v aged=%v", stClean.Weathered, stAged.Weathered)
	}

	// Verify stone roughness increases with weathering.
	cleanRough := scClean.Built.Drawables[0].Parts[0].Material.Roughness
	agedRough := scAged.Built.Drawables[0].Parts[0].Material.Roughness
	if agedRough <= cleanRough {
		t.Errorf("expected weathered stone roughness (%v) > clean roughness (%v)", agedRough, cleanRough)
	}

	// Verify GLB output differs with weathering (tilt, moss patches, material tint).
	glbClean, _, err := sceneexportglb.ExportGLB(scClean.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB clean: %v", err)
	}
	glbAged, _, err := sceneexportglb.ExportGLB(scAged.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB aged: %v", err)
	}
	if bytes.Equal(glbClean, glbAged) {
		t.Errorf("expected weathering 0 and 1 to produce distinct GLB output")
	}
}

func TestBuildGraveyardDeterminismAndDimensions(t *testing.T) {
	spec := GraveyardSpec{
		Type:              GraveyardTypeCrypt,
		Width:             4.0,
		Depth:             5.0,
		Height:            4.5,
		Weathered:         0.6,
		WeatheredExplicit: true,
		Seed:              42,
	}
	sc1, st1, err := BuildGraveyard(spec)
	if err != nil {
		t.Fatalf("BuildGraveyard 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	sc2, _, err := BuildGraveyard(spec)
	if err != nil {
		t.Fatalf("BuildGraveyard 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildGraveyard/ExportGLB is not deterministic for identical spec")
	}

	// Different seed should vary geometry.
	spec2 := spec
	spec2.Seed = 99
	sc3, _, err := BuildGraveyard(spec2)
	if err != nil {
		t.Fatalf("BuildGraveyard seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("different seeds produced identical GLB")
	}

	// Verify height override scaled the bounds proportionally.
	_, stTall, err := BuildGraveyard(GraveyardSpec{
		Type:   GraveyardTypeObelisk,
		Height: 7.2,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("BuildGraveyard tall obelisk: %v", err)
	}
	_, stDef, err := BuildGraveyard(GraveyardSpec{
		Type: GraveyardTypeObelisk,
		Seed: 5,
	})
	if err != nil {
		t.Fatalf("BuildGraveyard default obelisk: %v", err)
	}
	if math.Abs(stTall.Bounds.Max[1]-2.0*stDef.Bounds.Max[1]) > 0.05 {
		t.Errorf("tall obelisk maxY = %v, want ~%v (2x default)", stTall.Bounds.Max[1], 2.0*stDef.Bounds.Max[1])
	}
	if st1.Width != 4.0 || st1.Depth != 5.0 || st1.Height != 4.5 {
		t.Errorf("expected stats dims 4x5x4.5, got %vx%vx%v", st1.Width, st1.Depth, st1.Height)
	}
}

func TestBuildGraveyardValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec GraveyardSpec
	}{
		{"unknown preset", GraveyardSpec{Type: "castle"}},
		{"negative width", GraveyardSpec{Width: -1}},
		{"negative depth", GraveyardSpec{Depth: -1}},
		{"negative height", GraveyardSpec{Height: -1}},
		{"NaN height", GraveyardSpec{Height: math.NaN()}},
		{"weathered below 0", GraveyardSpec{Weathered: -0.1, WeatheredExplicit: true}},
		{"weathered above 1", GraveyardSpec{Weathered: 1.5, WeatheredExplicit: true}},
		{"weathered NaN", GraveyardSpec{Weathered: math.NaN(), WeatheredExplicit: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildGraveyard(tc.spec); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
