package cliassemble2

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// biomeCommand composes a complete playable procedural game biome level (terrain, water,
// trees, rocks, grass, props, mood lighting, vista camera rig, and biome.scene.yaml).
var BiomeCommand = &Command{
	Name:    "biome",
	Summary: "Compose a complete procedural game biome level (.scene.yaml + GLB asset bundle)",
	Define:  defineBiome,
}

type biomeAssetEntry struct {
	File      string `json:"file"`
	Category  string `json:"category"`
	Bytes     int    `json:"bytes"`
	Vertices  int    `json:"vertices"`
	Triangles int    `json:"triangles"`
}

type BiomeResult struct {
	clicore.JSONResult
	OutDir      string                  `json:"outDir"`
	SceneFile   string                  `json:"sceneFile"`
	SummaryFile string                  `json:"summaryFile"`
	TotalBytes  int                     `json:"totalBytes"`
	Summary     scenebiome.BiomeSummary `json:"summary"`
	Files       []biomeAssetEntry       `json:"files"`
}

func defineBiome(a *App, fs *flag.FlagSet) func([]string) error {
	var (
		biome   string
		size    float64
		density float64
		seed    int64
		outDir  string
		asJSON  bool
	)

	fs.StringVar(&biome, "biome", string(scenebiome.DefaultBiomePreset),
		fmt.Sprintf("biome `preset`: %s", strings.Join(scenebiome.BiomePresets(), ", ")))
	fs.StringVar(&biome, "preset", string(scenebiome.DefaultBiomePreset), "another name for -biome")
	fs.Float64Var(&size, "size", scenebiome.DefaultBiomeSize,
		fmt.Sprintf("terrain extent in `metres` (%.0f-%.0f)", scenebiome.MinBiomeSize, scenebiome.MaxBiomeSize))
	fs.Float64Var(&density, "density", scenebiome.DefaultBiomeDensity,
		fmt.Sprintf("prop and foliage placement density `multiplier` (%.1f-%.1f)", scenebiome.MinBiomeDensity, scenebiome.MaxBiomeDensity))
	fs.Int64Var(&seed, "seed", scenebiome.DefaultBiomeSeed, "deterministic RNG `seed`")
	fs.StringVar(&outDir, "out-dir", "./biome", "output `directory` for biome.scene.yaml, biome.json and GLB assets")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("biome takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clicore.Usagef("-out-dir cannot be empty")
		}

		preset, err := scenebiome.ParseBiomePreset(biome)
		if err != nil {
			return clicore.Usagef("-biome: %v", err)
		}
		if size < scenebiome.MinBiomeSize || size > scenebiome.MaxBiomeSize {
			return clicore.Usagef("-size must be between %.0f and %.0f metres, got %v", scenebiome.MinBiomeSize, scenebiome.MaxBiomeSize, size)
		}
		if density < scenebiome.MinBiomeDensity || density > scenebiome.MaxBiomeDensity {
			return clicore.Usagef("-density must be between %.1f and %.1f, got %v", scenebiome.MinBiomeDensity, scenebiome.MaxBiomeDensity, density)
		}

		built, err := scenebiome.BuildBiome(scenebiome.BiomeOptions{
			Preset:  preset,
			Size:    size,
			Density: density,
			Seed:    seed,
		})
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		entries := make([]biomeAssetEntry, 0, len(built.Assets))
		totalBytes := 0
		for _, asset := range built.Assets {
			glbBytes, _, err := sceneexportglb.ExportGLB(asset.Scene.Built, nil)
			if err != nil {
				return fmt.Errorf("export %s: %w", asset.Name, err)
			}
			assetPath := filepath.Join(outDir, asset.Name)
			if err := mediaexr.WriteFile(assetPath, glbBytes); err != nil {
				return err
			}
			totalBytes += len(glbBytes)
			entries = append(entries, biomeAssetEntry{
				File:      assetPath,
				Category:  asset.Category,
				Bytes:     len(glbBytes),
				Vertices:  asset.Vertices,
				Triangles: asset.Triangles,
			})
		}

		if err := mediaexr.WriteFile(filepath.Join(outDir, scenebiome.BiomeSkyFile), built.Sky); err != nil {
			return err
		}
		totalBytes += len(built.Sky)

		scenePath := filepath.Join(outDir, "biome.scene.yaml")
		if err := mediaexr.WriteFile(scenePath, built.SceneYAML); err != nil {
			return err
		}
		totalBytes += len(built.SceneYAML)

		var summaryBuf bytes.Buffer
		enc := json.NewEncoder(&summaryBuf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(built.Summary); err != nil {
			return fmt.Errorf("encode biome.json: %w", err)
		}
		summaryPath := filepath.Join(outDir, "biome.json")
		if err := mediaexr.WriteFile(summaryPath, summaryBuf.Bytes()); err != nil {
			return err
		}
		totalBytes += summaryBuf.Len()

		doc := BiomeResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "biome",
				Diagnostics: []diag.Diagnostic{},
			},
			OutDir:      outDir,
			SceneFile:   scenePath,
			SummaryFile: summaryPath,
			TotalBytes:  totalBytes,
			Summary:     built.Summary,
			Files:       entries,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			waterNote := "no water"
			if built.Summary.HasWater && built.Summary.WaterLevel != nil {
				waterNote = fmt.Sprintf("water=%.2fm", *built.Summary.WaterLevel)
			}
			fmt.Fprintf(w, "composed %s biome (size=%.0fm, seed=%d, mood=%s, %s, %d trees, %d rocks, %d grass, %d props, %d assets) -> %s (%d bytes)\n",
				built.Summary.Biome,
				built.Summary.Size,
				built.Summary.Seed,
				built.Summary.Mood,
				waterNote,
				built.Summary.Counts.Trees,
				built.Summary.Counts.Rocks,
				built.Summary.Counts.Grass,
				built.Summary.Counts.Props,
				len(entries),
				scenePath,
				totalBytes,
			)
		})
	}
}
