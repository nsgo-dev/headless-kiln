package scenetemple

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildTeahouseAllPresets(t *testing.T) {
	presets := TeahouseTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 teahouse presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildTeahouse(TeahouseOptions{
				Type:  preset,
				Style: TeahouseStyleKyotoCedar,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildTeahouse(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != TeahouseStyleKyotoCedar {
				t.Errorf("report.Style = %q, want %q", report.Style, TeahouseStyleKyotoCedar)
			}
			if report.Vertices < 64 || report.Triangles < 32 {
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

			// Verify unit normals, finite attributes, and matching lengths.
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
				}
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
			sceneYAML, err := BuildTeahouseSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildTeahouseSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing teahouse sky or fog environment", preset)
			}
		})
	}
}

func TestBuildTeahouseAllStyles(t *testing.T) {
	styles := TeahouseStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 teahouse styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildTeahouse(TeahouseOptions{
			Type:  TeahouseTypeZenTeahouse,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildTeahouse(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var hinoki, moss, silk [3]int
		var foundHinoki, foundMoss, foundSilk bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "hinoki_timber":
				foundHinoki = true
				hinoki = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "garden_moss":
				foundMoss = true
				moss = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "silk_scroll":
				foundSilk = true
				silk = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			}
		}
		if !foundHinoki || !foundMoss || !foundSilk {
			t.Fatalf("style=%s missing expected materials (hinoki=%v moss=%v silk=%v)", style, foundHinoki, foundMoss, foundSilk)
		}
		key := [9]int{hinoki[0], hinoki[1], hinoki[2], moss[0], moss[1], moss[2], silk[0], silk[1], silk[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildTeahouseDeterminismAndDimensions(t *testing.T) {
	opts := TeahouseOptions{
		Type:   TeahouseTypeZenTeahouse,
		Style:  TeahouseStyleAutumnMaple,
		Width:  12.4,
		Depth:  10.5,
		Height: 4.9,
		Seed:   42,
	}
	b1, r1, err := BuildTeahouse(opts)
	if err != nil {
		t.Fatalf("BuildTeahouse 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildTeahouse(opts)
	if err != nil {
		t.Fatalf("BuildTeahouse 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Errorf("expected byte-identical GLB for identical options and seed")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Errorf("report mismatch between deterministic runs: %+v vs %+v", r1, r2)
	}
	if r1.Width != 12.4 || r1.Depth != 10.5 || r1.Height != 4.9 {
		t.Errorf("unexpected dimensions in report: %+v", r1)
	}
	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled minY = %v, want 0", r1.Bounds.Min[1])
	}
}

func TestBuildTeahouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TeahouseOptions
	}{
		{"unknown type", TeahouseOptions{Type: "espresso-bar"}},
		{"unknown style", TeahouseOptions{Style: "cyber-tea"}},
		{"negative width", TeahouseOptions{Width: -1}},
		{"negative depth", TeahouseOptions{Depth: -2}},
		{"negative height", TeahouseOptions{Height: -3}},
		{"nan width", TeahouseOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildTeahouse(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
