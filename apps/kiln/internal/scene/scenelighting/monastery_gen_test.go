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

func TestBuildMonasteryAllPresets(t *testing.T) {
	types := MonasteryTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 monastery presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildMonastery(MonasteryOptions{
				Type:  preset,
				Style: MonasteryStyleGothicLimestone,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMonastery(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildMonastery(%s) returned nil or empty built scene", preset)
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

func TestBuildMonasteryStylesAndMaterials(t *testing.T) {
	styles := MonasteryStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 monastery styles, got %d: %v", len(styles), styles)
	}

	seenStone := make(map[[3]float32]string)
	seenFlame := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildMonastery(MonasteryOptions{
			Type:  MonasteryTypeCloisterCourtyard,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildMonastery(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s cloister-courtyard expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "dressed_stone":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenStone[key]; dup {
					t.Errorf("style %q shares dressed_stone color with %q", style, prev)
				}
				seenStone[key] = style
			case "candle_flame":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenFlame[key]; dup {
					t.Errorf("style %q shares candle_flame emissive with %q", style, prev)
				}
				seenFlame[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, organRep, err := BuildMonastery(MonasteryOptions{Type: MonasteryTypePipeOrgan, Style: MonasteryStyleAbbeySandstone, Seed: 2})
	if err != nil {
		t.Fatalf("pipe-organ: %v", err)
	}
	for _, want := range []string{"dark_oak", "organ_tin", "cast_bronze", "gilded_gold", "altar_cloth"} {
		if !slices.Contains(organRep.Materials, want) {
			t.Errorf("pipe-organ missing material %q: %v", want, organRep.Materials)
		}
	}

	_, winRep, err := BuildMonastery(MonasteryOptions{Type: MonasteryTypeStainedWindow, Style: MonasteryStyleCandlelitCrypt, Seed: 3})
	if err != nil {
		t.Fatalf("stained-window: %v", err)
	}
	for _, want := range []string{"dressed_stone", "carved_trim", "stained_ruby", "stained_sapphire", "gilded_gold"} {
		if !slices.Contains(winRep.Materials, want) {
			t.Errorf("stained-window missing material %q: %v", want, winRep.Materials)
		}
	}
	if !winRep.HasEmissive {
		t.Errorf("stained-window expected HasEmissive=true")
	}

	// Dimension overrides should scale bounds proportionally and keep y=0 grounding.
	_, baseRep, err := BuildMonastery(MonasteryOptions{Type: MonasteryTypeBellTower, Seed: 4})
	if err != nil {
		t.Fatalf("bell-tower default: %v", err)
	}
	_, scaledRep, err := BuildMonastery(MonasteryOptions{
		Type:   MonasteryTypeBellTower,
		Width:  7.60,
		Depth:  7.60,
		Height: 20.40,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("bell-tower scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled bell-tower height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled bell-tower Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildMonasteryDeterministic(t *testing.T) {
	opts := MonasteryOptions{
		Type:  MonasteryTypeCloisterCourtyard,
		Style: MonasteryStyleRuinedMoss,
		Seed:  42,
	}
	b1, _, err := BuildMonastery(opts)
	if err != nil {
		t.Fatalf("first BuildMonastery: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildMonastery(opts)
	if err != nil {
		t.Fatalf("second BuildMonastery: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildMonastery output is not byte-for-byte deterministic")
	}
}

func TestBuildMonasterySceneYAMLValidates(t *testing.T) {
	for _, style := range MonasteryStyles() {
		_, report, err := BuildMonastery(MonasteryOptions{
			Type:  MonasteryTypeAltarShrine,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildMonastery(%s): %v", style, err)
		}
		raw, err := BuildMonasterySceneYAML("altar.glb", report)
		if err != nil {
			t.Fatalf("BuildMonasterySceneYAML(%s): %v", style, err)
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

func TestBuildMonasteryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MonasteryOptions
	}{
		{"bad type", MonasteryOptions{Type: "catapult"}},
		{"bad style", MonasteryOptions{Style: "cyber-neon"}},
		{"negative width", MonasteryOptions{Width: -1}},
		{"negative depth", MonasteryOptions{Depth: -2}},
		{"negative height", MonasteryOptions{Height: -3}},
		{"nan width", MonasteryOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMonastery(tc.opts); err == nil {
				t.Errorf("BuildMonastery(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
