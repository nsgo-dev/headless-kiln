package clitexpack

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// terraintileCommand splits a continuous heightmap or procedural terrain into
// an NxM streaming grid of GLB tiles with stitched cross-tile vertex normals,
// halving-resolution LOD chains, crack-hiding downward skirts, a tiles.json
// streaming manifest, and an optional ready-to-render NSGo Game scene.
var TerraintileCommand = &cliassemble2.Command{
	Name:    "terraintile",
	Summary: "Split heightmap or procedural terrain into seamless NxM streaming tiles with stitched boundary normals, LOD chains and skirts",
	Define:  defineTerrainTile,
}

type TerrainTileResult struct {
	clicore.JSONResult
	OutDir     string                              `json:"outDir"`
	Manifest   string                              `json:"manifest"`
	SceneFile  string                              `json:"sceneFile,omitempty"`
	TotalBytes int                                 `json:"totalBytes"`
	Data       sceneterraingen.TerrainTileManifest `json:"tilesManifest"`
	// HeightmapSource describes a -heightmap read as an elevation grid.
	HeightmapSource *sceneterraingen.TerrainHeightSource `json:"heightmapSource,omitempty"`
}

func defineTerrainTile(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		heightmapPath string
		heightmapRes  string
		preset        string
		sizeStr       string
		height        float64
		seed          int64
		roughness     float64
		octaves       int
		scale         float64
		tilesStr      string
		tileRes       int
		lods          int
		skirt         float64
		outDir        string
		sceneOut      string
		asJSON        bool
	)

	fs.StringVar(&heightmapPath, "heightmap", "", terrainHeightmapUsage+" (overrides procedural generation)")
	fs.StringVar(&heightmapRes, "heightmap-res", "", "samples `C` or CxR of a -heightmap .r16, .raw or .r32 file that is not square")
	fs.StringVar(&preset, "style", string(sceneterraingen.DefaultTerrainPreset),
		fmt.Sprintf("procedural terrain `style`: %s", strings.Join(sceneterraingen.TerrainPresets(), ", ")))
	fs.StringVar(&sizeStr, "size", strconv.FormatFloat(sceneterraingen.DefaultTerrainTileSize, 'f', -1, 64), "world footprint `W` or WxD in metres (e.g. 128 or 256x128)")
	fs.Float64Var(&height, "height", sceneterraingen.DefaultTerrainTileHeight, "maximum terrain elevation in `metres` (> 0)")
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for procedural terrain")
	fs.Float64Var(&roughness, "roughness", sceneterraingen.DefaultTerrainTileRoughness, "procedural surface `roughness` (fBm persistence) in [0, 1]")
	fs.IntVar(&octaves, "octaves", sceneterraingen.DefaultTerrainOctaves, fmt.Sprintf("procedural noise octave count `N` (1-%d)", sceneterraingen.MaxTerrainOctaves))
	fs.Float64Var(&scale, "scale", sceneterraingen.DefaultTerrainScale, "procedural noise frequency `scale` (> 0)")
	fs.StringVar(&tilesStr, "tiles", fmt.Sprintf("%dx%d", sceneterraingen.DefaultTerrainTileCount, sceneterraingen.DefaultTerrainTileCount),
		fmt.Sprintf("tile grid dimensions `N` or NxM (%d-%d per axis)", sceneterraingen.MinTerrainTileCount, sceneterraingen.MaxTerrainTileCount))
	fs.IntVar(&tileRes, "tile-res", sceneterraingen.DefaultTerrainTileRes, fmt.Sprintf("grid cells per tile per axis at LOD0 `N` (%d-%d)", sceneterraingen.MinTerrainTileRes, sceneterraingen.MaxTerrainTileRes))
	fs.IntVar(&lods, "lods", sceneterraingen.DefaultTerrainTileLODs, fmt.Sprintf("halving-resolution LOD count per tile `N` (%d-%d)", sceneterraingen.MinTerrainTileLODs, sceneterraingen.MaxTerrainTileLODs))
	fs.Float64Var(&skirt, "skirt", sceneterraingen.DefaultTerrainTileSkirt, "downward boundary skirt depth in `metres` (>= 0; 0 disables skirts)")
	fs.StringVar(&outDir, "out-dir", "out/terrain-tiles", "output `directory` for tile_*.glb files and tiles.json")
	fs.StringVar(&sceneOut, "scene", "", "optional output NSGo Game version-4 `.scene.yaml` assembling all LOD0 tiles in world space")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	noiseControls := defineTerrainNoiseFlags(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("terraintile takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clicore.Usagef("-out-dir cannot be empty")
		}
		if sceneOut != "" && !strings.HasSuffix(strings.ToLower(sceneOut), ".scene.yaml") && !strings.HasSuffix(strings.ToLower(sceneOut), ".yaml") {
			return clicore.Usagef("-scene must end in .scene.yaml or .yaml, got %q", sceneOut)
		}

		tilesX, tilesZ, err := parseTerrainRes(tilesStr)
		if err != nil {
			return clicore.Usagef("-tiles: %v", err)
		}
		sizeX, sizeZ, err := parseTerrainSize(sizeStr)
		if err != nil {
			return clicore.Usagef("-size: %v", err)
		}
		if math.IsNaN(skirt) || math.IsInf(skirt, 0) || skirt < 0 {
			return clicore.Usagef("-skirt must be finite and >= 0, got %v", skirt)
		}

		noise, err := noiseControls()
		if err != nil {
			return err
		}
		opts := sceneterraingen.TerrainTileOptions{
			Noise:        noise,
			Name:         "terrain",
			Preset:       sceneterraingen.TerrainPreset(preset),
			TilesX:       tilesX,
			TilesZ:       tilesZ,
			TileRes:      tileRes,
			LODs:         lods,
			SizeX:        sizeX,
			SizeZ:        sizeZ,
			Height:       height,
			Seed:         seed,
			Octaves:      octaves,
			Scale:        scale,
			Roughness:    roughness,
			RoughnessSet: true,
			SkirtDepth:   skirt,
		}

		var heightSource *sceneterraingen.TerrainHeightSource
		if heightmapPath != "" || heightmapRes != "" {
			hm, src, err := loadTerrainHeightmap(fs, heightmapPath, heightmapRes, &opts.Height, &opts.SizeX, &opts.SizeZ)
			if err != nil {
				return err
			}
			opts.Heightmap = hm
			opts.HeightmapPath = heightmapPath
			heightSource = src
		}

		res, err := sceneterraingen.BuildTerrainTiles(opts)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		totalBytes := 0
		for ti := range res.Tiles {
			for li := range res.Tiles[ti].LODs {
				lod := &res.Tiles[ti].LODs[li]
				glbBytes, _, err := sceneexportglb.ExportGLB(lod.Scene.Built, nil)
				if err != nil {
					return fmt.Errorf("terraintile export %s: %w", lod.Info.File, err)
				}
				dest := filepath.Join(outDir, lod.Info.File)
				if err := mediaexr.WriteFile(dest, glbBytes); err != nil {
					return err
				}
				lod.Info.Bytes = len(glbBytes)
				res.Tiles[ti].Info.LODs[li].Bytes = len(glbBytes)
				res.Manifest.Tiles[ti].LODs[li].Bytes = len(glbBytes)
				totalBytes += len(glbBytes)
			}
		}

		manifestPath := filepath.Join(outDir, "tiles.json")
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(res.Manifest); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(manifestPath, buf.Bytes()); err != nil {
			return err
		}

		if sceneOut != "" {
			sceneDir := filepath.Dir(sceneOut)
			if err := os.MkdirAll(sceneDir, 0o755); err != nil {
				return err
			}
			absSceneDir, err := filepath.Abs(sceneDir)
			if err != nil {
				return err
			}
			absOutDir, err := filepath.Abs(outDir)
			if err != nil {
				return err
			}
			relPaths := make([]string, len(res.Manifest.Tiles))
			for i, tile := range res.Manifest.Tiles {
				tileAbs := filepath.Join(absOutDir, tile.LODs[0].File)
				rel, err := filepath.Rel(absSceneDir, tileAbs)
				if err != nil {
					rel = filepath.Join(outDir, tile.LODs[0].File)
				}
				relPaths[i] = filepath.ToSlash(rel)
			}
			stem := strings.TrimSuffix(filepath.Base(sceneOut), ".scene.yaml")
			stem = strings.TrimSuffix(stem, ".yaml")
			sceneYAML := sceneterraingen.BuildTerrainTilesSceneYAML(stem, res.Manifest, relPaths)
			if err := mediaexr.WriteFile(sceneOut, []byte(sceneYAML)); err != nil {
				return err
			}
		}

		doc := TerrainTileResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "terraintile",
				Diagnostics: []diag.Diagnostic{},
			},
			OutDir:     outDir,
			Manifest:   manifestPath,
			SceneFile:  sceneOut,
			TotalBytes: totalBytes,
			Data:       res.Manifest,

			HeightmapSource: heightSource,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "generated %dx%d %s terrain tiles (%d LODs/tile, res %d, %.1fx%.1fx%.1f m, skirt %.2f m, %d LOD0 tris) -> %s (%d bytes)\n",
				res.Manifest.NX, res.Manifest.NZ, res.Manifest.Source, res.Manifest.LODCount, res.Manifest.TileRes,
				res.Manifest.WorldSize[0], res.Manifest.WorldSize[1], res.Manifest.Height, res.Manifest.SkirtDepth,
				res.Manifest.TotalTriangles, manifestPath, totalBytes)
			printTerrainHeightSource(w, heightSource)
			if sceneOut != "" {
				fmt.Fprintf(w, "  scene -> %s\n", sceneOut)
			}
		})
	}
}
