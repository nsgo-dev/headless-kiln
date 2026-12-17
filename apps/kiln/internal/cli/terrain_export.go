package cli

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// parseTerrainExport validates the kiln terrain -export flags and returns nil when no export is requested.
func parseTerrainExport(format, outDir, layerBiome, layerRules string, weightMaps bool, collider string) (*scene.TerrainExportOptions, error) {
	if format == "" {
		if outDir != "" || layerBiome != "" || layerRules != "" || weightMaps || collider != "" {
			return nil, usagef("-out-dir, -layer-biome, -layer-rules, -weightmaps and -collider need -export")
		}
		return nil, nil
	}
	f := scene.TerrainExportFormat(strings.ToLower(strings.TrimSpace(format)))
	if !slices.Contains(scene.TerrainExportFormats(), string(f)) {
		return nil, usagef("-export must be one of %s, got %q", strings.Join(scene.TerrainExportFormats(), ", "), format)
	}
	if strings.TrimSpace(outDir) == "" {
		return nil, usagef("-export needs -out-dir <dir>")
	}
	if collider != "" && collider != "heightfield" {
		return nil, usagef("-collider must be heightfield, got %q", collider)
	}
	if f != scene.TerrainExportNSGo && (collider != "" || weightMaps) {
		return nil, usagef("-collider and -weightmaps apply to -export nsgo only")
	}
	if layerBiome != "" {
		if _, err := media.ParseSplatBiome(layerBiome); err != nil {
			return nil, usagef("-layer-biome: %v", err)
		}
	}
	return &scene.TerrainExportOptions{Format: f, LayerWeightMaps: weightMaps, Collider: collider != ""}, nil
}

// writeTerrainExport exports res for an engine into outDir. -layer-biome and -layer-rules regenerate the layers exactly as kiln splat -heightmap would from the terrain's 16-bit heightmap with default settings.
func writeTerrainExport(res *scene.TerrainResult, opts scene.TerrainExportOptions, outDir, layerBiome, layerRules string) (*scene.TerrainExport, error) {
	if layerBiome != "" || layerRules != "" {
		biome := media.DefaultSplatBiome
		if layerBiome != "" {
			biome = media.SplatBiome(layerBiome)
		}
		base := media.BiomeLayerRules(biome)
		rules, err := media.ParseSplatLayerRules(layerRules, base[:])
		if err != nil {
			return nil, usagef("-layer-rules: %v", err)
		}
		gen, err := media.GenerateSplatmap(media.SplatGenerateOptions{
			Heightmap:   res.HeightImage,
			Biome:       biome,
			Rules:       rules,
			Noise:       media.DefaultSplatNoise,
			Contrast:    media.DefaultSplatContrast,
			HeightScale: media.DefaultSplatHeightScale,
			Seed:        media.DefaultSplatSeed,
		})
		if err != nil {
			return nil, err
		}
		layers := &scene.TerrainLayerWeights{Names: gen.LayerNames, Maps: []*image.NRGBA{gen.Splatmap}}
		if gen.Splatmap1 != nil {
			layers.Maps = append(layers.Maps, gen.Splatmap1)
		}
		opts.Layers = layers
	}
	export, err := scene.ExportTerrain(res, opts)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("create output directory %s: %w", outDir, err)
	}
	for _, f := range export.Files {
		if err := media.WriteFile(filepath.Join(outDir, f.Name), f.Data); err != nil {
			return nil, err
		}
	}
	return export, nil
}
