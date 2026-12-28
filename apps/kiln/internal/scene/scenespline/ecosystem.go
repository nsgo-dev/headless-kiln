package scenespline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// EcosystemPreset identifies a built-in multi-layer ecological scatter preset.
type EcosystemPreset string

const (
	EcosystemPresetTemperateForest EcosystemPreset = "temperate-forest"
	EcosystemPresetAlpineMeadow    EcosystemPreset = "alpine-meadow"
	EcosystemPresetAridScrub       EcosystemPreset = "arid-scrub"
	EcosystemPresetSwampMarsh      EcosystemPreset = "swamp-marsh"
	EcosystemPresetBorealTaiga     EcosystemPreset = "boreal-taiga"
	EcosystemPresetTropicalJungle  EcosystemPreset = "tropical-jungle"
)

// Ecosystem layer names in ecological succession order.
const (
	EcosystemLayerCanopy = "canopy"
	EcosystemLayerShrub  = "shrub"
	EcosystemLayerRock   = "rock"
	EcosystemLayerGrass  = "grass"
)

// Ecosystem defaults and bounds.
const (
	EcosystemManifestVersion = 1

	DefaultEcosystemPreset       = EcosystemPresetTemperateForest
	DefaultEcosystemDensity      = 1.0
	MinEcosystemDensity          = 0.1
	MaxEcosystemDensity          = 5.0
	DefaultEcosystemMaxInstances = 500
	MinEcosystemMaxInstances     = 1
	MaxEcosystemMaxInstances     = 50000
	DefaultEcosystemSeed         = int64(42)
)

var ecosystemPresets = []EcosystemPreset{
	EcosystemPresetTemperateForest,
	EcosystemPresetAlpineMeadow,
	EcosystemPresetAridScrub,
	EcosystemPresetSwampMarsh,
	EcosystemPresetBorealTaiga,
	EcosystemPresetTropicalJungle,
}

// EcosystemPresets returns the canonical ordered list of ecological preset names.
func EcosystemPresets() []string {
	out := make([]string, len(ecosystemPresets))
	for i, p := range ecosystemPresets {
		out[i] = string(p)
	}
	return out
}

