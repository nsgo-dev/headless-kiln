package scenefloristry

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildFirestationAllPresets(t *testing.T) {
	types := FirestationTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 firestation presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildFirestation(FirestationOptions{
				Type:  preset,
				Style: FirestationStyleClassicRed,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildFirestation(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildFirestation(%s) returned nil or empty drawables", preset)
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
			if len(rep.Materials) < 3 {
				t.Fatalf("%s: expected >= 3 distinct PBR materials, got %v", preset, rep.Materials)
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

func TestBuildFirestationStylesAndMaterials(t *testing.T) {
	styles := FirestationStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 firestation styles, got %d: %v", len(styles), styles)
	}

	seenRed := make(map[[3]float32]string)
	seenBeacon := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildFirestation(FirestationOptions{
			Type:  FirestationTypeFirehouseBay,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildFirestation(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s firehouse-bay expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "red_enamel":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenRed[key]; dup {
					t.Errorf("style %q shares red_enamel color with %q", style, prev)
				}
				seenRed[key] = style
			case "beacon_emissive":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBeacon[key]; dup {
					t.Errorf("style %q shares beacon_emissive with %q", style, prev)
				}
				seenBeacon[key] = style
			}
		}
	}

	// Spot-check signature materials on key presets.
	_, hydRep, err := BuildFirestation(FirestationOptions{Type: FirestationTypeFireHydrant, Seed: 2})
	if err != nil {
		t.Fatalf("fire-hydrant: %v", err)
	}
	if !slices.Contains(hydRep.Materials, "red_enamel") || !slices.Contains(hydRep.Materials, "polished_brass") || !slices.Contains(hydRep.Materials, "cast_iron") {
		t.Errorf("fire-hydrant missing expected materials: %v", hydRep.Materials)
	}

	_, dispRep, err := BuildFirestation(FirestationOptions{Type: FirestationTypeDispatchConsole, Style: FirestationStyleNightAlert, Seed: 2})
	if err != nil {
		t.Fatalf("dispatch-console: %v", err)
	}
	if !slices.Contains(dispRep.Materials, "screen_emissive") || !slices.Contains(dispRep.Materials, "beacon_emissive") || !dispRep.HasEmissive {
		t.Errorf("dispatch-console missing expected emissive materials: %+v", dispRep)
	}

	// Dimension overrides should scale bounds proportionally while preserving Y=0 grounding.
	_, baseRep, err := BuildFirestation(FirestationOptions{Type: FirestationTypeFirePoleBay, Seed: 4})
	if err != nil {
		t.Fatalf("fire-pole-bay default: %v", err)
	}
	_, scaledRep, err := BuildFirestation(FirestationOptions{
		Type:   FirestationTypeFirePoleBay,
		Width:  5.6,
		Depth:  5.2,
		Height: 7.7,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("fire-pole-bay scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.8 {
		t.Errorf("scaled fire-pole-bay height %.2f expected ~2x base %.2f", scaledRep.Height, baseRep.Height)
	}
	if math.Abs(scaledRep.Bounds.Min[1]) > 1e-4 {
		t.Errorf("scaled fire-pole-bay Bounds.Min.Y = %.6f, want 0", scaledRep.Bounds.Min[1])
	}
}

func TestBuildFirestationDeterministic(t *testing.T) {
	opts := FirestationOptions{
		Type:  FirestationTypeFirehouseBay,
		Style: FirestationStyleNightAlert,
		Seed:  42,
	}
	b1, _, err := BuildFirestation(opts)
	if err != nil {
		t.Fatalf("first BuildFirestation: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildFirestation(opts)
	if err != nil {
		t.Fatalf("second BuildFirestation: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildFirestation/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildFirestationSceneYAML(t *testing.T) {
	for _, style := range FirestationStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildFirestation(FirestationOptions{
				Type:  FirestationTypeFirehouseBay,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildFirestation(%s): %v", style, err)
			}
			raw, err := BuildFirestationSceneYAML(rep, "firehouse_bay.glb")
			if err != nil {
				t.Fatalf("BuildFirestationSceneYAML(%s): %v", style, err)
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

func TestBuildFirestationValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts FirestationOptions
	}{
		{"bad type", FirestationOptions{Type: "firetruck-helicopter"}},
		{"bad style", FirestationOptions{Type: FirestationTypeFireHydrant, Style: "steampunk"}},
		{"negative width", FirestationOptions{Type: FirestationTypeFireHydrant, Width: -1.0}},
		{"negative depth", FirestationOptions{Type: FirestationTypeFireHydrant, Depth: -1.0}},
		{"negative height", FirestationOptions{Type: FirestationTypeFireHydrant, Height: -1.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildFirestation(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := BuildFirestationSceneDoc(FirestationReport{Type: FirestationTypeFireHydrant}, ""); err == nil {
		t.Errorf("expected error for empty scene model path, got nil")
	}
}
