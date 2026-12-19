package scenebathhousegen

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

func TestBuildBathhouseAllPresets(t *testing.T) {
	types := BathhouseTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 bathhouse presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildBathhouse(BathhouseOptions{
				Type:  preset,
				Style: BathhouseStyleHinokiNatural,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBathhouse(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildBathhouse(%s) returned nil Built", preset)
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

func TestBuildBathhouseStylesAndMaterials(t *testing.T) {
	styles := BathhouseStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bathhouse styles, got %d: %v", len(styles), styles)
	}

	seenHinoki := make(map[[3]float32]string)
	seenWater := make(map[[3]float32]string)
	var naturalTris, snowTris int

	for _, style := range styles {
		built, report, err := BuildBathhouse(BathhouseOptions{
			Type:  BathhouseTypeOnsenCourtyard,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildBathhouse(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s onsen-courtyard expected HasEmissive=true", style)
		}
		if style == BathhouseStyleHinokiNatural {
			naturalTris = report.Triangles
		}
		if style == BathhouseStyleSnowOnsen {
			snowTris = report.Triangles
			if !slices.Contains(report.Materials, "snow_drift") {
				t.Errorf("snow-onsen courtyard missing snow_drift material: %v", report.Materials)
			}
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "hinoki_cypress":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenHinoki[key]; dup {
					t.Errorf("style %q shares hinoki_cypress color with %q", style, prev)
				}
				seenHinoki[key] = style
			case "mineral_water":
				if p.Material.AlphaMode != render3d.AlphaBlend || !p.Material.DoubleSided {
					t.Errorf("style %q mineral_water should be AlphaBlend & DoubleSided", style)
				}
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWater[key]; dup {
					t.Errorf("style %q shares mineral_water color with %q", style, prev)
				}
				seenWater[key] = style
			}
		}
	}

	if snowTris <= naturalTris {
		t.Errorf("snow-onsen courtyard tris (%d) should exceed hinoki-natural (%d)", snowTris, naturalTris)
	}

	// Spot-check signature preset materials & emissive glow.
	_, lanternRep, err := BuildBathhouse(BathhouseOptions{Type: BathhouseTypeLanternPost, Style: BathhouseStyleTwilightLantern, Seed: 2})
	if err != nil {
		t.Fatalf("lantern-post: %v", err)
	}
	if !lanternRep.HasEmissive || !slices.Contains(lanternRep.Materials, "washi_lantern") {
		t.Errorf("lantern-post missing washi_lantern emissive: %+v", lanternRep)
	}

	_, tubRep, err := BuildBathhouse(BathhouseOptions{Type: BathhouseTypeHinokiTub, Style: BathhouseStyleHinokiNatural, Seed: 2})
	if err != nil {
		t.Fatalf("hinoki-tub: %v", err)
	}
	for _, want := range []string{"hinoki_cypress", "copper_brass", "mineral_water"} {
		if !slices.Contains(tubRep.Materials, want) {
			t.Errorf("hinoki-tub missing %q in %v", want, tubRep.Materials)
		}
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildBathhouse(BathhouseOptions{Type: BathhouseTypeSteamingPool, Seed: 4})
	if err != nil {
		t.Fatalf("steaming-pool default: %v", err)
	}
	_, scaledRep, err := BuildBathhouse(BathhouseOptions{
		Type:   BathhouseTypeSteamingPool,
		Width:  8.4,
		Depth:  6.8,
		Height: 2.5,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("steaming-pool scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 || scaledRep.Width < baseRep.Width*1.8 {
		t.Errorf("scaled steaming-pool %.2fx%.2f expected ~2x base %.2fx%.2f",
			scaledRep.Width, scaledRep.Height, baseRep.Width, baseRep.Height)
	}
}

func TestBuildBathhouseDeterministic(t *testing.T) {
	opts := BathhouseOptions{
		Type:  BathhouseTypeOnsenCourtyard,
		Style: BathhouseStyleSnowOnsen,
		Seed:  42,
	}
	b1, _, err := BuildBathhouse(opts)
	if err != nil {
		t.Fatalf("first BuildBathhouse: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildBathhouse(opts)
	if err != nil {
		t.Fatalf("second BuildBathhouse: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildBathhouse/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildBathhouseSceneYAML(t *testing.T) {
	for _, style := range BathhouseStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildBathhouse(BathhouseOptions{
				Type:  BathhouseTypeSteamingPool,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildBathhouse(%s): %v", style, err)
			}
			raw, err := BuildBathhouseSceneYAML("steaming_pool.glb", report)
			if err != nil {
				t.Fatalf("BuildBathhouseSceneYAML(%s): %v", style, err)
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

func TestBuildBathhouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts BathhouseOptions
	}{
		{"bad type", BathhouseOptions{Type: "sauna-cabin"}},
		{"bad style", BathhouseOptions{Type: BathhouseTypeSteamingPool, Style: "cyber-spa"}},
		{"negative width", BathhouseOptions{Type: BathhouseTypeSteamingPool, Width: -2.0}},
		{"negative depth", BathhouseOptions{Type: BathhouseTypeSteamingPool, Depth: -2.0}},
		{"negative height", BathhouseOptions{Type: BathhouseTypeSteamingPool, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildBathhouse(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
