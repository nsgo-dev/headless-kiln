package climatops

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// ecosystemCommand scatters a multi-layer procedural ecosystem (canopy trees, understory shrubs,
// boulders, and grass groundcover) onto a terrain mesh using BVH raycasts and ecological rules.
var EcosystemCommand = &cliassemble2.Command{
	Name:    "ecosystem",
	Args:    "<terrain" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Scatter a multi-layer procedural ecosystem onto a terrain mesh (.scene.yaml + GPU manifest); to scatter your own meshes use kiln scatter",
	Define:  defineEcosystem,
}

type ecosystemAssetEntry struct {
	File      string `json:"file"`
	Layer     string `json:"layer"`
	Bytes     int    `json:"bytes"`
	Vertices  int    `json:"vertices,omitempty"`
	Triangles int    `json:"triangles,omitempty"`
}

type EcosystemResult struct {
	clicore.JSONResult
	Terrain      string                        `json:"terrain"`
	OutDir       string                        `json:"outDir"`
	SceneFile    string                        `json:"sceneFile"`
	ManifestFile string                        `json:"manifestFile"`
	TotalBytes   int                           `json:"totalBytes"`
	Manifest     scenespline.EcosystemManifest `json:"manifest"`
	Files        []ecosystemAssetEntry         `json:"files"`
}

