package scenebookstoregen

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildBookstoreAllPresets(t *testing.T) {
	types := BookstoreTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 bookstore presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildBookstore(BookstoreOptions{
				Type:  preset,
				Style: BookstoreStyleLondonWalnut,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBookstore(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildBookstore(%s) returned nil or empty drawables", preset)
			}
			if rep.Type != preset {
				t.Fatalf("rep.Type = %q, want %q", rep.Type, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, rep)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, rep)
			}
			if len(rep.Materials) < 4 {
				t.Fatalf("%s: expected >= 4 distinct PBR materials, got %v", preset, rep.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, rep.Bounds.Max[1])
			}

			// Verify outward unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(rep.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(rep.Materials))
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
			glbBytes, expRep, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || expRep.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), expRep)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(rep.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(rep.Materials))
			}
		})
	}
}

func TestBuildBookstoreStylesAndMaterials(t *testing.T) {
	styles := BookstoreStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bookstore styles, got %d: %v", len(styles), styles)
	}

	seenWood := make(map[[3]float32]string)
	seenLamp := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildBookstore(BookstoreOptions{
			Type:  BookstoreTypeCozyBookshop,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildBookstore(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s cozy-bookshop expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "walnut_wood":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWood[key]; dup {
					t.Errorf("style %q shares walnut_wood color with %q", style, prev)
				}
				seenWood[key] = style
			case "lamp_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenLamp[key]; dup {
					t.Errorf("style %q shares lamp_glow emissive with %q", style, prev)
				}
				seenLamp[key] = style
			}
		}
	}

	// Spot-check translucent glass on espresso-bar and antique-curio.
	espBuilt, espRep, err := BuildBookstore(BookstoreOptions{Type: BookstoreTypeEspressoBar, Style: BookstoreStyleParisianCream, Seed: 2})
	if err != nil {
		t.Fatalf("espresso-bar: %v", err)
	}
	for _, want := range []string{"walnut_wood", "polished_brass", "chrome_steel", "marble_counter", "ceramic_cream", "cabinet_glass", "lamp_glow"} {
		if !slices.Contains(espRep.Materials, want) {
			t.Errorf("espresso-bar missing expected material %q: %v", want, espRep.Materials)
		}
	}
	foundGlassBlend := false
	for _, p := range espBuilt.Drawables[0].Parts {
		if p.Material.Name == "cabinet_glass" && p.Material.AlphaMode == render3d.AlphaBlend && p.Material.BaseColor.W < 1.0 {
			foundGlassBlend = true
		}
	}
	if !foundGlassBlend {
		t.Errorf("espresso-bar expected translucent AlphaBlend cabinet_glass material")
	}

	_, nookRep, err := BuildBookstore(BookstoreOptions{Type: BookstoreTypeReadingNook, Style: BookstoreStyleMidnightCafe, Seed: 3})
	if err != nil {
		t.Fatalf("reading-nook: %v", err)
	}
	for _, want := range []string{"stitched_leather", "walnut_wood", "polished_brass", "lamp_glow"} {
		if !slices.Contains(nookRep.Materials, want) {
			t.Errorf("reading-nook missing expected material %q: %v", want, nookRep.Materials)
		}
	}

	_, curioRep, err := BuildBookstore(BookstoreOptions{Type: BookstoreTypeAntiqueCurio, Style: BookstoreStyleNordicBirch, Seed: 4})
	if err != nil {
		t.Fatalf("antique-curio: %v", err)
	}
	for _, want := range []string{"walnut_wood", "polished_brass", "cabinet_glass", "ceramic_cream"} {
		if !slices.Contains(curioRep.Materials, want) {
			t.Errorf("antique-curio missing expected material %q: %v", want, curioRep.Materials)
		}
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildBookstore(BookstoreOptions{Type: BookstoreTypeLadderShelving, Seed: 4})
	if err != nil {
		t.Fatalf("ladder-shelving default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildBookstore(BookstoreOptions{
		Type:   BookstoreTypeLadderShelving,
		Width:  4.20,
		Depth:  1.10,
		Height: 5.80,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("ladder-shelving scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.75 {
		t.Errorf("scaled ladder-shelving height %.2f expected ~1.9x base %.2f", scaledRep.Height, baseRep.Height)
	}
	for _, p := range scaledBuilt.Drawables[0].Parts {
		for _, n := range p.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("non-uniform scaled normal not unit length: %.6f", nLen)
			}
		}
	}
}

func TestBuildBookstoreDeterministic(t *testing.T) {
	opts := BookstoreOptions{
		Type:  BookstoreTypeCozyBookshop,
		Style: BookstoreStyleMidnightCafe,
		Seed:  42,
	}
	b1, _, err := BuildBookstore(opts)
	if err != nil {
		t.Fatalf("first BuildBookstore: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildBookstore(opts)
	if err != nil {
		t.Fatalf("second BuildBookstore: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildBookstore/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildBookstoreSceneYAML(t *testing.T) {
	for _, style := range BookstoreStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildBookstore(BookstoreOptions{
				Type:  BookstoreTypeBookIsland,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildBookstore(%s): %v", style, err)
			}
			raw, err := BuildBookstoreSceneYAML("book_island.glb", rep)
			if err != nil {
				t.Fatalf("BuildBookstoreSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected bookstore environment in %s scene", style)
			}
		})
	}
}

func TestBuildBookstoreValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts BookstoreOptions
	}{
		{"bad type", BookstoreOptions{Type: "supermarket"}},
		{"bad style", BookstoreOptions{Type: BookstoreTypeBookIsland, Style: "neon-punk"}},
		{"negative width", BookstoreOptions{Type: BookstoreTypeBookIsland, Width: -1.0}},
		{"negative depth", BookstoreOptions{Type: BookstoreTypeBookIsland, Depth: -1.0}},
		{"negative height", BookstoreOptions{Type: BookstoreTypeBookIsland, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildBookstore(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