// ParseEcosystemPreset validates and normalizes an ecological preset name.
func ParseEcosystemPreset(name string) (EcosystemPreset, error) {
	p := EcosystemPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(ecosystemPresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown ecosystem preset %q (valid: %s)", name, strings.Join(EcosystemPresets(), ", "))
}

// EcosystemOptions configures multi-layer ecological scattering over a terrain mesh.
type EcosystemOptions struct {
	Preset        EcosystemPreset // temperate-forest|alpine-meadow|arid-scrub|swamp-marsh|boreal-taiga|tropical-jungle
	Density       float64         // density multiplier in [0.1, 5.0] (default 1.0)
	HasWaterLevel bool            // when true, exclude terrain below WaterLevel
	WaterLevel    float64         // world Y waterline elevation in metres
	MaxInstances  int             // global cap across all layers (default 500)
	Seed          int64           // deterministic RNG seed (default 42)
	TerrainFile   string          // relative terrain GLB filename in output dir (default "terrain.glb")
}

// EcosystemAsset holds one generated prototype GLB-ready asset in an ecosystem bundle.
type EcosystemAsset struct {
	Name      string
	Layer     string
	Scene     *sceneclothedit1.Scene
	Vertices  int
	Triangles int
	Parts     int
}

// EcosystemInstance records one GPU-instancing-ready world placement.
type EcosystemInstance struct {
	ID           string     `json:"id"`
	Layer        string     `json:"layer"`
	Prototype    string     `json:"prototype"`
	Position     [3]float64 `json:"position"`
	Rotation     [4]float64 `json:"rotation"` // unit quaternion [x, y, z, w]
	Euler        [3]float64 `json:"euler"`    // YXZ Euler radians [rx, ry, rz]
	Scale        [3]float64 `json:"scale"`
	Normal       [3]float64 `json:"normal"`
	SlopeDeg     float64    `json:"slopeDeg"`
	CanopyShade  float64    `json:"canopyShade"`
	CanopyRadius float64    `json:"canopyRadius,omitempty"`
}

// EcosystemLayerManifest groups all placed instances and draw-call stats for one ecological layer.
type EcosystemLayerManifest struct {
	Layer            string              `json:"layer"`
	Prototype        string              `json:"prototype"`
	InstanceCount    int                 `json:"instanceCount"`
	PartsPerInstance int                 `json:"partsPerInstance"`
	BeforeDrawCalls  int                 `json:"beforeDrawCalls"`
	AfterDrawCalls   int                 `json:"afterDrawCalls"`
	DensityPerM2     float64             `json:"densityPerM2"`
	MeanSlopeDeg     float64             `json:"meanSlopeDeg"`
	MeanCanopyShade  float64             `json:"meanCanopyShade"`
	Instances        []EcosystemInstance `json:"instances"`
}

// EcosystemLayerCounts summarizes instance counts across the four ecological layers.
type EcosystemLayerCounts struct {
	Canopy int `json:"canopy"`
	Shrub  int `json:"shrub"`
	Rock   int `json:"rock"`
	Grass  int `json:"grass"`
	Total  int `json:"total"`
}

// EcosystemStats summarizes ecological density, slope distribution, canopy shade, and GPU batching.
type EcosystemStats struct {
	TerrainAreaM2          float64              `json:"terrainAreaM2"`
	EligibleAreaM2         float64              `json:"eligibleAreaM2"`
	TotalInstances         int                  `json:"totalInstances"`
	DensityPerM2           float64              `json:"densityPerM2"`
	DrawCallBatches        int                  `json:"drawCallBatches"`
	BeforeDrawCalls        int                  `json:"beforeDrawCalls"`
	AfterDrawCalls         int                  `json:"afterDrawCalls"`
	DrawCallReductionRatio float64              `json:"drawCallReductionRatio"`
	LayerCounts            EcosystemLayerCounts `json:"layerCounts"`
	MeanSlopeDeg           map[string]float64   `json:"meanSlopeDeg"`
	MeanCanopyShade        map[string]float64   `json:"meanCanopyShade"`
}

// EcosystemManifest is the top-level JSON manifest written to ecosystem.json.
type EcosystemManifest struct {
	FormatVersion int                      `json:"formatVersion"`
	Preset        string                   `json:"preset"`
	Seed          int64                    `json:"seed"`
	Density       float64                  `json:"density"`
	WaterLevel    *float64                 `json:"waterLevel,omitempty"`
	MaxInstances  int                      `json:"maxInstances"`
	TerrainFile   string                   `json:"terrainFile"`
	SceneFile     string                   `json:"sceneFile"`
	Mood          string                   `json:"mood"`
	Bounds        scenecore4.Box           `json:"bounds"`
	Stats         EcosystemStats           `json:"stats"`
	Layers        []EcosystemLayerManifest `json:"layers"`
}

// EcosystemResult holds the complete generated ecosystem: manifest, validated SceneDoc,
// encoded scene YAML, prototype GLB-ready assets, and flat instance list.
type EcosystemResult struct {
	Manifest     EcosystemManifest
	ManifestJSON []byte
	SceneDoc     *sceneformat.SceneDoc
	SceneYAML    []byte
	Assets       []EcosystemAsset
	Instances    []EcosystemInstance
}

type ecosystemPresetConfig struct {
	moodPreset     string
	moodOpts       scenelighting.MoodOptions
	canopySpec     scenevfx.TreeSpec
	canopyRadius   float64 // base canopy shade radius at scale 1.0
	trunkClearance float64 // base trunk exclusion radius at scale 1.0
	shrubSpec      BushSpec
	shrubShadeBias float64 // 0..1 affinity for canopy edge / shade zones
	rockSpec       sceneperf.RockSpec
	rockFootprint  float64 // base boulder exclusion footprint radius for grass at scale 1.0
	grassSpec      scenevfx.GrassSpec
	canopyRule     scenescatter.ScatterLayerRule
	shrubRule      scenescatter.ScatterLayerRule
	rockRule       scenescatter.ScatterLayerRule
	grassRule      scenescatter.ScatterLayerRule
}

func ecosystemConfigFor(preset EcosystemPreset) ecosystemPresetConfig {
	flatTrue := true
	strataHigh := 0.72

	switch preset {
	case EcosystemPresetAlpineMeadow:
		return ecosystemPresetConfig{
			moodPreset:     "snow",
			moodOpts:       scenelighting.MoodOptions{Intensity: 1.05, Fog: 0.65},
			canopySpec:     scenevfx.TreeSpec{Preset: scenevfx.TreePresetPine, Height: 7.8, LeafColor: "#264d2b"},
			canopyRadius:   3.2,
			trunkClearance: 1.15,
			shrubSpec:      BushSpec{Type: BushTypeShrub, Season: BushSeasonSummer, Width: 1.25, Height: 0.95},
			shrubShadeBias: 0.65,
			rockSpec:       sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#7c8085"},
			rockFootprint:  1.35,
			grassSpec:      scenevfx.GrassSpec{Preset: scenevfx.GrassPresetFlower, Height: 0.46, Color: "#4c7d34", FlowerColor: "#e6c844"},
			canopyRule: scenescatter.ScatterLayerRule{
				Per100M2: 0.9, MinSpacing: 4.8, MinNormH: 0.05, MaxNormH: 0.72,
				MinSlopeDeg: 0, MaxSlopeDeg: 26, WaterClearance: 0.25,
				ScaleMin: 0.80, ScaleMax: 1.25, NormalAlign: 0.04,
			},
			shrubRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.8, MinSpacing: 2.0, MinNormH: 0.04, MaxNormH: 0.78,
				MinSlopeDeg: 0, MaxSlopeDeg: 32, WaterClearance: 0.15,
				ScaleMin: 0.75, ScaleMax: 1.20, NormalAlign: 0.25,
			},
			rockRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.6, MinSpacing: 2.6, MinNormH: 0.10, MaxNormH: 1.0,
				MinSlopeDeg: 15, MaxSlopeDeg: 55, WaterClearance: 0.10,
				ScaleMin: 0.75, ScaleMax: 1.55, NormalAlign: 0.75,
			},
			grassRule: scenescatter.ScatterLayerRule{
				Per100M2: 7.5, MinSpacing: 1.1, MinNormH: 0.02, MaxNormH: 0.80,
				MinSlopeDeg: 0, MaxSlopeDeg: 30, WaterClearance: 0.10,
				ScaleMin: 0.75, ScaleMax: 1.30, NormalAlign: 0.50,
			},
		}

	case EcosystemPresetAridScrub:
		return ecosystemPresetConfig{
			moodPreset:     "desert",
			moodOpts:       scenelighting.MoodOptions{Intensity: 1.05, Fog: 0.75},
			canopySpec:     scenevfx.TreeSpec{Preset: scenevfx.TreePresetDead, Height: 4.6, BarkColor: "#8c7456"},
			canopyRadius:   2.6,
			trunkClearance: 1.05,
			shrubSpec:      BushSpec{Type: BushTypeDesertCactus, Season: BushSeasonSummer, Width: 1.1, Height: 1.8},
			shrubShadeBias: 0.50,
			rockSpec:       sceneperf.RockSpec{Preset: sceneperf.RockPresetSlab, Strata: &strataHigh, FlatBottom: &flatTrue, Color: "#b58656"},
			rockFootprint:  1.45,
			grassSpec:      scenevfx.GrassSpec{Preset: scenevfx.GrassPresetWheat, Height: 0.58, Color: "#bda052"},
			canopyRule: scenescatter.ScatterLayerRule{
				Per100M2: 0.5, MinSpacing: 6.5, MinNormH: 0.04, MaxNormH: 0.85,
				MinSlopeDeg: 0, MaxSlopeDeg: 24, WaterClearance: 0.20,
				ScaleMin: 0.80, ScaleMax: 1.20, NormalAlign: 0.05,
			},
			shrubRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.5, MinSpacing: 2.4, MinNormH: 0.02, MaxNormH: 0.88,
				MinSlopeDeg: 0, MaxSlopeDeg: 30, WaterClearance: 0.12,
				ScaleMin: 0.75, ScaleMax: 1.25, NormalAlign: 0.20,
			},
			rockRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.8, MinSpacing: 2.8, MinNormH: 0.02, MaxNormH: 1.0,
				MinSlopeDeg: 15, MaxSlopeDeg: 55, WaterClearance: 0.08,
				ScaleMin: 0.80, ScaleMax: 1.65, NormalAlign: 0.80,
			},
			grassRule: scenescatter.ScatterLayerRule{
				Per100M2: 4.5, MinSpacing: 1.4, MinNormH: 0.02, MaxNormH: 0.82,
				MinSlopeDeg: 0, MaxSlopeDeg: 28, WaterClearance: 0.08,
				ScaleMin: 0.75, ScaleMax: 1.25, NormalAlign: 0.45,
			},
		}

	case EcosystemPresetSwampMarsh:
		return ecosystemPresetConfig{
			moodPreset:     "forest",
			moodOpts:       scenelighting.MoodOptions{Intensity: 0.85, Fog: 1.35},
			canopySpec:     scenevfx.TreeSpec{Preset: scenevfx.TreePresetOak, Height: 6.8, BarkColor: "#4a3e32", LeafColor: "#325228"},
			canopyRadius:   3.8,
			trunkClearance: 1.30,
			shrubSpec:      BushSpec{Type: BushTypeFernCluster, Season: BushSeasonSummer, Width: 1.35, Height: 0.85},
			shrubShadeBias: 0.85,
			rockSpec:       sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#596152"},
			rockFootprint:  1.25,
			grassSpec:      scenevfx.GrassSpec{Preset: scenevfx.GrassPresetFern, Height: 0.56, Color: "#2f5e28"},
			canopyRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.2, MinSpacing: 4.5, MinNormH: 0.02, MaxNormH: 0.90,
				MinSlopeDeg: 0, MaxSlopeDeg: 25, WaterClearance: 0.15,
				ScaleMin: 0.82, ScaleMax: 1.24, NormalAlign: 0.03,
			},
			shrubRule: scenescatter.ScatterLayerRule{
				Per100M2: 2.6, MinSpacing: 1.8, MinNormH: 0.01, MaxNormH: 0.92,
				MinSlopeDeg: 0, MaxSlopeDeg: 32, WaterClearance: 0.08,
				ScaleMin: 0.80, ScaleMax: 1.30, NormalAlign: 0.30,
			},
			rockRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.1, MinSpacing: 2.8, MinNormH: 0.02, MaxNormH: 1.0,
				MinSlopeDeg: 15, MaxSlopeDeg: 55, WaterClearance: 0.08,
				ScaleMin: 0.70, ScaleMax: 1.45, NormalAlign: 0.72,
			},
			grassRule: scenescatter.ScatterLayerRule{
				Per100M2: 7.0, MinSpacing: 1.1, MinNormH: 0.01, MaxNormH: 0.90,
				MinSlopeDeg: 0, MaxSlopeDeg: 30, WaterClearance: 0.06,
				ScaleMin: 0.80, ScaleMax: 1.35, NormalAlign: 0.50,
			},
		}

	case EcosystemPresetBorealTaiga:
		return ecosystemPresetConfig{
			moodPreset:     "snow",
			moodOpts:       scenelighting.MoodOptions{Intensity: 0.95, Fog: 0.90},
			canopySpec:     scenevfx.TreeSpec{Preset: scenevfx.TreePresetPine, Height: 9.2, BarkColor: "#4a3527", LeafColor: "#214228"},
			canopyRadius:   3.0,
			trunkClearance: 1.10,
			shrubSpec:      BushSpec{Type: BushTypeBerryBush, Season: BushSeasonAutumn, Width: 1.3, Height: 1.0},
			shrubShadeBias: 0.75,
			rockSpec:       sceneperf.RockSpec{Preset: sceneperf.RockPresetCliff, FlatBottom: &flatTrue, Color: "#666b70"},
			rockFootprint:  1.40,
			grassSpec:      scenevfx.GrassSpec{Preset: scenevfx.GrassPresetMoss, Height: 0.20, Color: "#3d632a"},
			canopyRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.5, MinSpacing: 4.0, MinNormH: 0.04, MaxNormH: 0.86,
				MinSlopeDeg: 0, MaxSlopeDeg: 28, WaterClearance: 0.22,
				ScaleMin: 0.82, ScaleMax: 1.28, NormalAlign: 0.02,
			},
			shrubRule: scenescatter.ScatterLayerRule{
				Per100M2: 2.0, MinSpacing: 1.9, MinNormH: 0.03, MaxNormH: 0.86,
				MinSlopeDeg: 0, MaxSlopeDeg: 32, WaterClearance: 0.14,
				ScaleMin: 0.75, ScaleMax: 1.20, NormalAlign: 0.25,
			},
			rockRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.5, MinSpacing: 2.6, MinNormH: 0.06, MaxNormH: 1.0,
				MinSlopeDeg: 15, MaxSlopeDeg: 55, WaterClearance: 0.10,
				ScaleMin: 0.72, ScaleMax: 1.55, NormalAlign: 0.78,
			},
			grassRule: scenescatter.ScatterLayerRule{
				Per100M2: 6.5, MinSpacing: 1.2, MinNormH: 0.02, MaxNormH: 0.84,
				MinSlopeDeg: 0, MaxSlopeDeg: 30, WaterClearance: 0.10,
				ScaleMin: 0.80, ScaleMax: 1.30, NormalAlign: 0.50,
			},
		}

	case EcosystemPresetTropicalJungle:
		return ecosystemPresetConfig{
			moodPreset:     "forest",
			moodOpts:       scenelighting.MoodOptions{Intensity: 1.10, Fog: 1.05},
			canopySpec:     scenevfx.TreeSpec{Preset: scenevfx.TreePresetOak, Height: 8.8, BarkColor: "#54402f", LeafColor: "#286624"},
			canopyRadius:   4.4,
			trunkClearance: 1.35,
			shrubSpec:      BushSpec{Type: BushTypeFernCluster, Season: BushSeasonSpring, Width: 1.5, Height: 1.05},
			shrubShadeBias: 0.90,
			rockSpec:       sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#5e6456"},
			rockFootprint:  1.30,
			grassSpec:      scenevfx.GrassSpec{Preset: scenevfx.GrassPresetFern, Height: 0.65, Color: "#2b7028"},
			canopyRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.6, MinSpacing: 4.2, MinNormH: 0.02, MaxNormH: 0.88,
				MinSlopeDeg: 0, MaxSlopeDeg: 28, WaterClearance: 0.18,
				ScaleMin: 0.85, ScaleMax: 1.30, NormalAlign: 0.03,
			},
			shrubRule: scenescatter.ScatterLayerRule{
				Per100M2: 3.0, MinSpacing: 1.6, MinNormH: 0.01, MaxNormH: 0.92,
				MinSlopeDeg: 0, MaxSlopeDeg: 34, WaterClearance: 0.10,
				ScaleMin: 0.80, ScaleMax: 1.35, NormalAlign: 0.30,
			},
			rockRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.2, MinSpacing: 2.8, MinNormH: 0.04, MaxNormH: 1.0,
				MinSlopeDeg: 15, MaxSlopeDeg: 55, WaterClearance: 0.10,
				ScaleMin: 0.72, ScaleMax: 1.50, NormalAlign: 0.75,
			},
			grassRule: scenescatter.ScatterLayerRule{
				Per100M2: 8.5, MinSpacing: 1.0, MinNormH: 0.01, MaxNormH: 0.90,
				MinSlopeDeg: 0, MaxSlopeDeg: 32, WaterClearance: 0.08,
				ScaleMin: 0.85, ScaleMax: 1.40, NormalAlign: 0.55,
			},
		}

	default: // EcosystemPresetTemperateForest
		return ecosystemPresetConfig{
			moodPreset:     "forest",
			moodOpts:       scenelighting.MoodOptions{Intensity: 1.0, Fog: 0.80},
			canopySpec:     scenevfx.TreeSpec{Preset: scenevfx.TreePresetOak, Height: 7.4, BarkColor: "#5c4330", LeafColor: "#3c6e2c"},
			canopyRadius:   3.6,
			trunkClearance: 1.25,
			shrubSpec:      BushSpec{Type: BushTypeBerryBush, Season: BushSeasonSummer, Width: 1.4, Height: 1.1},
			shrubShadeBias: 0.80,
			rockSpec:       sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#75736c"},
			rockFootprint:  1.35,
			grassSpec:      scenevfx.GrassSpec{Preset: scenevfx.GrassPresetTuft, Height: 0.45, Color: "#4a7d2e"},
			canopyRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.3, MinSpacing: 4.5, MinNormH: 0.04, MaxNormH: 0.84,
				MinSlopeDeg: 0, MaxSlopeDeg: 28, WaterClearance: 0.20,
				ScaleMin: 0.82, ScaleMax: 1.24, NormalAlign: 0.03,
			},
			shrubRule: scenescatter.ScatterLayerRule{
				Per100M2: 2.2, MinSpacing: 1.8, MinNormH: 0.03, MaxNormH: 0.88,
				MinSlopeDeg: 0, MaxSlopeDeg: 32, WaterClearance: 0.12,
				ScaleMin: 0.78, ScaleMax: 1.25, NormalAlign: 0.25,
			},
			rockRule: scenescatter.ScatterLayerRule{
				Per100M2: 1.4, MinSpacing: 2.7, MinNormH: 0.04, MaxNormH: 1.0,
				MinSlopeDeg: 15, MaxSlopeDeg: 55, WaterClearance: 0.10,
				ScaleMin: 0.75, ScaleMax: 1.55, NormalAlign: 0.75,
			},
			grassRule: scenescatter.ScatterLayerRule{
				Per100M2: 7.5, MinSpacing: 1.1, MinNormH: 0.02, MaxNormH: 0.88,
				MinSlopeDeg: 0, MaxSlopeDeg: 30, WaterClearance: 0.10,
				ScaleMin: 0.80, ScaleMax: 1.30, NormalAlign: 0.50,
			},
		}
	}
}

