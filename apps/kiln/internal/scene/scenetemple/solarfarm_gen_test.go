package scenetemple

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSolarfarmAllPresets(t *testing.T) {
	presets := SolarfarmTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 solarfarm presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildSolarfarm(SolarfarmOptions{
				Type:  preset,
				Style: SolarfarmStyleDesertUtility,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildSolarfarm(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != SolarfarmStyleDesertUtility {
				t.Errorf("report.Style = %q, want %q", report.Style, SolarfarmStyleDesertUtility)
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

			hasEmissive := false
			hasSensorGlass := false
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
					if part.Material.Name == "sensor_glass" && part.Material.AlphaMode == render3d.AlphaBlend {
						hasSensorGlass = true
					}
				}
			}
			if !hasEmissive {
				t.Errorf("%s: expected at least one emissive material", preset)
			}
			if (preset == SolarfarmTypePyranometerPost || preset == SolarfarmTypeHeliostatMirror || preset == SolarfarmTypeSolarfarmBay) && !hasSensorGlass {
				t.Errorf("%s: expected translucent AlphaBlend sensor_glass material", preset)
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
			sceneYAML, err := BuildSolarfarmSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildSolarfarmSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing solarfarm sky or fog environment", preset)
			}
		})
	}
}

func TestBuildSolarfarmAllStyles(t *testing.T) {
	styles := SolarfarmStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 solarfarm styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildSolarfarm(SolarfarmOptions{
			Type:  SolarfarmTypeSolarTracker,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildSolarfarm(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var pv, aluminum, status [3]int
		var foundPV, foundAluminum, foundStatus bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "pv_monocrystalline":
				foundPV = true
				pv = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "anodized_aluminum":
				foundAluminum = true
				aluminum = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "status_display":
				foundStatus = true
				status = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundPV || !foundAluminum || !foundStatus {
			t.Fatalf("style=%s missing expected materials (pv=%v aluminum=%v status=%v)", style, foundPV, foundAluminum, foundStatus)
		}
		key := [9]int{pv[0], pv[1], pv[2], aluminum[0], aluminum[1], aluminum[2], status[0], status[1], status[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildSolarfarmDeterminismAndDimensions(t *testing.T) {
	opts := SolarfarmOptions{
		Type:   SolarfarmTypeSolarfarmBay,
		Style:  SolarfarmStyleCyberGrid,
		Width:  14.0,
		Depth:  12.4,
		Height: 4.2,
		Seed:   42,
	}
	b1, r1, err := BuildSolarfarm(opts)
	if err != nil {
		t.Fatalf("BuildSolarfarm 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildSolarfarm(opts)
	if err != nil {
		t.Fatalf("BuildSolarfarm 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildSolarfarm is not deterministic across identical runs")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("report mismatch across deterministic runs: %+v vs %+v", r1, r2)
	}
	if math.Abs(r1.Width-opts.Width) > 0.55 {
		t.Errorf("width = %v, want near %v", r1.Width, opts.Width)
	}
	if math.Abs(r1.Depth-opts.Depth) > 0.55 {
		t.Errorf("depth = %v, want near %v", r1.Depth, opts.Depth)
	}
	if math.Abs(r1.Height-opts.Height) > 0.55 {
		t.Errorf("height = %v, want near %v", r1.Height, opts.Height)
	}
}

func TestBuildSolarfarmValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts SolarfarmOptions
	}{
		{"unknown type", SolarfarmOptions{Type: "wind-turbine"}},
		{"unknown style", SolarfarmOptions{Style: "neon-purple"}},
		{"negative width", SolarfarmOptions{Width: -1}},
		{"negative depth", SolarfarmOptions{Depth: -2}},
		{"negative height", SolarfarmOptions{Height: -3}},
		{"NaN width", SolarfarmOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSolarfarm(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
