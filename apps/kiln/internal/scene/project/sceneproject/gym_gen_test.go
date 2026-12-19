package sceneproject

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildGymAllPresets(t *testing.T) {
	types := GymTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 gym presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildGym(GymOptions{
				Type:  preset,
				Style: GymStyleOldschoolBoxing,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildGym(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildGym(%s) returned nil or empty built scene", preset)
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
			glbBytes, expReport, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || expReport.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), expReport)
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

func TestBuildGymStylesAndMaterials(t *testing.T) {
	styles := GymStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 gym styles, got %d: %v", len(styles), styles)
	}

	seenCanvas := make(map[[3]float32]string)
	seenEmit := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildGym(GymOptions{
			Type:  GymTypeFitnessStudio,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildGym(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s fitness-studio expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "ring_canvas":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenCanvas[key]; dup {
					t.Errorf("style %q shares ring_canvas color with %q", style, prev)
				}
				seenCanvas[key] = style
			case "console_emissive":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenEmit[key]; dup {
					t.Errorf("style %q shares console_emissive with %q", style, prev)
				}
				seenEmit[key] = style
			}
		}
	}

	// Spot-check signature preset material slots.
	_, ringRep, err := BuildGym(GymOptions{Type: GymTypeBoxingRing, Style: GymStyleOldschoolBoxing, Seed: 2})
	if err != nil {
		t.Fatalf("boxing-ring: %v", err)
	}
	for _, want := range []string{"ring_canvas", "stitched_leather", "ring_rope", "painted_steel"} {
		if !slices.Contains(ringRep.Materials, want) {
			t.Errorf("boxing-ring missing expected material %q: %v", want, ringRep.Materials)
		}
	}

	_, tmRep, err := BuildGym(GymOptions{Type: GymTypeTreadmill, Style: GymStyleNeonCrossfit, Seed: 2})
	if err != nil {
		t.Fatalf("treadmill: %v", err)
	}
	if !tmRep.HasEmissive || !slices.Contains(tmRep.Materials, "console_emissive") {
		t.Errorf("treadmill expected emissive console display: %+v", tmRep)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildGym(GymOptions{Type: GymTypeSquatRack, Seed: 4})
	if err != nil {
		t.Fatalf("squat-rack default: %v", err)
	}
	_, scaledRep, err := BuildGym(GymOptions{
		Type:   GymTypeSquatRack,
		Width:  3.30,
		Depth:  3.10,
		Height: 4.56,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("squat-rack scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled squat-rack height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
}

func TestBuildGymDeterministic(t *testing.T) {
	opts := GymOptions{
		Type:  GymTypeFitnessStudio,
		Style: GymStyleNeonCrossfit,
		Seed:  42,
	}
	b1, _, err := BuildGym(opts)
	if err != nil {
		t.Fatalf("first BuildGym: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildGym(opts)
	if err != nil {
		t.Fatalf("second BuildGym: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildGym/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildGymSceneYAML(t *testing.T) {
	for _, style := range GymStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildGym(GymOptions{
				Type:  GymTypeBoxingRing,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildGym(%s): %v", style, err)
			}
			raw, err := BuildGymSceneYAML("boxing_ring.glb", report)
			if err != nil {
				t.Fatalf("BuildGymSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected atmospheric environment in %s scene", style)
			}
		})
	}
}

func TestBuildGymValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts GymOptions
	}{
		{"bad type", GymOptions{Type: "sauna-room"}},
		{"bad style", GymOptions{Type: GymTypeBoxingRing, Style: "pastel-spa"}},
		{"negative width", GymOptions{Type: GymTypeBoxingRing, Width: -2.0}},
		{"negative depth", GymOptions{Type: GymTypeBoxingRing, Depth: -2.0}},
		{"negative height", GymOptions{Type: GymTypeBoxingRing, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildGym(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
