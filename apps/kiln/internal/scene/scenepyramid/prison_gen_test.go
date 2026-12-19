package scenepyramid

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildPrisonAllPresets(t *testing.T) {
	types := PrisonTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 prison presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildPrison(PrisonOptions{
				Type:  preset,
				Style: PrisonStyleConcreteModern,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildPrison(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildPrison(%s) returned nil/empty built scene", preset)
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
			if len(rep.Materials) < 2 {
				t.Fatalf("%s: expected >= 2 distinct PBR materials, got %v", preset, rep.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, rep.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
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

func TestBuildPrisonStylesAndMaterials(t *testing.T) {
	styles := PrisonStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 prison styles, got %d: %v", len(styles), styles)
	}

	seenConcrete := make(map[[3]float32]string)
	seenIron := make(map[[3]float32]string)
	seenLamp := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildPrison(PrisonOptions{
			Type:  PrisonTypeCellblockWing,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildPrison(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s cellblock-wing expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "poured_concrete":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenConcrete[key]; dup {
					t.Errorf("style %q shares poured_concrete color with %q", style, prev)
				}
				seenConcrete[key] = style
			case "dark_iron":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenIron[key]; dup {
					t.Errorf("style %q shares dark_iron color with %q", style, prev)
				}
				seenIron[key] = style
			case "lamp_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenLamp[key]; dup {
					t.Errorf("style %q shares lamp_glow emissive with %q", style, prev)
				}
				seenLamp[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, towerRep, err := BuildPrison(PrisonOptions{Type: PrisonTypeGuardTower, Style: PrisonStyleSciFiDetention, Seed: 2})
	if err != nil {
		t.Fatalf("guard-tower: %v", err)
	}
	if !slices.Contains(towerRep.Materials, "poured_concrete") || !slices.Contains(towerRep.Materials, "security_glass") || !slices.Contains(towerRep.Materials, "status_red") || !towerRep.HasEmissive {
		t.Errorf("guard-tower missing expected materials/emissive: %+v", towerRep)
	}

	_, bunkRep, err := BuildPrison(PrisonOptions{Type: PrisonTypeBunkCot, Style: PrisonStyleIronVintage, Seed: 2})
	if err != nil {
		t.Fatalf("bunk-cot: %v", err)
	}
	if !slices.Contains(bunkRep.Materials, "dark_iron") || !slices.Contains(bunkRep.Materials, "drab_mattress") || !slices.Contains(bunkRep.Materials, "folded_blanket") {
		t.Errorf("bunk-cot missing expected materials: %v", bunkRep.Materials)
	}

	_, gateRep, err := BuildPrison(PrisonOptions{Type: PrisonTypeSecurityGate, Style: PrisonStyleRustAbandoned, Seed: 2})
	if err != nil {
		t.Fatalf("security-gate: %v", err)
	}
	if !slices.Contains(gateRep.Materials, "status_red") || !slices.Contains(gateRep.Materials, "status_green") || !slices.Contains(gateRep.Materials, "security_glass") || !gateRep.HasEmissive {
		t.Errorf("security-gate missing expected materials/emissive: %+v", gateRep)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseRep, err := BuildPrison(PrisonOptions{Type: PrisonTypeCellBars, Seed: 4})
	if err != nil {
		t.Fatalf("cell-bars default: %v", err)
	}
	_, scaledRep, err := BuildPrison(PrisonOptions{
		Type:   PrisonTypeCellBars,
		Width:  6.4,
		Depth:  0.96,
		Height: 5.7,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("cell-bars scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled cell-bars height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
}

func TestBuildPrisonDeterministic(t *testing.T) {
	opts := PrisonOptions{
		Type:  PrisonTypeCellblockWing,
		Style: PrisonStyleSciFiDetention,
		Seed:  42,
	}
	b1, _, err := BuildPrison(opts)
	if err != nil {
		t.Fatalf("first BuildPrison: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildPrison(opts)
	if err != nil {
		t.Fatalf("second BuildPrison: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildPrison/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildPrisonSceneYAML(t *testing.T) {
	for _, style := range PrisonStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildPrison(PrisonOptions{
				Type:  PrisonTypeCellBars,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildPrison(%s): %v", style, err)
			}
			raw, err := BuildPrisonSceneYAML(rep, "cell_bars.glb")
			if err != nil {
				t.Fatalf("BuildPrisonSceneYAML(%s): %v", style, err)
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

func TestBuildPrisonValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts PrisonOptions
	}{
		{"bad type", PrisonOptions{Type: "electric-fence"}},
		{"bad style", PrisonOptions{Type: PrisonTypeCellBars, Style: "pastel-pink"}},
		{"negative width", PrisonOptions{Type: PrisonTypeCellBars, Width: -2.0}},
		{"negative depth", PrisonOptions{Type: PrisonTypeCellBars, Depth: -2.0}},
		{"negative height", PrisonOptions{Type: PrisonTypeCellBars, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildPrison(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
