package sceneobject

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildStadiumAllPresets(t *testing.T) {
	presets := StadiumTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 stadium presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildStadium(StadiumSpec{
				Type:    preset,
				Palette: StadiumPaletteClassic,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("BuildStadium(%s): %v", preset, err)
			}
			if stats.Type != preset {
				t.Errorf("stats.Type = %q, want %q", stats.Type, preset)
			}
			if stats.Palette != StadiumPaletteClassic {
				t.Errorf("stats.Palette = %q, want %q", stats.Palette, StadiumPaletteClassic)
			}
			if stats.Tiers != DefaultStadiumTiers {
				t.Errorf("stats.Tiers = %d, want %d", stats.Tiers, DefaultStadiumTiers)
			}
			if stats.Vertices < 24 || stats.Triangles < 12 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", preset, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs {
				t.Errorf("%s: expected HasUVs=true", preset)
			}
			if !stats.HasTangents {
				t.Errorf("%s: expected HasTangents=true", preset)
			}
			if len(stats.Materials) < 4 {
				t.Errorf("%s: expected at least 4 distinct PBR materials, got %v", preset, stats.Materials)
			}

			// Verify outward unit normals, finite attributes, and matching attribute lengths.
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s is empty", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", preset, part.Material.Name)
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", preset, part.Material.Name, l)
						}
					}
				}
			}

			// Verify flush y = 0 grounding.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 1.0 {
				t.Errorf("%s maxY = %v, want > 1.0", preset, stats.Bounds.Max[1])
			}

			// Export GLB and verify gltf.Load round-trip.
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", preset)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", preset, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty meshes", preset)
			}

			// Build and validate companion NSGo Game v4 .scene.yaml.
			sceneYAML, err := BuildStadiumSceneYAML(preset+".glb", stats)
			if err != nil {
				t.Fatalf("BuildStadiumSceneYAML(%s): %v", preset, err)
			}
			parsed, err := sceneformat.ParseWith(sceneYAML, sceneformat.ParseOptions{File: preset + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", preset, err)
			}
			if parsed.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version = %d, want %d", preset, parsed.Version, sceneformat.CurrentVersion)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", preset, err)
			}
			if parsed.Environment == nil || parsed.Environment.Sky == nil {
				t.Errorf("%s scene missing sky environment", preset)
			}
		})
	}
}

func TestBuildStadiumAllPalettes(t *testing.T) {
	palettes := StadiumPalettes()
	if len(palettes) != 4 {
		t.Fatalf("expected 4 stadium palettes, got %d: %v", len(palettes), palettes)
	}

	seen := make(map[[9]int]string)
	emissiveByPalette := make(map[string]float64)
	for _, pal := range palettes {
		sc, stats, err := BuildStadium(StadiumSpec{
			Type:    StadiumTypeScoreboard,
			Palette: pal,
			Seed:    3,
		})
		if err != nil {
			t.Fatalf("BuildStadium(palette=%s): %v", pal, err)
		}
		if stats.Palette != pal {
			t.Fatalf("stats.Palette = %q, want %q", stats.Palette, pal)
		}
		var pri, sec, led [3]int
		var foundPri, foundSec, foundLed bool
		for _, part := range sc.Built.Drawables[0].Parts {
			switch part.Material.Name {
			case "seat_primary":
				foundPri = true
				pri = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "seat_secondary":
				foundSec = true
				sec = [3]int{
					int(math.Round(float64(part.Material.BaseColor.X) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Y) * 100)),
					int(math.Round(float64(part.Material.BaseColor.Z) * 100)),
				}
			case "led_scoreboard":
				foundLed = true
				e := part.Material.Emissive
				led = [3]int{
					int(math.Round(float64(e.X) * 100)),
					int(math.Round(float64(e.Y) * 100)),
					int(math.Round(float64(e.Z) * 100)),
				}
				emissiveByPalette[pal] = math.Sqrt(float64(e.X*e.X + e.Y*e.Y + e.Z*e.Z))
			}
		}
		if !foundPri || !foundSec || !foundLed {
			t.Fatalf("palette=%s missing seat or LED materials", pal)
		}
		key := [9]int{pri[0], pri[1], pri[2], sec[0], sec[1], sec[2], led[0], led[1], led[2]}
		if prev, dup := seen[key]; dup {
			t.Errorf("palette=%s collides with %s: %v", pal, prev, key)
		}
		seen[key] = pal
	}
	if emissiveByPalette[StadiumPaletteNightNeon] <= emissiveByPalette[StadiumPaletteRetro] {
		t.Errorf("expected night-neon emissive (%v) > retro emissive (%v)",
			emissiveByPalette[StadiumPaletteNightNeon], emissiveByPalette[StadiumPaletteRetro])
	}
}

