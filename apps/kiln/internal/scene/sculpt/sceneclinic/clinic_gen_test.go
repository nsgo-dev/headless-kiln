package sceneclinic

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildClinicAllPresets(t *testing.T) {
	presets := ClinicTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 clinic presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildClinic(ClinicOptions{
				Type:  preset,
				Style: ClinicStyleSterileWhite,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildClinic(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != ClinicStyleSterileWhite {
				t.Errorf("report.Style = %q, want %q", report.Style, ClinicStyleSterileWhite)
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
			sceneYAML, err := BuildClinicSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildClinicSceneYAML(%s): %v", preset, err)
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

func TestBuildClinicAllStyles(t *testing.T) {
	styles := ClinicStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 clinic styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildClinic(ClinicOptions{
			Type:  ClinicTypeVitalMonitor,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildClinic(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}

		var enamel, vinyl, ecg [3]int
		var foundEnamel, foundVinyl, foundECG bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "clinical_enamel":
				foundEnamel = true
				enamel = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "clinical_vinyl":
				foundVinyl = true
				vinyl = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "ecg_monitor_emissive":
				foundECG = true
				ecg = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundEnamel || !foundVinyl || !foundECG {
			t.Fatalf("style %s missing expected materials (enamel=%v vinyl=%v ecg=%v)", style, foundEnamel, foundVinyl, foundECG)
		}
		key := [9]int{
			enamel[0], enamel[1], enamel[2],
			vinyl[0], vinyl[1], vinyl[2],
			ecg[0], ecg[1], ecg[2],
		}
		if prev, dup := seen[key]; dup {
			t.Fatalf("style %s has identical palette signature to %s", style, prev)
		}
		seen[key] = style
	}
}

func TestBuildClinicDeterminism(t *testing.T) {
	opts := ClinicOptions{
		Type:  ClinicTypeMedBay,
		Style: ClinicStyleSciFiMedbay,
		Seed:  42,
	}
	b1, r1, err := BuildClinic(opts)
	if err != nil {
		t.Fatalf("first BuildClinic: %v", err)
	}
	b2, r2, err := BuildClinic(opts)
	if err != nil {
		t.Fatalf("second BuildClinic: %v", err)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles || !slices.Equal(r1.Materials, r2.Materials) {
		t.Fatalf("non-deterministic reports: %+v vs %+v", r1, r2)
	}
	g1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	g2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("non-deterministic GLB bytes: len %d vs %d", len(g1), len(g2))
	}
}

func TestBuildClinicDimensionOverridesAndErrors(t *testing.T) {
	_, report, err := BuildClinic(ClinicOptions{
		Type:   ClinicTypeHospitalBed,
		Style:  ClinicStyleAbandonedClinic,
		Width:  1.40,
		Depth:  2.50,
		Height: 1.50,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("BuildClinic with overrides: %v", err)
	}
	if math.Abs(report.Width-1.40) > 1e-4 || math.Abs(report.Depth-2.50) > 1e-4 || math.Abs(report.Height-1.50) > 1e-4 {
		t.Errorf("unexpected dimensions: %+v", report)
	}
	if math.Abs(report.Bounds.Min[1]) > 1e-3 {
		t.Errorf("expected grounded MinY=0, got %v", report.Bounds.Min[1])
	}

	invalid := []ClinicOptions{
		{Type: "mri-scanner"},
		{Style: "neon-pink"},
		{Width: -1},
		{Depth: math.NaN()},
		{Height: math.Inf(1)},
	}
	for _, opts := range invalid {
		if _, _, err := BuildClinic(opts); err == nil {
			t.Errorf("expected error for invalid opts %+v, got nil", opts)
		}
	}
}