func defineEcosystem(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		preset       string
		density      float64
		waterLevel   float64
		maxInstances int
		seed         int64
		outDir       string
		asJSON       bool
	)

	fs.StringVar(&preset, "preset", string(scenespline.DefaultEcosystemPreset),
		fmt.Sprintf("ecological `preset`: %s", strings.Join(scenespline.EcosystemPresets(), ", ")))
	fs.Float64Var(&density, "density", scenespline.DefaultEcosystemDensity,
		fmt.Sprintf("placement density `multiplier` (%.1f-%.1f)", scenespline.MinEcosystemDensity, scenespline.MaxEcosystemDensity))
	fs.Float64Var(&waterLevel, "water-level", 0, "waterline Y elevation in `metres`; excludes submerged terrain below this height")
	fs.IntVar(&maxInstances, "max-instances", scenespline.DefaultEcosystemMaxInstances,
		fmt.Sprintf("maximum total scattered `instances` across all layers (%d-%d)", scenespline.MinEcosystemMaxInstances, scenespline.MaxEcosystemMaxInstances))
	fs.Int64Var(&seed, "seed", scenespline.DefaultEcosystemSeed, "deterministic RNG `seed`")
	fs.StringVar(&outDir, "out-dir", "./ecosystem", "output `directory` for ecosystem.scene.yaml, ecosystem.json and prototype GLBs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("ecosystem takes one terrain mesh file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clicore.Usagef("-out-dir cannot be empty")
		}
		parsedPreset, err := scenespline.ParseEcosystemPreset(preset)
		if err != nil {
			return clicore.Usagef("-preset: %v", err)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density < scenespline.MinEcosystemDensity || density > scenespline.MaxEcosystemDensity {
			return clicore.Usagef("-density must be between %.1f and %.1f, got %v", scenespline.MinEcosystemDensity, scenespline.MaxEcosystemDensity, density)
		}
		if set["water-level"] && (math.IsNaN(waterLevel) || math.IsInf(waterLevel, 0)) {
			return clicore.Usagef("-water-level must be finite, got %v", waterLevel)
		}
		if maxInstances < scenespline.MinEcosystemMaxInstances || maxInstances > scenespline.MaxEcosystemMaxInstances {
			return clicore.Usagef("-max-instances must be between %d and %d, got %d", scenespline.MinEcosystemMaxInstances, scenespline.MaxEcosystemMaxInstances, maxInstances)
		}

		terrainPath := args[0]
		terrainScene, ds, _, err := clibakemaps.LoadBakeInput(terrainPath)
		if err != nil {
			return err
		}
		doc := EcosystemResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "ecosystem",
				Diagnostics: ds,
			},
			Terrain: terrainPath,
			OutDir:  outDir,
			Files:   []ecosystemAssetEntry{},
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		built, err := scenespline.BuildEcosystem(terrainScene, scenespline.EcosystemOptions{
			Preset:        parsedPreset,
			Density:       density,
			HasWaterLevel: set["water-level"],
			WaterLevel:    waterLevel,
			MaxInstances:  maxInstances,
			Seed:          seed,
			TerrainFile:   "terrain.glb",
		})
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		entries := make([]ecosystemAssetEntry, 0, len(built.Assets)+1)
		totalBytes := 0

		// Copy or export the terrain mesh as terrain.glb, with its painted ground when it came without an image, so ecosystem.scene.yaml is self-contained.
		var terrainBytes []byte
		if built.Terrain == nil && strings.EqualFold(filepath.Ext(terrainPath), ".glb") {
			terrainBytes, err = os.ReadFile(terrainPath)
			if err != nil {
				return fmt.Errorf("read terrain %s: %w", terrainPath, err)
			}
		} else {
			ground := terrainScene
			if built.Terrain != nil {
				ground = built.Terrain
			}
			terrainBytes, _, err = sceneexportglb.ExportGLB(ground.Built, nil)
			if err != nil {
				return fmt.Errorf("export terrain.glb: %w", err)
			}
		}
		terrainOutPath := filepath.Join(outDir, "terrain.glb")
		if err := mediaexr.WriteFile(terrainOutPath, terrainBytes); err != nil {
			return err
		}
		totalBytes += len(terrainBytes)
		entries = append(entries, ecosystemAssetEntry{
			File:  terrainOutPath,
			Layer: "terrain",
			Bytes: len(terrainBytes),
		})

		// The four models that are placed many times, then what surrounds them.
		for _, asset := range append(slices.Clone(built.Assets), built.Extras...) {
			glbBytes, _, err := sceneexportglb.ExportGLB(asset.Scene.Built, nil)
			if err != nil {
				return fmt.Errorf("export %s: %w", asset.Name, err)
			}
			assetPath := filepath.Join(outDir, asset.Name)
			if err := mediaexr.WriteFile(assetPath, glbBytes); err != nil {
				return err
			}
			totalBytes += len(glbBytes)
			entries = append(entries, ecosystemAssetEntry{
				File:      assetPath,
				Layer:     asset.Layer,
				Bytes:     len(glbBytes),
				Vertices:  asset.Vertices,
				Triangles: asset.Triangles,
			})
		}

		skyPath := filepath.Join(outDir, scenespline.EcosystemSkyFile)
		if err := mediaexr.WriteFile(skyPath, built.Sky); err != nil {
			return err
		}
		totalBytes += len(built.Sky)
		entries = append(entries, ecosystemAssetEntry{File: skyPath, Layer: "sky", Bytes: len(built.Sky)})

		scenePath := filepath.Join(outDir, "ecosystem.scene.yaml")
		if err := mediaexr.WriteFile(scenePath, built.SceneYAML); err != nil {
			return err
		}
		totalBytes += len(built.SceneYAML)

		manifestPath := filepath.Join(outDir, "ecosystem.json")
		if err := mediaexr.WriteFile(manifestPath, built.ManifestJSON); err != nil {
			return err
		}
		totalBytes += len(built.ManifestJSON)

		doc.SceneFile = scenePath
		doc.ManifestFile = manifestPath
		doc.TotalBytes = totalBytes
		doc.Manifest = built.Manifest
		doc.Files = entries

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			waterNote := "no waterline"
			if built.Manifest.WaterLevel != nil {
				waterNote = fmt.Sprintf("water=%.2fm", *built.Manifest.WaterLevel)
			}
			c := built.Manifest.Stats.LayerCounts
			fmt.Fprintf(w, "scattered %s ecosystem (seed=%d, %s, %d canopy, %d shrub, %d rock, %d grass, %d batches) -> %s (%d bytes)\n",
				built.Manifest.Preset,
				built.Manifest.Seed,
				waterNote,
				c.Canopy,
				c.Shrub,
				c.Rock,
				c.Grass,
				built.Manifest.Stats.DrawCallBatches,
				scenePath,
				totalBytes,
			)
		})
	}
}
