package scenetoyshop

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildTheaterAllPresets(t *testing.T) {
	types := TheaterTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 theater presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildTheater(TheaterOptions{
				Type:  preset,
				Style: TheaterStyleOperaCrimson,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildTheater(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildTheater(%s) returned nil or empty Built", preset)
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
				t.Fatalf("%s: expected HasEmissive=true for theater stage/marquee/lens lighting", preset)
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

func TestBuildTheaterStylesAndMaterials(t *testing.T) {
	styles := TheaterStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 theater styles, got %d: %v", len(styles), styles)
	}

	seenVelvet := make(map[[3]float32]string)
	seenGilded := make(map[[3]float32]string)
	seenBulbs := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildTheater(TheaterOptions{
			Type:  TheaterTypeGrandAuditorium,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildTheater(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s grand-auditorium expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "plush_velvet":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenVelvet[key]; dup {
					t.Errorf("style %q shares plush_velvet color with %q", style, prev)
				}
				seenVelvet[key] = style
			case "gilded_plaster":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenGilded[key]; dup {
					t.Errorf("style %q shares gilded_plaster color with %q", style, prev)
				}
				seenGilded[key] = style
			case "stage_bulb_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBulbs[key]; dup {
					t.Errorf("style %q shares stage_bulb_glow emissive with %q", style, prev)
				}
				seenBulbs[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, stageRep, err := BuildTheater(TheaterOptions{Type: TheaterTypeProsceniumStage, Style: TheaterStyleOperaCrimson, Seed: 2})
	if err != nil {
		t.Fatalf("proscenium-stage: %v", err)
	}
	if !slices.Contains(stageRep.Materials, "plush_velvet") || !slices.Contains(stageRep.Materials, "gilded_plaster") || !slices.Contains(stageRep.Materials, "hardwood_stage") {
		t.Errorf("proscenium-stage missing expected materials: %v", stageRep.Materials)
	}

	_, rigRep, err := BuildTheater(TheaterOptions{Type: TheaterTypeSpotlightRig, Style: TheaterStyleConcertNeon, Seed: 2})
	if err != nil {
		t.Fatalf("spotlight-rig: %v", err)
	}
	if !slices.Contains(rigRep.Materials, "truss_steel") || !slices.Contains(rigRep.Materials, "accent_lens_glow") {
		t.Errorf("spotlight-rig missing expected materials: %v", rigRep.Materials)
	}

	_, projRep, err := BuildTheater(TheaterOptions{Type: TheaterTypeProjectorBooth, Style: TheaterStyleIndieNoir, Seed: 2})
	if err != nil {
		t.Fatalf("projector-booth: %v", err)
	}
	if !slices.Contains(projRep.Materials, "lens_glass") || !slices.Contains(projRep.Materials, "polished_brass") {
		t.Errorf("projector-booth missing expected materials: %v", projRep.Materials)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildTheater(TheaterOptions{Type: TheaterTypeTicketMarquee, Seed: 4})
	if err != nil {
		t.Fatalf("ticket-marquee default: %v", err)
	}
	_, scaledRep, err := BuildTheater(TheaterOptions{
		Type:   TheaterTypeTicketMarquee,
		Width:  9.6,
		Depth:  4.6,
		Height: 7.6,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("ticket-marquee scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled ticket-marquee height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
}

func TestBuildTheaterDeterministic(t *testing.T) {
	opts := TheaterOptions{
		Type:  TheaterTypeGrandAuditorium,
		Style: TheaterStyleArtDecoGold,
		Seed:  42,
	}
	b1, _, err := BuildTheater(opts)
	if err != nil {
		t.Fatalf("first BuildTheater: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildTheater(opts)
	if err != nil {
		t.Fatalf("second BuildTheater: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildTheater/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildTheaterSceneYAML(t *testing.T) {
	for _, style := range TheaterStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildTheater(TheaterOptions{
				Type:  TheaterTypeProsceniumStage,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildTheater(%s): %v", style, err)
			}
			raw, err := BuildTheaterSceneYAML("stage.glb", report)
			if err != nil {
				t.Fatalf("BuildTheaterSceneYAML(%s): %v", style, err)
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

func TestBuildTheaterValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TheaterOptions
	}{
		{"bad type", TheaterOptions{Type: "green-room"}},
		{"bad style", TheaterOptions{Type: TheaterTypeProsceniumStage, Style: "baroque-pink"}},
		{"negative width", TheaterOptions{Type: TheaterTypeProsceniumStage, Width: -2.0}},
		{"negative depth", TheaterOptions{Type: TheaterTypeProsceniumStage, Depth: -2.0}},
		{"negative height", TheaterOptions{Type: TheaterTypeProsceniumStage, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildTheater(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
