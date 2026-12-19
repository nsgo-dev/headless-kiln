package scenebunkergen

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildBunkerAllPresets(t *testing.T) {
	types := BunkerTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 bunker presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildBunker(BunkerOptions{
				Type:  preset,
				Style: BunkerStyleColdwarOlive,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBunker(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildBunker(%s) returned nil or empty drawables", preset)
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

func TestBuildBunkerStylesAndMaterials(t *testing.T) {
	styles := BunkerStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bunker styles, got %d: %v", len(styles), styles)
	}

	seenPaint := make(map[[3]float32]string)
	seenBeacon := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildBunker(BunkerOptions{
			Type:  BunkerTypeCommandBunker,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildBunker(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s command-bunker expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "olive_paint":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenPaint[key]; dup {
					t.Errorf("style %q shares olive_paint color with %q", style, prev)
				}
				seenPaint[key] = style
			case "alarm_beacon":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBeacon[key]; dup {
					t.Errorf("style %q shares alarm_beacon emissive with %q", style, prev)
				}
				seenBeacon[key] = style
			}
		}
	}

	// Spot-check key materials per signature preset.
	_, doorRep, err := BuildBunker(BunkerOptions{Type: BunkerTypeBlastDoor, Style: BunkerStyleVaultCobalt, Seed: 2})
	if err != nil {
		t.Fatalf("blast-door: %v", err)
	}
	for _, want := range []string{"concrete", "armor_steel", "hazard_yellow", "chrome_steel", "alarm_beacon"} {
		if !slices.Contains(doorRep.Materials, want) {
			t.Errorf("blast-door missing expected material %q: %v", want, doorRep.Materials)
		}
	}

	_, commsRep, err := BuildBunker(BunkerOptions{Type: BunkerTypeCommsConsole, Style: BunkerStyleColdwarOlive, Seed: 3})
	if err != nil {
		t.Fatalf("comms-console: %v", err)
	}
	if !commsRep.HasEmissive || !slices.Contains(commsRep.Materials, "crt_green") || !slices.Contains(commsRep.Materials, "olive_paint") {
		t.Errorf("comms-console missing expected emissive/chassis materials: %+v", commsRep)
	}

	_, hatchRep, err := BuildBunker(BunkerOptions{Type: BunkerTypeAirlockHatch, Style: BunkerStyleRedAlert, Seed: 4})
	if err != nil {
		t.Fatalf("airlock-hatch: %v", err)
	}
	for _, want := range []string{"armored_glass", "armor_steel", "alarm_beacon", "crt_green"} {
		if !slices.Contains(hatchRep.Materials, want) {
			t.Errorf("airlock-hatch missing expected material %q: %v", want, hatchRep.Materials)
		}
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildBunker(BunkerOptions{Type: BunkerTypeGeneratorUnit, Seed: 4})
	if err != nil {
		t.Fatalf("generator-unit default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildBunker(BunkerOptions{
		Type:   BunkerTypeGeneratorUnit,
		Width:  4.2,
		Depth:  2.1,
		Height: 3.9,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("generator-unit scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled generator-unit height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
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

func TestBuildBunkerDeterministic(t *testing.T) {
	opts := BunkerOptions{
		Type:  BunkerTypeCommandBunker,
		Style: BunkerStyleRedAlert,
		Seed:  42,
	}
	b1, _, err := BuildBunker(opts)
	if err != nil {
		t.Fatalf("first BuildBunker: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildBunker(opts)
	if err != nil {
		t.Fatalf("second BuildBunker: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildBunker/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildBunkerSceneYAML(t *testing.T) {
	for _, style := range BunkerStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildBunker(BunkerOptions{
				Type:  BunkerTypeBlastDoor,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildBunker(%s): %v", style, err)
			}
			raw, err := BuildBunkerSceneYAML("blast_door.glb", rep)
			if err != nil {
				t.Fatalf("BuildBunkerSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected bunker environment in %s scene", style)
			}
		})
	}
}

func TestBuildBunkerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts BunkerOptions
	}{
		{"bad type", BunkerOptions{Type: "missile-silo"}},
		{"bad style", BunkerOptions{Type: BunkerTypeBlastDoor, Style: "neon-disco"}},
		{"negative width", BunkerOptions{Type: BunkerTypeBlastDoor, Width: -1.0}},
		{"negative depth", BunkerOptions{Type: BunkerTypeBlastDoor, Depth: -1.0}},
		{"negative height", BunkerOptions{Type: BunkerTypeBlastDoor, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildBunker(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
