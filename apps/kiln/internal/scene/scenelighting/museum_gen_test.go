package scenelighting

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildMuseumAllPresets(t *testing.T) {
	types := MuseumTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 museum presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildMuseum(MuseumOptions{
				Type:  preset,
				Style: MuseumStyleClassicalMarble,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMuseum(%s): %v", preset, err)
			}
			if rep.Type != preset {
				t.Fatalf("rep.Type = %q, want %q", rep.Type, preset)
			}
			if rep.Style != MuseumStyleClassicalMarble {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, MuseumStyleClassicalMarble)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", preset, rep)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("expected UVs and tangents on %s: hasUVs=%v hasTangents=%v", preset, rep.HasUVs, rep.HasTangents)
			}
			if len(rep.Materials) < 2 {
				t.Fatalf("expected >= 2 distinct PBR materials on %s, got %v", preset, rep.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s MaxY = %.4f, expected > 0.4m", preset, rep.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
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

func TestBuildMuseumStylesAndMaterials(t *testing.T) {
	styles := MuseumStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 museum styles, got %d: %v", len(styles), styles)
	}

	// Each style should produce distinct veined_marble base colors.
	seenMarble := make(map[[3]float32]string)
	for _, style := range styles {
		built, rep, err := BuildMuseum(MuseumOptions{
			Type:  MuseumTypePedestalCase,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildMuseum(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		marbleMat := built.Drawables[0].Parts[0].Material
		key := [3]float32{marbleMat.BaseColor.X, marbleMat.BaseColor.Y, marbleMat.BaseColor.Z}
		if prev, dup := seenMarble[key]; dup {
			t.Errorf("style %q shares veined_marble base color with %q", style, prev)
		}
		seenMarble[key] = style
	}

	// Nocturne heist style should emit emissive alarm_laser beams on pedestal-case and exhibition-hall.
	for _, preset := range []string{MuseumTypePedestalCase, MuseumTypeExhibitionHall} {
		built, rep, err := BuildMuseum(MuseumOptions{
			Type:  preset,
			Style: MuseumStyleNocturneHeist,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildMuseum(%s, nocturne-heist): %v", preset, err)
		}
		if !rep.HasEmissive {
			t.Errorf("expected HasEmissive=true for %s in nocturne-heist", preset)
		}
		if !slices.Contains(rep.Materials, "alarm_laser") {
			t.Errorf("expected alarm_laser material in %s nocturne-heist, got %v", preset, rep.Materials)
		}
		foundLaser := false
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name == "alarm_laser" {
				foundLaser = true
				e := p.Material.Emissive
				if e.X+e.Y+e.Z <= 1.0 {
					t.Errorf("expected bright emissive alarm_laser in %s, got %+v", preset, e)
				}
			}
		}
		if !foundLaser {
			t.Errorf("alarm_laser part not found in %s", preset)
		}
	}

	// Exhibition hall vignette should combine core museum materials.
	_, hallRep, err := BuildMuseum(MuseumOptions{
		Type:  MuseumTypeExhibitionHall,
		Style: MuseumStyleClassicalMarble,
		Seed:  1,
	})
	if err != nil {
		t.Fatalf("exhibition-hall: %v", err)
	}
	for _, wantMat := range []string{
		"veined_marble", "alabaster_stone", "polished_brass", "crimson_velvet",
		"display_glass", "fossil_bone", "dark_walnut", "tufted_leather",
		"steel_armature", "canvas_art", "plaque_face", "gallery_light",
	} {
		if !slices.Contains(hallRep.Materials, wantMat) {
			t.Errorf("expected %q material in exhibition-hall, got %v", wantMat, hallRep.Materials)
		}
	}

	// Dimension overrides should take effect while preserving Y=0 grounding.
	_, ovRep, err := BuildMuseum(MuseumOptions{
		Type:   MuseumTypeGalleryBench,
		Width:  2.6,
		Depth:  0.95,
		Height: 0.62,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("gallery-bench overrides: %v", err)
	}
	if math.Abs(ovRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("expected grounded MinY=0 after override, got %.6f", ovRep.Bounds.Min[1])
	}
	if ovRep.Width < 2.4 || ovRep.Height < 0.58 {
		t.Errorf("expected overridden dimensions near 2.6x0.95x0.62, got %.2fx%.2fx%.2f", ovRep.Width, ovRep.Depth, ovRep.Height)
	}
}

func TestBuildMuseumDeterminism(t *testing.T) {
	opts := MuseumOptions{
		Type:  MuseumTypeExhibitionHall,
		Style: MuseumStyleEgyptianGold,
		Seed:  42,
	}
	builtA, repA, err := BuildMuseum(opts)
	if err != nil {
		t.Fatalf("BuildMuseum A: %v", err)
	}
	builtB, repB, err := BuildMuseum(opts)
	if err != nil {
		t.Fatalf("BuildMuseum B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bounds != repB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", repA, repB)
	}
	glbA, _, err := sceneexportglb.ExportGLB(builtA, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(builtB, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("GLB outputs are not byte-identical for identical seeds")
	}
}

func TestBuildMuseumSceneDocValidation(t *testing.T) {
	for _, style := range MuseumStyles() {
		_, rep, err := BuildMuseum(MuseumOptions{
			Type:  MuseumTypeExhibitionHall,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildMuseum(exhibition-hall, %s): %v", style, err)
		}
		doc := BuildMuseumSceneDoc("exhibition_hall.glb", rep)
		if doc.Version != sceneformat.CurrentVersion {
			t.Fatalf("scene version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
		}
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("sceneformat.Validate(%s): %v", style, err)
		}
		yamlBytes, err := BuildMuseumSceneYAML("exhibition_hall.glb", rep)
		if err != nil {
			t.Fatalf("BuildMuseumSceneYAML(%s): %v", style, err)
		}
		parsed, err := sceneformat.Parse(yamlBytes)
		if err != nil {
			t.Fatalf("sceneformat.Parse(%s): %v", style, err)
		}
		if err := sceneformat.Validate(parsed); err != nil {
			t.Fatalf("sceneformat.Validate(parsed %s): %v", style, err)
		}
	}
}

func TestBuildMuseumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MuseumOptions
	}{
		{"invalid type", MuseumOptions{Type: "gift-shop"}},
		{"invalid style", MuseumOptions{Style: "cyberpunk"}},
		{"negative width", MuseumOptions{Width: -1}},
		{"NaN depth", MuseumOptions{Depth: math.NaN()}},
		{"Inf height", MuseumOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMuseum(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
