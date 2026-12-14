package scene

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// BiomePreset identifies a built-in procedural game biome level preset.
type BiomePreset string

const (
	BiomePresetAlpine   BiomePreset = "alpine"
	BiomePresetDesert   BiomePreset = "desert"
	BiomePresetSwamp    BiomePreset = "swamp"
	BiomePresetVolcanic BiomePreset = "volcanic"
	BiomePresetCoastal  BiomePreset = "coastal"
	BiomePresetRuins    BiomePreset = "ruins"
)

// Biome generator defaults and limits.
const (
	DefaultBiomePreset  = BiomePresetAlpine
	DefaultBiomeSize    = 64.0
	MinBiomeSize        = 16.0
	MaxBiomeSize        = 512.0
	DefaultBiomeDensity = 1.0
	MinBiomeDensity     = 0.1
	MaxBiomeDensity     = 4.0
	DefaultBiomeSeed    = int64(42)

	maxBiomeInstancesPerCategory = 400
)

var biomePresets = []BiomePreset{
	BiomePresetAlpine,
	BiomePresetDesert,
	BiomePresetSwamp,
	BiomePresetVolcanic,
	BiomePresetCoastal,
	BiomePresetRuins,
}

// BiomePresets returns the canonical ordered list of built-in biome preset names.
func BiomePresets() []string {
	out := make([]string, len(biomePresets))
	for i, p := range biomePresets {
		out[i] = string(p)
	}
	return out
}

