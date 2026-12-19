package scenevertex

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildIzakayaAllPresets(t *testing.T) {
	types := IzakayaTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 izakaya presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildIzakaya(IzakayaOptions{
				Type:  preset,
				Style: IzakayaStyleShinjukuNight,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildIzakaya(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildIzakaya(%s) returned empty scene", preset)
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

func TestBuildIzakayaStylesAndMaterials(t *testing.T) {
	styles := IzakayaStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 izakaya styles, got %d: %v", len(styles), styles)
	}

	seenLanternRed := make(map[[3]float32]string)
	seenNeonEmit := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildIzakaya(IzakayaOptions{
			Type:  IzakayaTypeIzakayaAlley,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildIzakaya(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s izakaya-alley expected HasEmissive=true", style)
		}
		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "lantern_red":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenLanternRed[key]; dup {
					t.Errorf("style %q shares lantern_red emissive with %q", style, prev)
				}
				seenLanternRed[key] = style
			case "neon_sign":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenNeonEmit[key]; dup {
					t.Errorf("style %q shares neon_sign emissive with %q", style, prev)
				}
				seenNeonEmit[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, yataiRep, err := BuildIzakaya(IzakayaOptions{Type: IzakayaTypeRamenYatai, Style: IzakayaStyleShinjukuNight, Seed: 2})
	if err != nil {
		t.Fatalf("ramen-yatai: %v", err)
	}
	for _, want := range []string{"hinoki_wood", "noren_cloth", "lantern_red", "dark_iron", "ceramic_ware"} {
		if !slices.Contains(yataiRep.Materials, want) {
			t.Errorf("ramen-yatai missing %q in %v", want, yataiRep.Materials)
		}
	}

	_, vendRep, err := BuildIzakaya(IzakayaOptions{Type: IzakayaTypeVendingMachine, Style: IzakayaStyleNeonAlley, Seed: 2})
	if err != nil {
		t.Fatalf("vending-machine: %v", err)
	}
	for _, want := range []string{"vending_steel", "display_glass", "neon_sign"} {
		if !slices.Contains(vendRep.Materials, want) {
			t.Errorf("vending-machine missing %q in %v", want, vendRep.Materials)
		}
	}
	if !vendRep.HasEmissive {
		t.Errorf("vending-machine expected HasEmissive=true")
	}

	_, tatamiRep, err := BuildIzakaya(IzakayaOptions{Type: IzakayaTypeTatamiBooth, Style: IzakayaStyleKyotoCedar, Seed: 2})
	if err != nil {
		t.Fatalf("tatami-booth: %v", err)
	}
	for _, want := range []string{"woven_tatami", "crimson_lacquer", "noren_cloth", "lantern_cream"} {
		if !slices.Contains(tatamiRep.Materials, want) {
			t.Errorf("tatami-booth missing %q in %v", want, tatamiRep.Materials)
		}
	}

	_, sakeRep, err := BuildIzakaya(IzakayaOptions{Type: IzakayaTypeSakeWall, Style: IzakayaStyleKyotoCedar, Seed: 2})
	if err != nil {
		t.Fatalf("sake-wall: %v", err)
	}
	if !slices.Contains(sakeRep.Materials, "straw_cask") {
		t.Errorf("sake-wall missing straw_cask in %v", sakeRep.Materials)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildIzakaya(IzakayaOptions{Type: IzakayaTypeRamenYatai, Seed: 4})
	if err != nil {
		t.Fatalf("ramen-yatai default: %v", err)
	}
	_, scaledRep, err := BuildIzakaya(IzakayaOptions{
		Type:   IzakayaTypeRamenYatai,
		Width:  5.20,
		Depth:  3.50,
		Height: 4.80,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("ramen-yatai scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled ramen-yatai height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
}

func TestBuildIzakayaDeterministic(t *testing.T) {
	opts := IzakayaOptions{
		Type:  IzakayaTypeIzakayaAlley,
		Style: IzakayaStyleRainyNoir,
		Seed:  42,
	}
	b1, _, err := BuildIzakaya(opts)
	if err != nil {
		t.Fatalf("first BuildIzakaya: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildIzakaya(opts)
	if err != nil {
		t.Fatalf("second BuildIzakaya: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildIzakaya/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildIzakayaSceneYAML(t *testing.T) {
	for _, style := range IzakayaStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildIzakaya(IzakayaOptions{
				Type:  IzakayaTypeRamenYatai,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildIzakaya(%s): %v", style, err)
			}
			raw, err := BuildIzakayaSceneYAML("ramen_yatai.glb", report)
			if err != nil {
				t.Fatalf("BuildIzakayaSceneYAML(%s): %v", style, err)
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

func TestBuildIzakayaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts IzakayaOptions
	}{
		{"bad type", IzakayaOptions{Type: "bistro-patio"}},
		{"bad style", IzakayaOptions{Type: IzakayaTypeRamenYatai, Style: "daylight-beach"}},
		{"negative width", IzakayaOptions{Type: IzakayaTypeRamenYatai, Width: -2.0}},
		{"negative depth", IzakayaOptions{Type: IzakayaTypeRamenYatai, Depth: -2.0}},
		{"negative height", IzakayaOptions{Type: IzakayaTypeRamenYatai, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildIzakaya(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
