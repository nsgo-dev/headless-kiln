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

func TestBuildDojoAllPresets(t *testing.T) {
	types := DojoTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 dojo presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildDojo(DojoSpec{
				Type:   preset,
				Season: DojoSeasonSpring,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("BuildDojo(%s): %v", preset, err)
			}
			if sc == nil || sc.Built == nil {
				t.Fatalf("BuildDojo(%s) returned nil scene", preset)
			}
			if stats.Type != preset {
				t.Fatalf("stats.Type = %q, want %q", stats.Type, preset)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, stats)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, stats)
			}
			if len(stats.Materials) < 3 {
				t.Fatalf("%s: expected >= 3 distinct PBR materials, got %v", preset, stats.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.4m", preset, stats.Bounds.Max[1])
			}

			// Verify outward unit normals, UVs, and tangents on every part.
			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(stats.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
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
			glbBytes, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || report.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), report)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(stats.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(stats.Materials))
			}
		})
	}
}

func TestBuildDojoSeasonsAndMaterials(t *testing.T) {
	seasons := DojoSeasons()
	if len(seasons) != 4 {
		t.Fatalf("expected 4 dojo seasons, got %d: %v", len(seasons), seasons)
	}

	seenBlossom := make(map[[3]float32]string)
	seenShojiEmit := make(map[[3]float32]string)
	var springTris, winterTris int

	for _, season := range seasons {
		sc, stats, err := BuildDojo(DojoSpec{
			Type:   DojoTypeDojoCourtyard,
			Season: season,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("BuildDojo(season=%s): %v", season, err)
		}
		if stats.Season != season {
			t.Fatalf("stats.Season = %q, want %q", stats.Season, season)
		}
		if !stats.HasEmissive {
			t.Fatalf("season %s dojo-courtyard expected HasEmissive=true", season)
		}
		if season == DojoSeasonSpring {
			springTris = stats.Triangles
		}
		if season == DojoSeasonWinter {
			winterTris = stats.Triangles
			if !slices.Contains(stats.Materials, "snow_cap") {
				t.Errorf("winter dojo-courtyard missing snow_cap material: %v", stats.Materials)
			}
		}

		for _, p := range sc.Built.Drawables[0].Parts {
			switch p.Material.Name {
			case "sakura_blossoms":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenBlossom[key]; dup {
					t.Errorf("season %q shares sakura_blossoms color with %q", season, prev)
				}
				seenBlossom[key] = season
			case "shoji_paper":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenShojiEmit[key]; dup {
					t.Errorf("season %q shares shoji_paper emissive with %q", season, prev)
				}
				seenShojiEmit[key] = season
			}
		}
	}

	if winterTris <= springTris {
		t.Errorf("winter snow-dusted courtyard tris (%d) should exceed spring (%d)", winterTris, springTris)
	}

	// Spot-check key materials per signature preset.
	_, katanaStats, err := BuildDojo(DojoSpec{Type: DojoTypeKatanaStand, Season: DojoSeasonSpring, Seed: 2})
	if err != nil {
		t.Fatalf("katana-stand: %v", err)
	}
	if !slices.Contains(katanaStats.Materials, "forged_steel") || !slices.Contains(katanaStats.Materials, "crimson_lacquer") || !slices.Contains(katanaStats.Materials, "brass_finial") {
		t.Errorf("katana-stand missing expected materials: %v", katanaStats.Materials)
	}

	_, lanternStats, err := BuildDojo(DojoSpec{Type: DojoTypeStoneLantern, Season: DojoSeasonNight, Seed: 2})
	if err != nil {
		t.Fatalf("stone-lantern: %v", err)
	}
	if !slices.Contains(lanternStats.Materials, "carved_granite") || !slices.Contains(lanternStats.Materials, "shoji_paper") || !lanternStats.HasEmissive {
		t.Errorf("stone-lantern missing expected materials/emissive: %+v", lanternStats)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseStats, err := BuildDojo(DojoSpec{Type: DojoTypeDojoHall, Seed: 4})
	if err != nil {
		t.Fatalf("dojo-hall default: %v", err)
	}
	_, scaledStats, err := BuildDojo(DojoSpec{
		Type:   DojoTypeDojoHall,
		Width:  15.2,
		Depth:  12.4,
		Height: 10.8,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("dojo-hall scaled: %v", err)
	}
	if scaledStats.Height < baseStats.Height*1.8 {
		t.Errorf("scaled dojo-hall height %.2f expected ~2x base %.2f", scaledStats.Height, baseStats.Height)
	}
}

func TestBuildDojoDeterministic(t *testing.T) {
	spec := DojoSpec{
		Type:   DojoTypeDojoCourtyard,
		Season: DojoSeasonNight,
		Seed:   42,
	}
	sc1, _, err := BuildDojo(spec)
	if err != nil {
		t.Fatalf("first BuildDojo: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	sc2, _, err := BuildDojo(spec)
	if err != nil {
		t.Fatalf("second BuildDojo: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildDojo/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildDojoSceneYAML(t *testing.T) {
	for _, season := range DojoSeasons() {
		t.Run(season, func(t *testing.T) {
			_, stats, err := BuildDojo(DojoSpec{
				Type:   DojoTypeDojoHall,
				Season: season,
				Seed:   3,
			})
			if err != nil {
				t.Fatalf("BuildDojo(%s): %v", season, err)
			}
			raw, err := BuildDojoSceneYAML("dojo_hall.glb", stats)
			if err != nil {
				t.Fatalf("BuildDojoSceneYAML(%s): %v", season, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", season, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", season, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected atmospheric environment in %s scene", season)
			}
		})
	}
}

func TestBuildDojoValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec DojoSpec
	}{
		{"bad type", DojoSpec{Type: "castle-keep"}},
		{"bad season", DojoSpec{Type: DojoTypeDojoHall, Season: "monsoon"}},
		{"negative width", DojoSpec{Type: DojoTypeDojoHall, Width: -2.0}},
		{"negative depth", DojoSpec{Type: DojoTypeDojoHall, Depth: -2.0}},
		{"negative height", DojoSpec{Type: DojoTypeDojoHall, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildDojo(tc.spec); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
