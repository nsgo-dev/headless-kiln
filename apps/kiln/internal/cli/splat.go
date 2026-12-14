package cli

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

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// splatCommand generates normalized 4-channel RGBA terrain splatmaps from heightmaps
// and bakes height-lerp 4-layer PBR composite textures (albedo, RNM normal, ORM).
var splatCommand = &command{
	name:    "splat",
	summary: "Generate 4-channel terrain splatmaps from heightmaps and bake height-lerp PBR composite textures",
	define:  defineSplat,
}

type splatLayerCoverage struct {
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

type splatManifest struct {
	Mode         string                 `json:"mode"`
	Biome        string                 `json:"biome"`
	Width        int                    `json:"width"`
	Height       int                    `json:"height"`
	Contrast     float64                `json:"contrast"`
	Noise        float64                `json:"noise,omitempty"`
	Tiling       float64                `json:"tiling,omitempty"`
	Seed         int64                  `json:"seed"`
	Layers       []splatLayerCoverage   `json:"layers"`
	TerrainStats *splatTerrainStats     `json:"terrainStats,omitempty"`
	PixelStats   *media.SplatPixelStats `json:"pixelStats,omitempty"`
	Splatmap     string                 `json:"splatmap,omitempty"`
	Albedo       string                 `json:"albedo,omitempty"`
	Normal       string                 `json:"normal,omitempty"`
	ORM          string                 `json:"orm,omitempty"`
}

type splatResult struct {
	result
	Mode         string                 `json:"mode"`
	Biome        string                 `json:"biome"`
	Width        int                    `json:"width"`
	Height       int                    `json:"height"`
	Contrast     float64                `json:"contrast"`
	Noise        float64                `json:"noise,omitempty"`
	Tiling       float64                `json:"tiling,omitempty"`
	Seed         int64                  `json:"seed"`
	OutDir       string                 `json:"outDir"`
	Splatmap     string                 `json:"splatmap,omitempty"`
	Albedo       string                 `json:"albedo,omitempty"`
	Normal       string                 `json:"normal,omitempty"`
	ORM          string                 `json:"orm,omitempty"`
	ManifestFile string                 `json:"manifestFile"`
	Layers       []splatLayerCoverage   `json:"layers"`
	TerrainStats *splatTerrainStats     `json:"terrainStats,omitempty"`
	PixelStats   *media.SplatPixelStats `json:"pixelStats,omitempty"`
}

func defineSplat(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		heightmapPath  string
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
		asJSON         bool
	)

	fs.StringVar(&heightmapPath, "heightmap", "", "input 8-bit or 16-bit grayscale heightmap `.png` to generate a normalized RGBA splatmap (and optional macro normals for baking)")
	fs.StringVar(&splatmapPath, "splatmap", "", "input 4-channel RGBA splatmap `.png` to bake height-lerp PBR composite textures (albedo, normal, ORM)")
	fs.StringVar(&biomeSpec, "biome", string(media.DefaultSplatBiome),
		fmt.Sprintf("built-in biome `preset` for splatmap rules and procedural PBR layers: %s", strings.Join(media.SplatBiomes(), ", ")))
	fs.StringVar(&rulesSpec, "rules", "", "optional comma-separated overrides for up to 4 splatmap layer rules: `[name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]]`")
	fs.StringVar(&layersSpec, "layers", "", "optional comma-separated custom PBR layers (up to 4, R/G/B/A): a directory with albedo/height/normal/orm PNGs, `albedo=...;height=...;orm=...;normal=...`, `albedo;height;orm[;normal]`, or a single albedo image")
	fs.BoolVar(&bakeComposite, "bake", false, "also bake height-lerp albedo.png, normal.png and orm.png when generating a splatmap from -heightmap")
	fs.Float64Var(&noiseAmt, "noise", media.DefaultSplatNoise,
		fmt.Sprintf("organic multi-octave fBM edge breakup strength `N` (%.2f-%.2f)", media.MinSplatNoise, media.MaxSplatNoise))
	fs.Float64Var(&contrast, "contrast", media.DefaultSplatContrast,
		fmt.Sprintf("height-lerp blend sharpness `N` (%.2f-%.2f; lower is sharper, 1.0 approaches linear)", media.MinSplatContrast, media.MaxSplatContrast))
	fs.Float64Var(&heightScale, "height-scale", media.DefaultSplatHeightScale, "vertical elevation `scale` (> 0) for heightmap slope, concavity and macro normal derivation")
	fs.Float64Var(&tiling, "tiling", media.DefaultSplatTiling, "material layer UV repeat `factor` (> 0) across the terrain")
	fs.IntVar(&layerSize, "layer-size", media.DefaultSplatLayerSize,
		fmt.Sprintf("procedural biome PBR tile resolution in `pixels` (%d-%d)", media.MinSplatLayerSize, media.MaxSplatLayerSize))
	fs.Float64Var(&normalStrength, "normal-strength", media.DefaultSplatNormalStrength, "tangent-space normal slope `multiplier` (>= 0)")
	fs.Int64Var(&seed, "seed", media.DefaultSplatSeed, "deterministic integer `seed` for edge breakup noise and procedural biome layers")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for splatmap.png, albedo.png, normal.png, orm.png and splat.json (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("splat takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return usagef("splat needs -out-dir <dir>")
		}
		hasHeightmap := strings.TrimSpace(heightmapPath) != ""
		hasSplatmap := strings.TrimSpace(splatmapPath) != ""
		if !hasHeightmap && !hasSplatmap {
			return usagef("splat needs -heightmap <height.png> and/or -splatmap <splatmap.png>")
		}
		biome, err := media.ParseSplatBiome(biomeSpec)
		if err != nil {
			return usagef("-biome: %v", err)
		}
		if math.IsNaN(noiseAmt) || math.IsInf(noiseAmt, 0) || noiseAmt < media.MinSplatNoise || noiseAmt > media.MaxSplatNoise {
			return usagef("-noise must be between %.2f and %.2f, got %v", media.MinSplatNoise, media.MaxSplatNoise, noiseAmt)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < media.MinSplatContrast || contrast > media.MaxSplatContrast {
			return usagef("-contrast must be between %.2f and %.2f, got %v", media.MinSplatContrast, media.MaxSplatContrast, contrast)
		}
		if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
			return usagef("-height-scale must be > 0, got %v", heightScale)
		}
		if math.IsNaN(tiling) || math.IsInf(tiling, 0) || tiling <= 0 {
			return usagef("-tiling must be > 0, got %v", tiling)
		}
		if layerSize < media.MinSplatLayerSize || layerSize > media.MaxSplatLayerSize {
			return usagef("-layer-size must be between %d and %d, got %d", media.MinSplatLayerSize, media.MaxSplatLayerSize, layerSize)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength < 0 {
			return usagef("-normal-strength must be >= 0, got %v", normalStrength)
		}

		var rules *[4]media.SplatLayerRule
		if strings.TrimSpace(rulesSpec) != "" {
			parsed, rerr := media.ParseSplatLayerRules(rulesSpec, media.BiomeLayerRules(biome))
			if rerr != nil {
				return usagef("-rules: %v", rerr)
			}
			rules = &parsed
		}

		var customLayers [4]media.SplatMaterialLayer
		hasCustomLayers := strings.TrimSpace(layersSpec) != ""
		if hasCustomLayers {
			customLayers, err = loadSplatLayersSpec(layersSpec)
			if err != nil {
				return err
			}
		}

		var heightImg image.Image
		if hasHeightmap {
			heightImg, err = decodeTextureImage(heightmapPath)
			if err != nil {
				return err
			}
		}

		var splatImg image.Image
		if hasSplatmap {
			splatImg, err = decodeTextureImage(splatmapPath)
			if err != nil {
				return err
			}
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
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
			genRes        *media.SplatGenerateResult
			bakeRes       *media.SplatBakeResult
			splatOutPath  string
			albedoOutPath string
			normalOutPath string
			ormOutPath    string
		)

		if doGenerate {
			genRes, err = media.GenerateSplatmap(media.SplatGenerateOptions{
				Heightmap:   heightImg,
				Biome:       biome,
				Rules:       rules,
				Noise:       noiseAmt,
				Contrast:    contrast,
				HeightScale: heightScale,
				Seed:        seed,
			})
			if err != nil {
				return err
			}
			splatOutPath = filepath.Join(outDir, "splatmap.png")
			if err := media.WritePNG(splatOutPath, genRes.Splatmap); err != nil {
				return err
			}
			splatImg = genRes.Splatmap
			width, height = genRes.Width, genRes.Height
		}

		if doBake {
			bakeRes, err = media.BakeSplatPBR(media.SplatBakeOptions{
				Splatmap:       splatImg,
				Heightmap:      heightImg,
				Biome:          biome,
				Layers:         customLayers,
				Contrast:       contrast,
				HeightScale:    heightScale,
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
			if err := media.WritePNG(albedoOutPath, bakeRes.Albedo); err != nil {
				return err
			}
			if err := media.WritePNG(normalOutPath, bakeRes.Normal); err != nil {
				return err
			}
			if err := media.WritePNG(ormOutPath, bakeRes.ORM); err != nil {
				return err
			}
			width, height = bakeRes.Width, bakeRes.Height
		}

		channels := [4]string{"R", "G", "B", "A"}
		layerCov := make([]splatLayerCoverage, 4)
		for i := 0; i < 4; i++ {
			if bakeRes != nil {
				layerCov[i] = splatLayerCoverage{
					Channel:        channels[i],
					Name:           bakeRes.LayerNames[i],
					CoveragePct:    bakeRes.Coverage[i],
					RawCoveragePct: bakeRes.RawCoverage[i],
				}
			} else if genRes != nil {
				layerCov[i] = splatLayerCoverage{
					Channel:     channels[i],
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
		var pixelStats *media.SplatPixelStats
		if bakeRes != nil {
			s := bakeRes.Stats
			pixelStats = &s
		}

		manifest := splatManifest{
			Mode:         mode,
			Biome:        string(biome),
			Width:        width,
			Height:       height,
			Contrast:     contrast,
			Seed:         seed,
			Layers:       layerCov,
			TerrainStats: terrainStats,
			PixelStats:   pixelStats,
		}
		if doGenerate {
			manifest.Noise = noiseAmt
			manifest.Splatmap = "splatmap.png"
		}
		if doBake {
			manifest.Tiling = tiling
			manifest.Albedo = "albedo.png"
			manifest.Normal = "normal.png"
			manifest.ORM = "orm.png"
		}

		manifestPath := filepath.Join(outDir, "splat.json")
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return fmt.Errorf("encode splat.json: %w", err)
		}
		if err := media.WriteFile(manifestPath, buf.Bytes()); err != nil {
			return err
		}

		doc := splatResult{
			result: result{
				Version:     jsonVersion,
				Command:     "splat",
				Diagnostics: []diag.Diagnostic{},
			},
			Mode:         mode,
			Biome:        string(biome),
			Width:        width,
			Height:       height,
			Contrast:     contrast,
			Seed:         seed,
			OutDir:       outDir,
			Splatmap:     splatOutPath,
			Albedo:       albedoOutPath,
			Normal:       normalOutPath,
			ORM:          ormOutPath,
			ManifestFile: manifestPath,
			Layers:       layerCov,
			TerrainStats: terrainStats,
			PixelStats:   pixelStats,
		}
		if doGenerate {
			doc.Noise = noiseAmt
		}
		if doBake {
			doc.Tiling = tiling
		}

		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			var outs []string
			if splatOutPath != "" {
				outs = append(outs, "splatmap.png")
			}
			if albedoOutPath != "" {
				outs = append(outs, "albedo.png", "normal.png", "orm.png")
			}
			outs = append(outs, "splat.json")
			fmt.Fprintf(w, "splat %s (%s, %dx%d px, contrast=%.2f) -> %s (%s)\n",
				mode, biome, width, height, contrast, outDir, strings.Join(outs, ", "))
			for _, lc := range layerCov {
				fmt.Fprintf(w, "  %s %-15s %.2f%%\n", lc.Channel, lc.Name, lc.CoveragePct)
			}
		})
	}
}

func loadSplatLayersSpec(spec string) ([4]media.SplatMaterialLayer, error) {
	var out [4]media.SplatMaterialLayer
	parts := strings.Split(spec, ",")
	if len(parts) > 4 {
		return out, usagef("-layers accepts at most 4 comma-separated layers, got %d", len(parts))
	}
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

func loadOneSplatLayer(entry string, idx int) (media.SplatMaterialLayer, error) {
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
				return media.SplatMaterialLayer{}, usagef("expected key=value in %q", tok)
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
					return media.SplatMaterialLayer{}, usagef("invalid bias %q", v)
				}
				bias = b
			default:
				return media.SplatMaterialLayer{}, usagef("unknown layer key %q (want albedo, height, normal, orm, name, bias)", k)
			}
		}
	} else if strings.Contains(entry, ";") {
		toks := strings.Split(entry, ";")
		if len(toks) > 4 {
			return media.SplatMaterialLayer{}, usagef("expected at most 4 semicolon-separated paths (albedo;height;orm;normal), got %d", len(toks))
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
		return media.SplatMaterialLayer{}, usagef("layer %d requires an albedo image", idx)
	}
	albedoImg, err := decodeNRGBATexture(albedoPath)
	if err != nil {
		return media.SplatMaterialLayer{}, err
	}
	layer := media.SplatMaterialLayer{
		Name:       name,
		Albedo:     albedoImg,
		HeightBias: bias,
	}
	if heightPath != "" {
		layer.Height, err = decodeNRGBATexture(heightPath)
		if err != nil {
			return media.SplatMaterialLayer{}, err
		}
	}
	if normalPath != "" {
		layer.Normal, err = decodeNRGBATexture(normalPath)
		if err != nil {
			return media.SplatMaterialLayer{}, err
		}
	}
	if ormPath != "" {
		layer.ORM, err = decodeNRGBATexture(ormPath)
		if err != nil {
			return media.SplatMaterialLayer{}, err
		}
	}
	return layer, nil
}

func decodeNRGBATexture(path string) (*image.NRGBA, error) {
	img, err := decodeTextureImage(path)
	if err != nil {
		return nil, err
	}
	if n, ok := img.(*image.NRGBA); ok && n.Bounds().Min.X == 0 && n.Bounds().Min.Y == 0 {
		return n, nil
	}
	return media.ResizeBilinearNRGBA(img, img.Bounds().Dx(), img.Bounds().Dy()), nil
}
