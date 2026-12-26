package sceneterraingen

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func chunkTerrain(t *testing.T, opts TerrainOptions) *TerrainResult {
	t.Helper()
	if opts.ResX == 0 {
		opts.ResX = 33
	}
	opts.SizeX, opts.Height = 20, 5
	res, err := BuildTerrain(opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCraterShape(t *testing.T) {
	hf := chunkTerrain(t, TerrainOptions{Preset: TerrainPresetCrater, Seed: 4}).Heightfield
	ring := func(r float64) float64 {
		sum := 0.0
		for i := range 64 {
			a := float64(i) / 64 * 2 * math.Pi
			sum += hf[(16+int(math.Round(16*r*math.Sin(a))))*33+16+int(math.Round(16*r*math.Cos(a)))]
		}
		return sum / 64
	}
	bowl, rim, plain := ring(0.1), ring(0.52), ring(0.98)
	if rim < bowl+0.4 || rim < plain+0.2 || plain < bowl+0.1 {
		t.Errorf("mean heights are %.2f in the bowl, %.2f on the rim and %.2f on the plain", bowl, rim, plain)
	}
}

func TestChunkPresetsTakeNoiseControls(t *testing.T) {
	for _, p := range terrainChunkPresets {
		plain := chunkTerrain(t, TerrainOptions{Preset: p, Seed: 2}).Heightfield
		for name, c := range map[string]TerrainNoiseControls{
			"basis":    {Basis: TerrainNoiseVoronoi},
			"warp":     {Warp: 0.5, WarpSet: true},
			"terraces": {Terraces: 3, TerracesSet: true},
			"falloff":  {Falloff: TerrainFalloffSquare},
		} {
			hf := chunkTerrain(t, TerrainOptions{Preset: p, Seed: 2, Noise: c}).Heightfield
			if slices.Equal(hf, plain) {
				t.Errorf("%s ignores the %s control", p, name)
			}
			if name == "falloff" && hf[0] != 0 {
				t.Errorf("%s has height %v at its corner under a square falloff", p, hf[0])
			}
		}
	}
}

func TestChunkPresetsInTiles(t *testing.T) {
	for _, p := range terrainChunkPresets {
		res, err := BuildTerrainTiles(TerrainTileOptions{Preset: p, TilesX: 1, TileRes: 16, LODs: 1, SizeX: 20, Height: 5, Seed: 2, Roughness: 0.4, SkirtDepth: 0})
		if err != nil {
			t.Fatal(err)
		}
		info := res.Tiles[0].Info
		if info.MaxElevation-info.MinElevation < 1 || info.MaxElevation > 5 {
			t.Errorf("%s tile spans %v to %v m", p, info.MinElevation, info.MaxElevation)
		}
	}
}

func TestTerrainVertexColorsAndFlatSkirt(t *testing.T) {
	for _, mode := range terrainVertexColors {
		res := chunkTerrain(t, TerrainOptions{Preset: TerrainPresetHills, VertexColors: mode, SkirtDepth: 2, SkirtFlat: true})
		part := res.Scene.Built.Drawables[0].Parts[0]
		want := len(part.Mesh.Positions)
		if mode == TerrainVertexColorsNone {
			want = 0
		}
		if len(part.VertexColors) != want || len(part.Mesh.LinearColors) != want || res.Stats.HasVertexColors != (want > 0) {
			t.Errorf("%s: %d vertex colours, %d linear colours and hasVertexColors %v for %d vertices", mode, len(part.VertexColors), len(part.Mesh.LinearColors), res.Stats.HasVertexColors, len(part.Mesh.Positions))
		}
		if len(part.Mesh.Custom[TerrainSplatAttribute].Data) != 4*len(part.Mesh.Positions) {
			t.Errorf("%s: the splat weights are missing", mode)
		}
		for i := 33 * 33; i < len(part.Mesh.Positions); i += 2 {
			if y := part.Mesh.Positions[i+1].Y; y != -2 {
				t.Fatalf("%s: skirt vertex %d ends at %v, want -2", mode, i+1, y)
			}
		}
	}
	if _, err := BuildTerrain(TerrainOptions{SkirtFlat: true}); err == nil || !strings.Contains(err.Error(), "skirt depth") {
		t.Errorf("a flat skirt without a depth gives %v", err)
	}
	if _, err := BuildTerrain(TerrainOptions{VertexColors: "height"}); err == nil || !strings.Contains(err.Error(), "splat, biome, none") {
		t.Errorf("an unknown vertex colour mode gives %v", err)
	}
}
