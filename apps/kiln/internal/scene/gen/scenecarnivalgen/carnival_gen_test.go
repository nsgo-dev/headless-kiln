package scenecarnivalgen

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCarnivalAllPresets(t *testing.T) {
	types := CarnivalTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 carnival presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			sc, report, err := BuildCarnival(CarnivalOptions{
				Type:  preset,
				Style: CarnivalStyleClassicRed,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildCarnival(%s): %v", preset, err)
			}
			if sc == nil || sc.Built == nil {
				t.Fatalf("BuildCarnival(%s) returned nil scene", preset)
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
			if !report.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true for carnival marquee/festoon lighting", preset)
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

			// Verify outward unit normals, UVs, and tangents on every part.
			parts := sc.Built.Drawables[0].Parts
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
			glbBytes, glbRep, err := sceneexportglb.ExportGLB(sc.Built, nil)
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

func TestBuildCarnivalStylesAndMaterials(t *testing.T) {
	styles := CarnivalStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 carnival styles, got %d: %v", len(styles), styles)
	}

	seenCanvas := make(map[[3]float32]string)
	seenWood := make(map[[3]float32]string)
	seenBulbs := make(map[[3]float32]string)

	for _, style := range styles {
		sc, report, err := BuildCarnival(CarnivalOptions{
			Type:  CarnivalTypeFairgroundPlaza,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildCarnival(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s fairground-plaza expected HasEmissive=true", style)
		}

		for _, p := range sc.Built.Drawables[0].Parts {
			switch p.Material.Name {
			case "canvas_primary":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenCanvas[key]; dup {
					t.Errorf("style %q shares canvas_primary color with %q", style, prev)
				}
				seenCanvas[key] = style
			case "painted_wood":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWood[key]; dup {
					t.Errorf("style %q shares painted_wood color with %q", style, prev)
				}
				seenWood[key] = style
			case "marquee_bulb_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBulbs[key]; dup {
					t.Errorf("style %q shares marquee_bulb_glow emissive with %q", style, prev)
				}
				seenBulbs[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, carouselRep, err := BuildCarnival(CarnivalOptions{Type: CarnivalTypeCarousel, Style: CarnivalStyleClassicRed, Seed: 2})
	if err != nil {
		t.Fatalf("carousel: %v", err)
	}
	if !slices.Contains(carouselRep.Materials, "canvas_primary") || !slices.Contains(carouselRep.Materials, "polished_brass") || !slices.Contains(carouselRep.Materials, "marquee_bulb_glow") {
		t.Errorf("carousel missing expected materials: %v", carouselRep.Materials)
	}

	_, ferrisRep, err := BuildCarnival(CarnivalOptions{Type: CarnivalTypeFerrisWheel, Style: CarnivalStyleNeonNight, Seed: 2})
	if err != nil {
		t.Fatalf("ferris-wheel: %v", err)
	}
	if !slices.Contains(ferrisRep.Materials, "painted_steel") || !slices.Contains(ferrisRep.Materials, "marquee_bulb_glow") {
		t.Errorf("ferris-wheel missing expected materials: %v", ferrisRep.Materials)
	}

	_, popcornRep, err := BuildCarnival(CarnivalOptions{Type: CarnivalTypePopcornCart, Style: CarnivalStylePastelSummer, Seed: 2})
	if err != nil {
		t.Fatalf("popcorn-cart: %v", err)
	}
	if !slices.Contains(popcornRep.Materials, "clear_glass") || !slices.Contains(popcornRep.Materials, "polished_brass") {
		t.Errorf("popcorn-cart missing expected materials: %v", popcornRep.Materials)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildCarnival(CarnivalOptions{Type: CarnivalTypeTicketBooth, Seed: 4})
	if err != nil {
		t.Fatalf("ticket-booth default: %v", err)
	}
	_, scaledRep, err := BuildCarnival(CarnivalOptions{
		Type:   CarnivalTypeTicketBooth,
		Width:  4.2,
		Depth:  3.9,
		Height: 6.3,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("ticket-booth scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled ticket-booth height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
}

func TestBuildCarnivalDeterministic(t *testing.T) {
	opts := CarnivalOptions{
		Type:  CarnivalTypeFairgroundPlaza,
		Style: CarnivalStyleNeonNight,
		Seed:  42,
	}
	sc1, _, err := BuildCarnival(opts)
	if err != nil {
		t.Fatalf("first BuildCarnival: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	sc2, _, err := BuildCarnival(opts)
	if err != nil {
		t.Fatalf("second BuildCarnival: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCarnival/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildCarnivalSceneYAML(t *testing.T) {
	for _, style := range CarnivalStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildCarnival(CarnivalOptions{
				Type:  CarnivalTypeCarousel,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildCarnival(%s): %v", style, err)
			}
			raw, err := BuildCarnivalSceneYAML("carousel.glb", report)
			if err != nil {
				t.Fatalf("BuildCarnivalSceneYAML(%s): %v", style, err)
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

func TestBuildCarnivalValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CarnivalOptions
	}{
		{"bad type", CarnivalOptions{Type: "roller-coaster"}},
		{"bad style", CarnivalOptions{Type: CarnivalTypeCarousel, Style: "steampunk"}},
		{"negative width", CarnivalOptions{Type: CarnivalTypeCarousel, Width: -2.0}},
		{"negative depth", CarnivalOptions{Type: CarnivalTypeCarousel, Depth: -2.0}},
		{"negative height", CarnivalOptions{Type: CarnivalTypeCarousel, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCarnival(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
