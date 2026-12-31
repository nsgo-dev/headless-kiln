package scenebiome

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
)

type biomeTreeVariant struct {
	filename string
	spec     scenevfx.TreeSpec
	share    float64 // how many of the trees it makes up
	far      bool    // whether it also stands beyond the level
}

type biomeRockVariant struct {
	filename string
	style    landscape.RockStyle
	min, max float64 // scales of one that leads a group; the stones around it are smaller
}

type biomeGrassVariant struct {
	filename string
	style    landscape.PlantStyle
}

type biomePropVariant struct {
	filename string
	propSpec *sceneprop.PropSpec
	archSpec *sceneprop.ArchSpec
}

// biomeRule limits where a category goes. Counts are for a level of 64 m.
type biomeRule struct {
	count    int
	spacing  float64 // metres between two of them
	maxSlope float64 // degrees
	dry      float64 // least height above the water in metres
	min, max float64 // scales
	open     float64 // how likely one stands in the open middle that the camera looks across, against the sides
}

type biomeConfig struct {
	mood      string // the kiln mood preset nearest to its light
	trees     []biomeTreeVariant
	rocks     []biomeRockVariant
	grass     []biomeGrassVariant
	props     []biomePropVariant
	treeRule  biomeRule
	rockRule  biomeRule
	grassRule biomeRule
	cover     int // small plants of the meadow
	stones    int // pebbles of the meadow
	woods     int // trees beyond the level
}

func coat(name string, amount float64) scenelook.Coat {
	return scenelook.Coat{Name: name, Amount: amount}
}

