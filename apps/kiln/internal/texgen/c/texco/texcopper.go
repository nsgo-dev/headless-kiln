package texco

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	txcpMinSize           = 16
	txcpMaxSize           = 2048
	txcpDefaultSize       = 512
	txcpMinScale          = 0.25
	txcpMaxScale          = 16.0
	txcpDefaultScale      = 1.0
	txcpDefaultPatina     = 0.55
	txcpDefaultRoughness  = 0.28
	txcpDefaultSeed       = int64(42)
	txcpDefaultPresetName = "verdigris"
)

var txcpPresetNames = []string{
	"verdigris",
	"hammered",
	"riveted",
	"brushed",
	"tarnished",
	"roof",
}

var TexcopperCommand = &clikit.Command{
	Name:    "texcopper",
	Summary: "Synthesize seamless procedural hammered copper, verdigris oxidized roof sheets, riveted bronze plates, and brushed rose-copper PBR maps",
	Define:  txcpDefine,
}

type txcpRGB struct {
	r, g, b float64
}

type txcpPresetConfig struct {
	name             string
	defaultPatina    float64
	defaultRoughness float64
	normalStrength   float64
	aoStrength       float64
	copperBase       txcpRGB
	copperDark       txcpRGB
	copperBright     txcpRGB
}

type txcpOptions struct {
	preset    string
	width     int
	height    int
	patina    float64
	roughness float64
	scale     float64
	seed      int64
}

type txcpPaths struct {
	albedo    string
	normal    string
	roughness string
	metallic  string
	height    string
	ao        string
}

type txcpReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	RoughnessMap     string  `json:"roughnessMap"`
	MetallicMap      string  `json:"metallicMap"`
	HeightMap        string  `json:"heightMap"`
	AOMap            string  `json:"aoMap"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Preset           string  `json:"preset"`
	Patina           float64 `json:"patina"`
	Roughness        float64 `json:"roughness"`
	Scale            float64 `json:"scale"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanPatina       float64 `json:"meanPatina"`
	MeanMetallic     float64 `json:"meanMetallic"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type txcpResult struct {
	clikit.Result
	txcpReport
}

type txcpMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	metallic         *image.NRGBA
	height           *image.NRGBA
	ao               *image.NRGBA
	meanLuminance    float64
	meanPatina       float64
	meanMetallic     float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type txcpSample struct {
	albedo    txcpRGB
	height    float64
	patina    float64
	metallic  float64
	roughness float64
}

func txcpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		presetStr string
		patina    float64
		roughness float64
		scale     float64
		seed      int64
		repeat    int
		tint      string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output albedo PNG `file` or base path prefix for PBR maps, the file prefix or directory with standing-seam, boiler-plate and statue (required)")
	fs.StringVar(&presetStr, "preset", txcpDefaultPresetName, "copper material `preset` ("+strings.Join(txcpPresetNames, ", ")+"), or standing-seam (oxidized standing-seam roof sheets), boiler-plate (hammered riveted boiler plates) or statue (patinated cast statue bronze)")
	size := clikit.SizeVar(fs, txcpDefaultSize, txcpMinSize, txcpMaxSize)
	fs.Lookup("size").Usage = fmt.Sprintf("output size `N|WxH` in pixels, each side %d..%d (%d..%d with standing-seam, boiler-plate and statue)", txcpMinSize, txcpMaxSize, tcprpMinSize, tcprpMaxSize)
	fs.Float64Var(&patina, "patina", txcpDefaultPatina, fmt.Sprintf("verdigris oxidation `coverage` in [0..1] (uses preset default when omitted, %g with standing-seam, boiler-plate and statue)", tcprpDefaultWear))
	fs.Float64Var(&roughness, "roughness", txcpDefaultRoughness, "base metal `roughness` in [0..1] (uses preset default when omitted)")
	fs.Float64Var(&scale, "scale", txcpDefaultScale, fmt.Sprintf("pattern tiling `scale` multiplier (%g..%g)", txcpMinScale, txcpMaxScale))
	fs.Int64Var(&seed, "seed", txcpDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.IntVar(&repeat, "repeat", tcprpDefaultRepeat, fmt.Sprintf("with standing-seam, boiler-plate and statue, panel, plate, or casting pattern `repeats` per tile (%d..%d)", tcprpMinRepeat, tcprpMaxRepeat))
	fs.StringVar(&tint, "tint", "verdigris", "with standing-seam, boiler-plate and statue, metal alloy and patina `tint` ("+strings.Join(tcprpTints, ", ")+")")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex copper takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex copper requires -o <path>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if key := strings.ToLower(strings.TrimSpace(presetStr)); txcpPatinaPresets[key] != "" {
			for _, name := range []string{"roughness", "scale"} {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -preset %s", name, key)
				}
			}
			return tcprpRun(a, set, strings.TrimSpace(outPath), key, size, repeat, tint, patina, seed, asJSON)
		}
		for _, name := range []string{"repeat", "tint"} {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset %s only", name, strings.Join(txcpPatinaNames, ", "))
			}
		}

		cfg, ok := txcpLookupPreset(presetStr)
		if !ok {
			return clikit.Usagef("-preset must be one of %s, %s, got %q", strings.Join(txcpPresetNames, ", "), strings.Join(txcpPatinaNames, ", "), presetStr)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := txcpCheckFloatRange("patina", patina, 0, 1); err != nil {
			return err
		}
		if err := txcpCheckFloatRange("roughness", roughness, 0, 1); err != nil {
			return err
		}
		if err := txcpCheckFloatRange("scale", scale, txcpMinScale, txcpMaxScale); err != nil {
			return err
		}

		patinaExplicit := false
		roughnessExplicit := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "patina":
				patinaExplicit = true
			case "roughness":
				roughnessExplicit = true
			}
		})
		if !patinaExplicit {
			patina = cfg.defaultPatina
		}
		if !roughnessExplicit {
			roughness = cfg.defaultRoughness
		}

		opts := txcpOptions{
			preset:    cfg.name,
			width:     size.W,
			height:    size.H,
			patina:    patina,
			roughness: roughness,
			scale:     scale,
			seed:      seed,
		}

		report, err := txcpGenerateFiles(strings.TrimSpace(outPath), opts)
		if err != nil {
			return err
		}

		doc := txcpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texcopper"},
			txcpReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, patina=%.2f, roughness=%.2f, scale=%.2f, seed=%d, metal=%.3f, rough=%.3f, ao=%.3f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset,
				report.Patina, report.Roughness, report.Scale, report.Seed,
				report.MeanMetallic, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txcpLookupPreset(raw string) (txcpPresetConfig, bool) {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch key {
	case "verdigris":
		return txcpPresetConfig{
			name:             "verdigris",
			defaultPatina:    0.58,
			defaultRoughness: 0.28,
			normalStrength:   3.2,
			aoStrength:       1.4,
			copperBase:       txcpRGB{0.78, 0.45, 0.30},
			copperDark:       txcpRGB{0.34, 0.20, 0.14},
			copperBright:     txcpRGB{0.90, 0.56, 0.39},
		}, true
	case "hammered":
		return txcpPresetConfig{
			name:             "hammered",
			defaultPatina:    0.08,
			defaultRoughness: 0.20,
			normalStrength:   5.0,
			aoStrength:       1.6,
			copperBase:       txcpRGB{0.85, 0.46, 0.29},
			copperDark:       txcpRGB{0.50, 0.24, 0.14},
			copperBright:     txcpRGB{0.96, 0.62, 0.43},
		}, true
	case "riveted":
		return txcpPresetConfig{
			name:             "riveted",
			defaultPatina:    0.22,
			defaultRoughness: 0.34,
			normalStrength:   5.8,
			aoStrength:       2.0,
			copperBase:       txcpRGB{0.68, 0.41, 0.26},
			copperDark:       txcpRGB{0.26, 0.16, 0.11},
			copperBright:     txcpRGB{0.84, 0.54, 0.35},
		}, true
	case "brushed":
		return txcpPresetConfig{
			name:             "brushed",
			defaultPatina:    0.04,
			defaultRoughness: 0.22,
			normalStrength:   2.0,
			aoStrength:       0.9,
			copperBase:       txcpRGB{0.89, 0.56, 0.44},
			copperDark:       txcpRGB{0.67, 0.39, 0.30},
			copperBright:     txcpRGB{0.97, 0.69, 0.58},
		}, true
	case "tarnished":
		return txcpPresetConfig{
			name:             "tarnished",
			defaultPatina:    0.30,
			defaultRoughness: 0.38,
			normalStrength:   3.0,
			aoStrength:       1.3,
			copperBase:       txcpRGB{0.44, 0.26, 0.18},
			copperDark:       txcpRGB{0.18, 0.11, 0.08},
			copperBright:     txcpRGB{0.72, 0.44, 0.26},
		}, true
	case "roof":
		return txcpPresetConfig{
			name:             "roof",
			defaultPatina:    0.66,
			defaultRoughness: 0.32,
			normalStrength:   5.5,
			aoStrength:       1.9,
			copperBase:       txcpRGB{0.72, 0.42, 0.28},
			copperDark:       txcpRGB{0.30, 0.18, 0.13},
			copperBright:     txcpRGB{0.86, 0.53, 0.37},
		}, true
	default:
		return txcpPresetConfig{}, false
	}
}

func txcpResolvePaths(outPath string) txcpPaths {
	cleaned := filepath.Clean(outPath)
	if strings.HasSuffix(strings.ToLower(cleaned), ".png") {
		stem := cleaned[:len(cleaned)-4]
		return txcpPaths{
			albedo:    cleaned,
			normal:    stem + "_normal.png",
			roughness: stem + "_roughness.png",
			metallic:  stem + "_metallic.png",
			height:    stem + "_height.png",
			ao:        stem + "_ao.png",
		}
	}

	stem := cleaned
	if strings.HasSuffix(outPath, string(os.PathSeparator)) {
		stem = filepath.Join(cleaned, "copper")
	} else if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
		stem = filepath.Join(cleaned, "copper")
	}

	return txcpPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		metallic:  stem + "_metallic.png",
		height:    stem + "_height.png",
		ao:        stem + "_ao.png",
	}
}

func txcpGenerateFiles(outPath string, opts txcpOptions) (txcpReport, error) {
	maps := txcpSynthesize(opts)
	paths := txcpResolvePaths(outPath)

	writes := []struct {
		path string
		img  *image.NRGBA
	}{
		{paths.albedo, maps.albedo},
		{paths.normal, maps.normal},
		{paths.roughness, maps.roughness},
		{paths.metallic, maps.metallic},
		{paths.height, maps.height},
		{paths.ao, maps.ao},
	}
	for _, w := range writes {
		if err := txcpWritePNG(w.path, w.img); err != nil {
			return txcpReport{}, err
		}
	}

	return txcpReport{
		Output:           paths.albedo,
		Albedo:           paths.albedo,
		Normal:           paths.normal,
		RoughnessMap:     paths.roughness,
		MetallicMap:      paths.metallic,
		HeightMap:        paths.height,
		AOMap:            paths.ao,
		Width:            opts.width,
		Height:           opts.height,
		Preset:           opts.preset,
		Patina:           opts.patina,
		Roughness:        opts.roughness,
		Scale:            opts.scale,
		Seed:             opts.seed,
		MeanLuminance:    maps.meanLuminance,
		MeanPatina:       maps.meanPatina,
		MeanMetallic:     maps.meanMetallic,
		MeanRoughness:    maps.meanRoughness,
		MeanAO:           maps.meanAO,
		SeamlessEdgeDiff: maps.seamlessEdgeDiff,
	}, nil
}

func txcpWritePNG(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func txcpSynthesize(opts txcpOptions) txcpMaps {
	cfg, _ := txcpLookupPreset(opts.preset)
	w, h := opts.width, opts.height
	rect := image.Rect(0, 0, w, h)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	metalImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)

	heights := make([]float64, w*h)
	albedoLuma := make([]float64, w*h)

	seed := uint64(opts.seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumPatina, sumMetal, sumRough float64

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := txcpEvalSurface(u, v, opts, cfg, seed)

			idx := y*w + x
			heights[idx] = s.height

			r8 := txcpFloatToByte(s.albedo.r)
			g8 := txcpFloatToByte(s.albedo.g)
			b8 := txcpFloatToByte(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			h8 := txcpFloatToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro8 := txcpFloatToByte(s.roughness)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			m8 := txcpFloatToByte(s.metallic)
			metalImg.SetNRGBA(x, y, color.NRGBA{R: m8, G: m8, B: m8, A: 255})

			luma := 0.2126*s.albedo.r + 0.7152*s.albedo.g + 0.0722*s.albedo.b
			albedoLuma[idx] = luma
			sumLuma += luma
			sumPatina += s.patina
			sumMetal += s.metallic
			sumRough += s.roughness
		}
	}

	// Build seamless tangent-space normal map and local-cavity ambient occlusion from periodic heightfield.
	// Each axis spans one tile, so the slope and the AO probe radii along it scale with that side.
	normalScaleX := cfg.normalStrength * (float64(w) / 256.0)
	if normalScaleX < 1.2 {
		normalScaleX = 1.2
	}
	normalScaleY := cfg.normalStrength * (float64(h) / 256.0)
	if normalScaleY < 1.2 {
		normalScaleY = 1.2
	}
	aoRadius1X, aoRadius1Y := txcpMaxInt(1, w/64), txcpMaxInt(1, h/64)
	aoRadius2X, aoRadius2Y := txcpMaxInt(2, w/24), txcpMaxInt(2, h/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// 3x3 Sobel-like periodic gradient for smooth, artifact-free normals.
			tl := heights[ym*w+xm]
			tc := heights[ym*w+x]
			tr := heights[ym*w+xp]
			ml := heights[y*w+xm]
			mr := heights[y*w+xp]
			bl := heights[yp*w+xm]
			bc := heights[yp*w+x]
			br := heights[yp*w+xp]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25 * normalScaleX
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25 * normalScaleY

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: txcpFloatToByte(nx*0.5 + 0.5),
				G: txcpFloatToByte(ny*0.5 + 0.5),
				B: txcpFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})

			centerH := heights[y*w+x]
			occ := txcpSampleAO(heights, w, h, x, y, centerH, aoRadius1X, aoRadius1Y)*0.6 +
				txcpSampleAO(heights, w, h, x, y, centerH, aoRadius2X, aoRadius2Y)*0.4
			aoVal := txcpClamp01(1.0 - occ*cfg.aoStrength)
			ao8 := txcpFloatToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	// Measure wrapped seam continuity across opposite edges.
	var edgeDiff float64
	for y := 0; y < h; y++ {
		edgeDiff += math.Abs(albedoLuma[y*w] - albedoLuma[y*w+(w-1)])
	}
	for x := 0; x < w; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(h-1)*w+x])
	}
	edgeDiff /= float64(w + h)

	total := float64(w * h)
	return txcpMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		metallic:         metalImg,
		height:           heightImg,
		ao:               aoImg,
		meanLuminance:    sumLuma / total,
		meanPatina:       sumPatina / total,
		meanMetallic:     sumMetal / total,
		meanRoughness:    sumRough / total,
		meanAO:           sumAO / total,
		seamlessEdgeDiff: edgeDiff,
	}
}

func txcpSampleAO(heights []float64, w, h, x, y int, centerH float64, rx, ry int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-rx, 0}, {rx, 0}, {0, -ry}, {0, ry},
		{-rx, -ry}, {rx, -ry}, {-rx, ry}, {rx, ry},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%w + w) % w
		sy := ((y+off[1])%h + h) % h
		diff := heights[sy*w+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

func txcpEvalSurface(u, v float64, opts txcpOptions, cfg txcpPresetConfig, seed uint64) txcpSample {
	switch opts.preset {
	case "verdigris":
		return txcpEvalVerdigris(u, v, opts, cfg, seed)
	case "hammered":
		return txcpEvalHammered(u, v, opts, cfg, seed)
	case "riveted":
		return txcpEvalRiveted(u, v, opts, cfg, seed)
	case "brushed":
		return txcpEvalBrushed(u, v, opts, cfg, seed)
	case "tarnished":
		return txcpEvalTarnished(u, v, opts, cfg, seed)
	case "roof":
		return txcpEvalRoof(u, v, opts, cfg, seed)
	default:
		return txcpEvalVerdigris(u, v, opts, cfg, seed)
	}
}

// txcpEvalVerdigris models weathered architectural standing-seam copper sheets
// with turquoise/seafoam verdigris carbonate patina streaked into crevices and
// exposed warm copper ridges.
func txcpEvalVerdigris(u, v float64, opts txcpOptions, cfg txcpPresetConfig, seed uint64) txcpSample {
	seams := txcpRepeatCount(4, opts.scale)
	px := txcpRepeatCount(4, opts.scale)
	py := txcpRepeatCount(4, opts.scale)

	sx := u * float64(seams)
	fx := sx - math.Floor(sx)
	distSeam := math.Min(fx, 1.0-fx)

	// Standing seam rib plus flanking channel.
	rib := 1.0 - txcpSmoothstep(0.025, 0.055, distSeam)
	channel := txcpSmoothstep(0.045, 0.075, distSeam) * (1.0 - txcpSmoothstep(0.075, 0.13, distSeam))

	// Subtle sheet oil-canning wave and corrosion pits.
	wave := txcpFBM(u, v, px, py, 3, seed+11)
	pit := txcpFBM(u, v, px*4, py*4, 4, seed+29)
	streak := txcpFBM(u, v, px*3, txcpMaxInt(1, py/2), 4, seed+53)

	crevice := txcpClamp01(channel*0.85 + (1.0-wave)*0.25)
	patinaField := streak*0.50 + pit*0.25 + crevice*0.42 - rib*0.32
	patinaMask := txcpPatinaCoverage(patinaField, opts.patina)

	height := txcpClamp01(0.46 + rib*0.34 - channel*0.14 + (wave-0.5)*0.10 + (pit-0.5)*0.07 + patinaMask*0.05)

	copper := txcpMixRGB(cfg.copperDark, cfg.copperBase, txcpClamp01(0.35+wave*0.55+rib*0.25))
	copper = txcpMixRGB(copper, cfg.copperBright, txcpClamp01(rib*0.65+(pit-0.4)*0.35))

	albedo, metallic, roughness := txcpApplyCopperPatina(copper, patinaMask, pit, streak, opts.roughness, crevice*0.12, seed, u, v, px)
	return txcpSample{
		albedo:    albedo,
		height:    height,
		patina:    patinaMask,
		metallic:  metallic,
		roughness: roughness,
	}
}

// txcpEvalHammered models artisan hand-hammered copper cookware/armor sheets
// with Voronoi dimple normal relief and warm specular sheen.
func txcpEvalHammered(u, v float64, opts txcpOptions, cfg txcpPresetConfig, seed uint64) txcpSample {
	cells := txcpRepeatCount(10, opts.scale)
	f1, f2, cellRand := txcpVoronoi(u, v, cells, cells, 0.85, seed+101)
	edge := f2 - f1

	// Concave hammer dimple bowl with raised rim ridge.
	bowl := txcpClamp01(f1 * 1.35)
	dimpleH := bowl * bowl
	rim := 1.0 - txcpSmoothstep(0.0, 0.16, edge)
	micro := txcpFBM(u, v, cells*2, cells*2, 3, seed+137)

	height := txcpClamp01(0.24 + dimpleH*0.52 + rim*0.14 + (cellRand-0.5)*0.06 + (micro-0.5)*0.04)

	// Dimple centers darken slightly while raised rims catch burnished highlights.
	copper := txcpMixRGB(cfg.copperDark, cfg.copperBase, txcpClamp01(0.45+dimpleH*0.45+(cellRand-0.5)*0.18))
	copper = txcpMixRGB(copper, cfg.copperBright, txcpClamp01(rim*0.55+micro*0.18))

	// Patina gathers inside dimple basins and around micro-crevices.
	patinaField := (1.0-dimpleH)*0.55 + micro*0.45 - rim*0.30
	patinaMask := txcpPatinaCoverage(patinaField, opts.patina)

	albedo, metallic, roughness := txcpApplyCopperPatina(copper, patinaMask, micro, 1.0-dimpleH, opts.roughness, (1.0-dimpleH)*0.08, seed+17, u, v, cells)
	return txcpSample{
		albedo:    albedo,
		height:    height,
		patina:    patinaMask,
		metallic:  metallic,
		roughness: roughness,
	}
}

// txcpEvalRiveted models steampunk overlapped copper boiler plating with seam
// lines, domed perimeter rivets, and oil tarnish.
func txcpEvalRiveted(u, v float64, opts txcpOptions, cfg txcpPresetConfig, seed uint64) txcpSample {
	cols := txcpRepeatCount(2, opts.scale)
	rows := txcpRepeatCount(2, opts.scale)

	// Stagger alternate rows by half a plate for realistic boiler plating.
	rowIdx := int(math.Floor(v * float64(rows)))
	uShift := u
	if rowIdx%2 == 1 {
		uShift = math.Mod(u+0.5/float64(cols), 1.0)
	}

	gx := uShift * float64(cols)
	gy := v * float64(rows)
	ix := int(math.Floor(gx)) % cols
	iy := rowIdx % rows
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	plateRand := txcpHashFloat(ix, iy, cols, rows, seed+211)

	// Recessed seam bevel around each plate perimeter.
	distX := math.Min(fx, 1.0-fx)
	distY := math.Min(fy, 1.0-fy)
	distEdge := math.Min(distX, distY)
	seamGroove := 1.0 - txcpSmoothstep(0.012, 0.036, distEdge)
	bevel := txcpSmoothstep(0.018, 0.055, distEdge)

	// Perimeter domed rivets spaced evenly along all four edges of the plate.
	rivetH, rivetCollar := txcpEvalPlateRivets(fx, fy, 6, 4)

	noiseBase := txcpFBM(u, v, cols*4, rows*4, 4, seed+241)
	oilNoise := txcpFBM(u, v, cols*3, rows*3, 3, seed+277)

	// Oil and soot accumulate in seams and around rivet collars.
	oilTarnish := txcpClamp01((seamGroove*0.85 + rivetCollar*0.75) * (0.55 + oilNoise*0.65))

	// Slight per-plate overlap step + domed rivet relief.
	plateH := 0.44 + (plateRand-0.5)*0.05 + (noiseBase-0.5)*0.05
	height := plateH*bevel + (0.14 * (1.0 - bevel)) + rivetH*0.42
	height = txcpClamp01(height)

	copper := txcpMixRGB(cfg.copperDark, cfg.copperBase, txcpClamp01(0.40+plateRand*0.30+noiseBase*0.35))
	copper = txcpMixRGB(copper, cfg.copperBright, txcpClamp01(rivetH*0.50+(noiseBase-0.55)*0.40))
	// Darken with boiler oil grime near seams and rivets.
	oilColor := txcpRGB{0.10, 0.08, 0.07}
	copper = txcpMixRGB(copper, oilColor, oilTarnish*0.70)

	patinaField := oilNoise*0.42 + (seamGroove+rivetCollar)*0.45 + (1.0-noiseBase)*0.25 - rivetH*0.40
	patinaMask := txcpPatinaCoverage(patinaField, opts.patina)

	albedo, metallic, roughness := txcpApplyCopperPatina(copper, patinaMask, noiseBase, oilNoise, opts.roughness, oilTarnish*0.26, seed+29, u, v, cols*2)
	// Oil film also reduces metalness slightly inside greasy seams.
	metallic = txcpClamp01(metallic * (1.0 - oilTarnish*0.55))

	return txcpSample{
		albedo:    albedo,
		height:    height,
		patina:    patinaMask,
		metallic:  metallic,
		roughness: roughness,
	}
}

func txcpEvalPlateRivets(fx, fy float64, countX, countY int) (dome, collar float64) {
	const margin = 0.095
	const radius = 0.036

	checkRivet := func(rx, ry float64) {
		dx := fx - rx
		dy := fy - ry
		d := math.Sqrt(dx*dx + dy*dy)
		if d < radius {
			t := d / radius
			h := math.Sqrt(math.Max(0, 1.0-t*t))
			if h > dome {
				dome = h
			}
		}
		if d >= radius*0.85 && d < radius*1.85 {
			c := 1.0 - txcpSmoothstep(radius*0.85, radius*1.85, d)
			if c > collar {
				collar = c
			}
		}
	}

	// Top and bottom rows of rivets.
	for i := 0; i < countX; i++ {
		t := margin + (1.0-2*margin)*(float64(i)/float64(txcpMaxInt(1, countX-1)))
		checkRivet(t, margin)
		checkRivet(t, 1.0-margin)
	}
	// Left and right columns (excluding corners already placed).
	for j := 1; j < countY-1; j++ {
		t := margin + (1.0-2*margin)*(float64(j)/float64(txcpMaxInt(1, countY-1)))
		checkRivet(margin, t)
		checkRivet(1.0-margin, t)
	}
	return dome, collar
}

// txcpEvalBrushed models a clean anisotropic finely brushed rose-copper
// architectural panel.
func txcpEvalBrushed(u, v float64, opts txcpOptions, cfg txcpPresetConfig, seed uint64) txcpSample {
	px := txcpRepeatCount(2, opts.scale)
	py := txcpRepeatCount(24, opts.scale)

	// Fine horizontal anisotropic brush strokes.
	brushFine := txcpFBM(u, v, px*2, py, 3, seed+311)
	brushBroad := txcpFBM(u, v, px, txcpMaxInt(4, py/4), 2, seed+349)
	sheen := txcpFBM(u, v, txcpRepeatCount(3, opts.scale), txcpRepeatCount(3, opts.scale), 3, seed+373)

	// Subtle horizontal architectural panel joint centered inside each repeat cell.
	panels := txcpRepeatCount(2, opts.scale)
	pyCoord := v * float64(panels)
	fy := pyCoord - math.Floor(pyCoord)
	distJoint := math.Abs(fy - 0.5)
	joint := 1.0 - txcpSmoothstep(0.006, 0.018, distJoint)

	height := txcpClamp01(0.55 + (brushFine-0.5)*0.10 + (brushBroad-0.5)*0.05 - joint*0.28)

	copper := txcpMixRGB(cfg.copperDark, cfg.copperBase, txcpClamp01(0.45+brushBroad*0.40+sheen*0.20))
	copper = txcpMixRGB(copper, cfg.copperBright, txcpClamp01((brushFine-0.35)*0.55+sheen*0.20))
	copper = txcpMixRGB(copper, txcpRGB{0.35, 0.20, 0.16}, joint*0.55)

	patinaField := joint*0.60 + (1.0-sheen)*0.35 + brushBroad*0.20
	patinaMask := txcpPatinaCoverage(patinaField, opts.patina)

	anisoRoughDelta := (brushFine-0.5)*0.10 + joint*0.18
	albedo, metallic, roughness := txcpApplyCopperPatina(copper, patinaMask, brushFine, sheen, opts.roughness, anisoRoughDelta, seed+41, u, v, px*2)
	return txcpSample{
		albedo:    albedo,
		height:    height,
		patina:    patinaMask,
		metallic:  metallic,
		roughness: roughness,
	}
}

// txcpEvalTarnished models aged dark-brown oxidized bronze/copper with mottled
// rainbow heat-tint patina.
func txcpEvalTarnished(u, v float64, opts txcpOptions, cfg txcpPresetConfig, seed uint64) txcpSample {
	px := txcpRepeatCount(4, opts.scale)
	py := txcpRepeatCount(4, opts.scale)

	// Domain-warped periodic FBM for organic heat-tint mottling.
	warpX := (txcpFBM(u, v, px, py, 3, seed+401) - 0.5) * 0.14
	warpY := (txcpFBM(u, v, px, py, 3, seed+433) - 0.5) * 0.14
	wu := txcpWrap01(u + warpX)
	wv := txcpWrap01(v + warpY)

	mottle := txcpFBM(wu, wv, px, py, 4, seed+461)
	fine := txcpFBM(u, v, px*4, py*4, 4, seed+499)
	phase := txcpFBM(wu, wv, px*2, py*2, 3, seed+521)

	height := txcpClamp01(0.48 + (mottle-0.5)*0.16 + (fine-0.5)*0.14)

	// Base aged dark bronze/cuprite tone.
	copper := txcpMixRGB(cfg.copperDark, cfg.copperBase, txcpClamp01(0.25+mottle*0.65))
	copper = txcpMixRGB(copper, cfg.copperBright, txcpClamp01(txcpSmoothstep(0.62, 0.90, mottle)*0.60))

	// Thin-film heat-tint iridescence: violet, peacock blue, and warm gold bands.
	violet := txcpRGB{0.44, 0.23, 0.41}
	peacock := txcpRGB{0.19, 0.36, 0.47}
	amber := txcpRGB{0.73, 0.52, 0.24}

	var tint txcpRGB
	if phase < 0.5 {
		tint = txcpMixRGB(violet, peacock, phase*2.0)
	} else {
		tint = txcpMixRGB(peacock, amber, (phase-0.5)*2.0)
	}
	tintMask := txcpSmoothstep(0.32, 0.72, mottle) * (0.45 + 0.35*fine)
	copper = txcpMixRGB(copper, tint, tintMask*0.58)

	patinaField := (1.0-mottle)*0.48 + fine*0.42 + (1.0-phase)*0.22
	patinaMask := txcpPatinaCoverage(patinaField, opts.patina)

	albedo, metallic, roughness := txcpApplyCopperPatina(copper, patinaMask, fine, mottle, opts.roughness, (1.0-mottle)*0.16, seed+59, u, v, px)
	return txcpSample{
		albedo:    albedo,
		height:    height,
		patina:    patinaMask,
		metallic:  metallic,
		roughness: roughness,
	}
}

// txcpEvalRoof models standing-seam oxidized copper cathedral/dome roof panels
// with rainwater patina streaks.
func txcpEvalRoof(u, v float64, opts txcpOptions, cfg txcpPresetConfig, seed uint64) txcpSample {
	seams := txcpRepeatCount(4, opts.scale)
	crossRows := txcpRepeatCount(2, opts.scale)
	px := txcpRepeatCount(4, opts.scale)
	py := txcpRepeatCount(4, opts.scale)

	sx := u * float64(seams)
	panelIdx := int(math.Floor(sx)) % seams
	fx := sx - math.Floor(sx)
	distSeam := math.Min(fx, 1.0-fx)

	// Crisp trapezoidal standing seam with flanking drip channels.
	ribTop := 1.0 - txcpSmoothstep(0.022, 0.044, distSeam)
	ribSlope := 1.0 - txcpSmoothstep(0.040, 0.068, distSeam)
	dripChannel := txcpSmoothstep(0.055, 0.080, distSeam) * (1.0 - txcpSmoothstep(0.080, 0.15, distSeam))

	// Horizontal lock-seam cross joints staggered per panel.
	vShift := v
	if panelIdx%2 == 1 {
		vShift = math.Mod(v+0.5/float64(crossRows), 1.0)
	}
	sy := vShift * float64(crossRows)
	fy := sy - math.Floor(sy)
	lockJoint := 1.0 - txcpSmoothstep(0.008, 0.026, math.Min(fy, 1.0-fy))

	// Vertical rainwater runoff patina streaks (high X frequency, low Y frequency).
	rainStreak := txcpFBM(u, v, px*6, txcpMaxInt(1, py/2), 4, seed+607)
	sheetWarp := txcpFBM(u, v, px, py, 3, seed+641)
	panelRand := txcpHashFloat(panelIdx, 0, seams, 1, seed+673)

	height := txcpClamp01(0.40 + ribSlope*0.24 + ribTop*0.24 - dripChannel*0.10 - lockJoint*0.14 + (sheetWarp-0.5)*0.06)

	copper := txcpMixRGB(cfg.copperDark, cfg.copperBase, txcpClamp01(0.35+panelRand*0.25+sheetWarp*0.35))
	copper = txcpMixRGB(copper, cfg.copperBright, txcpClamp01(ribTop*0.55+(sheetWarp-0.45)*0.25))

	// Rainwater pulls turquoise carbonate patina down the panels and into lock seams.
	patinaField := rainStreak*0.56 + dripChannel*0.35 + lockJoint*0.32 + (1.0-sheetWarp)*0.18 - ribTop*0.28
	patinaMask := txcpPatinaCoverage(patinaField, opts.patina)

	albedo, metallic, roughness := txcpApplyCopperPatina(copper, patinaMask, sheetWarp, rainStreak, opts.roughness, (dripChannel+lockJoint)*0.14, seed+71, u, v, px)
	return txcpSample{
		albedo:    albedo,
		height:    height,
		patina:    patinaMask,
		metallic:  metallic,
		roughness: roughness,
	}
}

// txcpPatinaCoverage maps a surface patina propensity field and user coverage
// [0..1] to a smooth local patina mask [0..1], honoring exact endpoints 0 and 1.
func txcpPatinaCoverage(field, coverage float64) float64 {
	if coverage <= 0 {
		return 0
	}
	if coverage >= 1 {
		return 1
	}
	// Shift threshold linearly so higher coverage expands verdigris smoothly across the field.
	threshold := 1.02 - coverage*0.98
	return txcpSmoothstep(threshold-0.22, threshold+0.20, field)
}

// txcpApplyCopperPatina blends exposed metallic copper with dielectric verdigris
// carbonate patina, dark cuprite transition crust, matte patina roughness, and
// physical metallic contrast.
func txcpApplyCopperPatina(
	copper txcpRGB,
	patinaMask float64,
	detailNoise float64,
	streakNoise float64,
	baseRoughness float64,
	extraRoughness float64,
	seed uint64,
	u, v float64,
	freq int,
) (albedo txcpRGB, metallic float64, roughness float64) {
	// Transitional dark brown cuprite oxide rim between raw copper and green carbonate.
	cuprite := txcpRGB{0.23, 0.14, 0.10}
	rimMask := txcpSmoothstep(0.04, 0.30, patinaMask) * (1.0 - txcpSmoothstep(0.32, 0.70, patinaMask))

	// Multi-tone verdigris palette: deep malachite -> turquoise -> chalky seafoam.
	deepMalachite := txcpRGB{0.16, 0.42, 0.38}
	turquoise := txcpRGB{0.28, 0.62, 0.56}
	seafoam := txcpRGB{0.48, 0.76, 0.67}

	patinaTone := txcpFBM(u, v, txcpMaxInt(2, freq*2), txcpMaxInt(2, freq*2), 3, seed+911)
	verdigris := txcpMixRGB(deepMalachite, turquoise, txcpClamp01(0.25+patinaTone*0.75))
	verdigris = txcpMixRGB(verdigris, seafoam, txcpClamp01(txcpSmoothstep(0.55, 0.92, streakNoise*0.6+detailNoise*0.4)*0.75))

	albedo = txcpMixRGB(copper, cuprite, rimMask*0.65)
	albedo = txcpMixRGB(albedo, verdigris, txcpSmoothstep(0.18, 0.85, patinaMask))

	// Exposed copper is high-metallic (~0.95); oxidized verdigris carbonate is dielectric (~0.04).
	metalBase := 0.96 - rimMask*0.18
	dielectric := 0.04 + (1.0-patinaTone)*0.04
	metallic = txcpClamp01(txcpLerp(metalBase, dielectric, txcpSmoothstep(0.15, 0.75, patinaMask)))

	// Exposed copper uses base roughness; chalky patina becomes high-roughness matte (0.80..0.94).
	metalRough := txcpClamp01(baseRoughness + (detailNoise-0.5)*0.10 + extraRoughness + rimMask*0.18)
	patinaRough := txcpClamp01(0.80 + patinaTone*0.14)
	roughness = txcpClamp01(txcpLerp(metalRough, patinaRough, txcpSmoothstep(0.12, 0.75, patinaMask)))

	return albedo, metallic, roughness
}

// Periodic noise & math helpers (all strictly periodic on [0, 1) x [0, 1)).

func txcpRepeatCount(base int, scale float64) int {
	v := int(math.Round(float64(base) * scale))
	if v < 1 {
		return 1
	}
	return v
}

func txcpHash2(ix, iy, px, py int, seed uint64) uint64 {
	wx := ((ix % px) + px) % px
	wy := ((iy % py) + py) % py
	h := uint64(wx)*0x9e3779b185ebca87 ^ uint64(wy)*0xc2b2ae3d27d4eb4f ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func txcpHashFloat(ix, iy, px, py int, seed uint64) float64 {
	const invMax = 1.0 / float64(uint64(1)<<53)
	return float64(txcpHash2(ix, iy, px, py, seed)>>11) * invMax
}

func txcpValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	ux := fx * fx * fx * (fx*(fx*6-15) + 10)
	uy := fy * fy * fy * (fy*(fy*6-15) + 10)

	c00 := txcpHashFloat(ix, iy, px, py, seed)
	c10 := txcpHashFloat(ix+1, iy, px, py, seed)
	c01 := txcpHashFloat(ix, iy+1, px, py, seed)
	c11 := txcpHashFloat(ix+1, iy+1, px, py, seed)

	nx0 := c00 + (c10-c00)*ux
	nx1 := c01 + (c11-c01)*ux
	return nx0 + (nx1-nx0)*uy
}

func txcpFBM(u, v float64, basePx, basePy, octaves int, seed uint64) float64 {
	px := txcpMaxInt(1, basePx)
	py := txcpMaxInt(1, basePy)
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * txcpValueNoise(u, v, px, py, seed+uint64(i)*0x517cc1b727220a95)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func txcpVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	px = txcpMaxInt(1, px)
	py = txcpMaxInt(1, py)
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			cy := iy + oy
			rx := 0.5 + (txcpHashFloat(cx, cy, px, py, seed+1)-0.5)*jitter
			ry := 0.5 + (txcpHashFloat(cx, cy, px, py, seed+2)-0.5)*jitter
			dx := float64(ox) + rx - fx
			dy := float64(oy) + ry - fy
			d := math.Sqrt(dx*dx + dy*dy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = txcpHashFloat(cx, cy, px, py, seed+3)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func txcpMixRGB(a, b txcpRGB, t float64) txcpRGB {
	t = txcpClamp01(t)
	return txcpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func txcpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txcpSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := txcpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func txcpWrap01(x float64) float64 {
	x = math.Mod(x, 1.0)
	if x < 0 {
		x += 1.0
	}
	return x
}

func txcpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func txcpFloatToByte(v float64) uint8 {
	return uint8(math.Round(txcpClamp01(v) * 255.0))
}

func txcpMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func txcpCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txcpCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