// ParseBiomePreset validates and normalizes a biome preset name.
func ParseBiomePreset(name string) (BiomePreset, error) {
	p := BiomePreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(biomePresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown biome preset %q (valid: %s)", name, strings.Join(BiomePresets(), ", "))
}

// BiomeOptions configures one-command procedural biome level composition.
type BiomeOptions struct {
	Preset  BiomePreset // alpine|desert|swamp|volcanic|coastal|ruins (default alpine)
	Size    float64     // terrain extent along X and Z in metres (default 64)
	Density float64     // placement density multiplier in [0.1, 4.0] (default 1.0)
	Seed    int64       // deterministic RNG seed (default 42)
}

// BiomeAsset holds one generated GLB-ready asset in a biome bundle.
type BiomeAsset struct {
	Name      string
	Category  string // terrain|water|tree|rock|grass|prop
	Scene     *Scene
	Vertices  int
	Triangles int
}

// BiomePlacement records one terrain-conforming instanced asset placement in the biome.
type BiomePlacement struct {
	ID       string     `json:"id"`
	Category string     `json:"category"`
	Model    string     `json:"model"`
	Position [3]float64 `json:"position"`
	Rotation [3]float64 `json:"rotation"`
	Scale    float64    `json:"scale"`
	SlopeDeg float64    `json:"slopeDeg"`
}

// BiomeInstanceCounts summarizes placed instance counts by category.
type BiomeInstanceCounts struct {
	Trees int `json:"trees"`
	Rocks int `json:"rocks"`
	Grass int `json:"grass"`
	Props int `json:"props,omitempty"`
	Total int `json:"total"`
}

// BiomeSummary is the JSON summary written to biome.json and returned by the CLI.
type BiomeSummary struct {
	Biome      string              `json:"biome"`
	Seed       int64               `json:"seed"`
	Size       float64             `json:"size"`
	Density    float64             `json:"density"`
	Mood       string              `json:"mood"`
	HasWater   bool                `json:"hasWater"`
	WaterLevel *float64            `json:"waterLevel,omitempty"`
	Bounds     Box                 `json:"bounds"`
	Counts     BiomeInstanceCounts `json:"counts"`
	Assets     []string            `json:"assets"`
	SceneFile  string              `json:"sceneFile"`
}

// BiomeResult holds the complete composed biome: summary, validated SceneDoc, encoded YAML,
// generated GLB-ready assets, placements, and underlying terrain/water results.
type BiomeResult struct {
	Summary    BiomeSummary
	SceneDoc   *sceneformat.SceneDoc
	SceneYAML  []byte
	Assets     []BiomeAsset
	Placements []BiomePlacement
	Terrain    *TerrainResult
	Water      *WaterMeshResult
}

type biomeTreeVariant struct {
	filename string
	spec     TreeSpec
}

type biomeRockVariant struct {
	filename string
	spec     RockSpec
}

type biomeGrassVariant struct {
	filename string
	spec     GrassSpec
}

type biomePropVariant struct {
	filename string
	propSpec *PropSpec
	archSpec *ArchSpec
}

type biomeScatterRule struct {
	baseCount      int
	minSpacing     float64
	minNormH       float64
	maxNormH       float64
	maxSlopeDeg    float64
	waterClearance float64
	scaleMin       float64
	scaleMax       float64
	normalAlign    float64 // 0 = upright (+Y), 1 = full terrain normal alignment
}

type biomeConfig struct {
	terrainPreset  TerrainPreset
	heightRatio    float64 // terrain height as fraction of size
	octaves        int
	terrainScale   float64
	erodeDroplets  int
	roughness      float64
	hasWater       bool
	waterNormLevel float64 // normalized [0, 1] elevation of water plane
	waterPreset    WaterPreset
	waterColor     string
	waterRoughness float32
	waterEmissive  string
	moodPreset     string
	moodOpts       MoodOptions
	trees          []biomeTreeVariant
	rocks          []biomeRockVariant
	grass          []biomeGrassVariant
	props          []biomePropVariant
	treeRule       biomeScatterRule
	rockRule       biomeScatterRule
	grassRule      biomeScatterRule
	propRule       biomeScatterRule
}

func biomeConfigFor(preset BiomePreset) biomeConfig {
	flatTrue := true
	mossTrue := true
	strataHigh := 0.78

	switch preset {
	case BiomePresetDesert:
		return biomeConfig{
			terrainPreset: TerrainPresetDunes,
			heightRatio:   0.14,
			octaves:       5,
			terrainScale:  0.95,
			erodeDroplets: 0,
			roughness:     0.94,
			hasWater:      false,
			moodPreset:    "desert",
			moodOpts:      MoodOptions{Intensity: 1.0, Fog: 0.85},
			trees: []biomeTreeVariant{
				{filename: "tree_dead.glb", spec: TreeSpec{Preset: TreePresetDead, Height: 4.8, BarkColor: "#8c765a"}},
				{filename: "tree_bush.glb", spec: TreeSpec{Preset: TreePresetBush, Height: 1.35, BarkColor: "#7a6448", LeafColor: "#7d8242"}},
			},
			rocks: []biomeRockVariant{
				{filename: "rock_slab.glb", spec: RockSpec{Preset: RockPresetSlab, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#b88b5a"}},
				{filename: "rock_cliff.glb", spec: RockSpec{Preset: RockPresetCliff, Strata: &strataHigh, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#a87648"}},
			},
			grass: []biomeGrassVariant{
				{filename: "grass_wheat.glb", spec: GrassSpec{Preset: GrassPresetWheat, Height: 0.65, Color: "#bfa054"}},
				{filename: "grass_tuft.glb", spec: GrassSpec{Preset: GrassPresetTuft, Height: 0.34, Color: "#9a8d4a"}},
			},
			treeRule:  biomeScatterRule{baseCount: 10, minSpacing: 7.5, minNormH: 0.05, maxNormH: 0.82, maxSlopeDeg: 26, scaleMin: 0.80, scaleMax: 1.20, normalAlign: 0.0},
			rockRule:  biomeScatterRule{baseCount: 18, minSpacing: 4.0, minNormH: 0.02, maxNormH: 0.96, maxSlopeDeg: 46, scaleMin: 0.75, scaleMax: 1.65, normalAlign: 0.35},
			grassRule: biomeScatterRule{baseCount: 36, minSpacing: 2.2, minNormH: 0.04, maxNormH: 0.78, maxSlopeDeg: 28, scaleMin: 0.80, scaleMax: 1.30, normalAlign: 0.45},
		}

	case BiomePresetSwamp:
		return biomeConfig{
			terrainPreset:  TerrainPresetHills,
			heightRatio:    0.10,
			octaves:        5,
			terrainScale:   1.25,
			erodeDroplets:  800,
			roughness:      0.86,
			hasWater:       true,
			waterNormLevel: 0.34,
			waterPreset:    WaterPresetCalm,
			waterColor:     "#2b4233",
			waterRoughness: 0.16,
			moodPreset:     "forest",
			moodOpts:       MoodOptions{Intensity: 0.85, Fog: 1.35},
			trees: []biomeTreeVariant{
				{filename: "tree_oak.glb", spec: TreeSpec{Preset: TreePresetOak, Height: 6.8, BarkColor: "#4a3e32", LeafColor: "#325228"}},
				{filename: "tree_dead.glb", spec: TreeSpec{Preset: TreePresetDead, Height: 5.6, BarkColor: "#4f4a43"}},
			},
			rocks: []biomeRockVariant{
				{filename: "rock_boulder.glb", spec: RockSpec{Preset: RockPresetBoulder, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#5b6154"}},
				{filename: "rock_pebble.glb", spec: RockSpec{Preset: RockPresetPebble, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#53584d"}},
			},
			grass: []biomeGrassVariant{
				{filename: "grass_fern.glb", spec: GrassSpec{Preset: GrassPresetFern, Height: 0.62, Color: "#2f5c28"}},
				{filename: "grass_moss.glb", spec: GrassSpec{Preset: GrassPresetMoss, Color: "#3b6127"}},
			},
			treeRule:  biomeScatterRule{baseCount: 22, minSpacing: 4.8, minNormH: 0.36, maxNormH: 0.94, maxSlopeDeg: 28, waterClearance: 0.18, scaleMin: 0.82, scaleMax: 1.24, normalAlign: 0.0},
			rockRule:  biomeScatterRule{baseCount: 16, minSpacing: 3.2, minNormH: 0.35, maxNormH: 0.96, maxSlopeDeg: 44, waterClearance: 0.10, scaleMin: 0.70, scaleMax: 1.45, normalAlign: 0.30},
			grassRule: biomeScatterRule{baseCount: 54, minSpacing: 1.5, minNormH: 0.35, maxNormH: 0.92, maxSlopeDeg: 30, waterClearance: 0.12, scaleMin: 0.85, scaleMax: 1.35, normalAlign: 0.50},
		}

	case BiomePresetVolcanic:
		return biomeConfig{
			terrainPreset:  TerrainPresetCanyon,
			heightRatio:    0.24,
			octaves:        6,
			terrainScale:   1.10,
			erodeDroplets:  800,
			roughness:      0.95,
			hasWater:       true,
			waterNormLevel: 0.24,
			waterPreset:    WaterPresetStylized,
			waterColor:     "#e84c18",
			waterRoughness: 0.24,
			waterEmissive:  "#ff5e1a",
			moodPreset:     "sunset",
			moodOpts:       MoodOptions{Intensity: 0.95, Fog: 1.15},
			trees: []biomeTreeVariant{
				{filename: "tree_dead.glb", spec: TreeSpec{Preset: TreePresetDead, Height: 5.4, BarkColor: "#332e2c"}},
			},
			rocks: []biomeRockVariant{
				{filename: "rock_cliff.glb", spec: RockSpec{Preset: RockPresetCliff, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#383436"}},
				{filename: "rock_boulder.glb", spec: RockSpec{Preset: RockPresetBoulder, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#443e3e"}},
				{filename: "rock_crystal.glb", spec: RockSpec{Preset: RockPresetCrystal, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#d85a24"}},
			},
			grass: []biomeGrassVariant{
				{filename: "grass_tuft.glb", spec: GrassSpec{Preset: GrassPresetTuft, Height: 0.30, Color: "#5c4e38"}},
			},
			treeRule:  biomeScatterRule{baseCount: 10, minSpacing: 6.5, minNormH: 0.28, maxNormH: 0.96, maxSlopeDeg: 30, waterClearance: 0.30, scaleMin: 0.78, scaleMax: 1.18, normalAlign: 0.0},
			rockRule:  biomeScatterRule{baseCount: 28, minSpacing: 3.2, minNormH: 0.26, maxNormH: 0.99, maxSlopeDeg: 52, waterClearance: 0.15, scaleMin: 0.75, scaleMax: 1.70, normalAlign: 0.35},
			grassRule: biomeScatterRule{baseCount: 24, minSpacing: 2.4, minNormH: 0.28, maxNormH: 0.96, maxSlopeDeg: 32, waterClearance: 0.20, scaleMin: 0.75, scaleMax: 1.20, normalAlign: 0.40},
		}

	case BiomePresetCoastal:
		return biomeConfig{
			terrainPreset:  TerrainPresetIsland,
			heightRatio:    0.22,
			octaves:        6,
			terrainScale:   1.0,
			erodeDroplets:  800,
			roughness:      0.90,
			hasWater:       true,
			waterNormLevel: 0.18,
			waterPreset:    WaterPresetOcean,
			waterColor:     "#1c607d",
			waterRoughness: 0.08,
			moodPreset:     "forest",
			moodOpts:       MoodOptions{Intensity: 1.15, Fog: 0.65},
			trees: []biomeTreeVariant{
				{filename: "tree_pine.glb", spec: TreeSpec{Preset: TreePresetPine, Height: 7.8, LeafColor: "#2d5932"}},
				{filename: "tree_bush.glb", spec: TreeSpec{Preset: TreePresetBush, Height: 1.5, LeafColor: "#447834"}},
			},
			rocks: []biomeRockVariant{
				{filename: "rock_boulder.glb", spec: RockSpec{Preset: RockPresetBoulder, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#87837a"}},
				{filename: "rock_slab.glb", spec: RockSpec{Preset: RockPresetSlab, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#9a9488"}},
			},
			grass: []biomeGrassVariant{
				{filename: "grass_tuft.glb", spec: GrassSpec{Preset: GrassPresetTuft, Color: "#5b8c38"}},
				{filename: "grass_wheat.glb", spec: GrassSpec{Preset: GrassPresetWheat, Height: 0.72, Color: "#c4b068"}},
			},
			treeRule:  biomeScatterRule{baseCount: 20, minSpacing: 4.5, minNormH: 0.22, maxNormH: 0.85, maxSlopeDeg: 28, waterClearance: 0.25, scaleMin: 0.82, scaleMax: 1.22, normalAlign: 0.0},
			rockRule:  biomeScatterRule{baseCount: 20, minSpacing: 3.0, minNormH: 0.20, maxNormH: 0.94, maxSlopeDeg: 46, waterClearance: 0.12, scaleMin: 0.70, scaleMax: 1.55, normalAlign: 0.35},
			grassRule: biomeScatterRule{baseCount: 48, minSpacing: 1.6, minNormH: 0.20, maxNormH: 0.78, maxSlopeDeg: 28, waterClearance: 0.15, scaleMin: 0.80, scaleMax: 1.30, normalAlign: 0.45},
		}

	case BiomePresetRuins:
		return biomeConfig{
			terrainPreset: TerrainPresetPlateau,
			heightRatio:   0.16,
			octaves:       5,
			terrainScale:  1.0,
			erodeDroplets: 600,
			roughness:     0.91,
			hasWater:      false,
			moodPreset:    "forest",
			moodOpts:      MoodOptions{Intensity: 0.95, Fog: 0.90},
			trees: []biomeTreeVariant{
				{filename: "tree_oak.glb", spec: TreeSpec{Preset: TreePresetOak, Height: 7.2, LeafColor: "#3d692c"}},
				{filename: "tree_birch.glb", spec: TreeSpec{Preset: TreePresetBirch, Height: 6.4, LeafColor: "#5a8734"}},
			},
			rocks: []biomeRockVariant{
				{filename: "rock_slab.glb", spec: RockSpec{Preset: RockPresetSlab, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#8e8a80"}},
				{filename: "rock_boulder.glb", spec: RockSpec{Preset: RockPresetBoulder, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#7a7870"}},
			},
			grass: []biomeGrassVariant{
				{filename: "grass_fern.glb", spec: GrassSpec{Preset: GrassPresetFern, Color: "#396b2b"}},
				{filename: "grass_moss.glb", spec: GrassSpec{Preset: GrassPresetMoss, Color: "#416e2a"}},
				{filename: "grass_flower.glb", spec: GrassSpec{Preset: GrassPresetFlower, Color: "#46762e", FlowerColor: "#d9c8e8"}},
			},
			props: []biomePropVariant{
				{filename: "prop_column_ruin.glb", propSpec: &PropSpec{Type: PropTypeColumnRuin, Scale: 1.35, StoneColor: "#928d82"}},
				{filename: "prop_archway.glb", archSpec: &ArchSpec{Piece: ArchPieceArchway, Grid: 3.0, Height: 3.8, WallColor: "#969185", TrimColor: "#787368"}},
				{filename: "prop_lantern.glb", propSpec: &PropSpec{Type: PropTypeLantern, Scale: 1.15, StoneColor: "#8c877c"}},
			},
			propRule:  biomeScatterRule{baseCount: 10, minSpacing: 6.5, minNormH: 0.08, maxNormH: 0.92, maxSlopeDeg: 18, scaleMin: 0.90, scaleMax: 1.15, normalAlign: 0.0},
			treeRule:  biomeScatterRule{baseCount: 20, minSpacing: 5.0, minNormH: 0.06, maxNormH: 0.90, maxSlopeDeg: 28, scaleMin: 0.82, scaleMax: 1.22, normalAlign: 0.0},
			rockRule:  biomeScatterRule{baseCount: 18, minSpacing: 3.2, minNormH: 0.04, maxNormH: 0.96, maxSlopeDeg: 45, scaleMin: 0.72, scaleMax: 1.45, normalAlign: 0.30},
			grassRule: biomeScatterRule{baseCount: 56, minSpacing: 1.5, minNormH: 0.04, maxNormH: 0.92, maxSlopeDeg: 28, scaleMin: 0.80, scaleMax: 1.30, normalAlign: 0.45},
		}

	default: // BiomePresetAlpine
		return biomeConfig{
			terrainPreset:  TerrainPresetMountains,
			heightRatio:    0.26,
			octaves:        6,
			terrainScale:   1.0,
			erodeDroplets:  800,
			roughness:      0.92,
			hasWater:       true,
			waterNormLevel: 0.22,
			waterPreset:    WaterPresetCalm,
			waterColor:     "#2c5e7a",
			waterRoughness: 0.08,
			moodPreset:     "snow",
			moodOpts:       MoodOptions{Intensity: 1.0, Fog: 0.75},
			trees: []biomeTreeVariant{
				{filename: "tree_pine.glb", spec: TreeSpec{Preset: TreePresetPine, Height: 8.5, LeafColor: "#254a2a"}},
				{filename: "tree_birch.glb", spec: TreeSpec{Preset: TreePresetBirch, Height: 6.4, LeafColor: "#688f3a"}},
			},
			rocks: []biomeRockVariant{
				{filename: "rock_boulder.glb", spec: RockSpec{Preset: RockPresetBoulder, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#787a7e"}},
				{filename: "rock_cliff.glb", spec: RockSpec{Preset: RockPresetCliff, FlatBottom: &flatTrue, MossVColor: &mossTrue, Color: "#676a70"}},
			},
			grass: []biomeGrassVariant{
				{filename: "grass_tuft.glb", spec: GrassSpec{Preset: GrassPresetTuft, Color: "#4c7a34"}},
				{filename: "grass_flower.glb", spec: GrassSpec{Preset: GrassPresetFlower, Color: "#487630", FlowerColor: "#e6c844"}},
			},
			treeRule:  biomeScatterRule{baseCount: 24, minSpacing: 4.5, minNormH: 0.25, maxNormH: 0.72, maxSlopeDeg: 30, waterClearance: 0.25, scaleMin: 0.80, scaleMax: 1.25, normalAlign: 0.0},
			rockRule:  biomeScatterRule{baseCount: 22, minSpacing: 3.2, minNormH: 0.24, maxNormH: 0.94, maxSlopeDeg: 48, waterClearance: 0.12, scaleMin: 0.72, scaleMax: 1.60, normalAlign: 0.35},
			grassRule: biomeScatterRule{baseCount: 52, minSpacing: 1.6, minNormH: 0.24, maxNormH: 0.66, maxSlopeDeg: 28, waterClearance: 0.15, scaleMin: 0.80, scaleMax: 1.30, normalAlign: 0.45},
		}
	}
}

func normalizeBiomeOptions(opts BiomeOptions) (BiomeOptions, error) {
	if opts.Preset == "" {
		opts.Preset = DefaultBiomePreset
	}
	p, err := ParseBiomePreset(string(opts.Preset))
	if err != nil {
		return opts, fmt.Errorf("biome: %w", err)
	}
	opts.Preset = p

	if opts.Size == 0 {
		opts.Size = DefaultBiomeSize
	}
	if math.IsNaN(opts.Size) || math.IsInf(opts.Size, 0) || opts.Size < MinBiomeSize || opts.Size > MaxBiomeSize {
		return opts, fmt.Errorf("biome: size must be between %.0f and %.0f metres, got %v", MinBiomeSize, MaxBiomeSize, opts.Size)
	}

	if opts.Density == 0 {
		opts.Density = DefaultBiomeDensity
	}
	if math.IsNaN(opts.Density) || math.IsInf(opts.Density, 0) || opts.Density < MinBiomeDensity || opts.Density > MaxBiomeDensity {
		return opts, fmt.Errorf("biome: density must be between %.1f and %.1f, got %v", MinBiomeDensity, MaxBiomeDensity, opts.Density)
	}
	return opts, nil
}

// SampleTerrainHeight evaluates the exact triangle-mesh elevation, unit surface normal,
// and slope angle (in degrees from +Y) on a BuildTerrain heightfield at world (x, z).
func SampleTerrainHeight(res *TerrainResult, x, z float64) (y float64, normal [3]float64, slopeDeg float64) {
	if res == nil || len(res.Heightfield) == 0 || res.Stats.ResX < 2 || res.Stats.ResZ < 2 {
		return 0, [3]float64{0, 1, 0}, 0
	}
	resX, resZ := res.Stats.ResX, res.Stats.ResZ
	sizeX, sizeZ, height := res.Stats.SizeX, res.Stats.SizeZ, res.Stats.Height

	u := clampF64(x/sizeX+0.5, 0, 1)
	v := clampF64(z/sizeZ+0.5, 0, 1)
	gx := u * float64(resX-1)
	gz := v * float64(resZ-1)

	cx := clampInt(int(math.Floor(gx)), 0, resX-2)
	cz := clampInt(int(math.Floor(gz)), 0, resZ-2)
	fx := clampF64(gx-float64(cx), 0, 1)
	fz := clampF64(gz-float64(cz), 0, 1)

	idx00 := cz*resX + cx
	h00 := res.Heightfield[idx00] * height
	h10 := res.Heightfield[idx00+1] * height
	h01 := res.Heightfield[idx00+resX] * height
	h11 := res.Heightfield[idx00+resX+1] * height

	stepX := sizeX / float64(resX-1)
	stepZ := sizeZ / float64(resZ-1)

	// Match the exact triangulation in buildTerrainMeshScene: (v00, v01, v11) and (v00, v11, v10).
	var dhdx, dhdz float64
	if fz >= fx {
		y = h00 + fx*(h11-h01) + fz*(h01-h00)
		dhdx = (h11 - h01) / stepX
		dhdz = (h01 - h00) / stepZ
	} else {
		y = h00 + fx*(h10-h00) + fz*(h11-h10)
		dhdx = (h10 - h00) / stepX
		dhdz = (h11 - h10) / stepZ
	}

	normal = unit3([3]float64{-dhdx, 1.0, -dhdz})
	if dot3(normal, normal) < 1e-12 {
		normal = [3]float64{0, 1, 0}
	}
	slopeDeg = math.Acos(clampF64(normal[1], -1, 1)) * 180.0 / math.Pi
	return y, normal, slopeDeg
}

// BuildBiome composes a complete deterministic game biome level: terrain heightfield mesh,
// optional biome-tinted water/lava plane, procedural tree/rock/grass/prop GLB assets,
// terrain-conforming scattered placements, calibrated mood lighting/sky/fog, vista camera rig,
// and a validated NSGo Game version-4 scene YAML document.
func BuildBiome(opts BiomeOptions) (*BiomeResult, error) {
	norm, err := normalizeBiomeOptions(opts)
	if err != nil {
		return nil, err
	}
	cfg := biomeConfigFor(norm.Preset)

	// 1. Build deterministic heightfield terrain tuned to the biome.
	terrainRes := clampInt(int(math.Round(norm.Size)), 48, 96)
	terrainHeight := norm.Size * cfg.heightRatio
	terrain, err := BuildTerrain(TerrainOptions{
		Name:          "terrain",
		Preset:        cfg.terrainPreset,
		ResX:          terrainRes,
		ResZ:          terrainRes,
		SizeX:         norm.Size,
		SizeZ:         norm.Size,
		Height:        terrainHeight,
		Seed:          norm.Seed,
		Octaves:       cfg.octaves,
		Scale:         cfg.terrainScale,
		ErodeDroplets: cfg.erodeDroplets,
		SkirtDepth:    math.Max(1.0, terrainHeight*0.12),
		UVScale:       math.Max(1.0, norm.Size/16.0),
		Roughness:     cfg.roughness,
	})
	if err != nil {
		return nil, fmt.Errorf("biome: terrain: %w", err)
	}

	assets := make([]BiomeAsset, 0, 12)
	assets = append(assets, BiomeAsset{
		Name:      "terrain.glb",
		Category:  "terrain",
		Scene:     terrain.Scene,
		Vertices:  terrain.Stats.Vertices,
		Triangles: terrain.Stats.Triangles,
	})

	// 2. Build water/lava plane when the biome includes water.
	var water *WaterMeshResult
	var waterLevelPtr *float64
	waterLevel := 0.0
	if cfg.hasWater {
		waterLevel = round6(cfg.waterNormLevel * terrainHeight)
		wl := waterLevel
		waterLevelPtr = &wl

		waterRes := clampInt(terrainRes*3/4, 32, 64)
		water, err = BuildWaterMesh(WaterMeshOptions{
			Name:       "water",
			Preset:     cfg.waterPreset,
			Seed:       norm.Seed + 101,
			Time:       1.25,
			Amplitude:  math.Min(0.28, terrainHeight*0.018),
			Choppiness: 0.65,
			SizeX:      norm.Size,
			SizeZ:      norm.Size,
			ResX:       waterRes,
			ResZ:       waterRes,
			UVScale:    math.Max(1.0, norm.Size/16.0),
		})
		if err != nil {
			return nil, fmt.Errorf("biome: water: %w", err)
		}
		if err := tintBiomeWater(water.Scene, cfg.waterColor, cfg.waterRoughness, cfg.waterEmissive); err != nil {
			return nil, fmt.Errorf("biome: tint water: %w", err)
		}
		assets = append(assets, BiomeAsset{
			Name:      "water.glb",
			Category:  "water",
			Scene:     water.Scene,
			Vertices:  water.Stats.Vertices,
			Triangles: water.Stats.Triangles,
		})
	}

	// 3. Build biome-appropriate hero and filler procedural prop GLBs.
	treeModels := make([]string, 0, len(cfg.trees))
	for i, tv := range cfg.trees {
		spec := tv.spec
		spec.Seed = norm.Seed + 1000 + int64(i)*37
		sc, stats, err := BuildTree(spec)
		if err != nil {
			return nil, fmt.Errorf("biome: build %s: %w", tv.filename, err)
		}
		assets = append(assets, BiomeAsset{
			Name:      tv.filename,
			Category:  "tree",
			Scene:     sc,
			Vertices:  stats.BarkVertices + stats.LeafVertices,
			Triangles: stats.BarkTriangles + stats.LeafTriangles,
		})
		treeModels = append(treeModels, tv.filename)
	}

	rockModels := make([]string, 0, len(cfg.rocks))
	for i, rv := range cfg.rocks {
		spec := rv.spec
		spec.Seed = norm.Seed + 2000 + int64(i)*53
		spec.Subdiv = DefaultRockSubdiv
		sc, stats, err := BuildRock(spec)
		if err != nil {
			return nil, fmt.Errorf("biome: build %s: %w", rv.filename, err)
		}
		assets = append(assets, BiomeAsset{
			Name:      rv.filename,
			Category:  "rock",
			Scene:     sc,
			Vertices:  stats.Vertices,
			Triangles: stats.Triangles,
		})
		rockModels = append(rockModels, rv.filename)
	}

	grassModels := make([]string, 0, len(cfg.grass))
	for i, gv := range cfg.grass {
		spec := gv.spec
		spec.Seed = norm.Seed + 3000 + int64(i)*71
		sc, stats, err := BuildGrass(spec)
		if err != nil {
			return nil, fmt.Errorf("biome: build %s: %w", gv.filename, err)
		}
		assets = append(assets, BiomeAsset{
			Name:      gv.filename,
			Category:  "grass",
			Scene:     sc,
			Vertices:  stats.Vertices,
			Triangles: stats.Triangles,
		})
		grassModels = append(grassModels, gv.filename)
	}

	propModels := make([]string, 0, len(cfg.props))
	for i, pv := range cfg.props {
		switch {
		case pv.propSpec != nil:
			spec := *pv.propSpec
			spec.Seed = norm.Seed + 4000 + int64(i)*89
			sc, stats, err := BuildProp(spec)
			if err != nil {
				return nil, fmt.Errorf("biome: build %s: %w", pv.filename, err)
			}
			assets = append(assets, BiomeAsset{
				Name:      pv.filename,
				Category:  "prop",
				Scene:     sc,
				Vertices:  stats.Vertices,
				Triangles: stats.Triangles,
			})
			propModels = append(propModels, pv.filename)
		case pv.archSpec != nil:
			sc, stats, err := BuildArchPiece(*pv.archSpec)
			if err != nil {
				return nil, fmt.Errorf("biome: build %s: %w", pv.filename, err)
			}
			assets = append(assets, BiomeAsset{
				Name:      pv.filename,
				Category:  "prop",
				Scene:     sc,
				Vertices:  stats.Vertices,
				Triangles: stats.Triangles,
			})
			propModels = append(propModels, pv.filename)
		}
	}

	// 4. Scatter terrain-conforming placements in priority order: props -> trees -> rocks -> grass.
	rng := newTreeRNG(norm.Seed ^ 0x42696f6d65536361) // "BiomeSca"
	areaScale := (norm.Size / DefaultBiomeSize) * (norm.Size / DefaultBiomeSize)
	scaleTarget := func(base int) int {
		if base <= 0 {
			return 0
		}
		n := int(math.Round(float64(base) * areaScale * norm.Density))
		return clampInt(n, 1, maxBiomeInstancesPerCategory)
	}

	var occupied []biomeOccupiedSpot
	var placements []BiomePlacement
	var counts BiomeInstanceCounts

	if len(propModels) > 0 && cfg.propRule.baseCount > 0 {
		placed := scatterBiomeCategory(
			"prop", propModels, cfg.propRule, scaleTarget(cfg.propRule.baseCount),
			terrain, cfg.hasWater, waterLevel, &occupied, rng,
		)
		placements = append(placements, placed...)
		counts.Props = len(placed)
	}
	if len(treeModels) > 0 && cfg.treeRule.baseCount > 0 {
		placed := scatterBiomeCategory(
			"tree", treeModels, cfg.treeRule, scaleTarget(cfg.treeRule.baseCount),
			terrain, cfg.hasWater, waterLevel, &occupied, rng,
		)
		placements = append(placements, placed...)
		counts.Trees = len(placed)
	}
	if len(rockModels) > 0 && cfg.rockRule.baseCount > 0 {
		placed := scatterBiomeCategory(
			"rock", rockModels, cfg.rockRule, scaleTarget(cfg.rockRule.baseCount),
			terrain, cfg.hasWater, waterLevel, &occupied, rng,
		)
		placements = append(placements, placed...)
		counts.Rocks = len(placed)
	}
	if len(grassModels) > 0 && cfg.grassRule.baseCount > 0 {
		placed := scatterBiomeCategory(
			"grass", grassModels, cfg.grassRule, scaleTarget(cfg.grassRule.baseCount),
			terrain, cfg.hasWater, waterLevel, &occupied, rng,
		)
		placements = append(placements, placed...)
		counts.Grass = len(placed)
	}
	counts.Total = counts.Props + counts.Trees + counts.Rocks + counts.Grass

	// 5. Assemble complete NSGo Game version-4 SceneDoc with vista camera, assets, and mood lighting.
	doc := buildBiomeSceneDoc(norm, cfg, terrain, cfg.hasWater, waterLevel, placements)
	if _, err := ApplyMood(doc, cfg.moodPreset, cfg.moodOpts); err != nil {
		return nil, fmt.Errorf("biome: apply mood %q: %w", cfg.moodPreset, err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("biome: validate scene: %w", err)
	}
	sceneYAML, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("biome: encode scene: %w", err)
	}

	// 6. Compute world bounds and summary.
	half := norm.Size * 0.5
	maxY := terrain.Stats.MaxElevation
	if counts.Trees > 0 {
		maxY += 9.0
	} else if counts.Props > 0 {
		maxY += 4.0
	}
	minY := terrain.Stats.MinElevation
	if cfg.hasWater && waterLevel < minY {
		minY = waterLevel
	}
	assetNames := make([]string, len(assets))
	for i, a := range assets {
		assetNames[i] = a.Name
	}

	summary := BiomeSummary{
		Biome:      string(norm.Preset),
		Seed:       norm.Seed,
		Size:       round6(norm.Size),
		Density:    round6(norm.Density),
		Mood:       cfg.moodPreset,
		HasWater:   cfg.hasWater,
		WaterLevel: waterLevelPtr,
		Bounds: Box{
			Min: [3]float64{round6(-half), round6(minY), round6(-half)},
			Max: [3]float64{round6(half), round6(maxY), round6(half)},
		},
		Counts:    counts,
		Assets:    assetNames,
		SceneFile: "biome.scene.yaml",
	}

	return &BiomeResult{
		Summary:    summary,
		SceneDoc:   doc,
		SceneYAML:  sceneYAML,
		Assets:     assets,
		Placements: placements,
		Terrain:    terrain,
		Water:      water,
	}, nil
}

type biomeOccupiedSpot struct {
	x, z     float64
	radius   float64
	category string
}

func scatterBiomeCategory(
	category string,
	models []string,
	rule biomeScatterRule,
	target int,
	terrain *TerrainResult,
	hasWater bool,
	waterLevel float64,
	occupied *[]biomeOccupiedSpot,
	rng *treeRNG,
) []BiomePlacement {
	if target <= 0 || len(models) == 0 {
		return nil
	}

	sizeX := terrain.Stats.SizeX
	sizeZ := terrain.Stats.SizeZ
	height := terrain.Stats.Height
	marginX := sizeX * 0.06
	marginZ := sizeZ * 0.06
	spanX := sizeX - 2*marginX
	spanZ := sizeZ - 2*marginZ
	if spanX <= 0 || spanZ <= 0 {
		return nil
	}

	minY := rule.minNormH * height
	maxY := rule.maxNormH * height
	if hasWater {
		waterFloor := waterLevel + math.Max(rule.waterClearance, 0.08)
		if waterFloor > minY {
			minY = waterFloor
		}
	}

	// Obstacle clearance radius for cross-category spacing.
	ownRadius := rule.minSpacing * 0.5
	maxAttempts := max(target*40, 400)
	placed := make([]BiomePlacement, 0, target)

	for attempt := 0; attempt < maxAttempts && len(placed) < target; attempt++ {
		x := (rng.float64() - 0.5) * spanX
		z := (rng.float64() - 0.5) * spanZ

		y, normal, slopeDeg := SampleTerrainHeight(terrain, x, z)
		if y < minY || y > maxY {
			continue
		}
		if slopeDeg > rule.maxSlopeDeg {
			continue
		}

		// Enforce minimum spacing against already placed objects.
		tooClose := false
		for _, occ := range *occupied {
			dx := x - occ.x
			dz := z - occ.z
			minDist := rule.minSpacing
			if occ.category != category {
				if category == "grass" {
					// Grass can cluster closer to trees/rocks than trees do to each other.
					minDist = math.Min(rule.minSpacing, 0.9)
				} else {
					minDist = math.Max(ownRadius+occ.radius, math.Min(rule.minSpacing, occ.radius*2.0))
				}
			}
			if dx*dx+dz*dz < minDist*minDist {
				tooClose = true
				break
			}
		}
		if tooClose {
			continue
		}

		modelIdx := int(rng.nextUint64() % uint64(len(models)))
		scale := rule.scaleMin + rng.float64()*(rule.scaleMax-rule.scaleMin)
		yaw := rng.float64() * 2.0 * math.Pi

		var rotX, rotZ float64
		if rule.normalAlign > 0 {
			// Blend upright +Y toward terrain normal for natural ground-hugging tilt.
			pitch := math.Asin(clampF64(-normal[2], -0.8, 0.8)) * rule.normalAlign
			roll := math.Asin(clampF64(normal[0], -0.8, 0.8)) * rule.normalAlign
			rotX = pitch
			rotZ = roll
		}

		id := fmt.Sprintf("%s_%03d", category, len(placed)+1)
		placed = append(placed, BiomePlacement{
			ID:       id,
			Category: category,
			Model:    models[modelIdx],
			Position: [3]float64{round6(x), round6(y), round6(z)},
			Rotation: [3]float64{round6(rotX), round6(yaw), round6(rotZ)},
			Scale:    round6(scale),
			SlopeDeg: round6(slopeDeg),
		})
		*occupied = append(*occupied, biomeOccupiedSpot{
			x:        x,
			z:        z,
			radius:   ownRadius,
			category: category,
		})
	}
	return placed
}

func tintBiomeWater(sc *Scene, hexColor string, roughness float32, emissiveHex string) error {
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 || len(sc.Built.Drawables[0].Parts) == 0 {
		return nil
	}
	col, err := parseCurveColor(hexColor)
	if err != nil {
		return err
	}
	mat := &sc.Built.Drawables[0].Parts[0].Material
	mat.BaseColor = col
	mat.Roughness = roughness
	if emissiveHex != "" {
		em, err := parseCurveColor(emissiveHex)
		if err != nil {
			return err
		}
		mat.Emissive = math3d.Vec3{X: em.X * 1.6, Y: em.Y * 1.6, Z: em.Z * 1.6}
	}
	return nil
}

func buildBiomeSceneDoc(
	opts BiomeOptions,
	cfg biomeConfig,
	terrain *TerrainResult,
	hasWater bool,
	waterLevel float64,
	placements []BiomePlacement,
) *sceneformat.SceneDoc {
	size := opts.Size
	height := terrain.Stats.Height

	// Primary vista camera positioned at an elevated corner overlooking the biome center.
	camX := size * 0.42
	camZ := size * 0.42
	cornerY, _, _ := SampleTerrainHeight(terrain, camX, camZ)
	camY := math.Max(cornerY+height*0.55, terrain.Stats.MaxElevation+height*0.25)
	targetY := terrain.Stats.MeanElevation
	if hasWater && waterLevel > targetY {
		targetY = waterLevel
	}
	camPitch, camYaw := lookAtEuler(camX, camY, camZ, 0, targetY, 0)

	fov := float32(50)
	near := float32(0.2)
	far := float32(math.Max(500, size*10))

	// Secondary overview camera from the opposite elevated corner.
	ovX := -size * 0.46
	ovZ := -size * 0.46
	ovY := terrain.Stats.MaxElevation + size*0.38
	ovPitch, ovYaw := lookAtEuler(ovX, ovY, ovZ, 0, targetY, 0)

	objects := make([]sceneformat.ObjectDoc, 0, len(placements)+4)
	objects = append(objects,
		sceneformat.ObjectDoc{
			ID:   "vista_cam",
			Name: "Vista Camera",
			X:    roundF32Signed(camX),
			Y:    roundF32Signed(camY),
			PosZ: roundF32Signed(camZ),
			RotX: roundF32Signed(camPitch),
			RotY: roundF32Signed(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		sceneformat.ObjectDoc{
			ID:   "overview_cam",
			Name: "Overview Camera",
			X:    roundF32Signed(ovX),
			Y:    roundF32Signed(ovY),
			PosZ: roundF32Signed(ovZ),
			RotX: roundF32Signed(ovPitch),
			RotY: roundF32Signed(ovYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:  &fov,
				Near: &near,
				Far:  &far,
			},
		},
		sceneformat.ObjectDoc{
			ID:     "terrain",
			Name:   "Terrain",
			Groups: []string{"terrain"},
			Model:  "terrain.glb",
		},
	)

	if hasWater {
		objects = append(objects, sceneformat.ObjectDoc{
			ID:     "water",
			Name:   "Water",
			Groups: []string{"water"},
			Y:      roundF32Signed(waterLevel),
			Model:  "water.glb",
		})
	}

	for _, p := range placements {
		sc := roundF32Signed(p.Scale)
		sx, sy, sz := sc, sc, sc
		objects = append(objects, sceneformat.ObjectDoc{
			ID:     p.ID,
			Groups: []string{p.Category},
			X:      roundF32Signed(p.Position[0]),
			Y:      roundF32Signed(p.Position[1]),
			PosZ:   roundF32Signed(p.Position[2]),
			RotX:   roundF32Signed(p.Rotation[0]),
			RotY:   roundF32Signed(p.Rotation[1]),
			RotZ:   roundF32Signed(p.Rotation[2]),
			ScaleX: &sx,
			ScaleY: &sy,
			ScaleZ: &sz,
			Model:  p.Model,
		})
	}

	title := strings.ToUpper(string(opts.Preset)[:1]) + string(opts.Preset)[1:] + " Biome"
	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// lookAtEuler computes (pitch, yaw) in radians for a 3D camera whose forward axis is local -Z
// under the Rz * Ry * Rx rotation convention.
func lookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(clampF64(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

// roundF32Signed rounds v to 4 decimal places preserving sign and normalizing -0 to 0.
func roundF32Signed(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
