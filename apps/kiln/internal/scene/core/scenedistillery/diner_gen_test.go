package scenedistillery

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildDinerAllPresets(t *testing.T) {
	types := DinerTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 diner presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildDiner(DinerOptions{
				Type:  preset,
				Style: DinerStyleCherry50s,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildDiner(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildDiner(%s) returned nil Built", preset)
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
			if len(report.Materials) < 5 {
				t.Fatalf("%s: expected >= 5 distinct PBR materials, got %v", preset, report.Materials)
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
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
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

func TestBuildDinerStylesAndMaterials(t *testing.T) {
	styles := DinerStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 diner styles, got %d: %v", len(styles), styles)
	}

	seenVinyl := make(map[[3]float32]string)
	seenFormica := make(map[[3]float32]string)
	seenNeon := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildDiner(DinerOptions{
			Type:  DinerTypeRetroDiner,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildDiner(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s retro-diner expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "glossy_vinyl":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenVinyl[key]; dup {
					t.Errorf("style %q shares glossy_vinyl color with %q", style, prev)
				}
				seenVinyl[key] = style
			case "formica_laminate":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenFormica[key]; dup {
					t.Errorf("style %q shares formica_laminate color with %q", style, prev)
				}
				seenFormica[key] = style
			case "neon_primary":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenNeon[key]; dup {
					t.Errorf("style %q shares neon_primary emissive with %q", style, prev)
				}
				seenNeon[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, counterReport, err := BuildDiner(DinerOptions{Type: DinerTypeChromeCounter, Style: DinerStyleCherry50s, Seed: 2})
	if err != nil {
		t.Fatalf("chrome-counter: %v", err)
	}
	if !slices.Contains(counterReport.Materials, "polished_chrome") || !slices.Contains(counterReport.Materials, "clear_glass") || !slices.Contains(counterReport.Materials, "formica_laminate") {
		t.Errorf("chrome-counter missing expected materials: %v", counterReport.Materials)
	}

	_, jukeReport, err := BuildDiner(DinerOptions{Type: DinerTypeJukebox, Style: DinerStyleNeonMidnight, Seed: 2})
	if err != nil {
		t.Fatalf("jukebox: %v", err)
	}
	if !slices.Contains(jukeReport.Materials, "neon_primary") || !slices.Contains(jukeReport.Materials, "warm_glow") || !jukeReport.HasEmissive {
		t.Errorf("jukebox missing expected neon/glow materials: %+v", jukeReport)
	}

	_, signReport, err := BuildDiner(DinerOptions{Type: DinerTypeNeonSign, Style: DinerStyleWastelandRust, Seed: 2})
	if err != nil {
		t.Fatalf("neon-sign: %v", err)
	}
	if !slices.Contains(signReport.Materials, "neon_primary") || !slices.Contains(signReport.Materials, "neon_secondary") || !signReport.HasEmissive {
		t.Errorf("neon-sign missing expected neon materials: %+v", signReport)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseReport, err := BuildDiner(DinerOptions{Type: DinerTypeDinerBooth, Seed: 4})
	if err != nil {
		t.Fatalf("diner-booth default: %v", err)
	}
	_, scaledReport, err := BuildDiner(DinerOptions{
		Type:   DinerTypeDinerBooth,
		Width:  3.7,
		Depth:  3.5,
		Height: 2.5,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("diner-booth scaled: %v", err)
	}
	if scaledReport.Height < baseReport.Height*1.8 {
		t.Errorf("scaled diner-booth height %.2f expected ~2x base %.2f", scaledReport.Height, baseReport.Height)
	}
}

func TestBuildDinerDeterministic(t *testing.T) {
	opts := DinerOptions{
		Type:  DinerTypeRetroDiner,
		Style: DinerStyleMintPastel,
		Seed:  42,
	}
	b1, _, err := BuildDiner(opts)
	if err != nil {
		t.Fatalf("first BuildDiner: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildDiner(opts)
	if err != nil {
		t.Fatalf("second BuildDiner: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildDiner/ExportGLB is not byte-for-byte deterministic")
	}

	// Different seed should vary geometry.
	opts2 := opts
	opts2.Seed = 99
	b3, _, err := BuildDiner(opts2)
	if err != nil {
		t.Fatalf("third BuildDiner: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("third ExportGLB: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("expected different seeds to produce distinct GLB output")
	}
}

func TestBuildDinerSceneYAML(t *testing.T) {
	for _, style := range DinerStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildDiner(DinerOptions{
				Type:  DinerTypeJukebox,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildDiner(%s): %v", style, err)
			}
			raw, err := BuildDinerSceneYAML("jukebox.glb", report)
			if err != nil {
				t.Fatalf("BuildDinerSceneYAML(%s): %v", style, err)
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

func TestBuildDinerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts DinerOptions
	}{
		{"bad type", DinerOptions{Type: "drive-thru"}},
		{"bad style", DinerOptions{Type: DinerTypeDinerBooth, Style: "medieval"}},
		{"negative width", DinerOptions{Type: DinerTypeDinerBooth, Width: -2.0}},
		{"negative depth", DinerOptions{Type: DinerTypeDinerBooth, Depth: -2.0}},
		{"negative height", DinerOptions{Type: DinerTypeDinerBooth, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildDiner(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
