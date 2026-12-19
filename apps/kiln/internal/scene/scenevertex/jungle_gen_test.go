package scenevertex

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildJungleAllPresets(t *testing.T) {
	types := JungleTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 jungle presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildJungle(JungleOptions{
				Type:  preset,
				Style: JungleStyleMossyMayan,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildJungle(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildJungle(%s) returned nil or empty drawables", preset)
			}
			if rep.Type != preset {
				t.Fatalf("rep.Type = %q, want %q", rep.Type, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, rep)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, rep)
			}
			if len(rep.Materials) < 4 {
				t.Fatalf("%s: expected >= 4 distinct PBR materials, got %v", preset, rep.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, rep.Bounds.Max[1])
			}

			// Verify outward unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(rep.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(rep.Materials))
			}
			for i, p := range parts {
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents mismatch", i)
				}
				for j, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] not unit length: %.6f", i, j, nLen)
					}
				}
			}

			// glTF export & load round-trip.
			glbBytes, expRep, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || expRep.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), expRep)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(rep.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(rep.Materials))
			}
		})
	}
}

func TestBuildJungleStylesAndMaterials(t *testing.T) {
	styles := JungleStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 jungle styles, got %d: %v", len(styles), styles)
	}

	seenStone := make(map[[3]float32]string)
	seenBrazier := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildJungle(JungleOptions{
			Type:  JungleTypeJungleSanctum,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildJungle(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s jungle-sanctum expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "weathered_limestone":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenStone[key]; dup {
					t.Errorf("style %q shares weathered_limestone color with %q", style, prev)
				}
				seenStone[key] = style
			case "brazier_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBrazier[key]; dup {
					t.Errorf("style %q shares brazier_glow emissive with %q", style, prev)
				}
				seenBrazier[key] = style
			}
		}
	}

	// Spot-check key materials per signature preset.
	cenoteBuilt, cenoteRep, err := BuildJungle(JungleOptions{Type: JungleTypeCenotePool, Style: JungleStyleTwilightJade, Seed: 2})
	if err != nil {
		t.Fatalf("cenote-pool: %v", err)
	}
	for _, want := range []string{"weathered_limestone", "mossy_stone", "cenote_water", "jungle_foliage", "jade_glow"} {
		if !slices.Contains(cenoteRep.Materials, want) {
			t.Errorf("cenote-pool missing expected material %q: %v", want, cenoteRep.Materials)
		}
	}
	foundWaterBlend := false
	for _, p := range cenoteBuilt.Drawables[0].Parts {
		if p.Material.Name == "cenote_water" && p.Material.AlphaMode == render3d.AlphaBlend && p.Material.BaseColor.W < 1.0 {
			foundWaterBlend = true
		}
	}
	if !foundWaterBlend {
		t.Errorf("cenote-pool expected translucent AlphaBlend cenote_water material")
	}

	_, bridgeRep, err := BuildJungle(JungleOptions{Type: JungleTypeRopeBridge, Style: JungleStyleMossyMayan, Seed: 3})
	if err != nil {
		t.Fatalf("rope-bridge: %v", err)
	}
	for _, want := range []string{"timber_plank", "hemp_rope", "weathered_limestone", "mossy_stone"} {
		if !slices.Contains(bridgeRep.Materials, want) {
			t.Errorf("rope-bridge missing expected material %q: %v", want, bridgeRep.Materials)
		}
	}

	_, altarRep, err := BuildJungle(JungleOptions{Type: JungleTypeSunAltar, Style: JungleStyleGoldenEldorado, Seed: 4})
	if err != nil {
		t.Fatalf("sun-altar: %v", err)
	}
	for _, want := range []string{"burnished_gold", "jade_inlay", "carved_basalt", "brazier_glow"} {
		if !slices.Contains(altarRep.Materials, want) {
			t.Errorf("sun-altar missing expected material %q: %v", want, altarRep.Materials)
		}
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildJungle(JungleOptions{Type: JungleTypeStepZiggurat, Seed: 4})
	if err != nil {
		t.Fatalf("step-ziggurat default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildJungle(JungleOptions{
		Type:   JungleTypeStepZiggurat,
		Width:  14.4,
		Depth:  12.0,
		Height: 13.6,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("step-ziggurat scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled step-ziggurat height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	for _, p := range scaledBuilt.Drawables[0].Parts {
		for _, n := range p.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("non-uniform scaled normal not unit length: %.6f", nLen)
			}
		}
	}
}

func TestBuildJungleDeterministic(t *testing.T) {
	opts := JungleOptions{
		Type:  JungleTypeJungleSanctum,
		Style: JungleStyleObsidianAztec,
		Seed:  42,
	}
	b1, _, err := BuildJungle(opts)
	if err != nil {
		t.Fatalf("first BuildJungle: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildJungle(opts)
	if err != nil {
		t.Fatalf("second BuildJungle: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildJungle/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildJungleSceneYAML(t *testing.T) {
	for _, style := range JungleStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildJungle(JungleOptions{
				Type:  JungleTypeStepZiggurat,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildJungle(%s): %v", style, err)
			}
			raw, err := BuildJungleSceneYAML("step_ziggurat.glb", rep)
			if err != nil {
				t.Fatalf("BuildJungleSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected jungle environment in %s scene", style)
			}
		})
	}
}

func TestBuildJungleValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts JungleOptions
	}{
		{"bad type", JungleOptions{Type: "treehouse"}},
		{"bad style", JungleOptions{Type: JungleTypeVinePillar, Style: "arctic-ice"}},
		{"negative width", JungleOptions{Type: JungleTypeVinePillar, Width: -1.0}},
		{"negative depth", JungleOptions{Type: JungleTypeVinePillar, Depth: -1.0}},
		{"negative height", JungleOptions{Type: JungleTypeVinePillar, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildJungle(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
