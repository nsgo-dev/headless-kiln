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

func TestBuildOrchardAllPresets(t *testing.T) {
	types := OrchardTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 orchard presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildOrchard(OrchardOptions{
				Type:  preset,
				Style: OrchardStyleAutumnApple,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildOrchard(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildOrchard(%s) returned nil or empty built scene", preset)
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
			if len(report.Materials) < 4 {
				t.Fatalf("%s: expected >= 4 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, report.Bounds.Max[1])
			}

			// Verify outward unit normals, UVs, and tangents on every part.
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
			glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || glbRep.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), glbRep)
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

func TestBuildOrchardStylesAndMaterials(t *testing.T) {
	styles := OrchardStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 orchard styles, got %d: %v", len(styles), styles)
	}

	seenFoliage := make(map[[3]float32]string)
	seenFruit := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildOrchard(OrchardOptions{
			Type:  OrchardTypeOrchardGrove,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildOrchard(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if len(report.Materials) < 10 {
			t.Fatalf("orchard-grove style %s expected >= 10 materials, got %v", style, report.Materials)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "foliage":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenFoliage[key]; dup {
					t.Errorf("style %q shares foliage color with %q", style, prev)
				}
				seenFoliage[key] = style
			case "fruit_primary":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenFruit[key]; dup {
					t.Errorf("style %q shares fruit_primary color with %q", style, prev)
				}
				seenFruit[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, treeRep, err := BuildOrchard(OrchardOptions{Type: OrchardTypeFruitTree, Style: OrchardStyleSpringBlossom, Seed: 2})
	if err != nil {
		t.Fatalf("fruit-tree: %v", err)
	}
	for _, want := range []string{"rough_bark", "foliage", "foliage_accent", "fruit_primary", "oak_timber", "rich_soil"} {
		if !slices.Contains(treeRep.Materials, want) {
			t.Errorf("fruit-tree missing material %q: %v", want, treeRep.Materials)
		}
	}

	_, pressRep, err := BuildOrchard(OrchardOptions{Type: OrchardTypeCiderPress, Style: OrchardStyleGoldenHarvest, Seed: 3})
	if err != nil {
		t.Fatalf("cider-press: %v", err)
	}
	for _, want := range []string{"oak_timber", "wrought_iron", "fruit_primary", "honey_amber", "terracotta"} {
		if !slices.Contains(pressRep.Materials, want) {
			t.Errorf("cider-press missing material %q: %v", want, pressRep.Materials)
		}
	}

	_, wellRep, err := BuildOrchard(OrchardOptions{Type: OrchardTypeStoneWell, Style: OrchardStyleCitrusMediterranean, Seed: 4})
	if err != nil {
		t.Fatalf("stone-well: %v", err)
	}
	for _, want := range []string{"mossy_stone", "oak_timber", "shingle_wood", "straw_wicker", "wrought_iron", "well_water"} {
		if !slices.Contains(wellRep.Materials, want) {
			t.Errorf("stone-well missing material %q: %v", want, wellRep.Materials)
		}
	}

	// Dimension overrides should scale bounds proportionally while staying grounded on y = 0.
	_, baseRep, err := BuildOrchard(OrchardOptions{Type: OrchardTypeBeehiveStand, Seed: 4})
	if err != nil {
		t.Fatalf("beehive-stand default: %v", err)
	}
	_, scaledRep, err := BuildOrchard(OrchardOptions{
		Type:   OrchardTypeBeehiveStand,
		Width:  5.20,
		Depth:  2.70,
		Height: 4.30,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("beehive-stand scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled beehive-stand height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled beehive-stand Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildOrchardDeterministic(t *testing.T) {
	opts := OrchardOptions{
		Type:  OrchardTypeOrchardGrove,
		Style: OrchardStyleCitrusMediterranean,
		Seed:  42,
	}
	b1, _, err := BuildOrchard(opts)
	if err != nil {
		t.Fatalf("first BuildOrchard: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildOrchard(opts)
	if err != nil {
		t.Fatalf("second BuildOrchard: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildOrchard output is not byte-for-byte deterministic")
	}
}

func TestBuildOrchardSceneYAMLValidates(t *testing.T) {
	for _, style := range OrchardStyles() {
		_, report, err := BuildOrchard(OrchardOptions{
			Type:  OrchardTypeFruitTree,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildOrchard(%s): %v", style, err)
		}
		raw, err := BuildOrchardSceneYAML("fruit_tree.glb", report)
		if err != nil {
			t.Fatalf("BuildOrchardSceneYAML(%s): %v", style, err)
		}
		doc, err := sceneformat.Parse(raw)
		if err != nil {
			t.Fatalf("sceneformat.Parse(%s): %v", style, err)
		}
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("sceneformat.Validate(%s): %v", style, err)
		}
	}
}

func TestBuildOrchardValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts OrchardOptions
	}{
		{"bad type", OrchardOptions{Type: "vineyard-trellis"}},
		{"bad style", OrchardOptions{Style: "cyber-neon"}},
		{"negative width", OrchardOptions{Width: -1}},
		{"negative depth", OrchardOptions{Depth: -2}},
		{"negative height", OrchardOptions{Height: -3}},
		{"nan width", OrchardOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildOrchard(tc.opts); err == nil {
				t.Errorf("BuildOrchard(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
