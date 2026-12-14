package scene

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestBuildMallAllPresets(t *testing.T) {
	types := MallTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 mall presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildMall(MallOptions{
				Type:  preset,
				Style: MallStyleModernTerrazzo,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMall(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildMall(%s) returned nil or empty drawables", preset)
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
			glbBytes, expRep, err := ExportGLB(built, nil)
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

func TestBuildMallStylesAndMaterials(t *testing.T) {
	styles := MallStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 mall styles, got %d: %v", len(styles), styles)
	}

	seenTerrazzo := make(map[[3]float32]string)
	seenNeon := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildMall(MallOptions{
			Type:  MallTypeMallConcourse,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildMall(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s mall-concourse expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "terrazzo_stone":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenTerrazzo[key]; dup {
					t.Errorf("style %q shares terrazzo_stone color with %q", style, prev)
				}
				seenTerrazzo[key] = style
			case "neon_sign":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenNeon[key]; dup {
					t.Errorf("style %q shares neon_sign emissive with %q", style, prev)
				}
				seenNeon[key] = style
			}
		}
	}

	// Spot-check key materials per signature preset.
	_, kioskRep, err := BuildMall(MallOptions{Type: MallTypeGlassKiosk, Style: MallStyleRetro80sNeon, Seed: 2})
	if err != nil {
		t.Fatalf("glass-kiosk: %v", err)
	}
	for _, want := range []string{"display_glass", "brass_trim", "neon_sign", "screen_glow"} {
		if !slices.Contains(kioskRep.Materials, want) {
			t.Errorf("glass-kiosk missing expected material %q: %v", want, kioskRep.Materials)
		}
	}

	_, ftnRep, err := BuildMall(MallOptions{Type: MallTypeAtriumFountain, Style: MallStyleLuxuryBrass, Seed: 3})
	if err != nil {
		t.Fatalf("atrium-fountain: %v", err)
	}
	for _, want := range []string{"terrazzo_stone", "brass_trim", "fountain_water", "ornamental_foliage"} {
		if !slices.Contains(ftnRep.Materials, want) {
			t.Errorf("atrium-fountain missing expected material %q: %v", want, ftnRep.Materials)
		}
	}

	_, checkoutRep, err := BuildMall(MallOptions{Type: MallTypeCheckoutLane, Style: MallStyleAbandonedMall, Seed: 4})
	if err != nil {
		t.Fatalf("checkout-lane: %v", err)
	}
	if !checkoutRep.HasEmissive || !slices.Contains(checkoutRep.Materials, "conveyor_rubber") || !slices.Contains(checkoutRep.Materials, "screen_glow") {
		t.Errorf("checkout-lane missing expected conveyor/screen materials: %+v", checkoutRep)
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildMall(MallOptions{Type: MallTypeDirectoryTotem, Seed: 4})
	if err != nil {
		t.Fatalf("directory-totem default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildMall(MallOptions{
		Type:   MallTypeDirectoryTotem,
		Width:  1.9,
		Depth:  1.0,
		Height: 5.1,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("directory-totem scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled directory-totem height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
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

func TestBuildMallDeterministic(t *testing.T) {
	opts := MallOptions{
		Type:  MallTypeMallConcourse,
		Style: MallStyleRetro80sNeon,
		Seed:  42,
	}
	b1, _, err := BuildMall(opts)
	if err != nil {
		t.Fatalf("first BuildMall: %v", err)
	}
	glb1, _, err := ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildMall(opts)
	if err != nil {
		t.Fatalf("second BuildMall: %v", err)
	}
	glb2, _, err := ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildMall/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildMallSceneYAML(t *testing.T) {
	for _, style := range MallStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildMall(MallOptions{
				Type:  MallTypeGlassKiosk,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildMall(%s): %v", style, err)
			}
			raw, err := BuildMallSceneYAML("glass_kiosk.glb", rep)
			if err != nil {
				t.Fatalf("BuildMallSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected mall environment in %s scene", style)
			}
		})
	}
}

func TestBuildMallValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MallOptions
	}{
		{"bad type", MallOptions{Type: "escalator-tower"}},
		{"bad style", MallOptions{Type: MallTypeGlassKiosk, Style: "medieval-stone"}},
		{"negative width", MallOptions{Type: MallTypeGlassKiosk, Width: -1.0}},
		{"negative depth", MallOptions{Type: MallTypeGlassKiosk, Depth: -1.0}},
		{"negative height", MallOptions{Type: MallTypeGlassKiosk, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMall(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
