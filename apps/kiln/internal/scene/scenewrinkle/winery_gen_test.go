package scenewrinkle

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildWineryAllPresets(t *testing.T) {
	types := WineryTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 winery presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildWinery(WineryOptions{
				Type:  preset,
				Style: WineryStyleTuscanStone,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildWinery(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildWinery(%s) returned nil Built", preset)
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

			// Ground alignment: bottom must rest flush on y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.4m", preset, report.Bounds.Max[1])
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

func TestBuildWineryStylesAndMaterials(t *testing.T) {
	styles := WineryStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 winery styles, got %d: %v", len(styles), styles)
	}

	seenOak := make(map[[3]float32]string)
	seenStone := make(map[[3]float32]string)
	seenEmit := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildWinery(WineryOptions{
			Type:  WineryTypeWineryCellar,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildWinery(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s winery-cellar expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "aged_oak":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenOak[key]; dup {
					t.Errorf("style %q shares aged_oak color with %q", style, prev)
				}
				seenOak[key] = style
			case "dressed_limestone":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenStone[key]; dup {
					t.Errorf("style %q shares dressed_limestone color with %q", style, prev)
				}
				seenStone[key] = style
			case "warm_lantern_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenEmit[key]; dup {
					t.Errorf("style %q shares warm_lantern_glow emissive with %q", style, prev)
				}
				seenEmit[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, stillReport, err := BuildWinery(WineryOptions{Type: WineryTypeCopperStill, Style: WineryStyleBordeauxOak, Seed: 2})
	if err != nil {
		t.Fatalf("copper-still: %v", err)
	}
	if !slices.Contains(stillReport.Materials, "hammered_copper") || !slices.Contains(stillReport.Materials, "terracotta_brick") || !slices.Contains(stillReport.Materials, "warm_lantern_glow") || !stillReport.HasEmissive {
		t.Errorf("copper-still missing expected materials/emissive: %+v", stillReport)
	}

	_, vineReport, err := BuildWinery(WineryOptions{Type: WineryTypeVineRow, Style: WineryStyleNapaModern, Seed: 2})
	if err != nil {
		t.Fatalf("vine-row: %v", err)
	}
	if !slices.Contains(vineReport.Materials, "vine_foliage") || !slices.Contains(vineReport.Materials, "grape_cluster") {
		t.Errorf("vine-row missing expected materials: %v", vineReport.Materials)
	}

	_, barReport, err := BuildWinery(WineryOptions{Type: WineryTypeTastingBar, Style: WineryStyleAgedCrypt, Seed: 2})
	if err != nil {
		t.Fatalf("tasting-bar: %v", err)
	}
	if !slices.Contains(barReport.Materials, "bottle_glass") || !slices.Contains(barReport.Materials, "slate_chalkboard") || !barReport.HasEmissive {
		t.Errorf("tasting-bar missing expected materials/emissive: %+v", barReport)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseReport, err := BuildWinery(WineryOptions{Type: WineryTypeCaskRack, Seed: 4})
	if err != nil {
		t.Fatalf("cask-rack default: %v", err)
	}
	_, scaledReport, err := BuildWinery(WineryOptions{
		Type:   WineryTypeCaskRack,
		Width:  5.2,
		Depth:  2.3,
		Height: 4.3,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("cask-rack scaled: %v", err)
	}
	if scaledReport.Height < baseReport.Height*1.8 {
		t.Errorf("scaled cask-rack height %.2f expected ~2x base %.2f", scaledReport.Height, baseReport.Height)
	}
}

func TestBuildWineryDeterministic(t *testing.T) {
	opts := WineryOptions{
		Type:  WineryTypeWineryCellar,
		Style: WineryStyleBordeauxOak,
		Seed:  42,
	}
	b1, _, err := BuildWinery(opts)
	if err != nil {
		t.Fatalf("first BuildWinery: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildWinery(opts)
	if err != nil {
		t.Fatalf("second BuildWinery: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildWinery/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildWinerySceneYAML(t *testing.T) {
	for _, style := range WineryStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildWinery(WineryOptions{
				Type:  WineryTypeCellarArch,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildWinery(%s): %v", style, err)
			}
			raw, err := BuildWinerySceneYAML("cellar_arch.glb", report)
			if err != nil {
				t.Fatalf("BuildWinerySceneYAML(%s): %v", style, err)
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

func TestBuildWineryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts WineryOptions
	}{
		{"bad type", WineryOptions{Type: "cheese-cave"}},
		{"bad style", WineryOptions{Type: WineryTypeCaskRack, Style: "neon-disco"}},
		{"negative width", WineryOptions{Type: WineryTypeCaskRack, Width: -2.0}},
		{"negative depth", WineryOptions{Type: WineryTypeCaskRack, Depth: -2.0}},
		{"negative height", WineryOptions{Type: WineryTypeCaskRack, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildWinery(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
