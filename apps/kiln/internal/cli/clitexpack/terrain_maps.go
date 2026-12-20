package clitexpack

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// terrainMapsPlan is what kiln terrain records of its erosion: the maps -maps writes, and whether -layer-rules needs them too.
type terrainMapsPlan struct {
	write  []sceneterraingen.TerrainErosionMap
	prefix string
	record bool
}

// parseTerrainMaps validates -maps and -maps-out against the erosion that runs, including the maps -layer-rules and -foliage conditions test. The prefix defaults to -o without .glb, or to the export name in -out-dir.
func parseTerrainMaps(spec, prefix, out, outDir, name, layerBiome, layerRules string, foliageMaps []sceneterraingen.TerrainErosionMap, erode, thermal int) (terrainMapsPlan, error) {
	write, err := sceneterraingen.ParseTerrainErosionMaps(spec)
	if err != nil {
		return terrainMapsPlan{}, clicore.Usagef("-maps: %v", err)
	}
	if len(write) == 0 && prefix != "" {
		return terrainMapsPlan{}, clicore.Usagef("-maps-out needs -maps")
	}
	need := slices.Clone(write)
	if layerRules != "" {
		rules, err := terrainLayerRules(layerBiome, layerRules)
		if err != nil {
			return terrainMapsPlan{}, err
		}
		for _, m := range mediasprite.SplatRulesMaps(rules) {
			if tm := sceneterraingen.TerrainErosionMap(m); !slices.Contains(need, tm) {
				need = append(need, tm)
			}
		}
	}
	for _, m := range foliageMaps {
		if !slices.Contains(need, m) {
			need = append(need, m)
		}
	}
	for _, m := range need {
		if m == sceneterraingen.TerrainMapTalus && thermal == 0 {
			return terrainMapsPlan{}, clicore.Usagef("the talus map needs -thermal")
		}
		if m != sceneterraingen.TerrainMapTalus && erode == 0 {
			return terrainMapsPlan{}, clicore.Usagef("the %s map needs -erode", m)
		}
	}
	if len(write) > 0 && prefix == "" {
		if out != "" {
			prefix = strings.TrimSuffix(out, filepath.Ext(out))
		} else {
			prefix = filepath.Join(outDir, name)
		}
	}
	return terrainMapsPlan{write: write, prefix: prefix, record: len(need) > 0}, nil
}

// terrainLayerRules parses -layer-rules over the -layer-biome rules, as kiln splat -rules does.
func terrainLayerRules(layerBiome, layerRules string) ([]mediasprite.SplatLayerRule, error) {
	biome := mediasprite.DefaultSplatBiome
	if layerBiome != "" {
		biome = mediasprite.SplatBiome(layerBiome)
	}
	base := mediasprite.BiomeLayerRules(biome)
	rules, err := mediasprite.ParseSplatLayerRules(layerRules, base[:])
	if err != nil {
		return nil, clicore.Usagef("-layer-rules: %v", err)
	}
	return rules, nil
}

// writeTerrainMaps writes each requested map to <prefix>.<map>.png and returns their stats with the file names.
func writeTerrainMaps(maps *sceneterraingen.TerrainErosionMaps, plan terrainMapsPlan) ([]sceneterraingen.TerrainErosionMapStats, error) {
	if len(plan.write) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(plan.prefix), 0o755); err != nil {
		return nil, err
	}
	out := make([]sceneterraingen.TerrainErosionMapStats, 0, len(plan.write))
	for _, name := range plan.write {
		m := maps.Map(name)
		path := plan.prefix + "." + string(name) + ".png"
		if err := mediaexr.WritePNG(path, m.Image); err != nil {
			return nil, err
		}
		st := m.Stats
		st.File = path
		out = append(out, st)
	}
	return out, nil
}

// terrainSplatMaps hands a terrain's erosion maps to splat rule conditions.
func terrainSplatMaps(maps *sceneterraingen.TerrainErosionMaps) map[mediasprite.SplatMap]image.Image {
	if maps == nil {
		return nil
	}
	out := map[mediasprite.SplatMap]image.Image{}
	for _, name := range sceneterraingen.TerrainErosionMapNames() {
		out[mediasprite.SplatMap(name)] = maps.Map(sceneterraingen.TerrainErosionMap(name)).Image
	}
	return out
}
