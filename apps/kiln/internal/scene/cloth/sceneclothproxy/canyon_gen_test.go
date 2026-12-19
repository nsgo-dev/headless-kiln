package sceneclothproxy

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCanyonAllPresets(t *testing.T) {
	presets := CanyonTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 canyon presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			sc, report, err := BuildCanyon(CanyonOptions{
				Type:  preset,
				Style: CanyonStyleSedonaRed,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildCanyon(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != CanyonStyleSedonaRed {
				t.Errorf("report.Style = %q, want %q", report.Style, CanyonStyleSedonaRed)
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
			for _, d := range sc.Built.Drawables {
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
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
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
			sceneYAML, err := BuildCanyonSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildCanyonSceneYAML(%s): %v", preset, err)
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

func TestBuildCanyonAllStyles(t *testing.T) {
	styles := CanyonStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 canyon styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, st := range styles {
		sc, report, err := BuildCanyon(CanyonOptions{
			Type:  CanyonTypeMesaButte,
			Style: st,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildCanyon(style=%s): %v", st, err)
		}
		if report.Style != st {
			t.Fatalf("report.Style = %q, want %q", report.Style, st)
		}
		var deep, mid, capr [3]int
		var foundDeep, foundMid, foundCap bool
		for _, part := range sc.Built.Drawables[0].Parts {
			switch part.Material.Name {
			case "sandstone_deep":
				foundDeep = true
				deep = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "sandstone_mid":
				foundMid = true
				mid = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "caprock_dark":
				foundCap = true
				capr = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			}
		}
		if !foundDeep || !foundMid || !foundCap {
			t.Fatalf("style=%s missing stratified sandstone materials", st)
		}
		key := [9]int{deep[0], deep[1], deep[2], mid[0], mid[1], mid[2], capr[0], capr[1], capr[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s collides with %s: %v", st, prev, key)
		}
		seen[key] = st

		doc := BuildCanyonSceneDoc("mesa.glb", report)
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("style=%s sceneformat.Validate: %v", st, err)
		}
	}
}

func TestBuildCanyonDeterminismAndDimensions(t *testing.T) {
	opts := CanyonOptions{
		Type:   CanyonTypeCanyonDiorama,
		Style:  CanyonStyleUtahOchre,
		Width:  20.0,
		Depth:  16.0,
		Height: 9.5,
		Seed:   42,
	}
	scA, repA, err := BuildCanyon(opts)
	if err != nil {
		t.Fatalf("BuildCanyon A: %v", err)
	}
	scB, repB, err := BuildCanyon(opts)
	if err != nil {
		t.Fatalf("BuildCanyon B: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("BuildCanyon GLB output is not byte-deterministic")
	}
	if !slices.Equal(repA.Materials, repB.Materials) || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	// Verify seed changes geometry deterministically.
	opts2 := opts
	opts2.Seed = 99
	scC, _, err := BuildCanyon(opts2)
	if err != nil {
		t.Fatalf("BuildCanyon C: %v", err)
	}
	glbC, _, err := sceneexportglb.ExportGLB(scC.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB C: %v", err)
	}
	if bytes.Equal(glbA, glbC) {
		t.Fatalf("expected different seeds to produce distinct geometry")
	}

	// Verify dimension override scales bounding box.
	scDef, repDef, err := BuildCanyon(CanyonOptions{Type: CanyonTypeWaterTower, Seed: 5})
	if err != nil {
		t.Fatalf("BuildCanyon default water-tower: %v", err)
	}
	_ = scDef
	scTall, repTall, err := BuildCanyon(CanyonOptions{Type: CanyonTypeWaterTower, Height: 12.0, Seed: 5})
	if err != nil {
		t.Fatalf("BuildCanyon tall water-tower: %v", err)
	}
	_ = scTall
	if repTall.Bounds.Max[1] <= repDef.Bounds.Max[1]*1.3 {
		t.Errorf("expected taller height override to scale maxY: default=%v tall=%v", repDef.Bounds.Max[1], repTall.Bounds.Max[1])
	}
}

func TestBuildCanyonErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CanyonOptions
	}{
		{"unknown type", CanyonOptions{Type: "iceberg"}},
		{"unknown style", CanyonOptions{Style: "neon-pink"}},
		{"negative width", CanyonOptions{Width: -1}},
		{"negative depth", CanyonOptions{Depth: -2}},
		{"negative height", CanyonOptions{Height: -3}},
		{"nan width", CanyonOptions{Width: math.NaN()}},
		{"inf height", CanyonOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCanyon(tc.opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
