package scenebiome

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCasinoAllPresets(t *testing.T) {
	presets := CasinoTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 casino presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildCasino(CasinoOptions{
				Type:  preset,
				Style: CasinoStyleVegasGold,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildCasino(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != CasinoStyleVegasGold {
				t.Errorf("report.Style = %q, want %q", report.Style, CasinoStyleVegasGold)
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
			if !report.HasEmissive {
				t.Errorf("%s: expected HasEmissive=true", preset)
			}
			if len(report.Materials) < 5 {
				t.Errorf("%s: expected at least 5 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Verify unit normals, finite attributes, matching attribute lengths, and emissives.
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
							t.Fatalf("%s part %s non-finite UV %v", preset, part.Material.Name, uv)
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
			sceneYAML, err := BuildCasinoSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildCasinoSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing sky or fog environment", preset)
			}
		})
	}
}

func TestBuildCasinoAllStyles(t *testing.T) {
	styles := CasinoStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 casino styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildCasino(CasinoOptions{
			Type:  CasinoTypeRouletteTable,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildCasino(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var felt, wood, neon [3]int
		var foundFelt, foundWood, foundNeon bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "baize_felt":
				foundFelt = true
				felt = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "mahogany_wood":
				foundWood = true
				wood = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "neon_primary":
				foundNeon = true
				neon = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundFelt || !foundWood || !foundNeon {
			t.Fatalf("style=%s missing expected materials (felt=%v wood=%v neon=%v)", style, foundFelt, foundWood, foundNeon)
		}
		key := [9]int{felt[0], felt[1], felt[2], wood[0], wood[1], wood[2], neon[0], neon[1], neon[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildCasinoDeterminismAndDimensions(t *testing.T) {
	opts := CasinoOptions{
		Type:   CasinoTypeCasinoFloor,
		Style:  CasinoStyleCyberNeon,
		Width:  8.2,
		Depth:  6.8,
		Height: 3.5,
		Seed:   42,
	}
	b1, r1, err := BuildCasino(opts)
	if err != nil {
		t.Fatalf("BuildCasino 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, _, err := BuildCasino(opts)
	if err != nil {
		t.Fatalf("BuildCasino 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCasino/ExportGLB is not deterministic for identical options")
	}

	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled casino-floor minY = %v, want 0", r1.Bounds.Min[1])
	}
	for _, wantMat := range []string{"baize_felt", "mahogany_wood", "stitched_leather", "polished_brass", "chrome_steel", "veined_marble", "neon_primary", "reel_emissive"} {
		if !slices.Contains(r1.Materials, wantMat) {
			t.Errorf("casino-floor missing expected material %q in %v", wantMat, r1.Materials)
		}
	}

	// Different seed should vary chip/reel/wheel placement.
	opts2 := opts
	opts2.Seed = 99
	b3, _, err := BuildCasino(opts2)
	if err != nil {
		t.Fatalf("BuildCasino seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("expected different seeds to produce distinct GLB output")
	}
}

func TestBuildCasinoValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CasinoOptions
	}{
		{"unknown type", CasinoOptions{Type: "craps-table"}},
		{"unknown style", CasinoOptions{Style: "atlantic-city"}},
		{"negative width", CasinoOptions{Width: -1}},
		{"negative depth", CasinoOptions{Depth: -2}},
		{"negative height", CasinoOptions{Height: -3}},
		{"nan width", CasinoOptions{Width: math.NaN()}},
		{"inf height", CasinoOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCasino(tc.opts); err == nil {
				t.Errorf("expected error for %s (%+v), got nil", tc.name, tc.opts)
			}
		})
	}
}
