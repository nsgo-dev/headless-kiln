package scenebiome

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildDesertAllPresets(t *testing.T) {
	types := DesertTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 desert presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			sc, stats, err := BuildDesert(DesertSpec{
				Type:  assetType,
				Biome: DesertBiomeSahara,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildDesert(%s): %v", assetType, err)
			}
			if stats.Type != assetType {
				t.Fatalf("stats.Type = %q, want %q", stats.Type, assetType)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", assetType, stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", assetType)
			}
			if len(stats.Materials) < 3 {
				t.Fatalf("expected >= 3 distinct PBR materials on %s, got %v", assetType, stats.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", assetType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s MaxY = %.4f, expected > 0.5m", assetType, stats.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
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
				t.Fatalf("ExportGLB(%s): %v", assetType, err)
			}
			if len(glbBytes) == 0 || report.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", assetType, len(glbBytes), report)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", assetType, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(stats.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					assetType, len(doc.Meshes), len(doc.Materials), len(stats.Materials))
			}
		})
	}
}

func TestBuildDesertBiomesAndOverrides(t *testing.T) {
	biomes := DesertBiomes()
	if len(biomes) != 4 {
		t.Fatalf("expected 4 desert biomes, got %d: %v", len(biomes), biomes)
	}

	// Each biome should produce distinct desert_sand base colors.
	seenSand := make(map[[3]float32]string)
	for _, biome := range biomes {
		sc, stats, err := BuildDesert(DesertSpec{
			Type:  DesertTypeOasisPool,
			Biome: biome,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildDesert(biome=%s): %v", biome, err)
		}
		if stats.Biome != biome {
			t.Fatalf("stats.Biome = %q, want %q", stats.Biome, biome)
		}
		if !slices.Contains(stats.Materials, "desert_sand") || !slices.Contains(stats.Materials, "oasis_water") {
			t.Fatalf("oasis-pool missing expected materials: %v", stats.Materials)
		}
		sandMat := sc.Built.Drawables[0].Parts[0].Material
		key := [3]float32{sandMat.BaseColor.X, sandMat.BaseColor.Y, sandMat.BaseColor.Z}
		if prev, dup := seenSand[key]; dup {
			t.Errorf("biome %q shares desert_sand base color with %q", biome, prev)
		}
		seenSand[key] = biome
	}

	// Verify obelisk carries emissive sun_glow material.
	scOb, statsOb, err := BuildDesert(DesertSpec{
		Type:  DesertTypeDesertObelisk,
		Biome: DesertBiomeDunesGold,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("BuildDesert(desert-obelisk): %v", err)
	}
	if !slices.Contains(statsOb.Materials, "sun_glow") {
		t.Fatalf("desert-obelisk missing sun_glow material: %v", statsOb.Materials)
	}
	foundGlow := false
	for _, p := range scOb.Built.Drawables[0].Parts {
		if p.Material.Name == "sun_glow" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
			foundGlow = true
		}
	}
	if !foundGlow {
		t.Errorf("expected positive emissive on desert-obelisk sun_glow material")
	}

	// Dimension overrides should take effect.
	_, statsOv, err := BuildDesert(DesertSpec{
		Type:   DesertTypeNomadTent,
		Width:  8.5,
		Depth:  7.5,
		Height: 5.0,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("nomad-tent overrides: %v", err)
	}
	if statsOv.Width < 8.2 || statsOv.Depth < 7.2 || statsOv.Height < 4.8 {
		t.Errorf("expected overridden dimensions near 8.5x7.5x5.0, got %.2fx%.2fx%.2f", statsOv.Width, statsOv.Depth, statsOv.Height)
	}
}

func TestBuildDesertDeterminism(t *testing.T) {
	spec := DesertSpec{
		Type:  DesertTypeDesertDiorama,
		Biome: DesertBiomeRedRock,
		Seed:  42,
	}
	scA, statsA, err := BuildDesert(spec)
	if err != nil {
		t.Fatalf("BuildDesert A: %v", err)
	}
	scB, statsB, err := BuildDesert(spec)
	if err != nil {
		t.Fatalf("BuildDesert B: %v", err)
	}
	if statsA.Vertices != statsB.Vertices || statsA.Triangles != statsB.Triangles || statsA.Bounds != statsB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", statsA, statsB)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("GLB outputs are not byte-identical for identical seeds")
	}
}

func TestBuildDesertSceneDocValidation(t *testing.T) {
	for _, biome := range DesertBiomes() {
		_, stats, err := BuildDesert(DesertSpec{
			Type:  DesertTypeDesertDiorama,
			Biome: biome,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildDesert(desert-diorama, %s): %v", biome, err)
		}
		doc, yamlBytes, err := BuildDesertSceneDoc(stats, "desert_diorama.glb")
		if err != nil {
			t.Fatalf("BuildDesertSceneDoc(%s): %v", biome, err)
		}
		if doc.Version != sceneformat.CurrentVersion {
			t.Fatalf("scene version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
		}
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("sceneformat.Validate(%s): %v", biome, err)
		}
		decoded, err := sceneformat.Parse(yamlBytes)
		if err != nil {
			t.Fatalf("sceneformat.Parse(%s): %v", biome, err)
		}
		if err := sceneformat.Validate(decoded); err != nil {
			t.Fatalf("sceneformat.Validate(decoded, %s): %v", biome, err)
		}
	}
}

func TestBuildDesertInvalidSpec(t *testing.T) {
	cases := []DesertSpec{
		{Type: "unknown-desert-prop"},
		{Type: DesertTypeOasisPool, Biome: "tundra"},
		{Type: DesertTypeNomadTent, Width: -2.0},
		{Type: DesertTypeNomadTent, Depth: -1.0},
		{Type: DesertTypeNomadTent, Height: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildDesert(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
