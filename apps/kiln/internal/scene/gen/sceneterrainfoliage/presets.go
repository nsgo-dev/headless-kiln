package sceneterrainfoliage

import (
	"fmt"
	"slices"
	"strings"
)

// Presets are the built-in foliage rules, by name in stable order.
func Presets() []string { return []string{"temperate", "desert", "alpine"} }

// Each preset's splat lists name the layers of kiln terrain's own splatmap (grass, rock, sand, snow) and those of the kiln splat biome of the same climate, so it fits either export; a layer keeps the names the export has.
var (
	lushGround  = []string{"grass", "meadow", "moss_grass", "coastal_grass"}
	forestFloor = []string{"grass", "meadow", "moss_grass", "leaf_litter"}
	rockGround  = []string{"rock", "cliff_rock", "granite_rock", "scree", "sea_cliff", "sandstone"}
	dryGround   = []string{"sand", "dry_clay", "gravel"}
)

// Preset returns the named built-in rules.
func Preset(name string) (*Rules, error) {
	var r Rules
	switch name {
	case "temperate":
		r.Layers = []Layer{
			{Name: "grass", Mesh: "grass:tuft", Density: 1.2, Splat: lushGround, Slope: []float64{0, 35}, Scale: []float64{0.8, 1.3}, AlignToNormal: 0.7, DrawDistance: 45},
			{Name: "flowers", Mesh: "grass:flower", Density: 0.08, Splat: lushGround, Slope: []float64{0, 25}, Scale: []float64{0.8, 1.2}, AlignToNormal: 0.5, DrawDistance: 35},
			{Name: "oaks", Mesh: "tree:oak", Spacing: 9, Splat: forestFloor, Slope: []float64{0, 25}, Altitude: []float64{0, 0.75}, Scale: []float64{0.8, 1.25}, DrawDistance: 300},
			{Name: "birches", Mesh: "tree:birch", Spacing: 16, Splat: forestFloor, Slope: []float64{0, 25}, Altitude: []float64{0.1, 0.8}, Scale: []float64{0.85, 1.15}, DrawDistance: 300},
			{Name: "boulders", Mesh: "rock:boulder", Spacing: 7, Splat: rockGround, Slope: []float64{12, 60}, Scale: []float64{0.4, 1.2}, AlignToNormal: 0.8, DrawDistance: 150},
		}
	case "desert":
		r.Layers = []Layer{
			{Name: "shrubs", Mesh: "tree:bush", Spacing: 6, Splat: dryGround, Slope: []float64{0, 25}, Scale: []float64{0.5, 1}, DrawDistance: 120},
			{Name: "deadwood", Mesh: "tree:dead", Spacing: 22, Splat: dryGround, Slope: []float64{0, 20}, Scale: []float64{0.6, 1}, DrawDistance: 250},
			{Name: "drygrass", Mesh: "grass:wheat", Density: 0.25, Splat: dryGround, Slope: []float64{0, 30}, Scale: []float64{0.6, 1.1}, AlignToNormal: 0.6, DrawDistance: 40},
			{Name: "boulders", Mesh: "rock:boulder", Spacing: 6, Splat: rockGround, Slope: []float64{8, 60}, Scale: []float64{0.4, 1.4}, AlignToNormal: 0.8, DrawDistance: 150},
			{Name: "pebbles", Mesh: "rock:pebble", Density: 0.2, Splat: append([]string{"rock", "sandstone"}, dryGround...), Slope: []float64{0, 40}, Scale: []float64{0.5, 1.5}, AlignToNormal: 1, DrawDistance: 30},
		}
	case "alpine":
		r.Layers = []Layer{
			{Name: "pines", Mesh: "tree:pine", Spacing: 6, Splat: lushGround, Slope: []float64{0, 30}, Altitude: []float64{0, 0.6}, Scale: []float64{0.7, 1.3}, DrawDistance: 350},
			{Name: "tufts", Mesh: "grass:tuft", Density: 0.6, Splat: lushGround, Slope: []float64{0, 35}, Altitude: []float64{0, 0.7}, Scale: []float64{0.7, 1.1}, AlignToNormal: 0.7, DrawDistance: 40},
			{Name: "moss", Mesh: "grass:moss", Density: 0.4, Splat: append(slices.Clone(lushGround), "scree"), Slope: []float64{0, 40}, Altitude: []float64{0, 0.85}, Scale: []float64{0.8, 1.4}, AlignToNormal: 0.9, DrawDistance: 40},
			{Name: "boulders", Mesh: "rock:boulder", Spacing: 6, Splat: rockGround, Slope: []float64{15, 65}, Scale: []float64{0.5, 1.6}, AlignToNormal: 0.8, DrawDistance: 200},
			{Name: "scree", Mesh: "rock:pebble", Density: 0.3, Splat: rockGround, Slope: []float64{10, 55}, Scale: []float64{0.6, 1.8}, AlignToNormal: 1, DrawDistance: 40},
		}
	default:
		return nil, fmt.Errorf("unknown foliage preset %q (want %s, or a rules .yaml file)", name, strings.Join(Presets(), ", "))
	}
	return &r, r.Validate()
}
