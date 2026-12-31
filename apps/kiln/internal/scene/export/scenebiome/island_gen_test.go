package scenebiome

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape/landtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestBuildIslandAllPresets(t *testing.T) {
	presets := IslandPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 island presets, got %d: %v", len(presets), presets)
	}

	islets := 2
	foliage := 0.5
	for _, name := range presets {
		preset, err := ParseIslandPreset(name)
		if err != nil {
			t.Fatalf("ParseIslandPreset(%q): %v", name, err)
		}

		t.Run(name, func(t *testing.T) {
			res, err := BuildIsland(IslandOptions{
				Type:       preset,
				Radius:     40,
				Height:     14,
				Resolution: 48,
				Islets:     &islets,
				Foliage:    &foliage,
				Seed:       7,
				WantScene:  true,
			})
			if err != nil {
				t.Fatalf("BuildIsland(%s): %v", name, err)
			}

			// Verify peak > 0 and all perimeter vertices <= 0.
			if res.Stats.PeakHeight <= 0 {
				t.Fatalf("expected peak height > 0 for %s, got %v", name, res.Stats.PeakHeight)
			}
			stride := res.Resolution + 1
			for i := range stride {
				edges := [][2]int{{i, 0}, {i, res.Resolution}, {0, i}, {res.Resolution, i}}
				for _, e := range edges {
					h := res.Heights[e[1]*stride+e[0]]
					if h > 0 {
						t.Fatalf("%s perimeter (%d,%d) height = %.3f, want <= 0", name, e[0], e[1], h)
					}
				}
			}

			// Verify terrain + ocean meshes, normals, tangents, UVs, and vertex colors.
			wantParts := 2
			if preset == IslandPresetVolcanic {
				wantParts = 3
			}
			if len(res.Scene.Built.Drawables) != wantParts {
				t.Fatalf("%s drawables = %d, want %d", name, len(res.Scene.Built.Drawables), wantParts)
			}
			if res.Stats.Materials != wantParts {
				t.Fatalf("%s materials = %d, want %d", name, res.Stats.Materials, wantParts)
			}
			terrainPart := res.Scene.Built.Drawables[0].Parts[0]
			if len(terrainPart.Mesh.Tangents) != len(terrainPart.Mesh.Positions) {
				t.Fatalf("%s missing tangents on terrain mesh", name)
			}
			if len(terrainPart.Mesh.UVs) != len(terrainPart.Mesh.Positions) {
				t.Fatalf("%s missing UVs on terrain mesh", name)
			}
			if len(terrainPart.VertexColors) != len(terrainPart.Mesh.Positions) {
				t.Fatalf("%s missing vertex colors on terrain mesh", name)
			}
			for i, n := range terrainPart.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s terrain normal[%d] length = %.6f, want ~1", name, i, l)
				}
			}

			// Verify GLB export and gltf.Load round-trip.
			glb, _, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", name, err)
			}
			loaded, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", name, err)
			}
			if len(loaded.Meshes) != wantParts {
				t.Fatalf("gltf.Load(%s) meshes = %d, want %d", name, len(loaded.Meshes), wantParts)
			}

			// Verify companion .scene.yaml validation and dry-land prop placement.
			if res.SceneDoc == nil || len(res.SceneYAML) == 0 {
				t.Fatalf("%s expected SceneDoc and SceneYAML", name)
			}
			if err := sceneformat.Validate(res.SceneDoc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", name, err)
			}
			parsed, err := sceneformat.ParseWith(res.SceneYAML, sceneformat.ParseOptions{File: "island.scene.yaml"})
			if err != nil {
				t.Fatalf("ParseWith(%s): %v", name, err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("Validate(parsed %s): %v", name, err)
			}
			if res.Stats.PropCount == 0 || len(res.Placements) != res.Stats.PropCount {
				t.Fatalf("%s expected dry-land props, got count=%d placements=%d", name, res.Stats.PropCount, len(res.Placements))
			}
			models := map[string]*scenemodel.Built{}
			for _, a := range res.PropAssets {
				models[a.Name] = a.Scene.Built
			}
			ground := func(x, z float64) float64 {
				y, _, _ := res.SampleHeight(x, z)
				return y
			}
			for _, p := range res.Placements {
				if p.Category != "rock" && ground(p.Position[0], p.Position[2]) <= 0 {
					t.Errorf("%s prop %s stands in the sea", name, p.ID)
				}
				if p.Category != "grass" {
					landtest.Standing(t, p.ID, models[p.Model], p.Position, p.Rotation, p.Scale, 25, ground)
				}
			}
			if len(res.Sky) == 0 || res.SkyFile != "island_sky.hdr" {
				t.Errorf("%s has no sky", name)
			}
		})
	}
}