func normalizeEcosystemOptions(opts EcosystemOptions) (EcosystemOptions, error) {
	if opts.Preset == "" {
		opts.Preset = DefaultEcosystemPreset
	}
	p, err := ParseEcosystemPreset(string(opts.Preset))
	if err != nil {
		return opts, fmt.Errorf("ecosystem: %w", err)
	}
	opts.Preset = p

	if opts.Density == 0 {
		opts.Density = DefaultEcosystemDensity
	}
	if math.IsNaN(opts.Density) || math.IsInf(opts.Density, 0) || opts.Density < MinEcosystemDensity || opts.Density > MaxEcosystemDensity {
		return opts, fmt.Errorf("ecosystem: density must be between %.1f and %.1f, got %v", MinEcosystemDensity, MaxEcosystemDensity, opts.Density)
	}

	if opts.HasWaterLevel && (math.IsNaN(opts.WaterLevel) || math.IsInf(opts.WaterLevel, 0)) {
		return opts, fmt.Errorf("ecosystem: water-level must be finite, got %v", opts.WaterLevel)
	}

	if opts.MaxInstances == 0 {
		opts.MaxInstances = DefaultEcosystemMaxInstances
	}
	if opts.MaxInstances < MinEcosystemMaxInstances || opts.MaxInstances > MaxEcosystemMaxInstances {
		return opts, fmt.Errorf("ecosystem: max-instances must be between %d and %d, got %d", MinEcosystemMaxInstances, MaxEcosystemMaxInstances, opts.MaxInstances)
	}

	if strings.TrimSpace(opts.TerrainFile) == "" {
		opts.TerrainFile = "terrain.glb"
	}
	return opts, nil
}

