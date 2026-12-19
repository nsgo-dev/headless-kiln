package sceneprop

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildButcherAllPresets(t *testing.T) {
	presets := ButcherTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 butcher presets, got %d: %v", len(presets), presets)
	}

	lightedPresets := map[string]bool{
		ButcherTypeDeliCounter: true,
		ButcherTypeCleaverRack: true,
		ButcherTypeSausageRail: true,
		ButcherTypeColdLocker:  true,
		ButcherTypeTileSink:    true,
		ButcherTypeButcherShop: true,
	}
	glassPresets := map[string]bool{
		ButcherTypeDeliCounter: true,
		ButcherTypeColdLocker:  true,
		ButcherTypeButcherShop: true,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildButcher(ButcherOptions{
				Type:  preset,
				Style: ButcherStyleVictorianTile,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildButcher(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != ButcherStyleVictorianTile {
				t.Errorf("report.Style = %q, want %q", report.Style, ButcherStyleVictorianTile)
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

			// Verify unit normals, finite attributes, matching lengths, emissive and AlphaBlend glass materials.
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
				t.Errorf("%s: expected at least one emissive material", preset)
			}
			if glassPresets[preset] && !hasAlphaBlend {
				t.Errorf("%s: expected translucent AlphaBlend display glass material", preset)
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
			sceneYAML, err := BuildButcherSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildButcherSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing butcher sky or fog environment", preset)
			}
		})
	}
}

func TestBuildButcherAllStyles(t *testing.T) {
	styles := ButcherStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 butcher styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildButcher(ButcherOptions{
			Type:  ButcherTypeDeliCounter,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildButcher(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var tile, brass, glow [3]int
		var foundTile, foundBrass, foundGlow bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "subway_tile":
				foundTile = true
				tile = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "polished_brass":
				foundBrass = true
				brass = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "pendant_glow":
				foundGlow = true
				glow = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundTile || !foundBrass || !foundGlow {
			t.Fatalf("style=%s missing expected materials (tile=%v brass=%v glow=%v)", style, foundTile, foundBrass, foundGlow)
		}
		key := [9]int{tile[0], tile[1], tile[2], brass[0], brass[1], brass[2], glow[0], glow[1], glow[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildButcherDeterminismAndDimensions(t *testing.T) {
	opts := ButcherOptions{
		Type:   ButcherTypeButcherShop,
		Style:  ButcherStyleParisianMarble,
		Width:  7.0,
		Depth:  5.6,
		Height: 3.8,
		Seed:   42,
	}
	b1, r1, err := BuildButcher(opts)
	if err != nil {
		t.Fatalf("BuildButcher 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildButcher(opts)
	if err != nil {
		t.Fatalf("BuildButcher 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildButcher is not deterministic across identical runs")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("report mismatch across deterministic runs: %+v vs %+v", r1, r2)
	}
	if math.Abs(r1.Width-opts.Width) > 0.35 {
		t.Errorf("width = %v, want near %v", r1.Width, opts.Width)
	}
	if math.Abs(r1.Depth-opts.Depth) > 0.35 {
		t.Errorf("depth = %v, want near %v", r1.Depth, opts.Depth)
	}
	if math.Abs(r1.Height-opts.Height) > 0.35 {
		t.Errorf("height = %v, want near %v", r1.Height, opts.Height)
	}
}

func TestBuildButcherValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts ButcherOptions
	}{
		{"unknown type", ButcherOptions{Type: "meat-grinder"}},
		{"unknown style", ButcherOptions{Style: "neon-cyber"}},
		{"negative width", ButcherOptions{Width: -1}},
		{"negative depth", ButcherOptions{Depth: -2}},
		{"negative height", ButcherOptions{Height: -3}},
		{"NaN width", ButcherOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildButcher(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
