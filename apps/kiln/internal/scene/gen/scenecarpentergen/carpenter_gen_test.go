package scenecarpentergen

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCarpenterAllPresets(t *testing.T) {
	presets := CarpenterTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 carpenter presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildCarpenter(CarpenterOptions{
				Type:  preset,
				Style: CarpenterStyleHeritageMaple,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildCarpenter(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != CarpenterStyleHeritageMaple {
				t.Errorf("report.Style = %q, want %q", report.Style, CarpenterStyleHeritageMaple)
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
			if len(report.Materials) < 5 {
				t.Errorf("%s: expected at least 5 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Verify unit normals, finite attributes, matching lengths, and emissive shop lamps.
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
			if !hasEmissive {
				t.Errorf("%s: expected at least one emissive shop lamp material", preset)
			}

			// Verify flush y = 0 grounding.
			if math.Abs(report.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s maxY = %v, want > 0.5", preset, report.Bounds.Max[1])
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
			sceneYAML, err := BuildCarpenterSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildCarpenterSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing carpenter sky or fog environment", preset)
			}
		})
	}
}

func TestBuildCarpenterAllStyles(t *testing.T) {
	styles := CarpenterStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 carpenter styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildCarpenter(CarpenterOptions{
			Type:  CarpenterTypeJoinerWorkbench,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildCarpenter(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var bench, iron, lamp [3]int
		var foundBench, foundIron, foundLamp bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "laminated_maple":
				foundBench = true
				bench = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "cast_iron_paint":
				foundIron = true
				iron = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "shop_lamp_warm":
				foundLamp = true
				lamp = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundBench || !foundIron || !foundLamp {
			t.Fatalf("style=%s missing expected materials (bench=%v iron=%v lamp=%v)", style, foundBench, foundIron, foundLamp)
		}
		key := [9]int{bench[0], bench[1], bench[2], iron[0], iron[1], iron[2], lamp[0], lamp[1], lamp[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildCarpenterDeterminismAndDimensions(t *testing.T) {
	opts := CarpenterOptions{
		Type:   CarpenterTypeCarpenterShop,
		Style:  CarpenterStyleWalnutLuthier,
		Width:  8.4,
		Depth:  6.8,
		Height: 3.6,
		Seed:   42,
	}
	b1, r1, err := BuildCarpenter(opts)
	if err != nil {
		t.Fatalf("BuildCarpenter 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildCarpenter(opts)
	if err != nil {
		t.Fatalf("BuildCarpenter 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCarpenter output is not deterministic for identical options")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("reports differ between runs: %+v vs %+v", r1, r2)
	}
	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled minY = %v, want 0", r1.Bounds.Min[1])
	}

	// Verify distinct seeds vary procedural geometry (vise handle, lumber stacks, plank offsets).
	bSeedA, _, err := BuildCarpenter(CarpenterOptions{Type: CarpenterTypeLumberRack, Seed: 1})
	if err != nil {
		t.Fatalf("BuildCarpenter seed 1: %v", err)
	}
	bSeedB, _, err := BuildCarpenter(CarpenterOptions{Type: CarpenterTypeLumberRack, Seed: 99})
	if err != nil {
		t.Fatalf("BuildCarpenter seed 99: %v", err)
	}
	glbA, _, _ := sceneexportglb.ExportGLB(bSeedA, nil)
	glbB, _, _ := sceneexportglb.ExportGLB(bSeedB, nil)
	if bytes.Equal(glbA, glbB) {
		t.Errorf("expected distinct seeds to vary lumber-rack procedural geometry")
	}
}

func TestBuildCarpenterValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CarpenterOptions
	}{
		{"unknown type", CarpenterOptions{Type: "table-router"}},
		{"unknown style", CarpenterOptions{Style: "neon-plywood"}},
		{"negative width", CarpenterOptions{Width: -1}},
		{"negative depth", CarpenterOptions{Depth: -0.5}},
		{"negative height", CarpenterOptions{Height: -2}},
		{"NaN width", CarpenterOptions{Width: math.NaN()}},
		{"Inf height", CarpenterOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCarpenter(tc.opts); err == nil {
				t.Fatalf("BuildCarpenter(%+v) succeeded, want error", tc.opts)
			}
		})
	}
}
