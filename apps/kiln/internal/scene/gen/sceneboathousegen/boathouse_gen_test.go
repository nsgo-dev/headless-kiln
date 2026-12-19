package sceneboathousegen

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildBoathouseAllPresets(t *testing.T) {
	presets := BoathouseTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 boathouse presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildBoathouse(BoathouseOptions{
				Type:  preset,
				Style: BoathouseStyleOxfordCedar,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBoathouse(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != BoathouseStyleOxfordCedar {
				t.Errorf("report.Style = %q, want %q", report.Style, BoathouseStyleOxfordCedar)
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
			if !hasEmissive {
				t.Errorf("%s: expected at least one emissive material", preset)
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
			sceneYAML, err := BuildBoathouseSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildBoathouseSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing boathouse sky or fog environment", preset)
			}
		})
	}
}

func TestBuildBoathouseAllStyles(t *testing.T) {
	styles := BoathouseStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 boathouse styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildBoathouse(BoathouseOptions{
			Type:  BoathouseTypeScullRack,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildBoathouse(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var cedar, pier, trim [3]int
		var foundCedar, foundPier, foundTrim bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "varnished_cedar":
				foundCedar = true
				cedar = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "weathered_pier":
				foundPier = true
				pier = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "boathouse_trim":
				foundTrim = true
				trim = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			}
		}
		if !foundCedar || !foundPier || !foundTrim {
			t.Fatalf("style=%s missing expected materials (cedar=%v pier=%v trim=%v)", style, foundCedar, foundPier, foundTrim)
		}
		key := [9]int{cedar[0], cedar[1], cedar[2], pier[0], pier[1], pier[2], trim[0], trim[1], trim[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildBoathouseDeterminismAndDimensions(t *testing.T) {
	opts := BoathouseOptions{
		Type:   BoathouseTypeLakeBoathouse,
		Style:  BoathouseStyleRegattaNavy,
		Width:  9.8,
		Depth:  7.2,
		Height: 4.6,
		Seed:   42,
	}
	b1, r1, err := BuildBoathouse(opts)
	if err != nil {
		t.Fatalf("BuildBoathouse 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildBoathouse(opts)
	if err != nil {
		t.Fatalf("BuildBoathouse 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildBoathouse is non-deterministic: GLB bytes differ for identical options")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", r1, r2)
	}
	if r1.Width != opts.Width || r1.Depth != opts.Depth || r1.Height != opts.Height {
		t.Errorf("report dimensions = (%.2f, %.2f, %.2f), want (%.2f, %.2f, %.2f)",
			r1.Width, r1.Depth, r1.Height, opts.Width, opts.Depth, opts.Height)
	}
}

func TestBuildBoathouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts BoathouseOptions
	}{
		{"unknown type", BoathouseOptions{Type: "submarine-pen"}},
		{"unknown style", BoathouseOptions{Style: "cyber-neon"}},
		{"negative width", BoathouseOptions{Width: -1}},
		{"negative depth", BoathouseOptions{Depth: -2}},
		{"negative height", BoathouseOptions{Height: -3}},
		{"NaN width", BoathouseOptions{Width: math.NaN()}},
		{"Inf height", BoathouseOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildBoathouse(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
