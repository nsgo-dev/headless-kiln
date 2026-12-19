package scenepreflight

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

func TestBuildPowerplantAllPresets(t *testing.T) {
	types := PowerplantTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 powerplant presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildPowerplant(PowerplantOptions{
				Type:  preset,
				Style: PowerplantStyleIndustrialSteel,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildPowerplant(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildPowerplant(%s) returned nil Built", preset)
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

func TestBuildPowerplantStylesAndMaterials(t *testing.T) {
	styles := PowerplantStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 powerplant styles, got %d: %v", len(styles), styles)
	}

	seenConcrete := make(map[[3]float32]string)
	seenEnamel := make(map[[3]float32]string)
	var industrialTris, alertTris int

	for _, style := range styles {
		built, report, err := BuildPowerplant(PowerplantOptions{
			Type:  PowerplantTypeSubstationYard,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildPowerplant(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s substation-yard expected HasEmissive=true", style)
		}
		if style == PowerplantStyleIndustrialSteel {
			industrialTris = report.Triangles
		}
		if style == PowerplantStyleReactorAlert {
			alertTris = report.Triangles
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "poured_concrete":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenConcrete[key]; dup {
					t.Errorf("style %q shares poured_concrete color with %q", style, prev)
				}
				seenConcrete[key] = style
			case "turbine_enamel":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenEnamel[key]; dup {
					t.Errorf("style %q shares turbine_enamel color with %q", style, prev)
				}
				seenEnamel[key] = style
			case "gauge_glass":
				if p.Material.AlphaMode != render3d.AlphaBlend || !p.Material.DoubleSided {
					t.Errorf("style %q gauge_glass should be AlphaBlend & DoubleSided", style)
				}
			}
		}
	}

	if alertTris <= industrialTris {
		t.Errorf("reactor-alert substation-yard tris (%d) should exceed industrial-steel (%d)", alertTris, industrialTris)
	}

	// Spot-check signature preset materials & emissive glow.
	_, solarRep, err := BuildPowerplant(PowerplantOptions{Type: PowerplantTypeSolarArray, Style: PowerplantStyleCleanSolar, Seed: 2})
	if err != nil {
		t.Fatalf("solar-array: %v", err)
	}
	for _, want := range []string{"solar_silicon", "galvanized_steel", "panel_emissive"} {
		if !slices.Contains(solarRep.Materials, want) {
			t.Errorf("solar-array missing %q in %v", want, solarRep.Materials)
		}
	}

	_, panelRep, err := BuildPowerplant(PowerplantOptions{Type: PowerplantTypeControlPanel, Style: PowerplantStyleReactorAlert, Seed: 3})
	if err != nil {
		t.Fatalf("control-panel: %v", err)
	}
	if !panelRep.HasEmissive || !slices.Contains(panelRep.Materials, "beacon_emissive") || !slices.Contains(panelRep.Materials, "panel_emissive") {
		t.Errorf("control-panel missing emissive slots: %+v", panelRep)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildPowerplant(PowerplantOptions{Type: PowerplantTypeTransformerBank, Seed: 4})
	if err != nil {
		t.Fatalf("transformer-bank default: %v", err)
	}
	_, scaledRep, err := BuildPowerplant(PowerplantOptions{
		Type:   PowerplantTypeTransformerBank,
		Width:  8.8,
		Depth:  6.2,
		Height: 7.2,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("transformer-bank scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 || scaledRep.Width < baseRep.Width*1.8 {
		t.Errorf("scaled transformer-bank %.2fx%.2f expected ~2x base %.2fx%.2f",
			scaledRep.Width, scaledRep.Height, baseRep.Width, baseRep.Height)
	}
}

func TestBuildPowerplantDeterministic(t *testing.T) {
	opts := PowerplantOptions{
		Type:  PowerplantTypeSubstationYard,
		Style: PowerplantStyleReactorAlert,
		Seed:  42,
	}
	b1, _, err := BuildPowerplant(opts)
	if err != nil {
		t.Fatalf("first BuildPowerplant: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildPowerplant(opts)
	if err != nil {
		t.Fatalf("second BuildPowerplant: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildPowerplant/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildPowerplantSceneYAML(t *testing.T) {
	for _, style := range PowerplantStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildPowerplant(PowerplantOptions{
				Type:  PowerplantTypeCoolingTower,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildPowerplant(%s): %v", style, err)
			}
			raw, err := BuildPowerplantSceneYAML("cooling_tower.glb", report)
			if err != nil {
				t.Fatalf("BuildPowerplantSceneYAML(%s): %v", style, err)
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

func TestBuildPowerplantValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts PowerplantOptions
	}{
		{"bad type", PowerplantOptions{Type: "fusion-dome"}},
		{"bad style", PowerplantOptions{Type: PowerplantTypeCoolingTower, Style: "neon-grid"}},
		{"negative width", PowerplantOptions{Type: PowerplantTypeCoolingTower, Width: -2.0}},
		{"negative depth", PowerplantOptions{Type: PowerplantTypeCoolingTower, Depth: -2.0}},
		{"negative height", PowerplantOptions{Type: PowerplantTypeCoolingTower, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildPowerplant(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
