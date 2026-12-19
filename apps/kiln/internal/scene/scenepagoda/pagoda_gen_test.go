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

func TestBuildPagodaAllPresets(t *testing.T) {
	types := PagodaTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 pagoda presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildPagoda(PagodaOptions{
				Type:  preset,
				Style: PagodaStyleVermilionClassic,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildPagoda(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildPagoda(%s) returned empty scene", preset)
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
			if report.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.4m", preset, report.Bounds.Max[1])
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

func TestBuildPagodaStylesAndMaterials(t *testing.T) {
	styles := PagodaStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 pagoda styles, got %d: %v", len(styles), styles)
	}

	seenRoof := make(map[[3]float32]string)
	seenLanternEmit := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildPagoda(PagodaOptions{
			Type:  PagodaTypeZenCourtyard,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildPagoda(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s zen-courtyard expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "ceramic_roof_tile":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenRoof[key]; dup {
					t.Errorf("style %q shares ceramic_roof_tile color with %q", style, prev)
				}
				seenRoof[key] = style
			case "lantern_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenLanternEmit[key]; dup {
					t.Errorf("style %q shares lantern_glow emissive with %q", style, prev)
				}
				seenLanternEmit[key] = style
			}
		}
	}

	// Spot-check signature materials on key presets.
	_, lanternRep, err := BuildPagoda(PagodaOptions{Type: PagodaTypeStoneLantern, Style: PagodaStyleMistJade, Seed: 2})
	if err != nil {
		t.Fatalf("stone-lantern: %v", err)
	}
	if !slices.Contains(lanternRep.Materials, "carved_granite") || !slices.Contains(lanternRep.Materials, "lantern_glow") || !lanternRep.HasEmissive {
		t.Errorf("stone-lantern missing expected materials/emissive: %+v", lanternRep)
	}

	_, censerRep, err := BuildPagoda(PagodaOptions{Type: PagodaTypeIncenseCenser, Style: PagodaStyleAutumnGold, Seed: 3})
	if err != nil {
		t.Fatalf("incense-censer: %v", err)
	}
	if !slices.Contains(censerRep.Materials, "weathered_bronze") || !slices.Contains(censerRep.Materials, "ember_core") || !censerRep.HasEmissive {
		t.Errorf("incense-censer missing expected materials/emissive: %+v", censerRep)
	}

	_, teaRep, err := BuildPagoda(PagodaOptions{Type: PagodaTypeTeaPavilion, Style: PagodaStyleCedarZen, Seed: 4})
	if err != nil {
		t.Fatalf("tea-pavilion: %v", err)
	}
	if !slices.Contains(teaRep.Materials, "tatami_mat") || !slices.Contains(teaRep.Materials, "shoji_screen") || !slices.Contains(teaRep.Materials, "weathered_bronze") {
		t.Errorf("tea-pavilion missing expected materials: %v", teaRep.Materials)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildPagoda(PagodaOptions{Type: PagodaTypeTieredPagoda, Seed: 4})
	if err != nil {
		t.Fatalf("tiered-pagoda default: %v", err)
	}
	_, scaledRep, err := BuildPagoda(PagodaOptions{
		Type:   PagodaTypeTieredPagoda,
		Width:  12.8,
		Depth:  12.8,
		Height: 22.4,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("tiered-pagoda scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled tiered-pagoda height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
}

func TestBuildPagodaDeterministic(t *testing.T) {
	opts := PagodaOptions{
		Type:  PagodaTypeZenCourtyard,
		Style: PagodaStyleMistJade,
		Seed:  42,
	}
	b1, _, err := BuildPagoda(opts)
	if err != nil {
		t.Fatalf("first BuildPagoda: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildPagoda(opts)
	if err != nil {
		t.Fatalf("second BuildPagoda: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildPagoda/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildPagodaSceneYAML(t *testing.T) {
	for _, style := range PagodaStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildPagoda(PagodaOptions{
				Type:  PagodaTypeTieredPagoda,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildPagoda(%s): %v", style, err)
			}
			raw, err := BuildPagodaSceneYAML("tiered_pagoda.glb", report)
			if err != nil {
				t.Fatalf("BuildPagodaSceneYAML(%s): %v", style, err)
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

func TestBuildPagodaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts PagodaOptions
	}{
		{"bad type", PagodaOptions{Type: "castle-keep"}},
		{"bad style", PagodaOptions{Type: PagodaTypeTieredPagoda, Style: "neon-pink"}},
		{"negative width", PagodaOptions{Type: PagodaTypeTieredPagoda, Width: -2.0}},
		{"negative depth", PagodaOptions{Type: PagodaTypeTieredPagoda, Depth: -2.0}},
		{"negative height", PagodaOptions{Type: PagodaTypeTieredPagoda, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildPagoda(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
