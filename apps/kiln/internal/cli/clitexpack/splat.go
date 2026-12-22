package clitexpack

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// splatCommand generates normalized RGBA terrain splatmaps (4 layers, or 8 across two maps) from heightmaps
// and bakes height-lerp PBR composite textures (albedo, RNM normal, ORM).
var SplatCommand = &cliassemble2.Command{
	Name:    "splat",
	Summary: "Generate 4- or 8-layer terrain splatmaps from heightmaps and bake height-lerp PBR composite textures",
	Define:  defineSplat,
}

type splatLayerCoverage struct {
	Map            int     `json:"map,omitempty"`
	Channel        string  `json:"channel"`
	Name           string  `json:"name"`
	CoveragePct    float64 `json:"coveragePct"`
	RawCoveragePct float64 `json:"rawCoveragePct,omitempty"`
}

type splatTerrainStats struct {
	MeanAltitude  float64 `json:"meanAltitude"`
	MeanSlope     float64 `json:"meanSlope"`
	MeanConcavity float64 `json:"meanConcavity"`
}

type SplatManifest struct {
	Mode         string                       `json:"mode"`
	Biome        string                       `json:"biome"`
	Width        int                          `json:"width"`
	Height       int                          `json:"height"`
	Contrast     float64                      `json:"contrast"`
	Noise        float64                      `json:"noise,omitempty"`
	Tiling       float64                      `json:"tiling,omitempty"`
	Seed         int64                        `json:"seed"`
	Layers       []splatLayerCoverage         `json:"layers"`
	TerrainStats *splatTerrainStats           `json:"terrainStats,omitempty"`
	PixelStats   *mediasprite.SplatPixelStats `json:"pixelStats,omitempty"`
	Splatmap     string                       `json:"splatmap,omitempty"`
	Splatmap1    string                       `json:"splatmap1,omitempty"`
	Albedo       string                       `json:"albedo,omitempty"`
	Normal       string                       `json:"normal,omitempty"`
	ORM          string                       `json:"orm,omitempty"`
	Maps         map[string]string            `json:"maps,omitempty"`
}

