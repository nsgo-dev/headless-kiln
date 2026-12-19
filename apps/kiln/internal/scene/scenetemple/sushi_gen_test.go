package scenetemple

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSushiAllPresets(t *testing.T) {
	presets := SushiTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 sushi presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildSushi(SushiOptions{
				Type:  preset,
				Style: SushiStyleEdomaeHinoki,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildSushi(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Errorf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Style != SushiStyleEdomaeHinoki {
				t.Errorf("report.Style = %q, want %q", report.Style, SushiStyleEdomaeHinoki)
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
			if len(report.Materials) < 5 {
				t.Errorf("%s: expected at least 5 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Verify unit normals, finite attributes, matching lengths, emissive and AlphaBlend glass.
			hasEmissive := false
			hasAlphaBlendGlass := false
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
					if part.Material.Name == "showcase_glass" && part.Material.AlphaMode == render3d.AlphaBlend {
						hasAlphaBlendGlass = true
					}
				}
			}
			if !hasEmissive {
				t.Errorf("%s: expected at least one emissive material", preset)
			}
			if preset == SushiTypeNetaShowcase && !hasAlphaBlendGlass {
				t.Errorf("%s: expected showcase_glass with AlphaBlend", preset)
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
			sceneYAML, err := BuildSushiSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildSushiSceneYAML(%s): %v", preset, err)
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
				t.Errorf("%s scene missing sushi sky or fog environment", preset)
			}
		})
	}
}

func TestBuildSushiAllStyles(t *testing.T) {
	styles := SushiStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 sushi styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[[9]int]string)
	for _, style := range styles {
		built, report, err := BuildSushi(SushiOptions{
			Type:  SushiTypeHinokiCounter,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildSushi(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		var hinoki, verm, led [3]int
		var foundHinoki, foundVerm, foundLED bool
		for _, part := range built.Drawables[0].Parts {
			switch part.Material.Name {
			case "hinoki_cypress":
				foundHinoki = true
				hinoki = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "urushi_vermilion":
				foundVerm = true
				verm = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "led_strip_glow":
				foundLED = true
				led = [3]int{
					int(math.Round(float64(part.Material.Emissive.X) * 100)),
					int(math.Round(float64(part.Material.Emissive.Y) * 100)),
					int(math.Round(float64(part.Material.Emissive.Z) * 100)),
				}
			}
		}
		if !foundHinoki || !foundVerm || !foundLED {
			t.Fatalf("style=%s missing expected materials (hinoki=%v verm=%v led=%v)", style, foundHinoki, foundVerm, foundLED)
		}
		key := [9]int{hinoki[0], hinoki[1], hinoki[2], verm[0], verm[1], verm[2], led[0], led[1], led[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("style=%s palette collides with %s: %v", style, prev, key)
		}
		seen[key] = style
	}
}

func TestBuildSushiDeterminismAndDimensions(t *testing.T) {
	opts := SushiOptions{
		Type:   SushiTypeSushiIzakaya,
		Style:  SushiStyleNeonShinjuku,
		Width:  9.8,
		Depth:  7.8,
		Height: 3.6,
		Seed:   42,
	}
	b1, r1, err := BuildSushi(opts)
	if err != nil {
		t.Fatalf("BuildSushi 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, r2, err := BuildSushi(opts)
	if err != nil {
		t.Fatalf("BuildSushi 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("non-deterministic GLB output for identical SushiOptions")
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("non-deterministic stats: %+v vs %+v", r1, r2)
	}
	if math.Abs(r1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled minY = %v, want 0", r1.Bounds.Min[1])
	}

	// Verify a different seed varies procedural geometry.
	bSeedA, _, err := BuildSushi(SushiOptions{Type: SushiTypeSakeBarShelf, Seed: 1})
	if err != nil {
		t.Fatalf("BuildSushi seed 1: %v", err)
	}
	bSeedB, _, err := BuildSushi(SushiOptions{Type: SushiTypeSakeBarShelf, Seed: 99})
	if err != nil {
		t.Fatalf("BuildSushi seed 99: %v", err)
	}
	glbA, _, _ := sceneexportglb.ExportGLB(bSeedA, nil)
	glbB, _, _ := sceneexportglb.ExportGLB(bSeedB, nil)
	if bytes.Equal(glbA, glbB) {
		t.Errorf("expected distinct seeds to vary sake-bar-shelf arrangement")
	}
}

func TestBuildSushiInvalidOptions(t *testing.T) {
	cases := []SushiOptions{
		{Type: "ramen-cart"},
		{Style: "cyber-gold"},
		{Width: -1},
		{Depth: math.NaN()},
		{Height: math.Inf(1)},
	}
	for _, tc := range cases {
		if _, _, err := BuildSushi(tc); err == nil {
			t.Errorf("expected error for invalid options %+v, got nil", tc)
		}
	}
}
