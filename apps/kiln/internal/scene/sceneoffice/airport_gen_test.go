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

func TestBuildAirportAllPresets(t *testing.T) {
	presets := AirportTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 airport presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildAirport(AirportOptions{
				Type:  preset,
				Style: AirportStyleIntlModern,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildAirport(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != AirportStyleIntlModern {
				t.Errorf("report.Style = %q, want %q", report.Style, AirportStyleIntlModern)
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

			// Verify unit normals, finite UVs/tangents, and matching attribute lengths.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s is empty", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch (pos=%d nrm=%d uv=%d tan=%d)",
							preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", preset, part.Material.Name, l)
						}
					}
					for _, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV: %+v", preset, part.Material.Name, uv)
						}
					}
					for _, tg := range m.Tangents {
						if math.IsNaN(float64(tg.X)) || math.IsNaN(float64(tg.Y)) || math.IsNaN(float64(tg.Z)) || math.IsNaN(float64(tg.W)) {
							t.Fatalf("%s part %s non-finite tangent: %+v", preset, part.Material.Name, tg)
						}
					}
				}
			}

			// Verify flush y = 0 grounding.
			if math.Abs(report.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 1.0 {
				t.Errorf("%s maxY = %v, want > 1.0", preset, report.Bounds.Max[1])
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
			sceneYAML, err := BuildAirportSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildAirportSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing sky environment", preset)
			}
		})
	}
}

func TestBuildAirportAllStyles(t *testing.T) {
	styles := AirportStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 airport styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, st := range styles {
		built, report, err := BuildAirport(AirportOptions{
			Type:  AirportTypeControlTower,
			Style: st,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildAirport(style=%s): %v", st, err)
		}
		if report.Style != st {
			t.Fatalf("report.Style = %q, want %q", report.Style, st)
		}
		var conc, alum, glass [3]int
		var foundConc, foundAlum, foundGlass bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "concrete":
				foundConc = true
				conc = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "brushed_aluminum":
				foundAlum = true
				alum = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "tinted_glass":
				foundGlass = true
				glass = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			}
		}
		if !foundConc || !foundAlum || !foundGlass {
			t.Fatalf("style=%s missing core airport materials", st)
		}
		key := [9]int{conc[0], conc[1], conc[2], alum[0], alum[1], alum[2], glass[0], glass[1], glass[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s collides with %s: %v", st, prev, key)
		}
		seen[key] = st

		doc := BuildAirportSceneDoc("tower.glb", report)
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("style=%s sceneformat.Validate: %v", st, err)
		}
	}
}

func TestBuildAirportDeterminismAndDimensions(t *testing.T) {
	opts := AirportOptions{
		Type:   AirportTypeTerminalConcourse,
		Style:  AirportStyleNightTarmac,
		Width:  18.0,
		Depth:  13.5,
		Height: 6.2,
		Seed:   42,
	}
	builtA, repA, err := BuildAirport(opts)
	if err != nil {
		t.Fatalf("BuildAirport A: %v", err)
	}
	builtB, repB, err := BuildAirport(opts)
	if err != nil {
		t.Fatalf("BuildAirport B: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(builtA, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(builtB, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("BuildAirport GLB output is not byte-deterministic")
	}
	if !slices.Equal(repA.Materials, repB.Materials) || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	// Verify seed changes geometry deterministically.
	opts2 := opts
	opts2.Seed = 99
	builtC, _, err := BuildAirport(opts2)
	if err != nil {
		t.Fatalf("BuildAirport C: %v", err)
	}
	glbC, _, err := sceneexportglb.ExportGLB(builtC, nil)
	if err != nil {
		t.Fatalf("ExportGLB C: %v", err)
	}
	if bytes.Equal(glbA, glbC) {
		t.Fatalf("expected different seeds to produce distinct geometry")
	}

	// Verify dimension override scales bounding box.
	_, repDef, err := BuildAirport(AirportOptions{Type: AirportTypeControlTower, Seed: 5})
	if err != nil {
		t.Fatalf("BuildAirport default control-tower: %v", err)
	}
	_, repTall, err := BuildAirport(AirportOptions{Type: AirportTypeControlTower, Height: 26.0, Seed: 5})
	if err != nil {
		t.Fatalf("BuildAirport tall control-tower: %v", err)
	}
	if repTall.Bounds.Max[1] <= repDef.Bounds.Max[1]*1.3 {
		t.Errorf("expected taller height override to scale maxY: default=%v tall=%v", repDef.Bounds.Max[1], repTall.Bounds.Max[1])
	}
}

func TestBuildAirportErrors(t *testing.T) {
	cases := []struct {
		name string
		opts AirportOptions
	}{
		{"unknown type", AirportOptions{Type: "helipad"}},
		{"unknown style", AirportOptions{Style: "cyberpunk"}},
		{"negative width", AirportOptions{Width: -1}},
		{"negative depth", AirportOptions{Depth: -2}},
		{"negative height", AirportOptions{Height: -3}},
		{"nan width", AirportOptions{Width: math.NaN()}},
		{"inf height", AirportOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildAirport(tc.opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
