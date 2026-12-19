package sceneoffice

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildNewsstandAllPresets(t *testing.T) {
	presets := NewsstandTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 newsstand presets, got %d: %v", len(presets), presets)
	}

	emissivePresets := map[string]bool{
		NewsstandTypeCornerNewsstand:  true,
		NewsstandTypePhoneBooth:       true,
		NewsstandTypeMetroKioskSign:   true,
		NewsstandTypePosterColumn:     true,
		NewsstandTypeCityStreetCorner: true,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildNewsstand(NewsstandOptions{
				Type:  preset,
				Style: NewsstandStyleManhattanGreen,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildNewsstand(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != NewsstandStyleManhattanGreen {
				t.Errorf("report.Style = %q, want %q", report.Style, NewsstandStyleManhattanGreen)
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
			sceneYAML, err := BuildNewsstandSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildNewsstandSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing urban sky or fog environment", preset)
			}
		})
	}
}

func TestBuildNewsstandAllStyles(t *testing.T) {
	styles := NewsstandStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 newsstand styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildNewsstand(NewsstandOptions{
			Type:  NewsstandTypeCityStreetCorner,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildNewsstand(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var iron, awning, lightbox [3]int
		var foundIron, foundAwning, foundLightbox bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "cast_iron_panel":
				foundIron = true
				iron = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "awning_canvas_primary":
				foundAwning = true
				awning = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "kiosk_lightbox":
				foundLightbox = true
				lightbox = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundIron || !foundAwning || !foundLightbox {
			t.Fatalf("style=%s missing expected materials (iron=%v awning=%v lightbox=%v)", style, foundIron, foundAwning, foundLightbox)
		}
		key := [9]int{iron[0], iron[1], iron[2], awning[0], awning[1], awning[2], lightbox[0], lightbox[1], lightbox[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildNewsstandDeterminismAndDimensions(t *testing.T) {
	opts := NewsstandOptions{
		Type:   NewsstandTypeCityStreetCorner,
		Style:  NewsstandStyleTokyoNeon,
		Width:  8.0,
		Depth:  6.4,
		Height: 3.8,
		Seed:   42,
	}
	b1, r1, err := BuildNewsstand(opts)
	if err != nil {
		t.Fatalf("BuildNewsstand 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildNewsstand(opts)
	if err != nil {
		t.Fatalf("BuildNewsstand 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output for identical newsstand options")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", r1, r2)
	}
	if r1.Width != 8.0 || r1.Depth != 6.4 || r1.Height != 3.8 {
		t.Fatalf("unexpected custom dimensions: %+v", r1)
	}
	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Fatalf("custom dimensions minY = %v, want 0", r1.Bounds.Min[1])
	}
}

func TestBuildNewsstandValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts NewsstandOptions
	}{
		{"bad type", NewsstandOptions{Type: "hotdog-cart"}},
		{"bad style", NewsstandOptions{Style: "cyber-pink"}},
		{"negative width", NewsstandOptions{Width: -1}},
		{"negative depth", NewsstandOptions{Depth: -1}},
		{"negative height", NewsstandOptions{Height: -1}},
		{"NaN width", NewsstandOptions{Width: math.NaN()}},
		{"Inf height", NewsstandOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildNewsstand(tc.opts); err == nil {
				t.Errorf("BuildNewsstand(%+v) succeeded, want error", tc.opts)
			}
		})
	}
}