// ecosystemTerrainSampler performs fast top-down BVH raycasts over any terrain mesh Scene.
type ecosystemTerrainSampler struct {
	bvh          *scenecore7.SurfaceBVH
	triNormals   [][3]float64
	xMin, xMax   float64
	yMin, yMax   float64
	zMin, zMax   float64
	terrainArea  float64
	eligibleArea float64
	meanElev     float64
}

func newEcosystemTerrainSampler(sc *sceneclothedit1.Scene, hasWater bool, waterLevel float64) (*ecosystemTerrainSampler, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("ecosystem: nil terrain scene")
	}

	var tris [][3][3]float64
	var normals [][3]float64
	xMin, xMax := math.Inf(1), math.Inf(-1)
	yMin, yMax := math.Inf(1), math.Inf(-1)
	zMin, zMax := math.Inf(1), math.Inf(-1)

	addTri := func(a, b, c [3]float64) {
		e1 := scenecore3.Sub3(b, a)
		e2 := scenecore3.Sub3(c, a)
		n := scenecore3.Cross3(e1, e2)
		if scenecore3.Dot3(n, n) < 1e-18 {
			return
		}
		n = scenesculpt.Unit3(n)
		// Orient top-down terrain surface normal upward (+Y) so slope is in [0, 90] deg.
		if n[1] < 0 {
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		tris = append(tris, [3][3]float64{a, b, c})
		normals = append(normals, n)
	}

	for _, d := range sc.Built.Drawables {
		if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for _, p := range d.Parts {
			m := p.Mesh
			nV := len(m.Positions)
			if nV < 3 {
				continue
			}
			wpos := make([][3]float64, nV)
			for i, pos := range m.Positions {
				wp := wm.TransformPoint(pos)
				x, y, z := float64(wp.X), float64(wp.Y), float64(wp.Z)
				if x < xMin {
					xMin = x
				}
				if x > xMax {
					xMax = x
				}
				if y < yMin {
					yMin = y
				}
				if y > yMax {
					yMax = y
				}
				if z < zMin {
					zMin = z
				}
				if z > zMax {
					zMax = z
				}
				wpos[i] = [3]float64{x, y, z}
			}
			if len(m.Indices) >= 3 {
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := int(m.Indices[ti]), int(m.Indices[ti+1]), int(m.Indices[ti+2])
					if i0 < nV && i1 < nV && i2 < nV {
						addTri(wpos[i0], wpos[i1], wpos[i2])
					}
				}
			} else {
				for ti := 0; ti+2 < nV; ti += 3 {
					addTri(wpos[ti], wpos[ti+1], wpos[ti+2])
				}
			}
		}
	}

	if len(tris) == 0 {
		return nil, errors.New("ecosystem: terrain mesh contains no valid triangles")
	}
	spanX := xMax - xMin
	spanZ := zMax - zMin
	if spanX < 1e-4 || spanZ < 1e-4 {
		return nil, errors.New("ecosystem: terrain mesh has degenerate horizontal footprint")
	}

	s := &ecosystemTerrainSampler{
		bvh:        scenecore8.NewSurfaceBVH(tris),
		triNormals: normals,
		xMin:       xMin,
		xMax:       xMax,
		yMin:       yMin,
		yMax:       yMax,
		zMin:       zMin,
		zMax:       zMax,
	}

	// Probe a 16x16 deterministic grid to measure terrain coverage, above-water eligible area, and mean elevation.
	const gridN = 16
	bboxArea := spanX * spanZ
	hits := 0
	eligibleHits := 0
	elevSum := 0.0
	for iz := range gridN {
		fz := (float64(iz) + 0.5) / float64(gridN)
		z := zMin + fz*spanZ
		for ix := range gridN {
			fx := (float64(ix) + 0.5) / float64(gridN)
			x := xMin + fx*spanX
			if y, _, _, ok := s.Sample(x, z); ok {
				hits++
				elevSum += y
				if !hasWater || y > waterLevel {
					eligibleHits++
				}
			}
		}
	}
	if hits > 0 {
		s.terrainArea = bboxArea * float64(hits) / float64(gridN*gridN)
		s.eligibleArea = bboxArea * float64(eligibleHits) / float64(gridN*gridN)
		s.meanElev = elevSum / float64(hits)
	} else {
		s.terrainArea = bboxArea
		s.eligibleArea = bboxArea
		s.meanElev = 0.5 * (yMin + yMax)
	}

	return s, nil
}

// sample casts a vertical downward ray at world (x, z) through the terrain BVH, returning
// the highest surface elevation, upward-oriented unit normal, and slope angle in degrees.
func (s *ecosystemTerrainSampler) Sample(x, z float64) (y float64, normal [3]float64, slopeDeg float64, ok bool) {
	pad := math.Max(10.0, (s.yMax-s.yMin)*0.25)
	origin := [3]float64{x, s.yMax + pad, z}
	dir := [3]float64{0, -1, 0}
	tmax := (s.yMax - s.yMin) + 2*pad

	bestT := math.Inf(1)
	bestTri := int32(-1)
	s.bvh.Walk(origin, dir, 0, tmax, func(ti int32) bool {
		if t, hit := scenecore6.RayTri(origin, dir, &s.bvh.Tris[ti]); hit && t >= 0 && t <= tmax {
			if t < bestT || (t == bestT && ti < bestTri) {
				bestT = t
				bestTri = ti
			}
		}
		return true
	})
	if bestTri < 0 {
		return 0, [3]float64{0, 1, 0}, 0, false
	}

	y = origin[1] - bestT
	normal = s.triNormals[bestTri]
	slopeDeg = math.Acos(scenesculpt.ClampF64(normal[1], -1, 1)) * 180.0 / math.Pi
	return y, normal, slopeDeg, true
}

func (s *ecosystemTerrainSampler) normHeight(y float64) float64 {
	span := s.yMax - s.yMin
	if span < 1e-4 {
		return 0.5
	}
	return scenesculpt.ClampF64((y-s.yMin)/span, 0, 1)
}

type ecoGridKey2D struct{ ix, iz int64 }

type ecoPoissonGrid struct {
	cellSize float64
	cells    map[ecoGridKey2D][][2]float64
}

func newEcoPoissonGrid(minDist float64) *ecoPoissonGrid {
	cs := math.Max(minDist, 0.1)
	return &ecoPoissonGrid{
		cellSize: cs,
		cells:    make(map[ecoGridKey2D][][2]float64),
	}
}

