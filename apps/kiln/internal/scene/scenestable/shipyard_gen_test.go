package scenestable

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildShipyardAllPresets(t *testing.T) {
	types := ShipyardTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 shipyard presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildShipyard(ShipyardOptions{
				Type:  preset,
				Style: ShipyardStyleAgeOfSail,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildShipyard(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildShipyard(%s) returned nil or empty drawables", preset)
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

func TestBuildShipyardStylesAndMaterials(t *testing.T) {
	styles := ShipyardStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 shipyard styles, got %d: %v", len(styles), styles)
	}

	seenOak := make(map[[3]float32]string)
	seenEmber := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildShipyard(ShipyardOptions{
			Type:  ShipyardTypeShipyardBay,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildShipyard(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s shipyard-bay expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "seasoned_oak":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenOak[key]; dup {
					t.Errorf("style %q shares seasoned_oak color with %q", style, prev)
				}
				seenOak[key] = style
			case "firebox_ember":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenEmber[key]; dup {
					t.Errorf("style %q shares firebox_ember emissive with %q", style, prev)
				}
				seenEmber[key] = style
			}
		}
	}

	// Spot-check key materials per signature preset.
	_, cauldronRep, err := BuildShipyard(ShipyardOptions{Type: ShipyardTypePitchCauldron, Style: ShipyardStyleVictorianIron, Seed: 2})
	if err != nil {
		t.Fatalf("pitch-cauldron: %v", err)
	}
	if !cauldronRep.HasEmissive {
		t.Errorf("pitch-cauldron expected HasEmissive=true")
	}
	for _, want := range []string{"brick_masonry", "riveted_iron", "molten_pitch", "firebox_ember"} {
		if !slices.Contains(cauldronRep.Materials, want) {
			t.Errorf("pitch-cauldron missing expected material %q: %v", want, cauldronRep.Materials)
		}
	}

	_, loftRep, err := BuildShipyard(ShipyardOptions{Type: ShipyardTypeSailLoftTable, Style: ShipyardStyleNordicTar, Seed: 3})
	if err != nil {
		t.Fatalf("sail-loft-table: %v", err)
	}
	for _, want := range []string{"sail_canvas", "brass_fittings", "seasoned_oak", "hemp_rope"} {
		if !slices.Contains(loftRep.Materials, want) {
			t.Errorf("sail-loft-table missing expected material %q: %v", want, loftRep.Materials)
		}
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildShipyard(ShipyardOptions{Type: ShipyardTypeGantryWinch, Seed: 4})
	if err != nil {
		t.Fatalf("gantry-winch default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildShipyard(ShipyardOptions{
		Type:   ShipyardTypeGantryWinch,
		Width:  6.9,
		Depth:  6.3,
		Height: 12.8,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("gantry-winch scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled gantry-winch height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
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

func TestBuildShipyardDeterministic(t *testing.T) {
	opts := ShipyardOptions{
		Type:  ShipyardTypeShipyardBay,
		Style: ShipyardStyleIndustrialDock,
		Seed:  42,
	}
	b1, _, err := BuildShipyard(opts)
	if err != nil {
		t.Fatalf("first BuildShipyard: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildShipyard(opts)
	if err != nil {
		t.Fatalf("second BuildShipyard: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildShipyard/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildShipyardSceneYAML(t *testing.T) {
	for _, style := range ShipyardStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildShipyard(ShipyardOptions{
				Type:  ShipyardTypeShipRibFrame,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildShipyard(%s): %v", style, err)
			}
			raw, err := BuildShipyardSceneYAML("ship_rib_frame.glb", rep)
			if err != nil {
				t.Fatalf("BuildShipyardSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected shipyard environment in %s scene", style)
			}
		})
	}
}

func TestBuildShipyardValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts ShipyardOptions
	}{
		{"bad type", ShipyardOptions{Type: "submarine-pen"}},
		{"bad style", ShipyardOptions{Type: ShipyardTypeKeelCradle, Style: "neon-dock"}},
		{"negative width", ShipyardOptions{Type: ShipyardTypeKeelCradle, Width: -1.0}},
		{"negative depth", ShipyardOptions{Type: ShipyardTypeKeelCradle, Depth: -1.0}},
		{"negative height", ShipyardOptions{Type: ShipyardTypeKeelCradle, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildShipyard(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
