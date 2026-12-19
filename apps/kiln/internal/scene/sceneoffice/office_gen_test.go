package sceneoffice

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildOfficeAllPresets(t *testing.T) {
	presets := OfficeTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 office presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildOffice(OfficeOptions{
				Type:  preset,
				Style: OfficeStyleCorporateGray,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildOffice(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != OfficeStyleCorporateGray {
				t.Errorf("report.Style = %q, want %q", report.Style, OfficeStyleCorporateGray)
			}
			if report.Vertices < 24 || report.Triangles < 12 {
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
			sceneYAML, err := BuildOfficeSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildOfficeSceneYAML(%s): %v", preset, err)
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
			if parsed.Environment == nil || parsed.Environment.Sky == nil {
				t.Errorf("%s scene missing environment sky", preset)
			}
		})
	}
}

func TestBuildOfficeAllStyles(t *testing.T) {
	styles := OfficeStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 office styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildOffice(OfficeOptions{
			Type:  OfficeTypeWorkstation,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildOffice(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}

		var lam, fab, scr [3]int
		var foundLam, foundFab, foundScr bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "desk_laminate":
				foundLam = true
				lam = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "acoustic_fabric":
				foundFab = true
				fab = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "screen_emissive":
				foundScr = true
				scr = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundLam || !foundFab || !foundScr {
			t.Fatalf("style=%s missing expected materials (lam=%v fab=%v scr=%v)", style, foundLam, foundFab, foundScr)
		}
		key := [9]int{lam[0], lam[1], lam[2], fab[0], fab[1], fab[2], scr[0], scr[1], scr[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildOfficeDeterminismAndDimensions(t *testing.T) {
	opts := OfficeOptions{
		Type:   OfficeTypeOfficeFloor,
		Style:  OfficeStyleStartupWood,
		Width:  7.0,
		Depth:  5.8,
		Height: 3.0,
		Seed:   42,
	}
	b1, r1, err := BuildOffice(opts)
	if err != nil {
		t.Fatalf("BuildOffice 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, _, err := BuildOffice(opts)
	if err != nil {
		t.Fatalf("BuildOffice 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildOffice/ExportGLB is not deterministic for identical options")
	}

	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled office-floor minY = %v, want 0", r1.Bounds.Min[1])
	}
	for _, wantMat := range []string{"desk_laminate", "brushed_aluminum", "dark_steel", "acoustic_fabric", "office_leatherette", "clear_glass", "water_jug_blue", "screen_emissive", "led_green"} {
		if !slices.Contains(r1.Materials, wantMat) {
			t.Errorf("office-floor missing expected material %q in %v", wantMat, r1.Materials)
		}
	}

	// Different seed should vary geometry.
	opts2 := opts
	opts2.Seed = 99
	b3, _, err := BuildOffice(opts2)
	if err != nil {
		t.Fatalf("BuildOffice seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("expected different seeds to produce distinct GLB output")
	}
}

func TestBuildOfficeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts OfficeOptions
	}{
		{"unknown type", OfficeOptions{Type: "breakroom"}},
		{"unknown style", OfficeOptions{Style: "vintage-oak"}},
		{"negative width", OfficeOptions{Width: -1}},
		{"negative depth", OfficeOptions{Depth: -2}},
		{"negative height", OfficeOptions{Height: -3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildOffice(tc.opts); err == nil {
				t.Errorf("expected error for %s (%+v), got nil", tc.name, tc.opts)
			}
		})
	}
}
