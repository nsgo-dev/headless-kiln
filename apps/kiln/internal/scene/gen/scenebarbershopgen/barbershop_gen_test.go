package scenebarbershopgen

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildBarbershopAllPresets(t *testing.T) {
	presets := BarbershopTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 barbershop presets, got %d: %v", len(presets), presets)
	}

	emissivePresets := map[string]bool{
		BarbershopTypeBarberPole:        true,
		BarbershopTypeMirrorStation:     true,
		BarbershopTypeTowelWarmer:       true,
		BarbershopTypeClassicBarbershop: true,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildBarbershop(BarbershopOptions{
				Type:  preset,
				Style: BarbershopStyleBrooklynCrimson,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBarbershop(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != BarbershopStyleBrooklynCrimson {
				t.Errorf("report.Style = %q, want %q", report.Style, BarbershopStyleBrooklynCrimson)
			}
			if report.Vertices < 48 || report.Triangles < 24 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", preset, report.Vertices, report.Triangles)
			}
			if !report.HasUVs {
				t.Errorf("%s: expected HasUVs=true", preset)
			}
			if !report.HasTangents {
				t.Errorf("%s: expected HasTangents=true", preset)
			}
			if len(report.Materials) < 4 {
				t.Errorf("%s: expected at least 4 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Verify unit normals, finite attributes, matching lengths, and emissive materials.
			hasEmissive := false
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s is empty", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", preset, part.Material.Name)
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", preset, part.Material.Name, l)
						}
					}
					for _, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV %+v", preset, part.Material.Name, uv)
						}
					}
					if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
						hasEmissive = true
					}
				}
			}
			if emissivePresets[preset] && !hasEmissive {
				t.Errorf("%s: expected at least one emissive material", preset)
			}

			// Verify flush y = 0 grounding.
			if math.Abs(report.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s maxY = %v, want > 0.4", preset, report.Bounds.Max[1])
			}

			// Export GLB and verify gltf.Load round-trip.
			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", preset)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", preset, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty meshes", preset)
			}

			// Build and validate companion NSGo Game v4 .scene.yaml.
			sceneYAML, err := BuildBarbershopSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildBarbershopSceneYAML(%s): %v", preset, err)
			}
			parsed, err := sceneformat.ParseWith(sceneYAML, sceneformat.ParseOptions{File: preset + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", preset, err)
			}
			if parsed.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version = %d, want %d", preset, parsed.Version, sceneformat.CurrentVersion)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", preset, err)
			}
			if parsed.Environment == nil || parsed.Environment.Fog == nil || parsed.Environment.Sky == nil {
				t.Errorf("%s scene missing parlor sky or fog environment", preset)
			}
		})
	}
}

func TestBuildBarbershopAllStyles(t *testing.T) {
	styles := BarbershopStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 barbershop styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildBarbershop(BarbershopOptions{
			Type:  BarbershopTypeClassicBarbershop,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildBarbershop(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var vinyl, walnut, bulb [3]int
		var foundVinyl, foundWalnut, foundBulb bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "tufted_vinyl":
				foundVinyl = true
				vinyl = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "dark_walnut":
				foundWalnut = true
				walnut = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "vanity_bulb":
				foundBulb = true
				bulb = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundVinyl || !foundWalnut || !foundBulb {
			t.Fatalf("style=%s missing expected materials (vinyl=%v walnut=%v bulb=%v)", style, foundVinyl, foundWalnut, foundBulb)
		}
		key := [9]int{vinyl[0], vinyl[1], vinyl[2], walnut[0], walnut[1], walnut[2], bulb[0], bulb[1], bulb[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildBarbershopDeterminismAndDimensions(t *testing.T) {
	opts := BarbershopOptions{
		Type:   BarbershopTypeClassicBarbershop,
		Style:  BarbershopStyleNoirChrome,
		Width:  7.2,
		Depth:  5.8,
		Height: 3.1,
		Seed:   42,
	}
	b1, r1, err := BuildBarbershop(opts)
	if err != nil {
		t.Fatalf("BuildBarbershop 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildBarbershop(opts)
	if err != nil {
		t.Fatalf("BuildBarbershop 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output for identical barbershop options")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", r1, r2)
	}
	if r1.Width != 7.2 || r1.Depth != 5.8 || r1.Height != 3.1 {
		t.Fatalf("unexpected custom dimensions: %+v", r1)
	}
	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Fatalf("custom dimensions minY = %v, want 0", r1.Bounds.Min[1])
	}
}

func TestBuildBarbershopValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts BarbershopOptions
	}{
		{"bad type", BarbershopOptions{Type: "sauna-bench"}},
		{"bad style", BarbershopOptions{Style: "neon-velvet"}},
		{"negative width", BarbershopOptions{Width: -1}},
		{"negative depth", BarbershopOptions{Depth: -1}},
		{"negative height", BarbershopOptions{Height: -1}},
		{"NaN width", BarbershopOptions{Width: math.NaN()}},
		{"Inf height", BarbershopOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildBarbershop(tc.opts); err == nil {
				t.Errorf("BuildBarbershop(%+v) succeeded, want error", tc.opts)
			}
		})
	}
}
