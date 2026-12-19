package scenepagoda

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildAlchemistAllPresets(t *testing.T) {
	types := AlchemistTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 alchemist presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildAlchemist(AlchemistOptions{
				Type:  preset,
				Style: AlchemistStyleArcaneEmerald,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildAlchemist(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildAlchemist(%s) returned nil Built", preset)
			}
			if report.Type != preset {
				t.Fatalf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, report)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, report)
			}
			if !report.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true, got %+v", preset, report)
			}
			if len(report.Materials) < 4 {
				t.Fatalf("%s: expected >= 4 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Ground alignment: bottom must rest flush on y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, report.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(report.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(report.Materials))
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
			glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || glbReport.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), glbReport)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(report.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(report.Materials))
			}
		})
	}
}

func TestBuildAlchemistStylesAndMaterials(t *testing.T) {
	styles := AlchemistStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 alchemist styles, got %d: %v", len(styles), styles)
	}

	seenOak := make(map[[3]float32]string)
	seenPotion := make(map[[3]float32]string)
	seenCrystal := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildAlchemist(AlchemistOptions{
			Type:  AlchemistTypeAlchemistStudy,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildAlchemist(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s alchemist-study expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "aged_oak":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenOak[key]; dup {
					t.Errorf("style %q shares aged_oak color with %q", style, prev)
				}
				seenOak[key] = style
			case "potion_primary":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenPotion[key]; dup {
					t.Errorf("style %q shares potion_primary emissive with %q", style, prev)
				}
				seenPotion[key] = style
			case "crystal_flame":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenCrystal[key]; dup {
					t.Errorf("style %q shares crystal_flame emissive with %q", style, prev)
				}
				seenCrystal[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, tableReport, err := BuildAlchemist(AlchemistOptions{Type: AlchemistTypeAlembicTable, Style: AlchemistStyleCrimsonElixir, Seed: 2})
	if err != nil {
		t.Fatalf("alembic-table: %v", err)
	}
	if !slices.Contains(tableReport.Materials, "coiled_copper") || !slices.Contains(tableReport.Materials, "flask_glass") || !slices.Contains(tableReport.Materials, "crystal_flame") {
		t.Errorf("alembic-table missing expected materials: %v", tableReport.Materials)
	}

	_, deskReport, err := BuildAlchemist(AlchemistOptions{Type: AlchemistTypeGrimoireDesk, Style: AlchemistStyleAmberApothecary, Seed: 2})
	if err != nil {
		t.Fatalf("grimoire-desk: %v", err)
	}
	if !slices.Contains(deskReport.Materials, "leather_binding") || !slices.Contains(deskReport.Materials, "aged_parchment") || !slices.Contains(deskReport.Materials, "hammered_brass") {
		t.Errorf("grimoire-desk missing expected materials: %v", deskReport.Materials)
	}

	_, herbReport, err := BuildAlchemist(AlchemistOptions{Type: AlchemistTypeHerbRack, Style: AlchemistStyleShadowOccult, Seed: 2})
	if err != nil {
		t.Fatalf("herb-rack: %v", err)
	}
	if !slices.Contains(herbReport.Materials, "dried_herbs") || !slices.Contains(herbReport.Materials, "cork_stopper") {
		t.Errorf("herb-rack missing expected materials: %v", herbReport.Materials)
	}

	// Dimension overrides should scale bounds proportionally while preserving unit normals and grounding.
	_, baseReport, err := BuildAlchemist(AlchemistOptions{Type: AlchemistTypePotionShelf, Seed: 4})
	if err != nil {
		t.Fatalf("potion-shelf default: %v", err)
	}
	scaledBuilt, scaledReport, err := BuildAlchemist(AlchemistOptions{
		Type:   AlchemistTypePotionShelf,
		Width:  3.3,
		Depth:  1.1,
		Height: 4.7,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("potion-shelf scaled: %v", err)
	}
	if scaledReport.Height < baseReport.Height*1.8 {
		t.Errorf("scaled potion-shelf height %.2f expected ~2x base %.2f", scaledReport.Height, baseReport.Height)
	}
	if math.Abs(scaledReport.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled potion-shelf Min.Y = %.6f, want 0", scaledReport.Bounds.Min[1])
	}
	for i, p := range scaledBuilt.Drawables[0].Parts {
		for j, n := range p.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("scaled part %d normal[%d] not unit length: %.6f", i, j, nLen)
			}
		}
	}
}

func TestBuildAlchemistDeterministic(t *testing.T) {
	opts := AlchemistOptions{
		Type:  AlchemistTypeAlchemistStudy,
		Style: AlchemistStyleShadowOccult,
		Seed:  42,
	}
	b1, _, err := BuildAlchemist(opts)
	if err != nil {
		t.Fatalf("first BuildAlchemist: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildAlchemist(opts)
	if err != nil {
		t.Fatalf("second BuildAlchemist: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildAlchemist/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildAlchemistSceneYAML(t *testing.T) {
	for _, style := range AlchemistStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildAlchemist(AlchemistOptions{
				Type:  AlchemistTypeCrystalCrucible,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildAlchemist(%s): %v", style, err)
			}
			raw, err := BuildAlchemistSceneYAML("crystal_crucible.glb", report)
			if err != nil {
				t.Fatalf("BuildAlchemistSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected atmospheric environment in %s scene", style)
			}
		})
	}
}

func TestBuildAlchemistValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts AlchemistOptions
	}{
		{"bad type", AlchemistOptions{Type: "wizard-hat"}},
		{"bad style", AlchemistOptions{Type: AlchemistTypeAlembicTable, Style: "neon-disco"}},
		{"negative width", AlchemistOptions{Type: AlchemistTypeAlembicTable, Width: -2.0}},
		{"negative depth", AlchemistOptions{Type: AlchemistTypeAlembicTable, Depth: -2.0}},
		{"negative height", AlchemistOptions{Type: AlchemistTypeAlembicTable, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildAlchemist(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
