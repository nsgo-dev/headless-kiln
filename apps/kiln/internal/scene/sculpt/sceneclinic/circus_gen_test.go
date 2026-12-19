package sceneclinic

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCircusAllPresets(t *testing.T) {
	types := CircusTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 circus presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildCircus(CircusOptions{
				Type:  preset,
				Style: CircusStyleVintageScarlet,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildCircus(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildCircus(%s) returned nil or empty built scene", preset)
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

func TestBuildCircusStylesAndMaterials(t *testing.T) {
	styles := CircusStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 circus styles, got %d: %v", len(styles), styles)
	}

	seenCanvas := make(map[[3]float32]string)
	seenMarquee := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildCircus(CircusOptions{
			Type:  CircusTypeCircusGround,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildCircus(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s circus-ground expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "canvas_primary":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenCanvas[key]; dup {
					t.Errorf("style %q shares canvas_primary color with %q", style, prev)
				}
				seenCanvas[key] = style
			case "marquee_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenMarquee[key]; dup {
					t.Errorf("style %q shares marquee_glow emissive with %q", style, prev)
				}
				seenMarquee[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, tentRep, err := BuildCircus(CircusOptions{Type: CircusTypeBigTopTent, Style: CircusStyleRoyalGold, Seed: 2})
	if err != nil {
		t.Fatalf("big-top-tent: %v", err)
	}
	for _, want := range []string{"canvas_primary", "canvas_cream", "timber_pole", "gilded_brass", "velvet_drape", "marquee_glow"} {
		if !slices.Contains(tentRep.Materials, want) {
			t.Errorf("big-top-tent missing material %q: %v", want, tentRep.Materials)
		}
	}

	_, spotRep, err := BuildCircus(CircusOptions{Type: CircusTypeSpotlightStand, Style: CircusStyleMidnightTroupe, Seed: 3})
	if err != nil {
		t.Fatalf("spotlight-stand: %v", err)
	}
	if !slices.Contains(spotRep.Materials, "dark_iron") || !slices.Contains(spotRep.Materials, "gilded_brass") || !slices.Contains(spotRep.Materials, "spotlight_lens") || !spotRep.HasEmissive {
		t.Errorf("spotlight-stand missing expected materials/emissive: %+v", spotRep)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildCircus(CircusOptions{Type: CircusTypeWagonCaravan, Seed: 4})
	if err != nil {
		t.Fatalf("wagon-caravan default: %v", err)
	}
	_, scaledRep, err := BuildCircus(CircusOptions{
		Type:   CircusTypeWagonCaravan,
		Width:  5.30,
		Depth:  10.80,
		Height: 6.70,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("wagon-caravan scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled wagon-caravan height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled wagon-caravan Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildCircusDeterministic(t *testing.T) {
	opts := CircusOptions{
		Type:  CircusTypeCircusGround,
		Style: CircusStyleFadedCreepy,
		Seed:  42,
	}
	b1, _, err := BuildCircus(opts)
	if err != nil {
		t.Fatalf("first BuildCircus: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildCircus(opts)
	if err != nil {
		t.Fatalf("second BuildCircus: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCircus output is not byte-for-byte deterministic")
	}
}

func TestBuildCircusSceneYAMLValidates(t *testing.T) {
	for _, style := range CircusStyles() {
		_, report, err := BuildCircus(CircusOptions{
			Type:  CircusTypeBigTopTent,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildCircus(%s): %v", style, err)
		}
		raw, err := BuildCircusSceneYAML("big_top.glb", report)
		if err != nil {
			t.Fatalf("BuildCircusSceneYAML(%s): %v", style, err)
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

func TestBuildCircusValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CircusOptions
	}{
		{"bad type", CircusOptions{Type: "ferris-wheel"}},
		{"bad style", CircusOptions{Style: "neon-disco"}},
		{"negative width", CircusOptions{Width: -1}},
		{"negative depth", CircusOptions{Depth: -2}},
		{"negative height", CircusOptions{Height: -3}},
		{"nan width", CircusOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCircus(tc.opts); err == nil {
				t.Errorf("BuildCircus(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
