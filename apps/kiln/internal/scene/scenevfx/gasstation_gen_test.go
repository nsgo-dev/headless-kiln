package scenevfx

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildGasstationAllPresets(t *testing.T) {
	types := GasstationTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 gasstation presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildGasstation(GasstationOptions{
				Type:  preset,
				Style: GasstationStyleRoute66Retro,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildGasstation(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildGasstation(%s) returned nil or empty built scene", preset)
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

func TestBuildGasstationStylesAndMaterials(t *testing.T) {
	styles := GasstationStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 gasstation styles, got %d: %v", len(styles), styles)
	}

	seenFascia := make(map[[3]float32]string)
	seenPriceLED := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildGasstation(GasstationOptions{
			Type:  GasstationTypeServiceStation,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildGasstation(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s service-station expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "painted_fascia":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenFascia[key]; dup {
					t.Errorf("style %q shares painted_fascia color with %q", style, prev)
				}
				seenFascia[key] = style
			case "price_led":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenPriceLED[key]; dup {
					t.Errorf("style %q shares price_led emissive with %q", style, prev)
				}
				seenPriceLED[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, pumpRep, err := BuildGasstation(GasstationOptions{Type: GasstationTypeFuelPump, Style: GasstationStyleModernHighway, Seed: 2})
	if err != nil {
		t.Fatalf("fuel-pump: %v", err)
	}
	for _, want := range []string{"painted_fascia", "concrete_island", "tire_rubber", "brushed_chrome", "hazard_yellow", "price_led", "canopy_led"} {
		if !slices.Contains(pumpRep.Materials, want) {
			t.Errorf("fuel-pump missing material %q: %v", want, pumpRep.Materials)
		}
	}

	_, pylonRep, err := BuildGasstation(GasstationOptions{Type: GasstationTypePricePylon, Style: GasstationStyleNeonMidnight, Seed: 3})
	if err != nil {
		t.Fatalf("price-pylon: %v", err)
	}
	if !slices.Contains(pylonRep.Materials, "price_led") || !slices.Contains(pylonRep.Materials, "canopy_led") || !pylonRep.HasEmissive {
		t.Errorf("price-pylon missing expected emissive materials: %+v", pylonRep)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildGasstation(GasstationOptions{Type: GasstationTypeHydraulicLift, Seed: 4})
	if err != nil {
		t.Fatalf("hydraulic-lift default: %v", err)
	}
	_, scaledRep, err := BuildGasstation(GasstationOptions{
		Type:   GasstationTypeHydraulicLift,
		Width:  6.90,
		Depth:  5.20,
		Height: 7.70,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("hydraulic-lift scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled hydraulic-lift height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled hydraulic-lift Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildGasstationDeterministic(t *testing.T) {
	opts := GasstationOptions{
		Type:  GasstationTypeServiceStation,
		Style: GasstationStyleWastelandRust,
		Seed:  42,
	}
	b1, _, err := BuildGasstation(opts)
	if err != nil {
		t.Fatalf("first BuildGasstation: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildGasstation(opts)
	if err != nil {
		t.Fatalf("second BuildGasstation: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildGasstation output is not byte-for-byte deterministic")
	}
}

func TestBuildGasstationSceneYAMLValidates(t *testing.T) {
	for _, style := range GasstationStyles() {
		_, report, err := BuildGasstation(GasstationOptions{
			Type:  GasstationTypeServiceStation,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildGasstation(%s): %v", style, err)
		}
		raw, err := BuildGasstationSceneYAML("service_station.glb", report)
		if err != nil {
			t.Fatalf("BuildGasstationSceneYAML(%s): %v", style, err)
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

func TestBuildGasstationValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts GasstationOptions
	}{
		{"bad type", GasstationOptions{Type: "car-wash"}},
		{"bad style", GasstationOptions{Style: "cyber-baroque"}},
		{"negative width", GasstationOptions{Width: -1}},
		{"negative depth", GasstationOptions{Depth: -2}},
		{"negative height", GasstationOptions{Height: -3}},
		{"nan width", GasstationOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildGasstation(tc.opts); err == nil {
				t.Errorf("BuildGasstation(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