func biomeConfigFor(preset BiomePreset) biomeConfig {
	tree := func(file, kind string, height float64, bark, leaf string, share float64, far bool) biomeTreeVariant {
		return biomeTreeVariant{file, scenevfx.TreeSpec{Preset: kind, Height: height, BarkColor: bark, LeafColor: leaf}, share, far}
	}
	rock := func(file, kind string, size float64, color string, min, max float64, coats ...scenelook.Coat) biomeRockVariant {
		return biomeRockVariant{filename: file, style: landscape.RockStyle{Kind: kind, Size: size, Color: color, Coats: coats}, min: min, max: max}
	}
	plant := func(file, kind, color, bloom string) biomeGrassVariant {
		return biomeGrassVariant{file, landscape.PlantStyle{Kind: kind, Color: color, Bloom: bloom}}
	}
	switch preset {
	case BiomePresetDesert:
		return biomeConfig{
			mood:  "desert",
			trees: []biomeTreeVariant{tree("tree_dead.glb", scenevfx.TreePresetDead, 4.8, "#9a8468", "", 0.3, false), tree("tree_bush.glb", scenevfx.TreePresetBush, 1.35, "#7a6448", "#8b8c52", 0.7, false)},
			rocks: []biomeRockVariant{
				rock("rock_slab.glb", "slab", 1.15, "#c08a5e", 0.8, 1.7, coat("lichen", 0)),
				rock("rock_cliff.glb", "hoodoo", 1.5, "#b8764e", 0.9, 1.9, coat("lichen", 0)),
			},
			grass:     []biomeGrassVariant{plant("grass_wheat.glb", "wheat", "#b39c58", "#d9bf82"), plant("grass_tuft.glb", "tuft", "#a3964f", "")},
			treeRule:  biomeRule{count: 11, spacing: 5.5, maxSlope: 24, min: 0.8, max: 1.25, open: 0.25},
			rockRule:  biomeRule{count: 22, spacing: 1.2, maxSlope: 30, open: 0.4},
			grassRule: biomeRule{count: 36, spacing: 1.2, maxSlope: 26, min: 0.8, max: 1.4, open: 1},
			cover:     3600, stones: 900,
		}
	case BiomePresetSwamp:
		return biomeConfig{
			mood:  "forest",
			trees: []biomeTreeVariant{tree("tree_oak.glb", scenevfx.TreePresetOak, 9, "#51463a", "#4a6a33", 0.72, true), tree("tree_dead.glb", scenevfx.TreePresetDead, 6.6, "#5d574e", "", 0.28, true)},
			rocks: []biomeRockVariant{
				rock("rock_boulder.glb", "boulder", 0.8, "#5d6056", 0.8, 1.5, coat("lichen", 0.3), coat("moss", 1.1)),
				rock("rock_pebble.glb", "pebble", 0.4, "#585c50", 0.8, 1.4, coat("moss", 0.9)),
			},
			grass:     []biomeGrassVariant{plant("grass_fern.glb", "fern", "#46712f", ""), plant("grass_moss.glb", "moss", "#55752a", "")},
			treeRule:  biomeRule{count: 30, spacing: 4.2, maxSlope: 30, dry: 0.05, min: 0.75, max: 1.25, open: 0.1},
			rockRule:  biomeRule{count: 18, spacing: 0.8, maxSlope: 36, dry: -0.1, open: 0.5},
			grassRule: biomeRule{count: 60, spacing: 0.9, maxSlope: 32, dry: 0.08, min: 0.9, max: 1.5, open: 1},
			cover:     9000, stones: 0, woods: 2400,
		}
	case BiomePresetVolcanic:
		return biomeConfig{
			mood:  "sunset",
			trees: []biomeTreeVariant{tree("tree_dead.glb", scenevfx.TreePresetDead, 5.4, "#3a3431", "", 1, false)},
			rocks: []biomeRockVariant{
				rock("rock_cliff.glb", "cliff", 1.4, "#454246", 0.8, 1.8, coat("lichen", 0)),
				rock("rock_boulder.glb", "boulder", 1.1, "#4c484a", 0.8, 1.7, coat("lichen", 0)),
				rock("rock_crystal.glb", "shard", 0.7, "#1f1c24", 0.7, 1.3, coat("lichen", 0)),
			},
			grass:     []biomeGrassVariant{plant("grass_tuft.glb", "tuft", "#7f7046", "")},
			treeRule:  biomeRule{count: 10, spacing: 6, maxSlope: 26, dry: 1, min: 0.78, max: 1.18, open: 0.1},
			rockRule:  biomeRule{count: 34, spacing: 1.1, maxSlope: 38, dry: 0.35, open: 0.5},
			grassRule: biomeRule{count: 24, spacing: 1.4, maxSlope: 28, dry: 1, min: 0.75, max: 1.2, open: 1},
			cover:     1800, stones: 1500,
		}
	case BiomePresetCoastal:
		return biomeConfig{
			mood:  "forest",
			trees: []biomeTreeVariant{tree("tree_pine.glb", scenevfx.TreePresetPine, 8.6, "#6f543f", "#3f5f35", 0.62, true), tree("tree_bush.glb", scenevfx.TreePresetBush, 1.6, "", "#5a8340", 0.38, false)},
			rocks: []biomeRockVariant{
				rock("rock_boulder.glb", "boulder", 1.05, "#8f887b", 0.8, 1.7, coat("lichen", 0.35)),
				rock("rock_slab.glb", "slab", 1.2, "#978f80", 0.8, 1.6, coat("lichen", 0.35)),
			},
			grass:     []biomeGrassVariant{plant("grass_tuft.glb", "tuft", "#6f8a40", ""), plant("grass_wheat.glb", "wheat", "#a39c5e", "#d8c98f")},
			treeRule:  biomeRule{count: 24, spacing: 3.4, maxSlope: 30, dry: 1.9, min: 0.75, max: 1.25, open: 0.3},
			rockRule:  biomeRule{count: 26, spacing: 1, maxSlope: 36, dry: -0.45, open: 0.7},
			grassRule: biomeRule{count: 48, spacing: 1, maxSlope: 30, dry: 1.5, min: 0.9, max: 1.4, open: 1},
			cover:     9000, stones: 700, woods: 900,
		}
	case BiomePresetRuins:
		return biomeConfig{
			mood:  "forest",
			trees: []biomeTreeVariant{tree("tree_oak.glb", scenevfx.TreePresetOak, 9, "", "#4c7034", 0.6, true), tree("tree_birch.glb", scenevfx.TreePresetBirch, 8, "", "#728f45", 0.4, true)},
			rocks: []biomeRockVariant{
				rock("rock_slab.glb", "slab", 0.85, "#958e7e", 0.7, 1.4, coat("lichen", 0.4), coat("moss", 0.5)),
				rock("rock_boulder.glb", "boulder", 0.85, "#827e72", 0.8, 1.6, coat("lichen", 0.35), coat("moss", 0.7)),
			},
			grass: []biomeGrassVariant{plant("grass_fern.glb", "fern", "#4c7a30", ""), plant("grass_moss.glb", "moss", "#5b7f30", ""), plant("grass_flower.glb", "flower", "#5a8436", "#d9cbea")},
			props: []biomePropVariant{
				{filename: "prop_column_ruin.glb", propSpec: &sceneprop.PropSpec{Type: sceneprop.PropTypeColumnRuin, Scale: 1.35, StoneColor: "#a39b88"}},
				{filename: "prop_archway.glb", archSpec: &sceneprop.ArchSpec{Piece: sceneprop.ArchPieceArchway, Grid: 3.0, Height: 3.8, WallColor: "#a39a86", TrimColor: "#877f6d"}},
				{filename: "prop_lantern.glb", propSpec: &sceneprop.PropSpec{Type: sceneprop.PropTypeLantern, Scale: 1.15, StoneColor: "#8c877c"}},
			},
			treeRule:  biomeRule{count: 24, spacing: 4.4, maxSlope: 32, min: 0.8, max: 1.25, open: 0},
			rockRule:  biomeRule{count: 24, spacing: 0.9, maxSlope: 38, open: 0.5},
			grassRule: biomeRule{count: 56, spacing: 0.9, maxSlope: 32, min: 0.8, max: 1.4, open: 0.8},
			cover:     11000, stones: 250, woods: 2200,
		}
	}
	return biomeConfig{ // BiomePresetAlpine
		mood:  "snow",
		trees: []biomeTreeVariant{tree("tree_pine.glb", scenevfx.TreePresetPine, 9.5, "", "#36542f", 0.82, true), tree("tree_birch.glb", scenevfx.TreePresetBirch, 6.4, "", "#7d9446", 0.18, false)},
		rocks: []biomeRockVariant{
			rock("rock_boulder.glb", "boulder", 1.1, "#7f8184", 0.8, 1.9, coat("lichen", 0.25), coat("moss", 0.3)),
			rock("rock_cliff.glb", "cliff", 1.4, "#74777c", 0.8, 1.6, coat("lichen", 0.22), coat("moss", 0.25)),
		},
		grass:     []biomeGrassVariant{plant("grass_tuft.glb", "tuft", "#65853a", ""), plant("grass_flower.glb", "flower", "#5f8038", "#e9c93f")},
		treeRule:  biomeRule{count: 34, spacing: 3.2, maxSlope: 34, dry: 0.3, min: 0.7, max: 1.25, open: 0.05},
		rockRule:  biomeRule{count: 30, spacing: 1, maxSlope: 40, dry: -0.25, open: 0.55},
		grassRule: biomeRule{count: 52, spacing: 0.9, maxSlope: 30, dry: 0.2, min: 0.8, max: 1.3, open: 1},
		cover:     12000, stones: 800, woods: 2600,
	}
}
