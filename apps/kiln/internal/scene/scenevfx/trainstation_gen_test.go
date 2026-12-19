package scenevfx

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

func TestBuildTrainstationAllPresets(t *testing.T) {
	types := TrainstationTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 trainstation presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildTrainstation(TrainstationOptions{
				Type:  preset,
				Style: TrainstationStyleGrandCentral,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildTrainstation(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildTrainstation(%s) returned nil or empty drawables", preset)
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

func TestBuildTrainstationStylesAndMaterials(t *testing.T) {
	styles := TrainstationStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 trainstation styles, got %d: %v", len(styles), styles)
	}

	seenIron := make(map[[3]float32]string)
	seenAmber := make(map[[3]float32]string)

	for _, style := range styles {
		built, rep, err := BuildTrainstation(TrainstationOptions{
			Type:  TrainstationTypeStationConcourse,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildTrainstation(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !rep.HasEmissive {
			t.Fatalf("style %s station-concourse expected HasEmissive=true", style)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "cast_iron":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenIron[key]; dup {
					t.Errorf("style %q shares cast_iron color with %q", style, prev)
				}
				seenIron[key] = style
			case "amber_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenAmber[key]; dup {
					t.Errorf("style %q shares amber_glow emissive with %q", style, prev)
				}
				seenAmber[key] = style
			}
		}
	}

	// Spot-check translucent frosted canopy glass on canopy-bay.
	canopyBuilt, canopyRep, err := BuildTrainstation(TrainstationOptions{
		Type:  TrainstationTypeCanopyBay,
		Style: TrainstationStyleVictorianIron,
		Seed:  2,
	})
	if err != nil {
		t.Fatalf("canopy-bay: %v", err)
	}
	for _, want := range []string{"cast_iron", "brushed_brass", "limestone_masonry", "granite_curb", "frosted_glass", "amber_glow"} {
		if !slices.Contains(canopyRep.Materials, want) {
			t.Errorf("canopy-bay missing expected material %q: %v", want, canopyRep.Materials)
		}
	}
	foundGlassBlend := false
	for _, p := range canopyBuilt.Drawables[0].Parts {
		if p.Material.Name == "frosted_glass" && p.Material.AlphaMode == render3d.AlphaBlend && p.Material.BaseColor.W < 1.0 {
			foundGlassBlend = true
		}
	}
	if !foundGlassBlend {
		t.Errorf("canopy-bay expected translucent AlphaBlend frosted_glass material")
	}

	// Spot-check leather suitcases and brass frame on luggage-trolley.
	_, trolleyRep, err := BuildTrainstation(TrainstationOptions{
		Type:  TrainstationTypeLuggageTrolley,
		Style: TrainstationStyleMetroDeco,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("luggage-trolley: %v", err)
	}
	for _, want := range []string{"brushed_brass", "oak_wood", "leather_brown", "leather_crimson"} {
		if !slices.Contains(trolleyRep.Materials, want) {
			t.Errorf("luggage-trolley missing expected material %q: %v", want, trolleyRep.Materials)
		}
	}

	// Spot-check painted red/white signal arms and glowing lenses on signal-semaphore.
	_, sigRep, err := BuildTrainstation(TrainstationOptions{
		Type:  TrainstationTypeSignalSemaphore,
		Style: TrainstationStyleNordicTimber,
		Seed:  4,
	})
	if err != nil {
		t.Fatalf("signal-semaphore: %v", err)
	}
	for _, want := range []string{"cast_iron", "signal_red", "signal_white", "amber_glow", "signal_green_glow"} {
		if !slices.Contains(sigRep.Materials, want) {
			t.Errorf("signal-semaphore missing expected material %q: %v", want, sigRep.Materials)
		}
	}

	// Non-uniform dimension override preserves unit normals and scales height.
	_, baseRep, err := BuildTrainstation(TrainstationOptions{Type: TrainstationTypeDepartureBoard, Seed: 4})
	if err != nil {
		t.Fatalf("departure-board default: %v", err)
	}
	scaledBuilt, scaledRep, err := BuildTrainstation(TrainstationOptions{
		Type:   TrainstationTypeDepartureBoard,
		Width:  4.60,
		Depth:  1.05,
		Height: 5.20,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("departure-board scaled: %v", err)
	}
	if scaledRep.Height < baseRep.Height*1.45 {
		t.Errorf("scaled departure-board height %.2f expected ~1.6x base %.2f", scaledRep.Height, baseRep.Height)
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

func TestBuildTrainstationDeterministic(t *testing.T) {
	opts := TrainstationOptions{
		Type:  TrainstationTypeStationConcourse,
		Style: TrainstationStyleMetroDeco,
		Seed:  42,
	}
	b1, _, err := BuildTrainstation(opts)
	if err != nil {
		t.Fatalf("first BuildTrainstation: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := BuildTrainstation(opts)
	if err != nil {
		t.Fatalf("second BuildTrainstation: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildTrainstation/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildTrainstationSceneYAML(t *testing.T) {
	for _, style := range TrainstationStyles() {
		t.Run(style, func(t *testing.T) {
			_, rep, err := BuildTrainstation(TrainstationOptions{
				Type:  TrainstationTypeDepartureBoard,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildTrainstation(%s): %v", style, err)
			}
			raw, err := BuildTrainstationSceneYAML("departure_board.glb", rep)
			if err != nil {
				t.Fatalf("BuildTrainstationSceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
		})
	}
}

func TestBuildTrainstationValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TrainstationOptions
	}{
		{"unknown type", TrainstationOptions{Type: "helipad"}},
		{"unknown style", TrainstationOptions{Style: "cyberpunk"}},
		{"negative width", TrainstationOptions{Width: -1}},
		{"negative depth", TrainstationOptions{Depth: -0.5}},
		{"negative height", TrainstationOptions{Height: -2}},
		{"nan width", TrainstationOptions{Width: math.NaN()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildTrainstation(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
