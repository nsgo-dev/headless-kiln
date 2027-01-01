package scenebiome

import (
	"bytes"
	"maps"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape/landtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestBuildBiomeAllPresets(t *testing.T) {
	wantWater := map[BiomePreset]bool{
		BiomePresetAlpine:   true,
		BiomePresetDesert:   false,
		BiomePresetSwamp:    true,
		BiomePresetVolcanic: true,
		BiomePresetCoastal:  true,
		BiomePresetRuins:    false,
	}

	presets := BiomePresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 biome presets, got %d: %v", len(presets), presets)
	}

	for _, name := range presets {
		preset, err := ParseBiomePreset(name)
		if err != nil {
			t.Fatalf("ParseBiomePreset(%q): %v", name, err)
		}

		t.Run(name, func(t *testing.T) {
			res, err := BuildBiome(BiomeOptions{
				Preset:  preset,
				Size:    64,
				Density: 1.0,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("BuildBiome(%s): %v", name, err)
			}

			// Validate scene format v4 and round-trip YAML parse.
			if res.SceneDoc.Version != sceneformat.CurrentVersion {
				t.Fatalf("version = %d, want %d", res.SceneDoc.Version, sceneformat.CurrentVersion)
			}
			if err := sceneformat.Validate(res.SceneDoc); err != nil {
				t.Fatalf("sceneformat.Validate failed: %v", err)
			}
			parsed, err := sceneformat.ParseWith(res.SceneYAML, sceneformat.ParseOptions{File: "biome.scene.yaml"})
			if err != nil {
				t.Fatalf("ParseWith encoded YAML failed: %v", err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("Validate(parsed YAML) failed: %v", err)
			}

			// Verify mood environment and camera rig.
			if res.SceneDoc.Environment == nil || res.SceneDoc.Environment.Sky == nil || res.SceneDoc.Environment.Fog == nil {
				t.Fatalf("expected mood sky and fog on environment")
			}
			hasCurrentCam := false
			hasMoodLight := false
			for _, obj := range res.SceneDoc.Layers[0].Objects {
				if obj.Camera != nil && obj.Camera.Current {
					hasCurrentCam = true
				}
				if obj.Light != nil && obj.Light.Kind == sceneformat.LightDirectional {
					hasMoodLight = true
				}
			}
			if !hasCurrentCam {
				t.Fatalf("expected a current vista camera in biome scene")
			}
			if !hasMoodLight {
				t.Fatalf("expected directional mood lights in biome scene")
			}

			// Verify water presence matches biome design.
			if res.Summary.HasWater != wantWater[preset] {
				t.Fatalf("HasWater = %v, want %v", res.Summary.HasWater, wantWater[preset])
			}
			if wantWater[preset] && (res.Water == nil || res.Summary.WaterLevel == nil) {
				t.Fatalf("expected water mesh and waterLevel for %s", name)
			}
			if !wantWater[preset] && (res.Water != nil || res.Summary.WaterLevel != nil) {
				t.Fatalf("did not expect water for %s", name)
			}

			// Verify generated asset set covers every model referenced in the scene.
			assetSet := map[string]bool{}
			for _, a := range res.Assets {
				if a.Scene == nil || a.Scene.Built == nil || a.Vertices <= 0 || a.Triangles <= 0 {
					t.Fatalf("asset %s has empty geometry", a.Name)
				}
				assetSet[a.Name] = true
			}
			if !assetSet["terrain.glb"] {
				t.Fatalf("missing terrain.glb asset")
			}
			if wantWater[preset] && !assetSet["water.glb"] {
				t.Fatalf("missing water.glb asset for %s", name)
			}
			for _, obj := range res.SceneDoc.Layers[0].Objects {
				if obj.Model != "" && !assetSet[obj.Model] {
					t.Fatalf("scene object %q references missing asset %q", obj.ID, obj.Model)
				}
			}

			// Verify non-empty placement counts.
			c := res.Summary.Counts
			if c.Trees == 0 || c.Rocks == 0 || c.Grass == 0 {
				t.Fatalf("expected trees, rocks and grass for %s, got %+v", name, c)
			}
			if preset == BiomePresetRuins && c.Props == 0 {
				t.Fatalf("expected ruin props for ruins biome, got %+v", c)
			}
			if c.Total != len(res.Placements) {
				t.Fatalf("summary total %d != placements len %d", c.Total, len(res.Placements))
			}

			// Verify every placement stands in the terrain, inside bounds, and that nothing grows under water.
			models := map[string]*scenemodel.Built{}
			for _, a := range res.Assets {
				models[a.Name] = a.Scene.Built
			}
			ground := func(x, z float64) float64 {
				if h := res.Summary.Size / 2; math.Abs(x) > h || math.Abs(z) > h {
					return math.Inf(1) // the land goes on beyond the level
				}
				y, _, _ := SampleTerrainHeight(res.Terrain, x, z)
				return y
			}
			half := res.Summary.Size * 0.5
			for _, p := range res.Placements {
				x, y, z := p.Position[0], p.Position[1], p.Position[2]
				if math.Abs(x) > half || math.Abs(z) > half {
					t.Fatalf("placement %s at (%.2f, %.2f) outside terrain bounds [-%.1f, %.1f]", p.ID, x, z, half, half)
				}
				surfY, _, _ := SampleTerrainHeight(res.Terrain, x, z)
				switch p.Category {
				case "grass":
					if math.Abs(y-surfY) > 1e-3 {
						t.Errorf("placement %s Y=%.4f does not match terrain surface %.4f", p.ID, y, surfY)
					}
				default:
					landtest.Standing(t, p.ID, models[p.Model], p.Position, p.Rotation, p.Scale, 25, ground)
				}
				if res.Summary.HasWater && p.Category != "rock" && surfY <= *res.Summary.WaterLevel {
					t.Errorf("placement %s stands under water: ground %.4f, waterLevel %.4f", p.ID, surfY, *res.Summary.WaterLevel)
				}
			}
		})
	}
}

func TestBuildBiomeDeterminism(t *testing.T) {
	opts := BiomeOptions{
		Preset:  BiomePresetCoastal,
		Size:    48,
		Density: 1.0,
		Seed:    12345,
	}
	a, err := BuildBiome(opts)
	if err != nil {
		t.Fatalf("first BuildBiome: %v", err)
	}
	b, err := BuildBiome(opts)
	if err != nil {
		t.Fatalf("second BuildBiome: %v", err)
	}

	if !bytes.Equal(a.Sky, b.Sky) {
		t.Fatalf("the sky is not byte-identical across runs")
	}
	if !bytes.Equal(a.SceneYAML, b.SceneYAML) {
		t.Fatalf("biome.scene.yaml is not byte-identical across runs")
	}
	if len(a.Assets) != len(b.Assets) {
		t.Fatalf("asset count mismatch: %d vs %d", len(a.Assets), len(b.Assets))
	}
	for i := range a.Assets {
		glbA, _, err := sceneexportglb.ExportGLB(a.Assets[i].Scene.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB A[%d]: %v", i, err)
		}
		glbB, _, err := sceneexportglb.ExportGLB(b.Assets[i].Scene.Built, nil)
		if err != nil {
			t.Fatalf("ExportGLB B[%d]: %v", i, err)
		}
		if !bytes.Equal(glbA, glbB) {
			t.Fatalf("asset %s GLB is not byte-identical across runs", a.Assets[i].Name)
		}
	}
}

func TestBuildBiomeDensityScaling(t *testing.T) {
	low, err := BuildBiome(BiomeOptions{Preset: BiomePresetAlpine, Size: 64, Density: 0.4, Seed: 7})
	if err != nil {
		t.Fatalf("low density: %v", err)
	}
	high, err := BuildBiome(BiomeOptions{Preset: BiomePresetAlpine, Size: 64, Density: 1.8, Seed: 7})
	if err != nil {
		t.Fatalf("high density: %v", err)
	}
	if high.Summary.Counts.Total <= low.Summary.Counts.Total {
		t.Fatalf("expected higher density (%d) > lower density (%d)", high.Summary.Counts.Total, low.Summary.Counts.Total)
	}
}

func TestBuildBiomeValidationErrors(t *testing.T) {
	cases := []BiomeOptions{
		{Preset: "jungle"},
		{Preset: BiomePresetAlpine, Size: 4},
		{Preset: BiomePresetAlpine, Size: 1000},
		{Preset: BiomePresetAlpine, Density: -1},
		{Preset: BiomePresetAlpine, Density: 9},
	}
	for _, tc := range cases {
		if _, err := BuildBiome(tc); err == nil {
			t.Fatalf("expected error for %+v, got nil", tc)
		}
	}
}

// TestBuildLandscapesInTime keeps the landscapes, painted as finely as users get them, quick enough to wait for. The bound is loose, since a busy runner is many times slower than an idle one.
func TestBuildLandscapesInTime(t *testing.T) {
	defer func(coarse int) { landscape.Coarse = coarse }(landscape.Coarse)
	landscape.Coarse = 1
	start := time.Now()
	biome, err := BuildBiome(BiomeOptions{Preset: BiomePresetAlpine, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildIsland(IslandOptions{Seed: 1, WantScene: true}); err != nil {
		t.Fatal(err)
	}
	sides := map[int]bool{}
	for _, a := range biome.Assets {
		for _, d := range a.Scene.Built.Drawables {
			for i := range d.Parts {
				if tex := d.Parts[i].Material.BaseColorTexture; tex != nil && tex.Image != nil {
					sides[tex.Image.Bounds().Dx()] = true
				}
			}
		}
	}
	// The ground, the backdrop and the rocks.
	for _, side := range []int{2048, 3072, 864} {
		if !sides[side] {
			t.Errorf("no image of the biome is %d texels wide: %v", side, slices.Sorted(maps.Keys(sides)))
		}
	}
	if took := time.Since(start); took > 2*time.Minute {
		t.Errorf("a biome and an island took %s", took)
	}
}
