package scenewaterbody

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSawmillAllPresets(t *testing.T) {
	types := SawmillTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 sawmill presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildSawmill(SawmillOptions{
				Type:  preset,
				Style: SawmillStylePacificPine,
				Seed:  11,
			})
			if err != nil {
				t.Fatalf("BuildSawmill(%s): %v", preset, err)
			}
			if rep.Type != preset || rep.Style != SawmillStylePacificPine || rep.Seed != 11 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, rep)
			}
			if !rep.HasUVs || !rep.HasNormals || !rep.HasTangents {
				t.Fatalf("missing attributes for %s: uv=%v nrm=%v tan=%v",
					preset, rep.HasUVs, rep.HasNormals, rep.HasTangents)
			}
			if len(rep.Materials) < 3 {
				t.Fatalf("expected at least 3 PBR materials for %s, got %v", preset, rep.Materials)
			}

			// Ground alignment flush at Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0.0", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s MaxY = %.6f, expected positive height", preset, rep.Bounds.Max[1])
			}

			// Verify finite positions, unit normals, UVs, and tangents on all parts.
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid mesh: verts=%d idx=%d", preset, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %d attribute length mismatch: pos=%d nrm=%d uv=%d tan=%d",
							preset, pi, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
					}
					for vi, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %d vertex %d non-finite: %+v", preset, pi, vi, pos)
						}
					}
					for vi, n := range m.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length: %.6f (%+v)", preset, pi, vi, nLen, n)
						}
					}
					for vi, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d uv %d non-finite: %+v", preset, pi, vi, uv)
						}
					}
					for vi, tan := range m.Tangents {
						if math.IsNaN(float64(tan.X)) || math.IsInf(float64(tan.X), 0) ||
							math.IsNaN(float64(tan.Y)) || math.IsInf(float64(tan.Y), 0) ||
							math.IsNaN(float64(tan.Z)) || math.IsInf(float64(tan.Z), 0) ||
							math.IsNaN(float64(tan.W)) || math.IsInf(float64(tan.W), 0) {
							t.Fatalf("%s part %d tangent %d non-finite: %+v", preset, pi, vi, tan)
						}
					}
				}
			}

			// GLB export and gltf.Load round-trip.
			glb, expRep, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) < 64 || string(glb[:4]) != "glTF" || expRep.Meshes == 0 {
				t.Fatalf("invalid GLB for %s: bytes=%d report=%+v", preset, len(glb), expRep)
			}
			parsed, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) < 3 {
				t.Fatalf("unexpected parsed glTF for %s: meshes=%d mats=%d", preset, len(parsed.Meshes), len(parsed.Materials))
			}

			// Companion NSGo Game v4 .scene.yaml validation.
			yamlBytes, err := BuildSawmillSceneYAML(preset+".glb", rep)
			if err != nil {
				t.Fatalf("BuildSawmillSceneYAML(%s): %v", preset, err)
			}
			doc, err := sceneformat.ParseWith(yamlBytes, sceneformat.ParseOptions{File: preset + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v\n%s", preset, err, string(yamlBytes))
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", preset, err)
			}
			if doc.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version = %d, want %d", preset, doc.Version, sceneformat.CurrentVersion)
			}
		})
	}
}

func TestBuildSawmillAllStyles(t *testing.T) {
	styles := SawmillStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 sawmill styles, got %d: %v", len(styles), styles)
	}

	seenBark := make(map[[3]float32]string)
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := BuildSawmill(SawmillOptions{
				Type:  SawmillTypeBandSawmill,
				Style: style,
				Seed:  5,
			})
			if err != nil {
				t.Fatalf("BuildSawmill(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if !rep.HasEmissive {
				t.Errorf("band-sawmill (%s) expected emissive work lamp", style)
			}
			foundBark := false
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "rough_bark" {
						foundBark = true
						col := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
						if prev, dup := seenBark[col]; dup {
							t.Errorf("style %s shares rough_bark color with %s", style, prev)
						}
						seenBark[col] = style
					}
				}
			}
			if !foundBark {
				t.Fatalf("expected rough_bark material in style %s, got %v", style, rep.Materials)
			}
		})
	}
}

func TestBuildSawmillDeterminismAndOverrides(t *testing.T) {
	opts := SawmillOptions{
		Type:   SawmillTypeSawmillYard,
		Style:  SawmillStyleRedwoodRust,
		Width:  15.0,
		Depth:  13.0,
		Height: 7.0,
		Seed:   42,
	}
	builtA, repA, err := BuildSawmill(opts)
	if err != nil {
		t.Fatalf("BuildSawmill A: %v", err)
	}
	builtB, repB, err := BuildSawmill(opts)
	if err != nil {
		t.Fatalf("BuildSawmill B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bounds != repB.Bounds {
		t.Fatalf("report mismatch across identical runs: %+v vs %+v", repA, repB)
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
		t.Fatalf("GLB output is not byte-identical for identical seed")
	}
}

func TestBuildSawmillInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts SawmillOptions
	}{
		{"unknown type", SawmillOptions{Type: "quarry"}},
		{"unknown style", SawmillOptions{Type: SawmillTypeLogPile, Style: "neon"}},
		{"negative width", SawmillOptions{Type: SawmillTypeLogPile, Width: -2}},
		{"negative depth", SawmillOptions{Type: SawmillTypeLogPile, Depth: -1}},
		{"negative height", SawmillOptions{Type: SawmillTypeLogPile, Height: -0.5}},
		{"nan width", SawmillOptions{Type: SawmillTypeLogPile, Width: math.NaN()}},
		{"inf height", SawmillOptions{Type: SawmillTypeLogPile, Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSawmill(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