type SplatResult struct {
	clicore.JSONResult
	Mode     string  `json:"mode"`
	Biome    string  `json:"biome"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Contrast float64 `json:"contrast"`
	Noise    float64 `json:"noise,omitempty"`
	Tiling   float64 `json:"tiling,omitempty"`
	Seed     int64   `json:"seed"`
	// Wrap is set when -wrap sampled the heightmap across its borders.
	Wrap         bool                         `json:"wrap,omitempty"`
	OutDir       string                       `json:"outDir,omitempty"`
	Splatmap     string                       `json:"splatmap,omitempty"`
	Splatmap1    string                       `json:"splatmap1,omitempty"`
	Albedo       string                       `json:"albedo,omitempty"`
	Normal       string                       `json:"normal,omitempty"`
	ORM          string                       `json:"orm,omitempty"`
	ManifestFile string                       `json:"manifestFile,omitempty"`
	Maps         map[string]string            `json:"maps,omitempty"`
	Layers       []splatLayerCoverage         `json:"layers"`
	TerrainStats *splatTerrainStats           `json:"terrainStats,omitempty"`
	PixelStats   *mediasprite.SplatPixelStats `json:"pixelStats,omitempty"`
	// HeightmapSource describes a -heightmap read as an elevation grid.
	HeightmapSource *sceneterraingen.TerrainHeightSource `json:"heightmapSource,omitempty"`
}

func defineSplat(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		heightmapPath  string
		heightmapRes   string
		splatmapPath   string
		biomeSpec      string
		rulesSpec      string
		layersSpec     string
		bakeComposite  bool
		noiseAmt       float64
		contrast       float64
		heightScale    float64
		tiling         float64
		layerSize      int
		normalStrength float64
		seed           int64
		outDir         string
		outFile        string
		wrap           bool
		mapsSpec       string
		asJSON         bool
	)

	fs.StringVar(&heightmapPath, "heightmap", "", "input heightmap `file` to generate a normalized RGBA splatmap (and optional macro normals for baking): 8/16-bit grayscale .png, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr, whose relief over its cell size sets -height-scale unless given")
	fs.StringVar(&heightmapRes, "heightmap-res", "", "samples `C` or `CxR` of a -heightmap .r16, .raw or .r32 file that is not square")
	fs.StringVar(&splatmapPath, "splatmap", "", "input RGBA splatmap `.png` to bake height-lerp PBR composite textures (albedo, normal, ORM); give two comma-separated files for 5-8 layers")
	fs.StringVar(&biomeSpec, "biome", string(mediasprite.DefaultSplatBiome),
		fmt.Sprintf("built-in biome `preset` for splatmap rules and procedural PBR layers: %s", strings.Join(mediasprite.SplatBiomes(), ", ")))
	fs.StringVar(&rulesSpec, "rules", "", fmt.Sprintf("optional comma-separated overrides for up to 8 splatmap layer rules (rules 5-8 add splatmap1.png), each optionally ending in conditions on -maps data maps (%s; deposit is short for deposition) with a threshold in (0, 1): `[name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:map>t|:map<t...]`", strings.Join(mediasprite.SplatMaps(), ", ")))
	fs.StringVar(&mapsSpec, "maps", "", "data maps that -rules conditions test, as comma-separated `map=file.png` pairs the size of -heightmap, such as the flow and deposition maps of kiln terrain -maps")
	fs.StringVar(&layersSpec, "layers", "", "optional comma-separated custom PBR layers (up to 8: R/G/B/A of splatmap.png, then of splatmap1.png): a directory with albedo/height/normal/orm PNGs, `albedo=...;height=...;orm=...;normal=...`, `albedo;height;orm[;normal]`, or a single albedo image")
	fs.BoolVar(&bakeComposite, "bake", false, "also bake height-lerp albedo.png, normal.png and orm.png when generating a splatmap from -heightmap")
	fs.Float64Var(&noiseAmt, "noise", mediasprite.DefaultSplatNoise,
		fmt.Sprintf("organic multi-octave fBM edge breakup strength `N` (%.2f-%.2f)", mediasprite.MinSplatNoise, mediasprite.MaxSplatNoise))
	fs.Float64Var(&contrast, "contrast", mediasprite.DefaultSplatContrast,
		fmt.Sprintf("height-lerp blend sharpness `N` (%.2f-%.2f; lower is sharper, 1.0 approaches linear)", mediasprite.MinSplatContrast, mediasprite.MaxSplatContrast))
	fs.Float64Var(&heightScale, "height-scale", mediasprite.DefaultSplatHeightScale, "vertical elevation `scale` (> 0) for heightmap slope, concavity and macro normal derivation")
	fs.Float64Var(&tiling, "tiling", mediasprite.DefaultSplatTiling, "material layer UV repeat `factor` (> 0) across the terrain")
	fs.IntVar(&layerSize, "layer-size", mediasprite.DefaultSplatLayerSize,
		fmt.Sprintf("procedural biome PBR tile resolution in `pixels` (%d-%d)", mediasprite.MinSplatLayerSize, mediasprite.MaxSplatLayerSize))
	fs.Float64Var(&normalStrength, "normal-strength", mediasprite.DefaultSplatNormalStrength, "tangent-space normal slope `multiplier` (>= 0)")
	fs.Int64Var(&seed, "seed", mediasprite.DefaultSplatSeed, "deterministic integer `seed` for edge breakup noise and procedural biome layers")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for splatmap.png, splatmap1.png (5-8 layers), albedo.png, normal.png, orm.png and splat.json (required unless -o)")
	fs.StringVar(&outFile, "o", "", "write only the splatmap generated from -heightmap to this PNG `file`, without splat.json, instead of -out-dir; takes at most 4 layers and no baking")
	fs.BoolVar(&wrap, "wrap", false, "sample -heightmap slope and concavity across its opposite borders, for a heightmap that tiles, instead of clamping at its edges")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("splat takes no positional arguments, got %d", len(args))
		}
		single := strings.TrimSpace(outFile) != ""
		if single && strings.TrimSpace(outDir) != "" {
			return clicore.Usagef("splat takes -o <splatmap.png> or -out-dir <dir>, not both")
		}
		if !single && strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("splat needs -out-dir <dir>, or -o <splatmap.png> for the splatmap alone")
		}
		hasHeightmap := strings.TrimSpace(heightmapPath) != ""
		hasSplatmap := strings.TrimSpace(splatmapPath) != ""
		if !hasHeightmap && !hasSplatmap {
			return clicore.Usagef("splat needs -heightmap <height.png> and/or -splatmap <splatmap.png>")
		}
		if single && (hasSplatmap || !hasHeightmap || bakeComposite || strings.TrimSpace(layersSpec) != "") {
			return clicore.Usagef("-o writes the splatmap generated from -heightmap alone; use -out-dir with -splatmap, -bake or -layers")
		}
		if wrap && !(hasHeightmap && !hasSplatmap) {
			return clicore.Usagef("-wrap applies when generating a splatmap from -heightmap without -splatmap")
		}
		biome, err := mediasprite.ParseSplatBiome(biomeSpec)
		if err != nil {
			return clicore.Usagef("-biome: %v", err)
		}
		if math.IsNaN(noiseAmt) || math.IsInf(noiseAmt, 0) || noiseAmt < mediasprite.MinSplatNoise || noiseAmt > mediasprite.MaxSplatNoise {
			return clicore.Usagef("-noise must be between %.2f and %.2f, got %v", mediasprite.MinSplatNoise, mediasprite.MaxSplatNoise, noiseAmt)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < mediasprite.MinSplatContrast || contrast > mediasprite.MaxSplatContrast {
			return clicore.Usagef("-contrast must be between %.2f and %.2f, got %v", mediasprite.MinSplatContrast, mediasprite.MaxSplatContrast, contrast)
		}
		if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
			return clicore.Usagef("-height-scale must be > 0, got %v", heightScale)
		}
		if math.IsNaN(tiling) || math.IsInf(tiling, 0) || tiling <= 0 {
			return clicore.Usagef("-tiling must be > 0, got %v", tiling)
		}
		if layerSize < mediasprite.MinSplatLayerSize || layerSize > mediasprite.MaxSplatLayerSize {
			return clicore.Usagef("-layer-size must be between %d and %d, got %d", mediasprite.MinSplatLayerSize, mediasprite.MaxSplatLayerSize, layerSize)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength < 0 {
			return clicore.Usagef("-normal-strength must be >= 0, got %v", normalStrength)
		}

		var rules []mediasprite.SplatLayerRule
		if strings.TrimSpace(rulesSpec) != "" {
			base := mediasprite.BiomeLayerRules(biome)
			rules, err = mediasprite.ParseSplatLayerRules(rulesSpec, base[:])
			if err != nil {
				return clicore.Usagef("-rules: %v", err)
			}
		}

		dataMaps, mapFiles, err := loadSplatDataMaps(mapsSpec)
		if err != nil {
			return err
		}
		if dataMaps != nil && !(hasHeightmap && !hasSplatmap) {
			return clicore.Usagef("-maps applies when generating a splatmap from -heightmap without -splatmap")
		}
		for _, m := range mediasprite.SplatRulesMaps(rules) {
			if dataMaps[m] == nil {
				return clicore.Usagef("-rules tests the %s map; give it with -maps %s=<file.png>", m, m)
			}
		}

		var customLayers []mediasprite.SplatMaterialLayer
		hasCustomLayers := strings.TrimSpace(layersSpec) != ""
		if hasCustomLayers {
			customLayers, err = loadSplatLayersSpec(layersSpec)
			if err != nil {
				return err
			}
		}
		splatPaths := strings.Split(splatmapPath, ",")
		if hasSplatmap && len(splatPaths) > 2 {
			return clicore.Usagef("-splatmap takes at most 2 comma-separated images, got %d", len(splatPaths))
		}
		if single && len(rules) > 4 {
			return clicore.Usagef("-o writes one RGBA splatmap of at most 4 layers, but -rules has %d; use -out-dir for splatmap1.png", len(rules))
		}
		if hasHeightmap && !hasSplatmap && len(customLayers) > max(4, len(rules)) {
			return clicore.Usagef("-layers lists %d layers but only %d have rules; add -rules entries for layers 5-%d", len(customLayers), max(4, len(rules)), len(customLayers))
		}

		var (
			heightImg    image.Image
			heightSource *sceneterraingen.TerrainHeightSource
			heightScaleZ float64
		)
		switch {
		case heightmapRes != "" || sceneterraingen.IsTerrainHeightmapGrid(heightmapPath):
			if !hasHeightmap {
				return clicore.Usagef("-heightmap-res needs -heightmap")
			}
			cols, rows, err := sceneterraingen.ParseTerrainHeightmapRes(heightmapPath, heightmapRes)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if heightImg, heightSource, err = sceneterraingen.LoadTerrainHeightmap(heightmapPath, cols, rows); err != nil {
				return err
			}
			heightScale, heightScaleZ = splatHeightScales(fs, heightSource, heightScale)
		case hasHeightmap:
			heightImg, err = DecodeTextureImage(heightmapPath)
			if err != nil {
				return err
			}
		}

		var splatImg, splatImg1 image.Image
		if hasSplatmap {
			splatImg, err = DecodeTextureImage(strings.TrimSpace(splatPaths[0]))
			if err != nil {
				return err
			}
			if len(splatPaths) == 2 {
				splatImg1, err = DecodeTextureImage(strings.TrimSpace(splatPaths[1]))
				if err != nil {
					return err
				}
			}
		}

		mkdir := outDir
		if single {
			mkdir = filepath.Dir(outFile)
		}
		if err := os.MkdirAll(mkdir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", mkdir, err)
		}

		doGenerate := hasHeightmap && !hasSplatmap
		doBake := hasSplatmap || bakeComposite || hasCustomLayers

		var mode string
		switch {
		case doGenerate && doBake:
			mode = "generate+bake"
		case doGenerate:
			mode = "splatmap"
		default:
			mode = "bake"
		}

		var (
			width, height int
			genRes        *mediasprite.SplatGenerateResult
			bakeRes       *mediasprite.SplatBakeResult
			splatOutPath  string
			splat1OutPath string
			albedoOutPath string
			normalOutPath string
			ormOutPath    string
		)

		if doGenerate {
			genRes, err = mediasprite.GenerateSplatmap(mediasprite.SplatGenerateOptions{
				Heightmap:    heightImg,
				Biome:        biome,
				Rules:        rules,
				Noise:        noiseAmt,
				Contrast:     contrast,
				HeightScale:  heightScale,
				HeightScaleZ: heightScaleZ,
				Seed:         seed,
				Maps:         dataMaps,
				Wrap:         wrap,
			})
			if err != nil {
				return err
			}
			splatOutPath = filepath.Join(outDir, "splatmap.png")
			if single {
				splatOutPath = outFile
			}
			if err := mediaexr.WritePNG(splatOutPath, genRes.Splatmap); err != nil {
				return err
			}
			splatImg = genRes.Splatmap
			if genRes.Splatmap1 != nil {
				splat1OutPath = filepath.Join(outDir, "splatmap1.png")
				if err := mediaexr.WritePNG(splat1OutPath, genRes.Splatmap1); err != nil {
					return err
				}
				splatImg1 = genRes.Splatmap1
			}
			width, height = genRes.Width, genRes.Height
		}

		if doBake {
			bakeRes, err = mediasprite.BakeSplatPBR(mediasprite.SplatBakeOptions{
				Splatmap:       splatImg,
				Splatmap1:      splatImg1,
				Heightmap:      heightImg,
				Biome:          biome,
				Layers:         customLayers,
				Contrast:       contrast,
				HeightScale:    heightScale,
				HeightScaleZ:   heightScaleZ,
				Tiling:         tiling,
				LayerSize:      layerSize,
				NormalStrength: normalStrength,
				Seed:           seed,
			})
			if err != nil {
				return err
			}
			albedoOutPath = filepath.Join(outDir, "albedo.png")
			normalOutPath = filepath.Join(outDir, "normal.png")
			ormOutPath = filepath.Join(outDir, "orm.png")
			if err := mediaexr.WritePNG(albedoOutPath, bakeRes.Albedo); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(normalOutPath, bakeRes.Normal); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(ormOutPath, bakeRes.ORM); err != nil {
				return err
			}
			width, height = bakeRes.Width, bakeRes.Height
		}

		channels := [4]string{"R", "G", "B", "A"}
		nLayers := 0
		if bakeRes != nil {
			nLayers = len(bakeRes.LayerNames)
		} else if genRes != nil {
			nLayers = len(genRes.LayerNames)
		}
		layerCov := make([]splatLayerCoverage, nLayers)
		for i := 0; i < nLayers; i++ {
			if bakeRes != nil {
				layerCov[i] = splatLayerCoverage{
					Map:            i / 4,
					Channel:        channels[i%4],
					Name:           bakeRes.LayerNames[i],
					CoveragePct:    bakeRes.Coverage[i],
					RawCoveragePct: bakeRes.RawCoverage[i],
				}
			} else if genRes != nil {
				layerCov[i] = splatLayerCoverage{
					Map:         i / 4,
					Channel:     channels[i%4],
					Name:        genRes.LayerNames[i],
					CoveragePct: genRes.Coverage[i],
				}
			}
		}

		var terrainStats *splatTerrainStats
		if genRes != nil {
			terrainStats = &splatTerrainStats{
				MeanAltitude:  genRes.MeanAltitude,
				MeanSlope:     genRes.MeanSlope,
				MeanConcavity: genRes.MeanConcavity,
			}
		}
		var pixelStats *mediasprite.SplatPixelStats
		if bakeRes != nil {
			s := bakeRes.Stats
			pixelStats = &s
		}

		manifest := SplatManifest{
			Mode:         mode,
			Biome:        string(biome),
			Width:        width,
			Height:       height,
			Contrast:     contrast,
			Seed:         seed,
			Layers:       layerCov,
			TerrainStats: terrainStats,
			PixelStats:   pixelStats,
			Maps:         mapFiles,
		}
		if doGenerate {
			manifest.Noise = noiseAmt
			manifest.Splatmap = "splatmap.png"
			if splat1OutPath != "" {
				manifest.Splatmap1 = "splatmap1.png"
			}
		}
		if doBake {
			manifest.Tiling = tiling
			manifest.Albedo = "albedo.png"
			manifest.Normal = "normal.png"
			manifest.ORM = "orm.png"
		}

		var manifestPath string
		if !single {
			manifestPath = filepath.Join(outDir, "splat.json")
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(manifest); err != nil {
				return fmt.Errorf("encode splat.json: %w", err)
			}
			if err := mediaexr.WriteFile(manifestPath, buf.Bytes()); err != nil {
				return err
			}
		}

		doc := SplatResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "splat",
				Diagnostics: []diag.Diagnostic{},
			},
			Mode:            mode,
			Biome:           string(biome),
			Width:           width,
			Height:          height,
			Contrast:        contrast,
			Seed:            seed,
			OutDir:          outDir,
			Splatmap:        splatOutPath,
			Splatmap1:       splat1OutPath,
			Albedo:          albedoOutPath,
			Normal:          normalOutPath,
			ORM:             ormOutPath,
			ManifestFile:    manifestPath,
			Layers:          layerCov,
			TerrainStats:    terrainStats,
			PixelStats:      pixelStats,
			HeightmapSource: heightSource,
			Maps:            mapFiles,
		}
		if doGenerate {
			doc.Noise = noiseAmt
			doc.Wrap = wrap
		}
		if doBake {
			doc.Tiling = tiling
		}

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			if single {
				fmt.Fprintf(w, "splat %s (%s, %dx%d px, contrast=%.2f) -> %s\n", mode, biome, width, height, contrast, outFile)
				printTerrainHeightSource(w, heightSource)
				for _, lc := range layerCov {
					fmt.Fprintf(w, "  %s %-15s %.2f%%\n", lc.Channel, lc.Name, lc.CoveragePct)
				}
				return
			}
			var outs []string
			if splatOutPath != "" {
				outs = append(outs, "splatmap.png")
			}
			if splat1OutPath != "" {
				outs = append(outs, "splatmap1.png")
			}
			if albedoOutPath != "" {
				outs = append(outs, "albedo.png", "normal.png", "orm.png")
			}
			outs = append(outs, "splat.json")
			fmt.Fprintf(w, "splat %s (%s, %dx%d px, contrast=%.2f) -> %s (%s)\n",
				mode, biome, width, height, contrast, outDir, strings.Join(outs, ", "))
			printTerrainHeightSource(w, heightSource)
			for _, lc := range layerCov {
				ch := lc.Channel
				if lc.Map > 0 {
					ch = fmt.Sprintf("%d.%s", lc.Map, lc.Channel)
				}
				fmt.Fprintf(w, "  %s %-15s %.2f%%\n", ch, lc.Name, lc.CoveragePct)
			}
		})
	}
}

// splatHeightScales returns the height scales between columns and rows for an elevation grid: its relief over its cell size, so slopes are the real ones, unless -height-scale is given or the grid has no metric cell size.
func splatHeightScales(fs *flag.FlagSet, src *sceneterraingen.TerrainHeightSource, heightScale float64) (float64, float64) {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "height-scale" })
	r := src.Relief()
	if set || r <= 0 || len(src.CellSize) != 2 || src.CellSize[0] <= 0 || src.CellSize[1] <= 0 {
		return heightScale, 0
	}
	return r / src.CellSize[0], r / src.CellSize[1]
}

// loadSplatDataMaps reads -maps, returning nil maps when it is empty.
func loadSplatDataMaps(spec string) (map[mediasprite.SplatMap]image.Image, map[string]string, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, nil, nil
	}
	maps := map[mediasprite.SplatMap]image.Image{}
	files := map[string]string{}
	for _, entry := range strings.Split(spec, ",") {
		name, path, ok := strings.Cut(strings.TrimSpace(entry), "=")
		path = strings.TrimSpace(path)
		if !ok || path == "" {
			return nil, nil, clicore.Usagef("-maps: want map=file.png, got %q", entry)
		}
		m, err := mediasprite.ParseSplatMap(name)
		if err != nil {
			return nil, nil, clicore.Usagef("-maps: %v", err)
		}
		if maps[m] != nil {
			return nil, nil, clicore.Usagef("-maps: %s given twice", m)
		}
		img, err := DecodeTextureImage(path)
		if err != nil {
			return nil, nil, err
		}
		maps[m] = img
		files[string(m)] = path
	}
	return maps, files, nil
}

func loadSplatLayersSpec(spec string) ([]mediasprite.SplatMaterialLayer, error) {
	parts := strings.Split(spec, ",")
	if len(parts) > mediasprite.MaxSplatLayers {
		return nil, clicore.Usagef("-layers accepts at most %d comma-separated layers, got %d", mediasprite.MaxSplatLayers, len(parts))
	}
	out := make([]mediasprite.SplatMaterialLayer, len(parts))
	for i, raw := range parts {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		layer, err := loadOneSplatLayer(entry, i)
		if err != nil {
			return out, fmt.Errorf("layer %d: %w", i, err)
		}
		out[i] = layer
	}
	return out, nil
}

func loadOneSplatLayer(entry string, idx int) (mediasprite.SplatMaterialLayer, error) {
	var (
		albedoPath string
		heightPath string
		normalPath string
		ormPath    string
		name       string
		bias       float64
	)

	if strings.Contains(entry, "=") {
		for _, tok := range strings.Split(entry, ";") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			k, v, ok := strings.Cut(tok, "=")
			if !ok {
				return mediasprite.SplatMaterialLayer{}, clicore.Usagef("expected key=value in %q", tok)
			}
			v = strings.TrimSpace(v)
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "albedo", "color", "base":
				albedoPath = v
			case "height", "disp", "displacement":
				heightPath = v
			case "normal", "nrm":
				normalPath = v
			case "orm":
				ormPath = v
			case "name":
				name = v
			case "bias":
				b, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(b) || math.IsInf(b, 0) {
					return mediasprite.SplatMaterialLayer{}, clicore.Usagef("invalid bias %q", v)
				}
				bias = b
			default:
				return mediasprite.SplatMaterialLayer{}, clicore.Usagef("unknown layer key %q (want albedo, height, normal, orm, name, bias)", k)
			}
		}
	} else if strings.Contains(entry, ";") {
		toks := strings.Split(entry, ";")
		if len(toks) > 4 {
			return mediasprite.SplatMaterialLayer{}, clicore.Usagef("expected at most 4 semicolon-separated paths (albedo;height;orm;normal), got %d", len(toks))
		}
		albedoPath = strings.TrimSpace(toks[0])
		if len(toks) >= 2 {
			heightPath = strings.TrimSpace(toks[1])
		}
		if len(toks) >= 3 {
			ormPath = strings.TrimSpace(toks[2])
		}
		if len(toks) >= 4 {
			normalPath = strings.TrimSpace(toks[3])
		}
	} else if info, err := os.Stat(entry); err == nil && info.IsDir() {
		name = filepath.Base(entry)
		albedoPath = filepath.Join(entry, "albedo.png")
		if _, err := os.Stat(filepath.Join(entry, "height.png")); err == nil {
			heightPath = filepath.Join(entry, "height.png")
		}
		if _, err := os.Stat(filepath.Join(entry, "normal.png")); err == nil {
			normalPath = filepath.Join(entry, "normal.png")
		}
		if _, err := os.Stat(filepath.Join(entry, "orm.png")); err == nil {
			ormPath = filepath.Join(entry, "orm.png")
		}
	} else {
		albedoPath = entry
		name = strings.TrimSuffix(filepath.Base(entry), filepath.Ext(entry))
	}

	if albedoPath == "" {
		return mediasprite.SplatMaterialLayer{}, clicore.Usagef("layer %d requires an albedo image", idx)
	}
	albedoImg, err := decodeNRGBATexture(albedoPath)
	if err != nil {
		return mediasprite.SplatMaterialLayer{}, err
	}
	layer := mediasprite.SplatMaterialLayer{
		Name:       name,
		Albedo:     albedoImg,
		HeightBias: bias,
	}
	if heightPath != "" {
		layer.Height, err = decodeNRGBATexture(heightPath)
		if err != nil {
			return mediasprite.SplatMaterialLayer{}, err
		}
	}
	if normalPath != "" {
		layer.Normal, err = decodeNRGBATexture(normalPath)
		if err != nil {
			return mediasprite.SplatMaterialLayer{}, err
		}
	}
	if ormPath != "" {
		layer.ORM, err = decodeNRGBATexture(ormPath)
		if err != nil {
			return mediasprite.SplatMaterialLayer{}, err
		}
	}
	return layer, nil
}

func decodeNRGBATexture(path string) (*image.NRGBA, error) {
	img, err := DecodeTextureImage(path)
	if err != nil {
		return nil, err
	}
	if n, ok := img.(*image.NRGBA); ok && n.Bounds().Min.X == 0 && n.Bounds().Min.Y == 0 {
		return n, nil
	}
	return mediatexpack.ResizeBilinearNRGBA(img, img.Bounds().Dx(), img.Bounds().Dy()), nil
}
