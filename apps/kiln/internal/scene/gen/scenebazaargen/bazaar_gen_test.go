package scenebazaargen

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

func TestBuildBazaarAllPresets(t *testing.T) {
	types := BazaarTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 bazaar presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildBazaar(BazaarOptions{
				Type:  preset,
				Style: BazaarStyleMarrakechSpice,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBazaar(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildBazaar(%s) returned nil Built", preset)
			}
			if report.Type != preset {
				t.Fatalf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", preset, report)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("expected UVs and tangents on %s: %+v", preset, report)
			}
			if len(report.Materials) < 4 {
				t.Fatalf("expected >= 4 distinct PBR materials on %s, got %v", preset, report.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s MaxY = %.4f, expected > 0.5m", preset, report.Bounds.Max[1])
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
			glbBytes, expReport, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || expReport.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), expReport)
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

func TestBuildBazaarStylesAndMaterials(t *testing.T) {
	styles := BazaarStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bazaar styles, got %d: %v", len(styles), styles)
	}

	seenSandstone := make(map[[3]float32]string)
	seenWater := make(map[[3]float32]string)
	seenLinen := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildBazaar(BazaarOptions{
			Type:  BazaarTypeGrandBazaar,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildBazaar(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s grand-bazaar expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "sandstone":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenSandstone[key]; dup {
					t.Errorf("style %q shares sandstone color with %q", style, prev)
				}
				seenSandstone[key] = style
			case "linen_primary":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenLinen[key]; dup {
					t.Errorf("style %q shares linen_primary color with %q", style, prev)
				}
				seenLinen[key] = style
			case "oasis_water":
				if p.Material.AlphaMode != render3d.AlphaBlend || !p.Material.DoubleSided {
					t.Errorf("style %q oasis_water should be AlphaBlend & DoubleSided", style)
				}
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWater[key]; dup {
					t.Errorf("style %q shares oasis_water color with %q", style, prev)
				}
				seenWater[key] = style
			}
		}
	}

	// Spot-check signature preset materials & emissive glow.
	_, lampRep, err := BuildBazaar(BazaarOptions{Type: BazaarTypeBrassLampStand, Style: BazaarStyleTwilightSouk, Seed: 2})
	if err != nil {
		t.Fatalf("brass-lamp-stand: %v", err)
	}
	if !lampRep.HasEmissive || !slices.Contains(lampRep.Materials, "lantern_glow") || !slices.Contains(lampRep.Materials, "hammered_brass") {
		t.Errorf("brass-lamp-stand missing lantern_glow/hammered_brass: %+v", lampRep)
	}

	_, fountainRep, err := BuildBazaar(BazaarOptions{Type: BazaarTypeOasisFountain, Style: BazaarStylePersianCobalt, Seed: 2})
	if err != nil {
		t.Fatalf("oasis-fountain: %v", err)
	}
	for _, want := range []string{"sandstone", "glazed_tile", "oasis_water", "hammered_brass"} {
		if !slices.Contains(fountainRep.Materials, want) {
			t.Errorf("oasis-fountain missing %q in %v", want, fountainRep.Materials)
		}
	}

	_, stallRep, err := BuildBazaar(BazaarOptions{Type: BazaarTypeSpiceStall, Style: BazaarStyleMarrakechSpice, Seed: 2})
	if err != nil {
		t.Fatalf("spice-stall: %v", err)
	}
	for _, want := range []string{"spice_saffron", "spice_turmeric", "burlap_weave", "linen_primary", "linen_accent"} {
		if !slices.Contains(stallRep.Materials, want) {
			t.Errorf("spice-stall missing %q in %v", want, stallRep.Materials)
		}
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildBazaar(BazaarOptions{Type: BazaarTypeSpiceStall, Seed: 4})
	if err != nil {
		t.Fatalf("spice-stall default: %v", err)
	}
	_, scaledRep, err := BuildBazaar(BazaarOptions{
		Type:   BazaarTypeSpiceStall,
		Width:  5.2,
		Depth:  3.5,
		Height: 4.9,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("spice-stall scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 || scaledRep.Width < baseRep.Width*1.8 {
		t.Errorf("scaled spice-stall %.2fx%.2f expected ~2x base %.2fx%.2f",
			scaledRep.Width, scaledRep.Height, baseRep.Width, baseRep.Height)
	}
}

func TestBuildBazaarDeterministic(t *testing.T) {
	opts := BazaarOptions{
		Type:  BazaarTypeGrandBazaar,
		Style: BazaarStyleSilkGold,
		Seed:  42,
	}
	b1, _, err := BuildBazaar(opts)
	if err != nil {
		t.Fatalf("first BuildBazaar: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildBazaar(opts)
	if err != nil {
		t.Fatalf("second BuildBazaar: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildBazaar/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildBazaarSceneYAML(t *testing.T) {
	for _, style := range BazaarStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildBazaar(BazaarOptions{
				Type:  BazaarTypeSpiceStall,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildBazaar(%s): %v", style, err)
			}
			raw, err := BuildBazaarSceneYAML("spice_stall.glb", report)
			if err != nil {
				t.Fatalf("BuildBazaarSceneYAML(%s): %v", style, err)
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

func TestBuildBazaarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts BazaarOptions
	}{
		{"bad type", BazaarOptions{Type: "camel-cart"}},
		{"bad style", BazaarOptions{Type: BazaarTypeSpiceStall, Style: "neon-oasis"}},
		{"negative width", BazaarOptions{Type: BazaarTypeSpiceStall, Width: -2.0}},
		{"negative depth", BazaarOptions{Type: BazaarTypeSpiceStall, Depth: -2.0}},
		{"negative height", BazaarOptions{Type: BazaarTypeSpiceStall, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildBazaar(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
