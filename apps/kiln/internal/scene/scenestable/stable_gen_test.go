package scenestable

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

func TestBuildStableAllPresets(t *testing.T) {
	types := StableTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 stable presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildStable(StableOptions{
				Type:  preset,
				Style: StableStyleMedievalOak,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildStable(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildStable(%s) returned nil or empty built scene", preset)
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
			if len(report.Materials) < 3 {
				t.Fatalf("%s: expected >= 3 distinct PBR materials, got %v", preset, report.Materials)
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

func TestBuildStableStylesAndMaterials(t *testing.T) {
	styles := StableStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 stable styles, got %d: %v", len(styles), styles)
	}

	seenTimber := make(map[[3]float32]string)
	seenLantern := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildStable(StableOptions{
			Type:  StableTypeRanchCourtyard,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildStable(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s ranch-courtyard expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "barn_timber":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenTimber[key]; dup {
					t.Errorf("style %q shares barn_timber color with %q", style, prev)
				}
				seenTimber[key] = style
			case "lantern_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenLantern[key]; dup {
					t.Errorf("style %q shares lantern_glow emissive with %q", style, prev)
				}
				seenLantern[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	troughBuilt, troughRep, err := BuildStable(StableOptions{Type: StableTypeWaterTrough, Style: StableStyleFrontierRed, Seed: 2})
	if err != nil {
		t.Fatalf("water-trough: %v", err)
	}
	for _, want := range []string{"aged_oak", "wrought_iron", "trough_water", "cobble_stone"} {
		if !slices.Contains(troughRep.Materials, want) {
			t.Errorf("water-trough missing material %q: %v", want, troughRep.Materials)
		}
	}
	foundWater := false
	for _, p := range troughBuilt.Drawables[0].Parts {
		if p.Material.Name == "trough_water" {
			foundWater = true
			if p.Material.AlphaMode != render3d.AlphaBlend || p.Material.BaseColor.W >= 1.0 {
				t.Errorf("trough_water expected translucent AlphaBlend material, got mode=%v alpha=%.2f",
					p.Material.AlphaMode, p.Material.BaseColor.W)
			}
		}
	}
	if !foundWater {
		t.Errorf("water-trough missing trough_water part")
	}

	_, barnRep, err := BuildStable(StableOptions{Type: StableTypeFeedBarn, Style: StableStyleRoyalStone, Seed: 3})
	if err != nil {
		t.Fatalf("feed-barn: %v", err)
	}
	for _, want := range []string{"aged_oak", "barn_timber", "wrought_iron", "golden_hay", "roof_shingle", "cobble_stone", "lantern_glow"} {
		if !slices.Contains(barnRep.Materials, want) {
			t.Errorf("feed-barn missing material %q: %v", want, barnRep.Materials)
		}
	}
	if !barnRep.HasEmissive {
		t.Errorf("feed-barn expected HasEmissive=true")
	}

	// Dimension overrides should scale bounds proportionally while staying grounded.
	_, baseRep, err := BuildStable(StableOptions{Type: StableTypeHayCart, Seed: 4})
	if err != nil {
		t.Fatalf("hay-cart default: %v", err)
	}
	_, scaledRep, err := BuildStable(StableOptions{
		Type:   StableTypeHayCart,
		Width:  3.70,
		Depth:  7.20,
		Height: 3.90,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("hay-cart scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled hay-cart height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled hay-cart Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildStableDeterministic(t *testing.T) {
	opts := StableOptions{
		Type:  StableTypeRanchCourtyard,
		Style: StableStyleWeatheredRanch,
		Seed:  42,
	}
	b1, _, err := BuildStable(opts)
	if err != nil {
		t.Fatalf("first BuildStable: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildStable(opts)
	if err != nil {
		t.Fatalf("second BuildStable: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildStable output is not byte-for-byte deterministic")
	}
}

func TestBuildStableSceneYAMLValidates(t *testing.T) {
	for _, style := range StableStyles() {
		_, report, err := BuildStable(StableOptions{
			Type:  StableTypeFeedBarn,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildStable(%s): %v", style, err)
		}
		raw, err := BuildStableSceneYAML("feed_barn.glb", report)
		if err != nil {
			t.Fatalf("BuildStableSceneYAML(%s): %v", style, err)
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

func TestBuildStableValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts StableOptions
	}{
		{"bad type", StableOptions{Type: "chicken-coop"}},
		{"bad style", StableOptions{Style: "neon-ranch"}},
		{"negative width", StableOptions{Width: -1}},
		{"negative depth", StableOptions{Depth: -2}},
		{"negative height", StableOptions{Height: -3}},
		{"nan width", StableOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildStable(tc.opts); err == nil {
				t.Errorf("BuildStable(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
