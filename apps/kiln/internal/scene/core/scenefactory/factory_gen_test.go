package scenefactory

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildFactoryAllPresets(t *testing.T) {
	types := FactoryTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 factory presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildFactory(FactoryOptions{
				Type:  preset,
				Style: FactoryStyleSafetyYellow,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildFactory(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildFactory(%s) returned nil or empty built scene", preset)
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

func TestBuildFactoryStylesAndMaterials(t *testing.T) {
	styles := FactoryStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 factory styles, got %d: %v", len(styles), styles)
	}

	seenAccent := make(map[[3]float32]string)
	seenBeacon := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildFactory(FactoryOptions{
			Type:  FactoryTypeAssemblyLine,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildFactory(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s assembly-line expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "safety_accent":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenAccent[key]; dup {
					t.Errorf("style %q shares safety_accent color with %q", style, prev)
				}
				seenAccent[key] = style
			case "beacon_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBeacon[key]; dup {
					t.Errorf("style %q shares beacon_glow emissive with %q", style, prev)
				}
				seenBeacon[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, convRep, err := BuildFactory(FactoryOptions{Type: FactoryTypeConveyorBelt, Style: FactoryStyleRoboticsOrange, Seed: 2})
	if err != nil {
		t.Fatalf("conveyor-belt: %v", err)
	}
	for _, want := range []string{"machinery_steel", "safety_accent", "dark_steel", "rubber_belt", "brushed_aluminum", "pallet_wood", "scada_glow", "beacon_glow"} {
		if !slices.Contains(convRep.Materials, want) {
			t.Errorf("conveyor-belt missing material %q: %v", want, convRep.Materials)
		}
	}

	_, boothRep, err := BuildFactory(FactoryOptions{Type: FactoryTypeControlBooth, Style: FactoryStyleCleanroomWhite, Seed: 3})
	if err != nil {
		t.Fatalf("control-booth: %v", err)
	}
	for _, want := range []string{"machinery_steel", "safety_accent", "dark_steel", "brushed_aluminum", "booth_glass", "scada_glow", "beacon_glow"} {
		if !slices.Contains(boothRep.Materials, want) {
			t.Errorf("control-booth missing material %q: %v", want, boothRep.Materials)
		}
	}
	if !boothRep.HasEmissive {
		t.Errorf("control-booth expected HasEmissive=true")
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildFactory(FactoryOptions{Type: FactoryTypeOverheadGantry, Seed: 4})
	if err != nil {
		t.Fatalf("overhead-gantry default: %v", err)
	}
	_, scaledRep, err := BuildFactory(FactoryOptions{
		Type:   FactoryTypeOverheadGantry,
		Width:  17.20,
		Depth:  7.60,
		Height: 12.40,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("overhead-gantry scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled overhead-gantry height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled overhead-gantry Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildFactoryDeterministic(t *testing.T) {
	opts := FactoryOptions{
		Type:  FactoryTypeAssemblyLine,
		Style: FactoryStyleRustFoundry,
		Seed:  42,
	}
	b1, _, err := BuildFactory(opts)
	if err != nil {
		t.Fatalf("first BuildFactory: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}
	b2, _, err := BuildFactory(opts)
	if err != nil {
		t.Fatalf("second BuildFactory: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildFactory output is not byte-for-byte deterministic")
	}
}

func TestBuildFactorySceneYAMLValidates(t *testing.T) {
	for _, style := range FactoryStyles() {
		_, report, err := BuildFactory(FactoryOptions{
			Type:  FactoryTypeRobotArm,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildFactory(%s): %v", style, err)
		}
		raw, err := BuildFactorySceneYAML("robot_arm.glb", report)
		if err != nil {
			t.Fatalf("BuildFactorySceneYAML(%s): %v", style, err)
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

func TestBuildFactoryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts FactoryOptions
	}{
		{"bad type", FactoryOptions{Type: "forklift"}},
		{"bad style", FactoryOptions{Style: "neon-pink"}},
		{"negative width", FactoryOptions{Width: -1}},
		{"negative depth", FactoryOptions{Depth: -2}},
		{"negative height", FactoryOptions{Height: -3}},
		{"nan width", FactoryOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildFactory(tc.opts); err == nil {
				t.Errorf("BuildFactory(%+v): expected error, got nil", tc.opts)
			}
		})
	}
}
