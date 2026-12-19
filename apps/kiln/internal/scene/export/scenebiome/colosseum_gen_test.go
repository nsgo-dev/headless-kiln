package scenebiome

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

func TestBuildColosseumAllPresets(t *testing.T) {
	types := ColosseumTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 colosseum presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildColosseum(ColosseumOptions{
				Type:  preset,
				Style: ColosseumStyleImperialMarble,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildColosseum(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildColosseum(%s) returned nil or empty drawables", preset)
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
			if len(rep.Materials) < 3 {
				t.Fatalf("%s: expected >= 3 distinct PBR materials, got %v", preset, rep.Materials)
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

func TestBuildColosseumStylesAndMaterials(t *testing.T) {
	styles := ColosseumStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 colosseum styles, got %d: %v", len(styles), styles)
	}

	seenMarble := make(map[[3]float32]string)
	seenBrazier := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildColosseum(ColosseumOptions{
			Type:  ColosseumTypeRomanForum,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildColosseum(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s roman-forum expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "carrara_marble":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenMarble[key]; dup {
					t.Errorf("style %q shares carrara_marble color with %q", style, prev)
				}
				seenMarble[key] = style
			case "brazier_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBrazier[key]; dup {
					t.Errorf("style %q shares brazier_glow emissive with %q", style, prev)
				}
				seenBrazier[key] = style
			}
		}
	}

	// Spot-check translucent aqueduct water in aqueduct-bay.
	aqBuilt, aqRep, err := BuildColosseum(ColosseumOptions{Type: ColosseumTypeAqueductBay, Style: ColosseumStyleTravertineSun, Seed: 2})
	if err != nil {
		t.Fatalf("aqueduct-bay: %v", err)
	}
	for _, want := range []string{"travertine_limestone", "carrara_marble", "aqueduct_water", "burnished_bronze"} {
		if !slices.Contains(aqRep.Materials, want) {
			t.Errorf("aqueduct-bay missing expected material %q: %v", want, aqRep.Materials)
		}
	}
	foundWaterBlend := false
	for _, p := range aqBuilt.Drawables[0].Parts {
		if p.Material.Name == "aqueduct_water" && p.Material.AlphaMode == render3d.AlphaBlend && p.Material.BaseColor.W < 1.0 {
			foundWaterBlend = true
		}
	}
	if !foundWaterBlend {
		t.Errorf("aqueduct-bay expected translucent AlphaBlend aqueduct_water material")
	}

	// Spot-check chariot-prop oak, bronze, and crimson trim.
	_, chariotRep, err := BuildColosseum(ColosseumOptions{Type: ColosseumTypeChariotProp, Style: ColosseumStyleBronzeSenate, Seed: 3})
	if err != nil {
		t.Fatalf("chariot-prop: %v", err)
	}
	for _, want := range []string{"aged_oak", "burnished_bronze", "imperial_crimson"} {
		if !slices.Contains(chariotRep.Materials, want) {
			t.Errorf("chariot-prop missing expected material %q: %v", want, chariotRep.Materials)
		}
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildColosseum(ColosseumOptions{Type: ColosseumTypeTriumphalArch, Seed: 4})
	if err != nil {
		t.Fatalf("triumphal-arch default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildColosseum(ColosseumOptions{
		Type:   ColosseumTypeTriumphalArch,
		Width:  15.9,
		Depth:  5.0,
		Height: 18.4,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("triumphal-arch scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled triumphal-arch height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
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

func TestBuildColosseumDeterministic(t *testing.T) {
	opts := ColosseumOptions{
		Type:  ColosseumTypeRomanForum,
		Style: ColosseumStyleRuinedPompeii,
		Seed:  42,
	}
	b1, _, err := BuildColosseum(opts)
	if err != nil {
		t.Fatalf("first BuildColosseum: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildColosseum(opts)
	if err != nil {
		t.Fatalf("second BuildColosseum: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildColosseum/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildColosseumSceneYAML(t *testing.T) {
	for _, style := range ColosseumStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildColosseum(ColosseumOptions{
				Type:  ColosseumTypeRomanArch,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildColosseum(%s): %v", style, err)
			}
			raw, err := BuildColosseumSceneYAML("roman_arch.glb", rep)
			if err != nil {
				t.Fatalf("BuildColosseumSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected roman environment in %s scene", style)
			}
		})
	}
}

func TestBuildColosseumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts ColosseumOptions
	}{
		{"bad type", ColosseumOptions{Type: "skyscraper"}},
		{"bad style", ColosseumOptions{Type: ColosseumTypeRomanArch, Style: "neon-cyber"}},
		{"negative width", ColosseumOptions{Type: ColosseumTypeRomanArch, Width: -1.0}},
		{"negative depth", ColosseumOptions{Type: ColosseumTypeRomanArch, Depth: -1.0}},
		{"negative height", ColosseumOptions{Type: ColosseumTypeRomanArch, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildColosseum(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