func TestBuildIslandVolcanicCraterDepression(t *testing.T) {
	islets := 0
	res, err := BuildIsland(IslandOptions{
		Type:       IslandPresetVolcanic,
		Radius:     45,
		Height:     18,
		Resolution: 64,
		Islets:     &islets,
		Seed:       42,
	})
	if err != nil {
		t.Fatalf("BuildIsland volcanic: %v", err)
	}

	centerY, _, _ := res.SampleHeight(0, 0)
	rimRadius := 45.0 * 0.24
	rimMax := math.Inf(-1)
	for i := range 16 {
		ang := float64(i) * 2.0 * math.Pi / 16.0
		ry, _, _ := res.SampleHeight(math.Cos(ang)*rimRadius, math.Sin(ang)*rimRadius)
		if ry > rimMax {
			rimMax = ry
		}
	}
	if rimMax <= centerY+3.0 {
		t.Fatalf("expected volcanic crater rim (%.2fm) well above center caldera floor (%.2fm)", rimMax, centerY)
	}
	if centerY <= 0 {
		t.Fatalf("expected volcanic caldera floor above sea level, got %.2fm", centerY)
	}
}

func TestBuildIslandAtollLagoonDepression(t *testing.T) {
	islets := 0
	res, err := BuildIsland(IslandOptions{
		Type:       IslandPresetAtoll,
		Radius:     45,
		Height:     14,
		Resolution: 64,
		Islets:     &islets,
		Seed:       19,
	})
	if err != nil {
		t.Fatalf("BuildIsland atoll: %v", err)
	}

	centerY, _, _ := res.SampleHeight(0, 0)
	if centerY >= 0 {
		t.Fatalf("expected atoll central lagoon below sea level (y < 0), got %.3fm", centerY)
	}

	ringRadius := 45.0 * 0.60
	aboveSea := 0
	belowSea := 0
	for i := range 36 {
		ang := float64(i) * 2.0 * math.Pi / 36.0
		ry, _, _ := res.SampleHeight(math.Cos(ang)*ringRadius, math.Sin(ang)*ringRadius)
		if ry > 0.5 {
			aboveSea++
		}
		if ry < 0 {
			belowSea++
		}
	}
	if aboveSea < 20 {
		t.Fatalf("expected coral ring mostly above sea level, got %d/36 samples > 0.5m", aboveSea)
	}
	if belowSea < 1 {
		t.Fatalf("expected navigable channel opening below sea level in coral ring, got 0/36 samples < 0")
	}
}

func TestBuildIslandDeterminism(t *testing.T) {
	islets := 2
	foliage := 0.5
	opts := IslandOptions{
		Type:       IslandPresetTropical,
		Radius:     36,
		Height:     12,
		Resolution: 32,
		Islets:     &islets,
		Foliage:    &foliage,
		Seed:       1234,
		WantScene:  true,
	}
	a, err := BuildIsland(opts)
	if err != nil {
		t.Fatalf("first BuildIsland: %v", err)
	}
	b, err := BuildIsland(opts)
	if err != nil {
		t.Fatalf("second BuildIsland: %v", err)
	}

	glbA, _, err := sceneexportglb.ExportGLB(a.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(b.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("island GLB is not byte-identical across runs")
	}
	if !bytes.Equal(a.SceneYAML, b.SceneYAML) {
		t.Fatalf("island .scene.yaml is not byte-identical across runs")
	}

	optsDiff := opts
	optsDiff.Seed = 5678
	c, err := BuildIsland(optsDiff)
	if err != nil {
		t.Fatalf("BuildIsland different seed: %v", err)
	}
	glbC, _, err := sceneexportglb.ExportGLB(c.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB C: %v", err)
	}
	if bytes.Equal(glbA, glbC) {
		t.Fatalf("expected different seeds to produce different GLB output")
	}
}

func TestBuildIslandResolutionClampingAndValidation(t *testing.T) {
	zero := 0
	zeroF := 0.0
	low, err := BuildIsland(IslandOptions{
		Type:       IslandPresetNordic,
		Resolution: 8, // clamped to 16
		Islets:     &zero,
		Foliage:    &zeroF,
		Seed:       1,
	})
	if err != nil {
		t.Fatalf("BuildIsland low res: %v", err)
	}
	if low.Resolution != MinIslandResolution {
		t.Fatalf("resolution = %d, want clamped %d", low.Resolution, MinIslandResolution)
	}
	if low.Stats.PropCount != 0 {
		t.Fatalf("expected 0 props when foliage=0, got %d", low.Stats.PropCount)
	}

	high, err := BuildIsland(IslandOptions{
		Type:       IslandPresetRockyCrag,
		Resolution: 300, // clamped to 160
		Islets:     &zero,
		Foliage:    &zeroF,
		Seed:       1,
	})
	if err != nil {
		t.Fatalf("BuildIsland high res: %v", err)
	}
	if high.Resolution != MaxIslandResolution {
		t.Fatalf("resolution = %d, want clamped %d", high.Resolution, MaxIslandResolution)
	}

	neg := -1
	badF := 1.5
	badCases := []IslandOptions{
		{Type: "unknown"},
		{Type: IslandPresetTropical, Radius: 2},
		{Type: IslandPresetTropical, Height: 500},
		{Type: IslandPresetTropical, Resolution: -4},
		{Type: IslandPresetTropical, Islets: &neg},
		{Type: IslandPresetTropical, Foliage: &badF},
	}
	for i, tc := range badCases {
		if _, err := BuildIsland(tc); err == nil {
			t.Fatalf("badCases[%d]: expected error, got nil", i)
		}
	}
}
