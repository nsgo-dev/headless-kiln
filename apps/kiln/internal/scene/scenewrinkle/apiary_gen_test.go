package scenewrinkle

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildApiaryAllPresets(t *testing.T) {
	presets := ApiaryTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 apiary presets, got %d: %v", len(presets), presets)
	}

	lightedPresets := map[string]bool{
		ApiaryTypeCombFrameRack: true,
		ApiaryTypeSmokerBench:   true,
		ApiaryTypePollinatorBed: true,
		ApiaryTypeHoneyStall:    true,
		ApiaryTypeMeadowApiary:  true,
	}
	honeyPresets := map[string]bool{
		ApiaryTypeHoneyExtractor: true,
		ApiaryTypeSmokerBench:    true,
		ApiaryTypeHoneyStall:     true,
		ApiaryTypeMeadowApiary:   true,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildApiary(ApiaryOptions{
				Type:  preset,
				Style: ApiaryStyleMeadowPastel,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildApiary(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != ApiaryStyleMeadowPastel {
				t.Errorf("report.Style = %q, want %q", report.Style, ApiaryStyleMeadowPastel)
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

			// Verify unit normals, finite attributes, matching lengths, emissive and AlphaBlend honey materials.
			hasEmissive := false
			hasAlphaBlend := false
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
					if part.Material.AlphaMode == render3d.AlphaBlend {
						hasAlphaBlend = true
					}
				}
			}
			if lightedPresets[preset] && !hasEmissive {
				t.Errorf("%s: expected at least one emissive lantern material", preset)
			}
			if honeyPresets[preset] && !hasAlphaBlend {
				t.Errorf("%s: expected translucent AlphaBlend amber honey material", preset)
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
			sceneYAML, err := BuildApiarySceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildApiarySceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing apiary sky or fog environment", preset)
			}
		})
	}
}

func TestBuildApiaryAllStyles(t *testing.T) {
	styles := ApiaryStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 apiary styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildApiary(ApiaryOptions{
			Type:  ApiaryTypeHoneyStall,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildApiary(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var hiveWood, honey, glow [3]int
		var foundWood, foundHoney, foundGlow bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "hive_wood":
				foundWood = true
				hiveWood = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "amber_honey":
				foundHoney = true
				honey = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "lantern_glow":
				foundGlow = true
				glow = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundWood || !foundHoney || !foundGlow {
			t.Fatalf("style=%s missing expected materials (wood=%v honey=%v glow=%v)", style, foundWood, foundHoney, foundGlow)
		}
		key := [9]int{hiveWood[0], hiveWood[1], hiveWood[2], honey[0], honey[1], honey[2], glow[0], glow[1], glow[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildApiaryDeterminismAndDimensions(t *testing.T) {
	opts := ApiaryOptions{
		Type:   ApiaryTypeMeadowApiary,
		Style:  ApiaryStyleNaturalCedar,
		Width:  7.2,
		Depth:  5.8,
		Height: 2.9,
		Seed:   42,
	}
	b1, r1, err := BuildApiary(opts)
	if err != nil {
		t.Fatalf("BuildApiary 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildApiary(opts)
	if err != nil {
		t.Fatalf("BuildApiary 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildApiary is not deterministic across identical runs")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("report mismatch across deterministic runs: %+v vs %+v", r1, r2)
	}
	if math.Abs(r1.Width-opts.Width) > 0.45 {
		t.Errorf("width = %v, want near %v", r1.Width, opts.Width)
	}
	if math.Abs(r1.Depth-opts.Depth) > 0.45 {
		t.Errorf("depth = %v, want near %v", r1.Depth, opts.Depth)
	}
	if math.Abs(r1.Height-opts.Height) > 0.45 {
		t.Errorf("height = %v, want near %v", r1.Height, opts.Height)
	}
}

func TestBuildApiaryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts ApiaryOptions
	}{
		{"unknown type", ApiaryOptions{Type: "bee-barn"}},
		{"unknown style", ApiaryOptions{Style: "neon-honey"}},
		{"negative width", ApiaryOptions{Width: -1}},
		{"negative depth", ApiaryOptions{Depth: -2}},
		{"negative height", ApiaryOptions{Height: -3}},
		{"NaN width", ApiaryOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildApiary(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