func (g *ecoPoissonGrid) conflicts(x, z, minDist float64) bool {
	if minDist <= 0 {
		return false
	}
	r := int64(math.Ceil(minDist / g.cellSize))
	cx := int64(math.Floor(x / g.cellSize))
	cz := int64(math.Floor(z / g.cellSize))
	minDistSq := minDist * minDist
	for dx := -r; dx <= r; dx++ {
		for dz := -r; dz <= r; dz++ {
			for _, pt := range g.cells[ecoGridKey2D{cx + dx, cz + dz}] {
				ddx := x - pt[0]
				ddz := z - pt[1]
				if ddx*ddx+ddz*ddz < minDistSq {
					return true
				}
			}
		}
	}
	return false
}

func (g *ecoPoissonGrid) Add(x, z float64) {
	k := ecoGridKey2D{
		ix: int64(math.Floor(x / g.cellSize)),
		iz: int64(math.Floor(z / g.cellSize)),
	}
	g.cells[k] = append(g.cells[k], [2]float64{x, z})
}

type canopyRecord struct {
	trunk        scenescatter.ScatterDisc
	canopyRadius float64
}

func evaluateCanopyShade(x, z float64, trees []canopyRecord) (shade float64, inTrunk bool) {
	if len(trees) == 0 {
		return 0, false
	}
	transmittance := 1.0
	for _, t := range trees {
		if t.trunk.Within(x, z, 0) {
			return 1.0, true
		}
		dx := x - t.trunk.X
		dz := z - t.trunk.Z
		dSq := dx*dx + dz*dz
		outer := t.canopyRadius * 1.45
		if dSq >= outer*outer {
			continue
		}
		d := math.Sqrt(dSq)
		inner := t.canopyRadius * 0.55
		var s float64
		if d <= inner {
			s = 1.0
		} else {
			u := scenesculpt.ClampF64((outer-d)/(outer-inner), 0, 1)
			s = u * u * (3 - 2*u)
		}
		transmittance *= (1.0 - 0.85*s)
	}
	return scenesculpt.ClampF64(1.0-transmittance, 0, 1), false
}

func computeEcosystemTargets(eligibleArea float64, density float64, maxInstances int, cfg ecosystemPresetConfig) (canopyT, shrubT, rockT, grassT int) {
	areaUnits := math.Max(eligibleArea, 1.0) / 100.0
	raw := [4]float64{
		cfg.canopyRule.Per100M2 * areaUnits * density,
		cfg.shrubRule.Per100M2 * areaUnits * density,
		cfg.rockRule.Per100M2 * areaUnits * density,
		cfg.grassRule.Per100M2 * areaUnits * density,
	}
	var targets [4]int
	sum := 0
	for i, r := range raw {
		t := int(math.Round(r))
		if t < 1 && raw[i] > 0 {
			t = 1
		}
		targets[i] = t
		sum += t
	}
	if sum > maxInstances {
		scale := float64(maxInstances) / float64(sum)
		sum = 0
		for i := range targets {
			t := int(math.Floor(float64(targets[i]) * scale))
			if t < 1 && maxInstances >= 4 {
				t = 1
			}
			targets[i] = t
			sum += t
		}
		// Trim or top up from the largest layer (grass first) to match maxInstances exactly.
		for sum > maxInstances {
			best := -1
			for i := 3; i >= 0; i-- {
				if targets[i] > 1 && (best < 0 || targets[i] > targets[best]) {
					best = i
				}
			}
			if best < 0 {
				for i := 3; i >= 0 && sum > maxInstances; i-- {
					if targets[i] > 0 {
						targets[i]--
						sum--
					}
				}
				break
			}
			targets[best]--
			sum--
		}
		for sum < maxInstances {
			targets[3]++
			sum++
		}
	}
	return targets[0], targets[1], targets[2], targets[3]
}

