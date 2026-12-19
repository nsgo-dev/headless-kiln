package scenesculptgrid

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildRecordshopAllPresets(t *testing.T) {
	presets := RecordshopTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 recordshop presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildRecordshop(RecordshopOptions{
				Type:  preset,
				Style: RecordshopStyleIndieBirch,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildRecordshop(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != RecordshopStyleIndieBirch {
				t.Errorf("report.Style = %q, want %q", report.Style, RecordshopStyleIndieBirch)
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
			sceneYAML, err := BuildRecordshopSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildRecordshopSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing recordshop sky or fog environment", preset)
			}
		})
	}
}

func TestBuildRecordshopAllStyles(t *testing.T) {
	styles := RecordshopStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 recordshop styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildRecordshop(RecordshopOptions{
			Type:  RecordshopTypeListeningStation,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildRecordshop(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var wood, vu, neon [3]int
		var foundWood, foundVU, foundNeon bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "crate_wood":
				foundWood = true
				wood = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "vu_amber":
				foundVU = true
				vu = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			case "neon_magenta":
				foundNeon = true
				neon = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundWood || !foundVU || !foundNeon {
			t.Fatalf("style=%s missing expected materials (wood=%v vu=%v neon=%v)", style, foundWood, foundVU, foundNeon)
		}
		key := [9]int{wood[0], wood[1], wood[2], vu[0], vu[1], vu[2], neon[0], neon[1], neon[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildRecordshopDeterminismAndDimensions(t *testing.T) {
	opts := RecordshopOptions{
		Type:   RecordshopTypeRecordShop,
		Style:  RecordshopStyleShibuyaVinyl,
		Width:  9.8,
		Depth:  7.6,
		Height: 3.8,
		Seed:   42,
	}
	b1, r1, err := BuildRecordshop(opts)
	if err != nil {
		t.Fatalf("BuildRecordshop 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildRecordshop(opts)
	if err != nil {
		t.Fatalf("BuildRecordshop 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildRecordshop is not deterministic across identical runs")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("report mismatch across deterministic runs: %+v vs %+v", r1, r2)
	}
	if math.Abs(r1.Width-opts.Width) > 0.25 {
		t.Errorf("width = %v, want near %v", r1.Width, opts.Width)
	}
	if math.Abs(r1.Depth-opts.Depth) > 0.25 {
		t.Errorf("depth = %v, want near %v", r1.Depth, opts.Depth)
	}
	if math.Abs(r1.Height-opts.Height) > 0.25 {
		t.Errorf("height = %v, want near %v", r1.Height, opts.Height)
	}
}

func TestBuildRecordshopValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts RecordshopOptions
	}{
		{"unknown type", RecordshopOptions{Type: "cd-tower"}},
		{"unknown style", RecordshopOptions{Style: "chrome-80s"}},
		{"negative width", RecordshopOptions{Width: -1}},
		{"negative depth", RecordshopOptions{Depth: -2}},
		{"negative height", RecordshopOptions{Height: -3}},
		{"NaN width", RecordshopOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildRecordshop(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
