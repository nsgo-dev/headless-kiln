package scenetemple

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSwampAllPresets(t *testing.T) {
	types := SwampTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 swamp presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildSwamp(SwampSpec{
				Type: preset,
				Mood: SwampMoodMurky,
				Seed: 7,
			})
			if err != nil {
				t.Fatalf("BuildSwamp(%s): %v", preset, err)
			}
			if sc == nil || sc.Built == nil {
				t.Fatalf("BuildSwamp(%s) returned nil scene", preset)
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
			if stats.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, stats.Bounds.Max[1])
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

func TestBuildSwampMoodsAndMoss(t *testing.T) {
	moods := SwampMoods()
	if len(moods) != 4 {
		t.Fatalf("expected 4 swamp moods, got %d: %v", len(moods), moods)
	}

	seenWater := make(map[[3]float32]string)
	seenBiolum := make(map[[3]float32]string)
	for _, mood := range moods {
		sc, stats, err := BuildSwamp(SwampSpec{
			Type: SwampTypeBayouDiorama,
			Mood: mood,
			Seed: 5,
		})
		if err != nil {
			t.Fatalf("BuildSwamp(mood=%s): %v", mood, err)
		}
		if stats.Mood != mood {
			t.Fatalf("stats.Mood = %q, want %q", stats.Mood, mood)
		}
		if !stats.HasEmissive {
			t.Fatalf("mood %s bayou-diorama expected HasEmissive=true", mood)
		}
		for _, p := range sc.Built.Drawables[0].Parts {
			switch p.Material.Name {
			case "bog_water":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWater[key]; dup {
					t.Errorf("mood %q shares bog_water color with %q", mood, prev)
				}
				seenWater[key] = mood
			case "biolum_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenBiolum[key]; dup {
					t.Errorf("mood %q shares biolum_glow emissive with %q", mood, prev)
				}
				seenBiolum[key] = mood
			}
		}
	}

	// Higher moss density should produce more triangles than moss=0.
	for _, preset := range []string{
		SwampTypeCypressTree,
		SwampTypeStiltShack,
		SwampTypeBoardwalk,
		SwampTypeMossyLog,
		SwampTypeBogRuin,
	} {
		_, sparse, err := BuildSwamp(SwampSpec{Type: preset, Moss: 0.0, MossExplicit: true, Seed: 9})
		if err != nil {
			t.Fatalf("%s moss=0: %v", preset, err)
		}
		_, dense, err := BuildSwamp(SwampSpec{Type: preset, Moss: 1.0, MossExplicit: true, Seed: 9})
		if err != nil {
			t.Fatalf("%s moss=1: %v", preset, err)
		}
		if dense.Triangles <= sparse.Triangles {
			t.Errorf("%s moss=1 tris (%d) should exceed moss=0 tris (%d)", preset, dense.Triangles, sparse.Triangles)
		}
	}

	// Glow mushroom should contain biolum_glow; stilt-shack should contain lantern_glow and bog_water.
	_, mushStats, err := BuildSwamp(SwampSpec{Type: SwampTypeGlowMushroom, Mood: SwampMoodBiolum, Seed: 2})
	if err != nil {
		t.Fatalf("glow-mushroom: %v", err)
	}
	if !slices.Contains(mushStats.Materials, "biolum_glow") || !mushStats.HasEmissive {
		t.Errorf("glow-mushroom missing biolum_glow: %+v", mushStats)
	}

	_, shackStats, err := BuildSwamp(SwampSpec{Type: SwampTypeStiltShack, Mood: SwampMoodMurky, Seed: 2})
	if err != nil {
		t.Fatalf("stilt-shack: %v", err)
	}
	if !slices.Contains(shackStats.Materials, "lantern_glow") || !slices.Contains(shackStats.Materials, "bog_water") {
		t.Errorf("stilt-shack missing expected materials: %v", shackStats.Materials)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseStats, err := BuildSwamp(SwampSpec{Type: SwampTypeBogRuin, Seed: 4})
	if err != nil {
		t.Fatalf("bog-ruin default: %v", err)
	}
	_, scaledStats, err := BuildSwamp(SwampSpec{
		Type:   SwampTypeBogRuin,
		Width:  7.2,
		Depth:  6.0,
		Height: 8.4,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("bog-ruin scaled: %v", err)
	}
	if scaledStats.Height < baseStats.Height*1.8 {
		t.Errorf("scaled bog-ruin height %.2f expected ~2x base %.2f", scaledStats.Height, baseStats.Height)
	}
}

func TestBuildSwampDeterministic(t *testing.T) {
	spec := SwampSpec{
		Type:         SwampTypeBayouDiorama,
		Mood:         SwampMoodToxic,
		Moss:         0.85,
		MossExplicit: true,
		Seed:         42,
	}
	sc1, _, err := BuildSwamp(spec)
	if err != nil {
		t.Fatalf("first BuildSwamp: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	sc2, _, err := BuildSwamp(spec)
	if err != nil {
		t.Fatalf("second BuildSwamp: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildSwamp/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildSwampSceneYAML(t *testing.T) {
	for _, mood := range SwampMoods() {
		t.Run(mood, func(t *testing.T) {
			_, stats, err := BuildSwamp(SwampSpec{
				Type: SwampTypeStiltShack,
				Mood: mood,
				Seed: 3,
			})
			if err != nil {
				t.Fatalf("BuildSwamp(%s): %v", mood, err)
			}
			raw, err := BuildSwampSceneYAML("stilt_shack.glb", stats)
			if err != nil {
				t.Fatalf("BuildSwampSceneYAML(%s): %v", mood, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", mood, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", mood, err)
			}
			if doc.Environment == nil || doc.Environment.Fog == nil {
				t.Fatalf("expected foggy bayou environment in %s scene", mood)
			}
		})
	}
}

func TestBuildSwampValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec SwampSpec
	}{
		{"bad type", SwampSpec{Type: "volcano"}},
		{"bad mood", SwampSpec{Type: SwampTypeCypressTree, Mood: "sunny"}},
		{"moss below 0", SwampSpec{Type: SwampTypeCypressTree, Moss: -0.1, MossExplicit: true}},
		{"moss above 1", SwampSpec{Type: SwampTypeCypressTree, Moss: 1.5, MossExplicit: true}},
		{"negative width", SwampSpec{Type: SwampTypeCypressTree, Width: -2.0}},
		{"negative depth", SwampSpec{Type: SwampTypeCypressTree, Depth: -2.0}},
		{"negative height", SwampSpec{Type: SwampTypeCypressTree, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSwamp(tc.spec); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