func TestBuildStadiumTiersVariation(t *testing.T) {
	for _, preset := range []string{StadiumTypeBleachers, StadiumTypeMiniStadium} {
		t.Run(preset, func(t *testing.T) {
			scLow, stLow, err := BuildStadium(StadiumSpec{
				Type:          preset,
				Palette:       StadiumPaletteChampionship,
				Tiers:         2,
				TiersExplicit: true,
				Seed:          5,
			})
			if err != nil {
				t.Fatalf("BuildStadium(%s tiers=2): %v", preset, err)
			}
			scHigh, stHigh, err := BuildStadium(StadiumSpec{
				Type:          preset,
				Palette:       StadiumPaletteChampionship,
				Tiers:         10,
				TiersExplicit: true,
				Seed:          5,
			})
			if err != nil {
				t.Fatalf("BuildStadium(%s tiers=10): %v", preset, err)
			}
			if stLow.Tiers != 2 || stHigh.Tiers != 10 {
				t.Fatalf("unexpected tiers: low=%d high=%d", stLow.Tiers, stHigh.Tiers)
			}
			if stHigh.Triangles <= stLow.Triangles {
				t.Errorf("%s: expected 10 tiers (%d tris) > 2 tiers (%d tris)", preset, stHigh.Triangles, stLow.Triangles)
			}
			glbLow, _, err := sceneexportglb.ExportGLB(scLow.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB low: %v", err)
			}
			glbHigh, _, err := sceneexportglb.ExportGLB(scHigh.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB high: %v", err)
			}
			if bytes.Equal(glbLow, glbHigh) {
				t.Errorf("%s: expected tiers 2 and 10 to produce distinct GLB output", preset)
			}
		})
	}
}

func TestBuildStadiumDeterminismAndDimensions(t *testing.T) {
	spec := StadiumSpec{
		Type:          StadiumTypeMiniStadium,
		Palette:       StadiumPaletteNightNeon,
		Tiers:         6,
		TiersExplicit: true,
		Width:         26.0,
		Depth:         18.0,
		Height:        10.0,
		Seed:          42,
	}
	sc1, st1, err := BuildStadium(spec)
	if err != nil {
		t.Fatalf("BuildStadium 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	sc2, _, err := BuildStadium(spec)
	if err != nil {
		t.Fatalf("BuildStadium 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildStadium/ExportGLB is not deterministic for identical spec")
	}

	if math.Abs(st1.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled mini-stadium minY = %v, want 0", st1.Bounds.Min[1])
	}
	for _, wantMat := range []string{"turf_grass", "turf_light", "chalk_white", "painted_steel", "galvanized_truss", "seat_primary", "led_scoreboard", "floodlight_emitter"} {
		if !slices.Contains(st1.Materials, wantMat) {
			t.Errorf("mini-stadium missing expected material %q in %v", wantMat, st1.Materials)
		}
	}

	// Verify trophy-podium includes gold/silver/bronze materials.
	_, stPod, err := BuildStadium(StadiumSpec{Type: StadiumTypeTrophyPodium, Seed: 1})
	if err != nil {
		t.Fatalf("BuildStadium(trophy-podium): %v", err)
	}
	for _, wantMat := range []string{"gold_trophy", "silver_accent", "bronze_accent"} {
		if !slices.Contains(stPod.Materials, wantMat) {
			t.Errorf("trophy-podium missing expected material %q in %v", wantMat, stPod.Materials)
		}
	}

	// Different seed should vary geometry.
	spec2 := spec
	spec2.Seed = 99
	sc3, _, err := BuildStadium(spec2)
	if err != nil {
		t.Fatalf("BuildStadium seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("expected different seeds to produce distinct GLB output")
	}
}

func TestBuildStadiumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec StadiumSpec
	}{
		{"unknown type", StadiumSpec{Type: "tennis-net"}},
		{"unknown palette", StadiumSpec{Palette: "sepia"}},
		{"tiers zero explicit", StadiumSpec{Tiers: 0, TiersExplicit: true}},
		{"tiers too low", StadiumSpec{Tiers: 1, TiersExplicit: true}},
		{"tiers too high", StadiumSpec{Tiers: 13, TiersExplicit: true}},
		{"negative width", StadiumSpec{Width: -1}},
		{"negative depth", StadiumSpec{Depth: -2}},
		{"negative height", StadiumSpec{Height: -3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildStadium(tc.spec); err == nil {
				t.Errorf("expected error for %s (%+v), got nil", tc.name, tc.spec)
			}
		})
	}
}
