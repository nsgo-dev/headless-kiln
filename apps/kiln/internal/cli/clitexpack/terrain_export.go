package clitexpack

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// parseTerrainExport validates the kiln terrain -export flags and returns nil when no export is requested.
func parseTerrainExport(format, outDir, layerBiome, layerRules string, weightMaps bool, collider string, layerArray bool) (*sceneterraingen.TerrainExportOptions, error) {
	if format == "" {
		if outDir != "" || layerBiome != "" || layerRules != "" || weightMaps || collider != "" || layerArray {
			return nil, clicore.Usagef("-out-dir, -layer-biome, -layer-rules, -weightmaps, -collider and -layer-array need -export")
		}
		return nil, nil
	}
	if layerArray && layerBiome == "" && layerRules == "" {
		return nil, clicore.Usagef("-layer-array needs -layer-biome or -layer-rules: the terrain's own grass, rock, sand and snow layers have no layer textures")
	}
	f := sceneterraingen.TerrainExportFormat(strings.ToLower(strings.TrimSpace(format)))
	if !slices.Contains(sceneterraingen.TerrainExportFormats(), string(f)) {
		return nil, clicore.Usagef("-export must be one of %s, got %q", strings.Join(sceneterraingen.TerrainExportFormats(), ", "), format)
	}
	if strings.TrimSpace(outDir) == "" {
		return nil, clicore.Usagef("-export needs -out-dir <dir>")
	}
	if collider != "" && collider != "heightfield" {
		return nil, clicore.Usagef("-collider must be heightfield, got %q", collider)
	}
	if f != sceneterraingen.TerrainExportNSGo && (collider != "" || weightMaps) {
		return nil, clicore.Usagef("-collider and -weightmaps apply to -export nsgo only")
	}
	if layerBiome != "" {
		if _, err := mediasprite.ParseSplatBiome(layerBiome); err != nil {
			return nil, clicore.Usagef("-layer-biome: %v", err)
		}
	}
	return &sceneterraingen.TerrainExportOptions{Format: f, LayerWeightMaps: weightMaps, Collider: collider != ""}, nil
}

// writeTerrainExport exports res for an engine into outDir. -layer-biome and -layer-rules regenerate the layers exactly as kiln splat -heightmap would from the terrain's 16-bit heightmap with default settings.
func writeTerrainExport(res *sceneterraingen.TerrainResult, opts sceneterraingen.TerrainExportOptions, outDir, layerBiome, layerRules string, layerArray bool) (*sceneterraingen.TerrainExport, error) {
	biome := mediasprite.DefaultSplatBiome
	if layerBiome != "" || layerRules != "" {
		if layerBiome != "" {
			biome = mediasprite.SplatBiome(layerBiome)
		}
		base := mediasprite.BiomeLayerRules(biome)
		rules, err := mediasprite.ParseSplatLayerRules(layerRules, base[:])
		if err != nil {
			return nil, clicore.Usagef("-layer-rules: %v", err)
		}
		gen, err := mediasprite.GenerateSplatmap(mediasprite.SplatGenerateOptions{
			Heightmap:   res.HeightImage,
			Biome:       biome,
			Rules:       rules,
			Noise:       mediasprite.DefaultSplatNoise,
			Contrast:    mediasprite.DefaultSplatContrast,
			HeightScale: mediasprite.DefaultSplatHeightScale,
			Seed:        mediasprite.DefaultSplatSeed,
		})
		if err != nil {
			return nil, err
		}
		if layerArray && len(gen.LayerNames) > 4 {
			return nil, clicore.Usagef("-layer-array: layers 5-%d from -layer-rules have no biome textures; only layers 1-4 do", len(gen.LayerNames))
		}
		layers := &sceneterraingen.TerrainLayerWeights{Names: gen.LayerNames, Maps: []*image.NRGBA{gen.Splatmap}}
		if gen.Splatmap1 != nil {
			layers.Maps = append(layers.Maps, gen.Splatmap1)
		}
		opts.Layers = layers
	}
	export, err := sceneterraingen.ExportTerrain(res, opts)
	if err != nil {
		return nil, err
	}
	if layerArray {
		if err := addTerrainLayerArrays(export, biome, opts.Name); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("create output directory %s: %w", outDir, err)
	}
	for _, f := range export.Files {
		if err := mediaexr.WriteFile(filepath.Join(outDir, f.Name), f.Data); err != nil {
			return nil, err
		}
	}
	return export, nil
}

// addTerrainLayerArrays adds the albedo, normal and ORM sheets of the export's layers to its files: layer i takes the biome's procedural material i, as kiln splat -bake does for a layer without its own textures, so slice i matches weight channel i.
func addTerrainLayerArrays(export *sceneterraingen.TerrainExport, biome mediasprite.SplatBiome, name string) error {
	mats, err := mediasprite.GenerateBiomeLayers(biome, mediasprite.DefaultSplatLayerSize, mediasprite.DefaultSplatSeed)
	if err != nil {
		return err
	}
	n := len(export.Layers)
	cols, rows, err := mediatexdelight.TexArrayGrid(mediatexdelight.TexArrayLayoutColumns, n)
	if err != nil {
		return err
	}
	la := &sceneterraingen.TerrainLayerArray{Columns: cols, Rows: rows, LayerSize: mediasprite.DefaultSplatLayerSize, Layers: slices.Clone(export.Layers)}
	for _, m := range []struct {
		suffix string
		file   *string
		pick   func(mediasprite.SplatMaterialLayer) image.Image
	}{
		{"albedo", &la.Albedo, func(l mediasprite.SplatMaterialLayer) image.Image { return l.Albedo }},
		{"normal", &la.Normal, func(l mediasprite.SplatMaterialLayer) image.Image { return l.Normal }},
		{"orm", &la.ORM, func(l mediasprite.SplatMaterialLayer) image.Image { return l.ORM }},
	} {
		imgs := make([]image.Image, n)
		for i := range imgs {
			imgs[i] = m.pick(mats[i])
		}
		sheet, err := mediatexdelight.PackTexArray(imgs, cols, rows)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := mediaexr.EncodePNG(&buf, sheet); err != nil {
			return err
		}
		*m.file = fmt.Sprintf("%s_layers_%s_array.png", name, m.suffix)
		export.Files = append(export.Files, sceneterraingen.TerrainExportFile{Name: *m.file, Role: "layer-" + m.suffix + "-array", Data: buf.Bytes()})
	}
	export.LayerArray = la
	return nil
}