// BuildEcosystem scatters a four-layer procedural ecosystem (canopy trees -> understory shrubs ->
// boulders -> grass groundcover) directly onto any terrain mesh Scene using top-down BVH raycasts
// and ecological competition rules, producing prototype GLB-ready assets, a validated NSGo Game
// version-4 scene YAML, and a GPU-instancing-ready layered JSON manifest.
func BuildEcosystem(terrain *sceneclothedit1.Scene, opts EcosystemOptions) (*EcosystemResult, error) {
	norm, err := normalizeEcosystemOptions(opts)
	if err != nil {
		return nil, err
	}
	cfg := ecosystemConfigFor(norm.Preset)

	sampler, err := newEcosystemTerrainSampler(terrain, norm.HasWaterLevel, norm.WaterLevel)
	if err != nil {
		return nil, err
	}

	// 1. Generate the four deterministic prototype GLB-ready assets.
	canopySpec := cfg.canopySpec
	canopySpec.Seed = norm.Seed + 101
	canopyScene, canopyStats, err := scenevfx.BuildTree(canopySpec)
	if err != nil {
		return nil, fmt.Errorf("ecosystem: build canopy.glb: %w", err)
	}

	shrubSpec := cfg.shrubSpec
	shrubSpec.Seed = norm.Seed + 202
	shrubScene, shrubStats, err := BuildBush(shrubSpec)
	if err != nil {
		return nil, fmt.Errorf("ecosystem: build shrub.glb: %w", err)
	}

	rockSpec := cfg.rockSpec
	rockSpec.Seed = norm.Seed + 303
	rockSpec.Subdiv = sceneperf.DefaultRockSubdiv
	rockScene, rockStats, err := sceneperf.BuildRock(rockSpec)
	if err != nil {
		return nil, fmt.Errorf("ecosystem: build rock.glb: %w", err)
	}

	grassSpec := cfg.grassSpec
	grassSpec.Seed = norm.Seed + 404
	grassScene, grassStats, err := scenevfx.BuildGrass(grassSpec)
	if err != nil {
		return nil, fmt.Errorf("ecosystem: build grass.glb: %w", err)
	}

	countParts := func(sc *sceneclothedit1.Scene) int {
		n := 0
		if sc != nil && sc.Built != nil {
			for _, d := range sc.Built.Drawables {
				n += len(d.Parts)
			}
		}
		if n == 0 {
			return 1
		}
		return n
	}

	assets := []EcosystemAsset{
		{
			Name:      "canopy.glb",
			Layer:     EcosystemLayerCanopy,
			Scene:     canopyScene,
			Vertices:  canopyStats.BarkVertices + canopyStats.LeafVertices,
			Triangles: canopyStats.BarkTriangles + canopyStats.LeafTriangles,
			Parts:     countParts(canopyScene),
		},
		{
			Name:      "shrub.glb",
			Layer:     EcosystemLayerShrub,
			Scene:     shrubScene,
			Vertices:  shrubStats.Vertices,
			Triangles: shrubStats.Triangles,
			Parts:     countParts(shrubScene),
		},
		{
			Name:      "rock.glb",
			Layer:     EcosystemLayerRock,
			Scene:     rockScene,
			Vertices:  rockStats.Vertices,
			Triangles: rockStats.Triangles,
			Parts:     countParts(rockScene),
		},
		{
			Name:      "grass.glb",
			Layer:     EcosystemLayerGrass,
			Scene:     grassScene,
			Vertices:  grassStats.Vertices,
			Triangles: grassStats.Triangles,
			Parts:     countParts(grassScene),
		},
	}

	// 2. Allocate layer budgets within MaxInstances and run 4-layer ecological competition.
	canopyT, shrubT, rockT, grassT := computeEcosystemTargets(sampler.eligibleArea, norm.Density, norm.MaxInstances, cfg)

	rng := rand.New(rand.NewPCG(uint64(norm.Seed)^0x45636f7379737465, uint64(norm.Seed)+0x9e3779b97f4a7c15))

	spanX := sampler.xMax - sampler.xMin
	spanZ := sampler.zMax - sampler.zMin
	marginX := spanX * 0.03
	marginZ := spanZ * 0.03
	sampleXMin, sampleSpanX := sampler.xMin+marginX, spanX-2*marginX
	sampleZMin, sampleSpanZ := sampler.zMin+marginZ, spanZ-2*marginZ
	if sampleSpanX <= 0 {
		sampleXMin, sampleSpanX = sampler.xMin, spanX
	}
	if sampleSpanZ <= 0 {
		sampleZMin, sampleSpanZ = sampler.zMin, spanZ
	}

	makeInstance := func(id, layer, proto string, pos, normal [3]float64, slopeDeg, normalAlign, scale, shade, canopyRadius float64) EcosystemInstance {
		q := scenescatter.AlignUpQuat(normal, normalAlign)
		yaw := rng.Float64() * 2.0 * math.Pi
		q = scenecore3.QuatMul(q, scenescatter.QuatFromAxisAngle([3]float64{0, 1, 0}, yaw))
		q = instancerCanonicalQuat(scenescatter.QuatNormalize(q))
		eulerDeg := scenescatter.QuatToEulerYXZDeg(q)
		const degToRad = math.Pi / 180.0
		rs := scenescatter.Round6(scale)
		return EcosystemInstance{
			ID:           id,
			Layer:        layer,
			Prototype:    proto,
			Position:     [3]float64{scenescatter.Round6(pos[0]), scenescatter.Round6(pos[1]), scenescatter.Round6(pos[2])},
			Rotation:     [4]float64{scenescatter.Round6(q[0]), scenescatter.Round6(q[1]), scenescatter.Round6(q[2]), scenescatter.Round6(q[3])},
			Euler:        [3]float64{scenescatter.Round6(eulerDeg[0] * degToRad), scenescatter.Round6(eulerDeg[1] * degToRad), scenescatter.Round6(eulerDeg[2] * degToRad)},
			Scale:        [3]float64{rs, rs, rs},
			Normal:       [3]float64{scenescatter.Round6(normal[0]), scenescatter.Round6(normal[1]), scenescatter.Round6(normal[2])},
			SlopeDeg:     scenescatter.Round6(slopeDeg),
			CanopyShade:  scenescatter.Round6(shade),
			CanopyRadius: scenescatter.Round6(canopyRadius),
		}
	}

	remaining := norm.MaxInstances

	// --- Layer 1: Canopy Trees ---
	canopyTarget := min(canopyT, remaining)
	canopyGrid := newEcoPoissonGrid(cfg.canopyRule.MinSpacing)
	var canopyInsts []EcosystemInstance
	var canopyTrees []canopyRecord
	if canopyTarget > 0 {
		maxAttempts := max(canopyTarget*45, 500)
		for attempt := 0; attempt < maxAttempts && len(canopyInsts) < canopyTarget; attempt++ {
			x := sampleXMin + rng.Float64()*sampleSpanX
			z := sampleZMin + rng.Float64()*sampleSpanZ
			y, normal, slopeDeg, ok := sampler.Sample(x, z)
			if !ok {
				continue
			}
			if norm.HasWaterLevel && y <= norm.WaterLevel+cfg.canopyRule.WaterClearance {
				continue
			}
			if slopeDeg > cfg.canopyRule.MaxSlopeDeg {
				continue
			}
			nh := sampler.normHeight(y)
			if nh < cfg.canopyRule.MinNormH || nh > cfg.canopyRule.MaxNormH {
				continue
			}
			if canopyGrid.conflicts(x, z, cfg.canopyRule.MinSpacing) {
				continue
			}

			scale := cfg.canopyRule.ScaleMin + rng.Float64()*(cfg.canopyRule.ScaleMax-cfg.canopyRule.ScaleMin)
			cRadius := cfg.canopyRadius * scale
			tClear := cfg.trunkClearance * scale
			canopyGrid.Add(x, z)
			canopyTrees = append(canopyTrees, canopyRecord{
				trunk:        scenescatter.ScatterDisc{X: x, Z: z, Radius: tClear},
				canopyRadius: cRadius,
			})
			id := fmt.Sprintf("canopy_%04d", len(canopyInsts)+1)
			canopyInsts = append(canopyInsts, makeInstance(
				id, EcosystemLayerCanopy, "canopy.glb",
				[3]float64{x, y, z}, normal, slopeDeg,
				cfg.canopyRule.NormalAlign, scale, 1.0, cRadius,
			))
		}
	}
	remaining -= len(canopyInsts)

	// --- Layer 2: Understory Shrubs & Ferns ---
	shrubTarget := min(shrubT, remaining)
	shrubGrid := newEcoPoissonGrid(cfg.shrubRule.MinSpacing)
	var shrubInsts []EcosystemInstance
	if shrubTarget > 0 {
		maxAttempts := max(shrubTarget*55, 600)
		for attempt := 0; attempt < maxAttempts && len(shrubInsts) < shrubTarget; attempt++ {
			var x, z float64
			// Preferentially sample near canopy edges and shade-tolerant understory zones.
			if len(canopyTrees) > 0 && rng.Float64() < cfg.shrubShadeBias {
				t := canopyTrees[rng.IntN(len(canopyTrees))]
				angle := rng.Float64() * 2.0 * math.Pi
				minR := math.Max(t.trunk.Radius*1.12, t.canopyRadius*0.55)
				maxR := math.Max(minR+0.5, t.canopyRadius*1.38)
				r := minR + rng.Float64()*(maxR-minR)
				x = t.trunk.X + math.Cos(angle)*r
				z = t.trunk.Z + math.Sin(angle)*r
				if x < sampler.xMin || x > sampler.xMax || z < sampler.zMin || z > sampler.zMax {
					continue
				}
			} else {
				x = sampleXMin + rng.Float64()*sampleSpanX
				z = sampleZMin + rng.Float64()*sampleSpanZ
			}

			y, normal, slopeDeg, ok := sampler.Sample(x, z)
			if !ok {
				continue
			}
			if norm.HasWaterLevel && y <= norm.WaterLevel+cfg.shrubRule.WaterClearance {
				continue
			}
			if slopeDeg > cfg.shrubRule.MaxSlopeDeg {
				continue
			}
			nh := sampler.normHeight(y)
			if nh < cfg.shrubRule.MinNormH || nh > cfg.shrubRule.MaxNormH {
				continue
			}
			shade, inTrunk := evaluateCanopyShade(x, z, canopyTrees)
			if inTrunk {
				continue
			}
			if len(canopyTrees) > 0 {
				// Favor canopy-edge / shade-tolerant zones while allowing sparse sun-lit shrubs.
				acceptProb := (1.0 - cfg.shrubShadeBias*0.75) + cfg.shrubShadeBias*0.75*shade
				if rng.Float64() > acceptProb {
					continue
				}
			}
			if shrubGrid.conflicts(x, z, cfg.shrubRule.MinSpacing) {
				continue
			}

			scale := cfg.shrubRule.ScaleMin + rng.Float64()*(cfg.shrubRule.ScaleMax-cfg.shrubRule.ScaleMin)
			shrubGrid.Add(x, z)
			id := fmt.Sprintf("shrub_%04d", len(shrubInsts)+1)
			shrubInsts = append(shrubInsts, makeInstance(
				id, EcosystemLayerShrub, "shrub.glb",
				[3]float64{x, y, z}, normal, slopeDeg,
				cfg.shrubRule.NormalAlign, scale, shade, 0,
			))
		}
	}
	remaining -= len(shrubInsts)

	// --- Layer 3: Boulders & Outcrops ---
	rockTarget := min(rockT, remaining)
	rockGrid := newEcoPoissonGrid(cfg.rockRule.MinSpacing)
	var rockInsts []EcosystemInstance
	var rockFootprints []scenescatter.ScatterDisc
	if rockTarget > 0 {
		placeRocks := func(minSlope float64, attempts int, requireRidgeBias bool) {
			for attempt := 0; attempt < attempts && len(rockInsts) < rockTarget; attempt++ {
				x := sampleXMin + rng.Float64()*sampleSpanX
				z := sampleZMin + rng.Float64()*sampleSpanZ
				y, normal, slopeDeg, ok := sampler.Sample(x, z)
				if !ok {
					continue
				}
				if norm.HasWaterLevel && y <= norm.WaterLevel+cfg.rockRule.WaterClearance {
					continue
				}
				if slopeDeg < minSlope || slopeDeg > cfg.rockRule.MaxSlopeDeg {
					continue
				}
				nh := sampler.normHeight(y)
				if nh < cfg.rockRule.MinNormH || nh > cfg.rockRule.MaxNormH {
					continue
				}
				shade, inTrunk := evaluateCanopyShade(x, z, canopyTrees)
				if inTrunk {
					continue
				}
				if requireRidgeBias {
					// Favor steeper slopes and upper ridges.
					slopeWeight := scenesculpt.ClampF64((slopeDeg-minSlope)/math.Max(cfg.rockRule.MaxSlopeDeg-minSlope, 1.0), 0, 1)
					acceptProb := 0.35 + 0.40*slopeWeight + 0.25*nh
					if rng.Float64() > acceptProb {
						continue
					}
				}
				if rockGrid.conflicts(x, z, cfg.rockRule.MinSpacing) {
					continue
				}

				scale := cfg.rockRule.ScaleMin + rng.Float64()*(cfg.rockRule.ScaleMax-cfg.rockRule.ScaleMin)
				rockGrid.Add(x, z)
				rockFootprints = append(rockFootprints, scenescatter.ScatterDisc{X: x, Z: z, Radius: cfg.rockFootprint * scale})
				id := fmt.Sprintf("rock_%04d", len(rockInsts)+1)
				rockInsts = append(rockInsts, makeInstance(
					id, EcosystemLayerRock, "rock.glb",
					[3]float64{x, y, z}, normal, slopeDeg,
					cfg.rockRule.NormalAlign, scale, shade, 0,
				))
			}
		}

		// Primary pass: strictly steep slopes (15..55 deg) and rocky ridges.
		placeRocks(cfg.rockRule.MinSlopeDeg, max(rockTarget*75, 1000), true)
		// Fallback pass only for flat terrains where steep slopes are scarce.
		if len(rockInsts) < max(1, rockTarget/4) {
			placeRocks(0, max(rockTarget*30, 300), false)
		}
	}
	remaining -= len(rockInsts)

	// --- Layer 4: Grass & Groundcover ---
	grassTarget := min(grassT, remaining)
	grassGrid := newEcoPoissonGrid(cfg.grassRule.MinSpacing)
	var grassInsts []EcosystemInstance
	if grassTarget > 0 {
		maxAttempts := max(grassTarget*40, 800)
		for attempt := 0; attempt < maxAttempts && len(grassInsts) < grassTarget; attempt++ {
			x := sampleXMin + rng.Float64()*sampleSpanX
			z := sampleZMin + rng.Float64()*sampleSpanZ
			y, normal, slopeDeg, ok := sampler.Sample(x, z)
			if !ok {
				continue
			}
			if norm.HasWaterLevel && y <= norm.WaterLevel+cfg.grassRule.WaterClearance {
				continue
			}
			if slopeDeg > cfg.grassRule.MaxSlopeDeg {
				continue
			}
			nh := sampler.normHeight(y)
			if nh < cfg.grassRule.MinNormH || nh > cfg.grassRule.MaxNormH {
				continue
			}
			shade, inTrunk := evaluateCanopyShade(x, z, canopyTrees)
			if inTrunk {
				continue
			}
			if scenescatter.InsideAnyDisc(x, z, rockFootprints) {
				continue
			}
			if grassGrid.conflicts(x, z, cfg.grassRule.MinSpacing) {
				continue
			}

			scale := cfg.grassRule.ScaleMin + rng.Float64()*(cfg.grassRule.ScaleMax-cfg.grassRule.ScaleMin)
			// Slightly softer growth in deep canopy shade.
			scale *= 1.0 - 0.15*shade
			grassGrid.Add(x, z)
			id := fmt.Sprintf("grass_%04d", len(grassInsts)+1)
			grassInsts = append(grassInsts, makeInstance(
				id, EcosystemLayerGrass, "grass.glb",
				[3]float64{x, y, z}, normal, slopeDeg,
				cfg.grassRule.NormalAlign, scale, shade, 0,
			))
		}
	}

	// 3. Build layered GPU-instancing manifest and ecological statistics.
	allInstances := make([]EcosystemInstance, 0, len(canopyInsts)+len(shrubInsts)+len(rockInsts)+len(grassInsts))
	allInstances = append(allInstances, canopyInsts...)
	allInstances = append(allInstances, shrubInsts...)
	allInstances = append(allInstances, rockInsts...)
	allInstances = append(allInstances, grassInsts...)

	layerSlices := [][]EcosystemInstance{canopyInsts, shrubInsts, rockInsts, grassInsts}
	layers := make([]EcosystemLayerManifest, 0, 4)
	meanSlope := make(map[string]float64, 4)
	meanShade := make(map[string]float64, 4)

	drawCallBatches := 0
	beforeDrawCalls := 0
	afterDrawCalls := 0
	areaDenom := math.Max(sampler.eligibleArea, 1e-6)

	for i, asset := range assets {
		insts := layerSlices[i]
		if insts == nil {
			insts = []EcosystemInstance{}
		}
		var slopeSum, shadeSum float64
		for _, inst := range insts {
			slopeSum += inst.SlopeDeg
			shadeSum += inst.CanopyShade
		}
		var avgSlope, avgShade float64
		if len(insts) > 0 {
			avgSlope = scenescatter.Round4(slopeSum / float64(len(insts)))
			avgShade = scenescatter.Round4(shadeSum / float64(len(insts)))
			drawCallBatches++
			beforeDrawCalls += len(insts) * asset.Parts
			afterDrawCalls += asset.Parts
		}
		meanSlope[asset.Layer] = avgSlope
		meanShade[asset.Layer] = avgShade

		layers = append(layers, EcosystemLayerManifest{
			Layer:            asset.Layer,
			Prototype:        asset.Name,
			InstanceCount:    len(insts),
			PartsPerInstance: asset.Parts,
			BeforeDrawCalls:  len(insts) * asset.Parts,
			AfterDrawCalls: func() int {
				if len(insts) > 0 {
					return asset.Parts
				}
				return 0
			}(),
			DensityPerM2:    scenescatter.Round6(float64(len(insts)) / areaDenom),
			MeanSlopeDeg:    avgSlope,
			MeanCanopyShade: avgShade,
			Instances:       insts,
		})
	}

	reductionRatio := 1.0
	if afterDrawCalls > 0 {
		reductionRatio = scenescatter.Round4(float64(beforeDrawCalls) / float64(afterDrawCalls))
	}

	var waterPtr *float64
	if norm.HasWaterLevel {
		wl := scenescatter.Round6(norm.WaterLevel)
		waterPtr = &wl
	}

	maxY := sampler.yMax
	if len(canopyInsts) > 0 {
		maxY += 9.0
	} else if len(shrubInsts) > 0 {
		maxY += 2.0
	}

	manifest := EcosystemManifest{
		FormatVersion: EcosystemManifestVersion,
		Preset:        string(norm.Preset),
		Seed:          norm.Seed,
		Density:       scenescatter.Round6(norm.Density),
		WaterLevel:    waterPtr,
		MaxInstances:  norm.MaxInstances,
		TerrainFile:   norm.TerrainFile,
		SceneFile:     "ecosystem.scene.yaml",
		Mood:          cfg.moodPreset,
		Bounds: scenecore4.Box{
			Min: [3]float64{scenescatter.Round6(sampler.xMin), scenescatter.Round6(sampler.yMin), scenescatter.Round6(sampler.zMin)},
			Max: [3]float64{scenescatter.Round6(sampler.xMax), scenescatter.Round6(maxY), scenescatter.Round6(sampler.zMax)},
		},
		Stats: EcosystemStats{
			TerrainAreaM2:          scenescatter.Round4(sampler.terrainArea),
			EligibleAreaM2:         scenescatter.Round4(sampler.eligibleArea),
			TotalInstances:         len(allInstances),
			DensityPerM2:           scenescatter.Round6(float64(len(allInstances)) / areaDenom),
			DrawCallBatches:        drawCallBatches,
			BeforeDrawCalls:        beforeDrawCalls,
			AfterDrawCalls:         afterDrawCalls,
			DrawCallReductionRatio: reductionRatio,
			LayerCounts: EcosystemLayerCounts{
				Canopy: len(canopyInsts),
				Shrub:  len(shrubInsts),
				Rock:   len(rockInsts),
				Grass:  len(grassInsts),
				Total:  len(allInstances),
			},
			MeanSlopeDeg:    meanSlope,
			MeanCanopyShade: meanShade,
		},
		Layers: layers,
	}

	var manifestBuf bytes.Buffer
	enc := json.NewEncoder(&manifestBuf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(manifest); err != nil {
		return nil, fmt.Errorf("ecosystem: encode manifest: %w", err)
	}

	// 4. Assemble and validate NSGo Game version-4 scene YAML with biome-matched lighting.
	doc, vistaDist := buildEcosystemSceneDoc(norm, sampler, allInstances)
	if _, err := scenelighting.ApplyMood(doc, cfg.moodPreset, scenebiome.VistaMood(cfg.moodOpts, vistaDist)); err != nil {
		return nil, fmt.Errorf("ecosystem: apply mood %q: %w", cfg.moodPreset, err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("ecosystem: validate scene: %w", err)
	}
	sceneYAML, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("ecosystem: encode scene: %w", err)
	}

	return &EcosystemResult{
		Manifest:     manifest,
		ManifestJSON: manifestBuf.Bytes(),
		SceneDoc:     doc,
		SceneYAML:    sceneYAML,
		Assets:       assets,
		Instances:    allInstances,
	}, nil
}

// buildEcosystemSceneDoc also returns how far the vista camera stands from the point it looks at.
func buildEcosystemSceneDoc(
	opts EcosystemOptions,
	sampler *ecosystemTerrainSampler,
	instances []EcosystemInstance,
) (*sceneformat.SceneDoc, float64) {
	cx := 0.5 * (sampler.xMin + sampler.xMax)
	cz := 0.5 * (sampler.zMin + sampler.zMax)
	spanX := sampler.xMax - sampler.xMin
	spanZ := sampler.zMax - sampler.zMin
	diag := math.Hypot(spanX, spanZ)
	height := math.Max(sampler.yMax-sampler.yMin, 2.0)

	camX := cx + spanX*0.44
	camZ := cz + spanZ*0.44
	cornerY := sampler.meanElev
	if y, _, _, ok := sampler.Sample(camX, camZ); ok {
		cornerY = y
	}
	camY := math.Max(cornerY+height*0.55, sampler.yMax+height*0.25)
	targetY := sampler.meanElev
	if opts.HasWaterLevel && opts.WaterLevel > targetY {
		targetY = opts.WaterLevel
	}
	target := [3]float64{cx, targetY, cz}
	fov := float32(50)
	spots := make([][3]float64, len(instances))
	for i, inst := range instances {
		spots[i] = inst.Position
	}
	corners := scenebiome.TerrainCorners(sampler.xMin, sampler.xMax, sampler.yMax, sampler.zMin, sampler.zMax)
	vista, vistaDist := scenebiome.StepBackToFit([3]float64{camX, camY, camZ}, target, float64(fov), spots, corners)
	camPitch, camYaw := scenebiome.LookAtEuler(vista[0], vista[1], vista[2], cx, targetY, cz)

	ovX := cx - spanX*0.48
	ovZ := cz - spanZ*0.48
	ovY := sampler.yMax + diag*0.32
	over, _ := scenebiome.StepBackToFit([3]float64{ovX, ovY, ovZ}, target, float64(fov), spots, corners)
	ovPitch, ovYaw := scenebiome.LookAtEuler(over[0], over[1], over[2], cx, targetY, cz)

	near := float32(0.2)
	far := float32(math.Max(500, diag*8))

	objects := make([]sceneformat.ObjectDoc, 0, len(instances)+3)
	objects = append(objects,
		sceneformat.ObjectDoc{
			ID:   "vista_cam",
			Name: "Vista Camera",
			X:    scenebiome.RoundF32Signed(vista[0]),
			Y:    scenebiome.RoundF32Signed(vista[1]),
			PosZ: scenebiome.RoundF32Signed(vista[2]),
			RotX: scenebiome.RoundF32Signed(camPitch),
			RotY: scenebiome.RoundF32Signed(camYaw),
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
			X:    scenebiome.RoundF32Signed(over[0]),
			Y:    scenebiome.RoundF32Signed(over[1]),
			PosZ: scenebiome.RoundF32Signed(over[2]),
			RotX: scenebiome.RoundF32Signed(ovPitch),
			RotY: scenebiome.RoundF32Signed(ovYaw),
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
			Model:  opts.TerrainFile,
		},
	)

	for _, inst := range instances {
		sx := scenebiome.RoundF32Signed(inst.Scale[0])
		sy := scenebiome.RoundF32Signed(inst.Scale[1])
		sz := scenebiome.RoundF32Signed(inst.Scale[2])
		objects = append(objects, sceneformat.ObjectDoc{
			ID:     inst.ID,
			Groups: []string{inst.Layer},
			X:      scenebiome.RoundF32Signed(inst.Position[0]),
			Y:      scenebiome.RoundF32Signed(inst.Position[1]),
			PosZ:   scenebiome.RoundF32Signed(inst.Position[2]),
			RotX:   scenebiome.RoundF32Signed(inst.Euler[0]),
			RotY:   scenebiome.RoundF32Signed(inst.Euler[1]),
			RotZ:   scenebiome.RoundF32Signed(inst.Euler[2]),
			ScaleX: &sx,
			ScaleY: &sy,
			ScaleZ: &sz,
			Model:  inst.Prototype,
		})
	}

	titleParts := strings.Split(string(opts.Preset), "-")
	for i, part := range titleParts {
		if len(part) > 0 {
			titleParts[i] = strings.ToUpper(part[:1]) + part[1:]
		}
	}
	title := strings.Join(titleParts, " ") + " Ecosystem"

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}, vistaDist
}
