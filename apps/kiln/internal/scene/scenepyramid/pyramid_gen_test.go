package scenepyramid

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildPyramidAllPresets(t *testing.T) {
	types := PyramidTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 pyramid presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildPyramid(PyramidOptions{
				Type:  preset,
				Style: PyramidStyleSandstoneSun,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildPyramid(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildPyramid(%s) returned nil or empty built scene", preset)
			}
			if report.Type != preset {
				t.Fatalf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, report)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, report)
			}
			if len(report.Materials) < 3 {
				t.Fatalf("%s: expected >= 3 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, report.Bounds.Max[1])
			}

			// Verify outward unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(report.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(report.Materials))
			}
			for i, p := range parts {
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents mismatch", i)
				}
				for j, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] not unit length: %.6f", i, j, nLen)
					}
				}
			}

			// glTF export & load round-trip.
			glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || glbRep.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), glbRep)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(report.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(report.Materials))
			}
		})
	}
}

func TestBuildPyramidStylesAndMaterials(t *testing.T) {
	styles := PyramidStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 pyramid styles, got %d: %v", len(styles), styles)
	}

	seenLimestone := make(map[[3]float32]string)
	seenBrazier := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildPyramid(PyramidOptions{
			Type:  PyramidTypeTombChamber,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildPyramid(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s tomb-chamber expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "limestone":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenLimestone[key]; dup {
					t.Errorf("style %q shares limestone color with %q", style, prev)
				}
				seenLimestone[key] = style
			case "brazier_flame":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBrazier[key]; dup {
					t.Errorf("style %q shares brazier_flame emissive with %q", style, prev)
				}
				seenBrazier[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, pyrRep, err := BuildPyramid(PyramidOptions{Type: PyramidTypeSteppedPyramid, Style: PyramidStyleRoyalLapis, Seed: 2})
	if err != nil {
		t.Fatalf("stepped-pyramid: %v", err)
	}
	for _, want := range []string{"limestone", "red_granite", "dark_basalt", "burnished_gold", "lapis_inlay", "brazier_flame"} {
		if !slices.Contains(pyrRep.Materials, want) {
			t.Errorf("stepped-pyramid missing material %q: %v", want, pyrRep.Materials)
		}
	}

	_, altRep, err := BuildPyramid(PyramidOptions{Type: PyramidTypeCanopicAltar, Style: PyramidStyleAlabasterTemple, Seed: 3})
	if err != nil {
		t.Fatalf("canopic-altar: %v", err)
	}
	for _, want := range []string{"alabaster", "burnished_gold", "lapis_inlay", "turquoise_faience", "brazier_flame"} {
		if !slices.Contains(altRep.Materials, want) {
			t.Errorf("canopic-altar missing material %q: %v", want, altRep.Materials)
		}
	}
	if !altRep.HasEmissive {
		t.Errorf("canopic-altar expected HasEmissive=true")
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildPyramid(PyramidOptions{Type: PyramidTypeGraniteObelisk, Seed: 4})
	if err != nil {
		t.Fatalf("granite-obelisk default: %v", err)
	}
	_, scaledRep, err := BuildPyramid(PyramidOptions{
		Type:   PyramidTypeGraniteObelisk,
		Width:  5.60,
		Depth:  5.60,
		Height: 22.40,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("granite-obelisk scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled granite-obelisk height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled granite-obelisk Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildPyramidDeterministic(t *testing.T) {
	opts := PyramidOptions{
		Type:  PyramidTypeTombChamber,
		Style: PyramidStyleObsidianCurse,
		Seed:  42,
	}
	b1, _, err := BuildPyramid(opts)
	if err != nil {
		t.Fatalf("first BuildPyramid: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildPyramid(opts)
	if err != nil {
		t.Fatalf("second BuildPyramid: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildPyramid output is not byte-for-byte deterministic")
	}
}

func TestBuildPyramidSceneYAMLValidates(t *testing.T) {
	for _, style := range PyramidStyles() {
		_, report, err := BuildPyramid(PyramidOptions{
			Type:  PyramidTypeSteppedPyramid,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildPyramid(%s): %v", style, err)
		}
		raw, err := BuildPyramidSceneYAML("stepped_pyramid.glb", report)
		if err != nil {
			t.Fatalf("BuildPyramidSceneYAML(%s): %v", style, err)
		}
		doc, err := sceneformat.Parse(raw)
		if err != nil {
			t.Fatalf("sceneformat.Parse(%s): %v", style, err)
		}
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("sceneformat.Validate(%s): %v", style, err)
		}
	}
}

func TestBuildPyramidValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts PyramidOptions
	}{
		{"bad type", PyramidOptions{Type: "sphinx-gate"}},
		{"bad style", PyramidOptions{Style: "cyber-neon"}},
		{"negative width", PyramidOptions{Width: -1}},
		{"negative depth", PyramidOptions{Depth: -2}},
		{"negative height", PyramidOptions{Height: -3}},
		{"nan width", PyramidOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildPyramid(tc.opts); err == nil {
				t.Errorf("BuildPyramid(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
