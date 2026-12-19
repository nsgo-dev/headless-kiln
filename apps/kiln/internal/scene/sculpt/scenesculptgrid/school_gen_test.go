package scenesculptgrid

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSchoolAllPresets(t *testing.T) {
	types := SchoolTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 school presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildSchool(SchoolOptions{
				Type:  preset,
				Style: SchoolStyleJapaneseHighschool,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildSchool(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildSchool(%s) returned nil or empty built scene", preset)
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

func TestBuildSchoolStylesAndMaterials(t *testing.T) {
	styles := SchoolStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 school styles, got %d: %v", len(styles), styles)
	}

	seenWood := make(map[[3]float32]string)
	seenGlow := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildSchool(SchoolOptions{
			Type:  SchoolTypeClassroomInterior,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildSchool(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s classroom-interior expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "plywood_oak":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWood[key]; dup {
					t.Errorf("style %q shares plywood_oak color with %q", style, prev)
				}
				seenWood[key] = style
			case "clock_lamp_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenGlow[key]; dup {
					t.Errorf("style %q shares clock_lamp_glow emissive with %q", style, prev)
				}
				seenGlow[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, boardRep, err := BuildSchool(SchoolOptions{Type: SchoolTypeChalkboard, Style: SchoolStyleClassicIvy, Seed: 2})
	if err != nil {
		t.Fatalf("chalkboard: %v", err)
	}
	for _, want := range []string{"chalkboard_slate", "brushed_aluminum", "plywood_oak", "clock_lamp_glow"} {
		if !slices.Contains(boardRep.Materials, want) {
			t.Errorf("chalkboard missing material %q: %v", want, boardRep.Materials)
		}
	}
	if !boardRep.HasEmissive {
		t.Errorf("chalkboard expected HasEmissive=true")
	}

	_, sciRep, err := BuildSchool(SchoolOptions{Type: SchoolTypeScienceBench, Style: SchoolStyleModernCampus, Seed: 3})
	if err != nil {
		t.Fatalf("science-bench: %v", err)
	}
	for _, want := range []string{"lab_resin", "brass_hardware", "lab_glass", "tubular_steel", "plywood_oak"} {
		if !slices.Contains(sciRep.Materials, want) {
			t.Errorf("science-bench missing material %q: %v", want, sciRep.Materials)
		}
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildSchool(SchoolOptions{Type: SchoolTypeLockerRow, Seed: 4})
	if err != nil {
		t.Fatalf("locker-row default: %v", err)
	}
	_, scaledRep, err := BuildSchool(SchoolOptions{
		Type:   SchoolTypeLockerRow,
		Width:  4.20,
		Depth:  1.12,
		Height: 3.90,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("locker-row scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled locker-row height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled locker-row Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildSchoolDeterministic(t *testing.T) {
	opts := SchoolOptions{
		Type:  SchoolTypeClassroomInterior,
		Style: SchoolStyleAbandonedSchool,
		Seed:  42,
	}
	b1, _, err := BuildSchool(opts)
	if err != nil {
		t.Fatalf("first BuildSchool: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildSchool(opts)
	if err != nil {
		t.Fatalf("second BuildSchool: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildSchool output is not byte-for-byte deterministic")
	}
}

func TestBuildSchoolSceneYAMLValidates(t *testing.T) {
	for _, style := range SchoolStyles() {
		_, report, err := BuildSchool(SchoolOptions{
			Type:  SchoolTypeClassroomInterior,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildSchool(%s): %v", style, err)
		}
		raw, err := BuildSchoolSceneYAML("classroom.glb", report)
		if err != nil {
			t.Fatalf("BuildSchoolSceneYAML(%s): %v", style, err)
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

func TestBuildSchoolValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts SchoolOptions
	}{
		{"bad type", SchoolOptions{Type: "gymnasium"}},
		{"bad style", SchoolOptions{Style: "cyber-academy"}},
		{"negative width", SchoolOptions{Width: -1}},
		{"negative depth", SchoolOptions{Depth: -2}},
		{"negative height", SchoolOptions{Height: -3}},
		{"nan width", SchoolOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSchool(tc.opts); err == nil {
				t.Errorf("BuildSchool(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
