package scene

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestBuildMarinaAllPresets(t *testing.T) {
	types := MarinaTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 marina presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildMarina(MarinaOptions{
				Type:  preset,
				Style: MarinaStyleNewEnglandCedar,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMarina(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildMarina(%s) returned nil or empty drawables", preset)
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

func TestBuildMarinaStylesAndMaterials(t *testing.T) {
	styles := MarinaStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 marina styles, got %d: %v", len(styles), styles)
	}

	seenHull := make(map[[3]float32]string)
	seenLantern := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildMarina(MarinaOptions{
			Type:  MarinaTypeMarinaCove,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildMarina(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s marina-cove expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "hull_paint":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenHull[key]; dup {
					t.Errorf("style %q shares hull_paint color with %q", style, prev)
				}
				seenHull[key] = style
			case "lantern_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenLantern[key]; dup {
					t.Errorf("style %q shares lantern_glow emissive with %q", style, prev)
				}
				seenLantern[key] = style
			}
		}
	}

	// Spot-check key materials per signature preset.
	_, stallRep, err := BuildMarina(MarinaOptions{Type: MarinaTypeFishStall, Style: MarinaStyleMediterraneanWhite, Seed: 2})
	if err != nil {
		t.Fatalf("fish-stall: %v", err)
	}
	for _, want := range []string{"awning_stripe", "ice_shimmer", "fish_catch", "brass_hardware"} {
		if !slices.Contains(stallRep.Materials, want) {
			t.Errorf("fish-stall missing expected material %q: %v", want, stallRep.Materials)
		}
	}

	_, rackRep, err := BuildMarina(MarinaOptions{Type: MarinaTypeNetRack, Style: MarinaStyleNordicRed, Seed: 3})
	if err != nil {
		t.Fatalf("net-rack: %v", err)
	}
	for _, want := range []string{"rope_fiber", "glass_float", "pier_timber"} {
		if !slices.Contains(rackRep.Materials, want) {
			t.Errorf("net-rack missing expected material %q: %v", want, rackRep.Materials)
		}
	}

	_, fuelRep, err := BuildMarina(MarinaOptions{Type: MarinaTypeFuelDock, Style: MarinaStyleFoggyHarbor, Seed: 4})
	if err != nil {
		t.Fatalf("fuel-dock: %v", err)
	}
	if !fuelRep.HasEmissive || !slices.Contains(fuelRep.Materials, "rubber_fender") || !slices.Contains(fuelRep.Materials, "lantern_glow") {
		t.Errorf("fuel-dock missing expected emissive/hose materials: %+v", fuelRep)
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildMarina(MarinaOptions{Type: MarinaTypeBoathouse, Seed: 4})
	if err != nil {
		t.Fatalf("boathouse default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildMarina(MarinaOptions{
		Type:   MarinaTypeBoathouse,
		Width:  9.6,
		Depth:  11.1,
		Height: 10.4,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("boathouse scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled boathouse height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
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

func TestBuildMarinaDeterministic(t *testing.T) {
	opts := MarinaOptions{
		Type:  MarinaTypeMarinaCove,
		Style: MarinaStyleFoggyHarbor,
		Seed:  42,
	}
	b1, _, err := BuildMarina(opts)
	if err != nil {
		t.Fatalf("first BuildMarina: %v", err)
	}
	glb1, _, err := ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildMarina(opts)
	if err != nil {
		t.Fatalf("second BuildMarina: %v", err)
	}
	glb2, _, err := ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildMarina/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildMarinaSceneYAML(t *testing.T) {
	for _, style := range MarinaStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildMarina(MarinaOptions{
				Type:  MarinaTypeFishingTrawler,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildMarina(%s): %v", style, err)
			}
			raw, err := BuildMarinaSceneYAML("fishing_trawler.glb", rep)
			if err != nil {
				t.Fatalf("BuildMarinaSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected coastal environment in %s scene", style)
			}
		})
	}
}

func TestBuildMarinaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MarinaOptions
	}{
		{"bad type", MarinaOptions{Type: "aircraft-carrier"}},
		{"bad style", MarinaOptions{Type: MarinaTypeWoodenPier, Style: "tropical-neon"}},
		{"negative width", MarinaOptions{Type: MarinaTypeWoodenPier, Width: -1.0}},
		{"negative depth", MarinaOptions{Type: MarinaTypeWoodenPier, Depth: -1.0}},
		{"negative height", MarinaOptions{Type: MarinaTypeWoodenPier, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMarina(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
