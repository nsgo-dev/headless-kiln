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

func TestBuildAquariumAllPresets(t *testing.T) {
	types := AquariumTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 aquarium presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildAquarium(AquariumOptions{
				Type:  preset,
				Style: AquariumStyleDeepOcean,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildAquarium(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildAquarium(%s) returned nil Built", preset)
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

func TestBuildAquariumStylesAndMaterials(t *testing.T) {
	styles := AquariumStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 aquarium styles, got %d: %v", len(styles), styles)
	}

	seenWater := make(map[[3]float32]string)
	seenSteel := make(map[[3]float32]string)
	seenEmit := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildAquarium(AquariumOptions{
			Type:  AquariumTypeAquariumHall,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildAquarium(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s aquarium-hall expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "water_volume":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWater[key]; dup {
					t.Errorf("style %q shares water_volume color with %q", style, prev)
				}
				seenWater[key] = style
			case "brushed_steel":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenSteel[key]; dup {
					t.Errorf("style %q shares brushed_steel color with %q", style, prev)
				}
				seenSteel[key] = style
			case "biolum_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenEmit[key]; dup {
					t.Errorf("style %q shares biolum_glow emissive with %q", style, prev)
				}
				seenEmit[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, tankReport, err := BuildAquarium(AquariumOptions{Type: AquariumTypeCoralTank, Style: AquariumStyleTropicalReef, Seed: 2})
	if err != nil {
		t.Fatalf("coral-tank: %v", err)
	}
	if !slices.Contains(tankReport.Materials, "acrylic_glass") || !slices.Contains(tankReport.Materials, "reef_sand") || !slices.Contains(tankReport.Materials, "coral_primary") || !tankReport.HasEmissive {
		t.Errorf("coral-tank missing expected materials/emissive: %+v", tankReport)
	}

	_, jellyReport, err := BuildAquarium(AquariumOptions{Type: AquariumTypeJellyfishTank, Style: AquariumStyleBioluminescent, Seed: 2})
	if err != nil {
		t.Fatalf("jellyfish-tank: %v", err)
	}
	if !slices.Contains(jellyReport.Materials, "acrylic_glass") || !slices.Contains(jellyReport.Materials, "water_volume") || !slices.Contains(jellyReport.Materials, "biolum_glow") || !jellyReport.HasEmissive {
		t.Errorf("jellyfish-tank missing expected materials/emissive: %+v", jellyReport)
	}

	_, filterReport, err := BuildAquarium(AquariumOptions{Type: AquariumTypeFiltrationUnit, Style: AquariumStyleBrassNautilus, Seed: 2})
	if err != nil {
		t.Fatalf("filtration-unit: %v", err)
	}
	if !slices.Contains(filterReport.Materials, "pvc_pipe") || !slices.Contains(filterReport.Materials, "brushed_steel") || !slices.Contains(filterReport.Materials, "accent_metal") {
		t.Errorf("filtration-unit missing expected materials: %v", filterReport.Materials)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseReport, err := BuildAquarium(AquariumOptions{Type: AquariumTypeGlassTunnel, Seed: 4})
	if err != nil {
		t.Fatalf("glass-tunnel default: %v", err)
	}
	_, scaledReport, err := BuildAquarium(AquariumOptions{
		Type:   AquariumTypeGlassTunnel,
		Width:  7.2,
		Depth:  10.8,
		Height: 6.2,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("glass-tunnel scaled: %v", err)
	}
	if scaledReport.Height < baseReport.Height*1.8 {
		t.Errorf("scaled glass-tunnel height %.2f expected ~2x base %.2f", scaledReport.Height, baseReport.Height)
	}
}

func TestBuildAquariumDeterministic(t *testing.T) {
	opts := AquariumOptions{
		Type:  AquariumTypeAquariumHall,
		Style: AquariumStyleBioluminescent,
		Seed:  42,
	}
	b1, _, err := BuildAquarium(opts)
	if err != nil {
		t.Fatalf("first BuildAquarium: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildAquarium(opts)
	if err != nil {
		t.Fatalf("second BuildAquarium: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildAquarium/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildAquariumSceneYAML(t *testing.T) {
	for _, style := range AquariumStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildAquarium(AquariumOptions{
				Type:  AquariumTypeCoralTank,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildAquarium(%s): %v", style, err)
			}
			raw, err := BuildAquariumSceneYAML("coral_tank.glb", report)
			if err != nil {
				t.Fatalf("BuildAquariumSceneYAML(%s): %v", style, err)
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

func TestBuildAquariumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts AquariumOptions
	}{
		{"bad type", AquariumOptions{Type: "submarine-dock"}},
		{"bad style", AquariumOptions{Type: AquariumTypeGlassTunnel, Style: "lava-cave"}},
		{"negative width", AquariumOptions{Type: AquariumTypeGlassTunnel, Width: -2.0}},
		{"negative depth", AquariumOptions{Type: AquariumTypeGlassTunnel, Depth: -2.0}},
		{"negative height", AquariumOptions{Type: AquariumTypeGlassTunnel, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildAquarium(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
