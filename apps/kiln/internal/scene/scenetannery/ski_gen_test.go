package scenetannery

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSkiAllPresets(t *testing.T) {
	types := SkiTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 ski presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildSki(SkiOptions{
				Type:  preset,
				Style: SkiStyleSwissTimber,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildSki(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildSki(%s) returned nil or empty built scene", preset)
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
			if len(report.Materials) < 4 {
				t.Fatalf("%s: expected >= 4 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, report.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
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

func TestBuildSkiStylesAndMaterials(t *testing.T) {
	styles := SkiStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 ski styles, got %d: %v", len(styles), styles)
	}

	seenEnamel := make(map[[3]float32]string)
	seenEmit := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildSki(SkiOptions{
			Type:  SkiTypeAlpineStation,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildSki(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s alpine-station expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "gondola_enamel":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenEnamel[key]; dup {
					t.Errorf("style %q shares gondola_enamel color with %q", style, prev)
				}
				seenEnamel[key] = style
			case "hearth_emissive":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenEmit[key]; dup {
					t.Errorf("style %q shares hearth_emissive with %q", style, prev)
				}
				seenEmit[key] = style
			}
		}
	}

	// Spot-check signature preset material slots.
	_, gondolaRep, err := BuildSki(SkiOptions{Type: SkiTypeGondolaCabin, Style: SkiStyleSwissTimber, Seed: 2})
	if err != nil {
		t.Fatalf("gondola-cabin: %v", err)
	}
	for _, want := range []string{"gondola_enamel", "tinted_glass", "galvanized_steel", "larch_timber"} {
		if !slices.Contains(gondolaRep.Materials, want) {
			t.Errorf("gondola-cabin missing expected material %q: %v", want, gondolaRep.Materials)
		}
	}

	_, hearthRep, err := BuildSki(SkiOptions{Type: SkiTypeChaletHearth, Style: SkiStyleNightPowder, Seed: 2})
	if err != nil {
		t.Fatalf("chalet-hearth: %v", err)
	}
	if !hearthRep.HasEmissive || !slices.Contains(hearthRep.Materials, "hearth_emissive") {
		t.Errorf("chalet-hearth expected glowing hearth_emissive slot: %+v", hearthRep)
	}

	_, signRep, err := BuildSki(SkiOptions{Type: SkiTypeTrailSignpost, Style: SkiStyleRetro80s, Seed: 3})
	if err != nil {
		t.Fatalf("trail-signpost: %v", err)
	}
	for _, want := range []string{"trail_green", "trail_blue", "dark_iron", "safety_yellow"} {
		if !slices.Contains(signRep.Materials, want) {
			t.Errorf("trail-signpost missing expected material %q: %v", want, signRep.Materials)
		}
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildSki(SkiOptions{Type: SkiTypeLiftTower, Seed: 4})
	if err != nil {
		t.Fatalf("lift-tower default: %v", err)
	}
	_, scaledRep, err := BuildSki(SkiOptions{
		Type:   SkiTypeLiftTower,
		Width:  8.40,
		Depth:  5.20,
		Height: 15.20,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("lift-tower scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled lift-tower height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
}

func TestBuildSkiDeterministic(t *testing.T) {
	opts := SkiOptions{
		Type:  SkiTypeAlpineStation,
		Style: SkiStyleNightPowder,
		Seed:  42,
	}
	builtA, repA, err := BuildSki(opts)
	if err != nil {
		t.Fatalf("first BuildSki: %v", err)
	}
	builtB, repB, err := BuildSki(opts)
	if err != nil {
		t.Fatalf("second BuildSki: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bounds != repB.Bounds {
		t.Fatalf("non-deterministic reports: %+v vs %+v", repA, repB)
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
		t.Fatalf("GLB outputs differ across identical BuildSki calls (%d vs %d bytes)", len(glbA), len(glbB))
	}
}

func TestBuildSkiSceneDocAndYAML(t *testing.T) {
	for _, style := range SkiStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildSki(SkiOptions{
				Type:  SkiTypeTimberDeck,
				Style: style,
				Seed:  9,
			})
			if err != nil {
				t.Fatalf("BuildSki: %v", err)
			}
			doc := BuildSkiSceneDoc("deck.glb", rep)
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			raw, err := BuildSkiSceneYAML("deck.glb", rep)
			if err != nil {
				t.Fatalf("BuildSkiSceneYAML(%s): %v", style, err)
			}
			parsed, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("re-validate(%s): %v", style, err)
			}
		})
	}
}

func TestBuildSkiValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts SkiOptions
	}{
		{"unknown type", SkiOptions{Type: "ice-rink"}},
		{"unknown style", SkiOptions{Style: "tropical-beach"}},
		{"negative width", SkiOptions{Width: -1}},
		{"nan depth", SkiOptions{Depth: math.NaN()}},
		{"inf height", SkiOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSki(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
