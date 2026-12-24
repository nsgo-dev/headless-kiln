package texpo

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tplwtDefaultSize   = 512
	tplwtMinSize       = 16
	tplwtMaxSize       = 4096
	tplwtDefaultStyle  = "pool"
	tplwtDefaultRepeat = 3
	tplwtMinRepeat     = 1
	tplwtMaxRepeat     = 32
	tplwtDefaultWear   = 0.35
	tplwtMinWear       = 0.0
	tplwtMaxWear       = 1.0
	tplwtDefaultSeed   = int64(42)
)

var tplwtStyles = []string{"pool", "lagoon", "pond"}

var TexpoolwaterCommand = &clikit.Command{
	Name:    "texpoolwater",
	Summary: "Synthesize seamless procedural swimming pool caustic water, tropical turquoise lagoon, and woodland pond ripple PBR texture maps",
	Define:  tplwtDefine,
}

type tplwtOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tplwtReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tplwtResult struct {
	clikit.Result
	tplwtReport
}

type tplwtRGB struct {
	r, g, b float64
}

type tplwtMaps struct {
	size      int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	heightImg *image.NRGBA
	report    tplwtReport
}

type tplwtRippleCenter struct {
	u, v  float64
	freq  float64
	phase float64
	decay float64
	amp   float64
}

func tplwtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&styleStr, "style", tplwtDefaultStyle, "water surface `style` (pool, lagoon, pond)")
	size := clikit.SizeVar(fs, tplwtDefaultSize, tplwtMinSize, tplwtMaxSize)
	fs.IntVar(&repeat, "repeat", tplwtDefaultRepeat, fmt.Sprintf("pattern tiling `repeat` count per tile (%d..%d)", tplwtMinRepeat, tplwtMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional water color override `#RRGGBB` hex tint")
	fs.Float64Var(&wear, "wear", tplwtDefaultWear, fmt.Sprintf("ripple choppiness and wind turbulence `intensity` (%g..%g)", tplwtMinWear, tplwtMaxWear))
	fs.Int64Var(&seed, "seed", tplwtDefaultSeed, "deterministic integer `seed` for waves, caustics, and surface detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex poolwater takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex poolwater requires -o <directory>")
		}

		style, err := tplwtParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tplwtCheckIntRange("repeat", repeat, tplwtMinRepeat, tplwtMaxRepeat); err != nil {
			return err
		}
		if err := tplwtCheckFloatRange("wear", wear, tplwtMinWear, tplwtMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tplwtParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tplwtOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tplwtGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tplwtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texpoolwater"},
			tplwtReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tplwtParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "pool", "lagoon", "pond":
		return v, nil
	default:
		return "", fmt.Errorf("expected %s, got %q", strings.Join(tplwtStyles, ", "), s)
	}
}

func tplwtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tplwtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tplwtParseHexColor(s string) (tplwtRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tplwtRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tplwtRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tplwtRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tplwtGenerateFiles(opts tplwtOptions) (tplwtReport, error) {
	maps, err := tplwtSynthesize(opts)
	if err != nil {
		return tplwtReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tplwtReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.heightImg},
	}
	for _, f := range files {
		if err := tplwtWritePNG(f.path, f.img); err != nil {
			return tplwtReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tplwtWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tplwtSynthesize(opts tplwtOptions) (*tplwtMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tplwtRGB
	if opts.Tint != "" {
		c, err := tplwtParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x517CC1B727220A95
	repCount := opts.Repeat
	wear := opts.Wear

	var pondCenters []tplwtRippleCenter
	if opts.Style == "pond" {
		pondCenters = tplwtBuildPondCenters(repCount, wear, seedBase^0x709D)
	}

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma   float64
		sumLumaSq float64
		sumHeight float64
		sumRough  float64
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			var col tplwtRGB
			var hVal, rough, aoBias float64

			switch opts.Style {
			case "pool":
				col, hVal, rough, aoBias = tplwtSamplePool(u, v, repCount, wear, seedBase, hasTint, tintColor)
			case "lagoon":
				col, hVal, rough, aoBias = tplwtSampleLagoon(u, v, repCount, wear, seedBase, hasTint, tintColor)
			case "pond":
				col, hVal, rough, aoBias = tplwtSamplePond(u, v, repCount, wear, seedBase, pondCenters, hasTint, tintColor)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			hVal = tplwtClamp(hVal, 0, 1)
			rough = tplwtClamp(rough, 0.01, 0.98)
			aoBias = tplwtClamp(aoBias, 0, 0.75)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = tplwtToByte(col.r)
			albedoImg.Pix[off+1] = tplwtToByte(col.g)
			albedoImg.Pix[off+2] = tplwtToByte(col.b)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	baseNormStr := 1.6 + 2.0*wear
	if opts.Style == "lagoon" {
		baseNormStr = 2.2 + 2.6*wear
	} else if opts.Style == "pond" {
		baseNormStr = 1.4 + 1.8*wear
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	normStrX := tplwtClamp(baseNormStr*(float64(w)/256.0), 0.9, 10.0)
	normStrY := tplwtClamp(baseNormStr*(float64(h)/256.0), 0.9, 10.0)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normStrX
			ny := -dy * normStrY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			off := normalImg.PixOffset(x, y)
			normalImg.Pix[off] = tplwtToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = tplwtToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = tplwtToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion and write grayscale PBR maps.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	aoStep1 := max(1, min(w, h)/64)
	aoStep2 := max(2, min(w, h)/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			occ := 0.0
			for _, step := range [2]int{aoStep1, aoStep2} {
				xm := (x - step + w) % w
				xp := (x + step) % w
				ym := (y - step + h) % h
				yp := (y + step) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := tplwtClamp(1.0-occ*0.75-aoBiasBuf[idx]*0.32, 0.35, 1.0)
			sumAO += aoVal

			tplwtSetGray(aoImg, x, y, aoVal)
			tplwtSetGray(roughImg, x, y, roughBuf[idx])
			tplwtSetGray(heightImg, x, y, hc)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := tplwtComputeSeamDiff(albedoImg, heightImg)

	rep := tplwtReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tplwtRound4(meanLuma),
		ContrastStdDev:   tplwtRound4(math.Sqrt(variance)),
		MeanHeight:       tplwtRound4(sumHeight * invN),
		MeanRoughness:    tplwtRound4(sumRough * invN),
		MeanAO:           tplwtRound4(sumAO * invN),
		SeamlessEdgeDiff: tplwtRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &tplwtMaps{
		size:      w,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		heightImg: heightImg,
		report:    rep,
	}, nil
}

// tplwtSamplePool synthesizes luminous sky-cyan swimming pool water crisscrossed by bright
// Voronoi caustic light-web ribbons over gentle overlapping wavelets.
func tplwtSamplePool(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint tplwtRGB) (col tplwtRGB, hVal, rough, aoBias float64) {
	// Gentle overlapping periodic wavelets.
	wave1 := tplwtPeriodicWave(u, v, repeat*2, repeat, 0.35, seed^0x101)
	wave2 := tplwtPeriodicWave(u, v, -repeat, repeat*2, 1.45, seed^0x102)
	wave3 := tplwtPeriodicWave(u, v, repeat*3, -repeat*2, 2.60, seed^0x103)
	waveMacro := (wave1*0.44+wave2*0.36+wave3*0.20)*0.5 + 0.5

	// Fine capillary choppiness controlled by wear.
	chopFBM := tplwtTileFBM(u, v, repeat*4, repeat*4, 4, seed^0x104)
	microChop := tplwtTileFBM(u, v, repeat*8, repeat*8, 3, seed^0x105)
	hVal = 0.50 + (waveMacro-0.5)*(0.42+0.28*wear) + (chopFBM-0.5)*(0.12+0.22*wear) + (microChop-0.5)*0.08*wear

	// Periodic domain warp for refracted Voronoi caustic webs.
	warpAmp := (0.025 + 0.045*wear) / float64(max(1, repeat))
	warpU := (tplwtTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x111) - 0.5) * 2.0 * warpAmp
	warpV := (tplwtTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x112) - 0.5) * 2.0 * warpAmp
	wu := tplwtWrap01(u + warpU)
	wv := tplwtWrap01(v + warpV)

	// Two-layer Voronoi caustic light-web ribbons (edgeDist near 0 = focused light filaments).
	g1 := repeat * 2
	g2 := repeat * 3
	d1a, _, edgeA, _ := tplwtTileVoronoi(wu, wv, g1, g1, seed^0x121)
	_, _, edgeB, _ := tplwtTileVoronoi(tplwtWrap01(wu+0.17/float64(g2)), tplwtWrap01(wv+0.31/float64(g2)), g2, g2, seed^0x122)

	ribbonWidth := 0.14 + 0.06*wear
	webA := math.Pow(1.0-tplwtSmoothstep(0.0, ribbonWidth, edgeA), 2.2)
	webB := math.Pow(1.0-tplwtSmoothstep(0.0, ribbonWidth*0.95, edgeB), 2.5)
	// Brighter nodes at Voronoi vertices where d1 is largest.
	nodeBloom := tplwtSmoothstep(0.42, 0.72, d1a) * webA * 0.45
	caustic := tplwtClamp(webA*0.78+webB*0.48+nodeBloom, 0, 1)

	// Subtle chromatic dispersion offset for crisp pool refraction feel.
	_, _, edgeR, _ := tplwtTileVoronoi(tplwtWrap01(wu+0.004), tplwtWrap01(wv-0.003), g1, g1, seed^0x121)
	causticWarm := math.Pow(1.0-tplwtSmoothstep(0.0, ribbonWidth*0.85, edgeR), 2.4)

	// Luminous sky-cyan swimming pool palette.
	deepPool := tplwtRGB{0.07, 0.55, 0.78}
	midPool := tplwtRGB{0.15, 0.72, 0.90}
	brightAqua := tplwtRGB{0.44, 0.88, 0.97}
	causticCore := tplwtRGB{0.90, 0.99, 1.00}

	if hasTint {
		deepPool = tplwtTintColor(deepPool, tint, 0.65)
		midPool = tplwtTintColor(midPool, tint, 0.72)
		brightAqua = tplwtTintColor(brightAqua, tint, 0.45)
	}

	waterCol := tplwtLerpRGB(deepPool, midPool, tplwtClamp(0.25+0.65*waveMacro, 0, 1))
	waterCol = tplwtLerpRGB(waterCol, brightAqua, tplwtSmoothstep(0.15, 0.75, caustic)*0.65)
	col = tplwtLerpRGB(waterCol, causticCore, tplwtSmoothstep(0.45, 0.95, caustic)*0.82)
	// Subtle warm-cyan glint along refractive edge.
	col.r = tplwtClamp(col.r+causticWarm*0.06, 0, 1)
	col.g = tplwtClamp(col.g+caustic*0.04, 0, 1)

	// Mirror-smooth ultra-low water roughness with slight wavelet chop increase.
	slopeMod := math.Abs(waveMacro-0.5) * 0.04
	rough = 0.032 + 0.038*wear + slopeMod + (microChop-0.5)*0.018
	aoBias = (1.0 - waveMacro) * 0.14
	return col, hVal, rough, aoBias
}

// tplwtSampleLagoon synthesizes vibrant tropical turquoise-to-emerald coastal water with
// directional wind-driven wave crests, lacy white foam streaks, and glassy ripples.
func tplwtSampleLagoon(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint tplwtRGB) (col tplwtRGB, hVal, rough, aoBias float64) {
	// Directional wind-driven wave trains (integer wavevectors for exact tiling).
	wPrimary := tplwtPeriodicWave(u, v, repeat*2, repeat, 0.2, seed^0x201)
	wSteep := tplwtPeriodicWave(u, v, repeat*4, repeat*2, 1.1, seed^0x202)
	wCross := tplwtPeriodicWave(u, v, repeat, -repeat*3, 2.3, seed^0x203)
	wRipples := tplwtPeriodicWave(u, v, repeat*5, repeat*3, 0.7, seed^0x204)

	// Sharpen crests slightly (trochoidal wave profile).
	crestCurve := math.Pow(0.5+0.5*wPrimary, 1.35)*0.60 + (0.5+0.5*wSteep)*0.22 + (0.5+0.5*wCross)*0.18
	chopNoise := tplwtTileFBM(u, v, repeat*4, repeat*2, 4, seed^0x205)
	fineRipple := tplwtTileFBM(u, v, repeat*8, repeat*6, 3, seed^0x206)

	hVal = 0.44 + (crestCurve-0.5)*(0.52+0.26*wear) + (wRipples*0.05)*(0.4+0.6*wear) + (chopNoise-0.5)*(0.12+0.20*wear) + (fineRipple-0.5)*0.06*wear

	// Shallow translucent tropical turquoise-to-emerald palette.
	depthFBM := tplwtTileFBM(u, v, repeat, repeat, 3, seed^0x210)
	deepEmerald := tplwtRGB{0.03, 0.34, 0.40}
	midTurquoise := tplwtRGB{0.07, 0.60, 0.66}
	shallowCyan := tplwtRGB{0.22, 0.80, 0.78}

	if hasTint {
		deepEmerald = tplwtTintColor(deepEmerald, tint, 0.65)
		midTurquoise = tplwtTintColor(midTurquoise, tint, 0.75)
		shallowCyan = tplwtTintColor(shallowCyan, tint, 0.50)
	}

	waterMix := tplwtClamp(0.30+0.50*crestCurve+0.28*(depthFBM-0.5), 0, 1)
	var waterCol tplwtRGB
	if waterMix < 0.52 {
		waterCol = tplwtLerpRGB(deepEmerald, midTurquoise, waterMix/0.52)
	} else {
		waterCol = tplwtLerpRGB(midTurquoise, shallowCyan, (waterMix-0.52)/0.48)
	}

	// Subtle refracted seabed caustics visible in clear shallow turquoise zones.
	_, _, caustEdge, _ := tplwtTileVoronoi(u, v, repeat*3, repeat*3, seed^0x215)
	subCaustic := math.Pow(1.0-tplwtSmoothstep(0.0, 0.14, caustEdge), 2.4) * (1.0 - crestCurve*0.5) * 0.22
	waterCol = tplwtLerpRGB(waterCol, tplwtRGB{0.58, 0.94, 0.92}, subCaustic)

	// Delicate lacy white foam streaks along wind-driven wave crests.
	streakNoise := tplwtTileFBM(u, v, repeat*6, repeat*2, 4, seed^0x220)
	// Lacy cellular bubble holes via Voronoi.
	d1Foam, _, edgeFoam, _ := tplwtTileVoronoi(u, v, repeat*8, repeat*6, seed^0x221)
	lacyWeb := math.Pow(1.0-tplwtSmoothstep(0.0, 0.20, edgeFoam), 1.6)
	bubbleGap := tplwtSmoothstep(0.18, 0.42, d1Foam)

	crestBand := tplwtSmoothstep(0.56-0.20*wear, 0.86-0.12*wear, crestCurve)
	foamField := crestBand*(0.52+0.48*streakNoise)*(0.45+0.55*lacyWeb)*bubbleGap +
		tplwtSmoothstep(0.74-0.18*wear, 0.92-0.10*wear, streakNoise*0.7+crestCurve*0.35)*0.45*lacyWeb
	foamMask := tplwtClamp(foamField*(0.45+0.85*wear), 0, 1)
	foamMask = tplwtSmoothstep(0.16, 0.72, foamMask)

	foamCol := tplwtLerpRGB(tplwtRGB{0.84, 0.96, 0.97}, tplwtRGB{0.98, 0.99, 1.00}, fineRipple)
	col = tplwtLerpRGB(waterCol, foamCol, foamMask*0.92)

	// Foam adds tiny bubbly surface relief and matte aerated roughness.
	hVal += foamMask * (0.025 + 0.020*fineRipple)
	waterRough := 0.048 + 0.045*wear + (fineRipple-0.5)*0.022
	foamRough := 0.62 + 0.14*fineRipple
	rough = waterRough*(1.0-foamMask) + foamRough*foamMask
	aoBias = (1.0-crestCurve)*0.20 + foamMask*0.10
	return col, hVal, rough, aoBias
}

// tplwtSamplePond synthesizes a serene dark-emerald woodland pond surface with concentric
// gentle ripples, organic murk mottling, and slightly rougher floating pollen/duckweed specks.
func tplwtSamplePond(u, v float64, repeat int, wear float64, seed uint64, centers []tplwtRippleCenter, hasTint bool, tint tplwtRGB) (col tplwtRGB, hVal, rough, aoBias float64) {
	// Sum damped concentric ripples across toroidal pond centers.
	rippleSum := 0.0
	for _, c := range centers {
		du := u - c.u
		if du > 0.5 {
			du -= 1.0
		} else if du < -0.5 {
			du += 1.0
		}
		dv := v - c.v
		if dv > 0.5 {
			dv -= 1.0
		} else if dv < -0.5 {
			dv += 1.0
		}
		dist := math.Sqrt(du*du + dv*dv)
		env := math.Exp(-dist * c.decay)
		// Smooth radial cutoff near 0.48 so toroidal wrap has zero seam discontinuity.
		cutoff := 1.0 - tplwtSmoothstep(0.36, 0.49, dist)
		rippleSum += math.Sin(2.0*math.Pi*c.freq*dist-c.phase) * env * cutoff * c.amp
	}

	// Gentle wind micro-ripples scaled by wear.
	windWave := tplwtPeriodicWave(u, v, repeat*2, repeat*3, 0.9, seed^0x301) * 0.5
	windFBM := tplwtTileFBM(u, v, repeat*5, repeat*5, 4, seed^0x302)
	murkMacro := tplwtTileFBM(u, v, repeat*2, repeat*2, 4, seed^0x303)
	murkDetail := tplwtTileFBM(u, v, repeat*6, repeat*6, 3, seed^0x304)

	hVal = 0.50 + rippleSum*(0.24+0.12*wear) + windWave*(0.04+0.14*wear) + (windFBM-0.5)*(0.06+0.18*wear)

	// Serene dark-emerald woodland pond palette with organic murk mottling.
	deepPond := tplwtRGB{0.04, 0.14, 0.11}
	midEmerald := tplwtRGB{0.08, 0.24, 0.18}
	murkOlive := tplwtRGB{0.14, 0.29, 0.19}
	canopyGlint := tplwtRGB{0.18, 0.35, 0.26}

	if hasTint {
		deepPond = tplwtTintColor(deepPond, tint, 0.55)
		midEmerald = tplwtTintColor(midEmerald, tint, 0.72)
		murkOlive = tplwtTintColor(murkOlive, tint, 0.50)
	}

	murkMix := tplwtClamp(murkMacro*0.65+murkDetail*0.35, 0, 1)
	col = tplwtLerpRGB(deepPond, midEmerald, tplwtSmoothstep(0.22, 0.78, murkMix))
	col = tplwtLerpRGB(col, murkOlive, tplwtSmoothstep(0.55, 0.88, murkMacro)*0.55)
	// Subtle specular-like tonal lift on ripple crests.
	crestLift := tplwtSmoothstep(0.05, 0.45, rippleSum)
	col = tplwtLerpRGB(col, canopyGlint, crestLift*0.25)

	// Floating pollen and duckweed micro-specks using periodic Voronoi droplets.
	speckGrid := repeat * 10
	d1Speck, _, _, speckID := tplwtTileVoronoi(u, v, speckGrid, speckGrid, seed^0x320)
	// Cluster specks organically in calmer murk pockets.
	clusterMask := tplwtSmoothstep(0.46-0.18*wear, 0.78-0.12*wear, murkMacro*0.65+windFBM*0.35)
	speckRadius := 0.12 + 0.14*speckID
	speckShape := 1.0 - tplwtSmoothstep(speckRadius*0.55, speckRadius, d1Speck)
	// Only populate a fraction of Voronoi cells so specks remain delicate and sparse.
	cellPresent := tplwtSmoothstep(0.54-0.16*wear, 0.62-0.16*wear, speckID)
	speckMask := tplwtClamp(speckShape*cellPresent*(0.35+0.65*clusterMask), 0, 1)

	duckweedCol := tplwtRGB{0.34, 0.47, 0.20}
	pollenCol := tplwtRGB{0.68, 0.65, 0.30}
	speckCol := tplwtLerpRGB(duckweedCol, pollenCol, tplwtSmoothstep(0.60, 0.95, speckID))
	col = tplwtLerpRGB(col, speckCol, speckMask*0.88)

	// Subtle biofilm sheen patches increase roughness slightly on stagnant areas.
	biofilm := tplwtSmoothstep(0.58, 0.86, murkMacro) * (0.3 + 0.5*wear)
	hVal += speckMask * 0.032

	waterRough := 0.055 + 0.042*wear + biofilm*0.14 + (murkDetail-0.5)*0.025
	speckRough := 0.58 + 0.18*murkDetail
	rough = waterRough*(1.0-speckMask) + speckRough*speckMask
	aoBias = (1.0-tplwtClamp(0.5+rippleSum, 0, 1))*0.18 + speckMask*0.22
	return col, hVal, rough, aoBias
}

func tplwtBuildPondCenters(repeat int, wear float64, seed uint64) []tplwtRippleCenter {
	count := max(3, min(14, repeat*2+2))
	centers := make([]tplwtRippleCenter, count)
	for i := 0; i < count; i++ {
		h0 := tplwtHash01(i, 1, seed)
		h1 := tplwtHash01(i, 2, seed)
		h2 := tplwtHash01(i, 3, seed)
		h3 := tplwtHash01(i, 4, seed)
		centers[i] = tplwtRippleCenter{
			u:     h0,
			v:     h1,
			freq:  float64(repeat) * (4.5 + 4.0*h2),
			phase: h3 * 2.0 * math.Pi,
			decay: 5.5 + 4.5*(1.0-h2),
			amp:   (0.55 + 0.45*h3) * (0.75 + 0.45*wear) / math.Sqrt(float64(count)*0.5),
		}
	}
	return centers
}

func tplwtPeriodicWave(u, v float64, kx, ky int, phase float64, seed uint64) float64 {
	jitter := tplwtHash01(kx+31, ky+57, seed) * 2.0 * math.Pi
	angle := 2.0*math.Pi*(float64(kx)*u+float64(ky)*v) + phase + jitter
	return math.Sin(angle)
}

func tplwtTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	amp := 0.5
	norm := 0.0
	sum := 0.0
	curX, curY := max(1, px), max(1, py)
	for i := 0; i < octaves; i++ {
		sum += amp * tplwtTileValueNoise(u, v, curX, curY, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		curX *= 2
		curY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tplwtTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx := tx * tx * tx * (tx*(tx*6-15) + 10)
	sy := ty * ty * ty * (ty*(ty*6-15) + 10)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	v00 := tplwtHash01(ix0, iy0, seed)
	v10 := tplwtHash01(ix1, iy0, seed)
	v01 := tplwtHash01(ix0, iy1, seed)
	v11 := tplwtHash01(ix1, iy1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tplwtTileVoronoi(u, v float64, gx, gy int, seed uint64) (d1, d2, edgeDist, cellID float64) {
	gx = max(1, gx)
	gy = max(1, gy)
	fx := u * float64(gx)
	fy := v * float64(gy)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	minD1 := 1e9
	minD2 := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := ((nx % gx) + gx) % gx
			wy := ((ny % gy) + gy) % gy

			jx := 0.10 + 0.80*tplwtHash01(wx, wy, seed^0x1111)
			jy := 0.10 + 0.80*tplwtHash01(wx, wy, seed^0x2222)

			px := float64(nx) + jx
			py := float64(ny) + jy
			ddx := px - fx
			ddy := py - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < minD1 {
				minD2 = minD1
				minD1 = d
				bestID = tplwtHash01(wx, wy, seed^0x3333)
			} else if d < minD2 {
				minD2 = d
			}
		}
	}

	return minD1, minD2, minD2 - minD1, bestID
}

func tplwtComputeSeamDiff(albedo, heightImg *image.NRGBA) float64 {
	b := albedo.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		o0 := albedo.PixOffset(0, y)
		o1 := albedo.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(albedo.Pix[o0+c])-float64(albedo.Pix[o1+c])) / 255.0
			count++
		}
		h0 := heightImg.Pix[heightImg.PixOffset(0, y)]
		h1 := heightImg.Pix[heightImg.PixOffset(w-1, y)]
		sum += math.Abs(float64(h0)-float64(h1)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		o0 := albedo.PixOffset(x, 0)
		o1 := albedo.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(albedo.Pix[o0+c])-float64(albedo.Pix[o1+c])) / 255.0
			count++
		}
		h0 := heightImg.Pix[heightImg.PixOffset(x, 0)]
		h1 := heightImg.Pix[heightImg.PixOffset(x, h-1)]
		sum += math.Abs(float64(h0)-float64(h1)) / 255.0
		count++
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tplwtTintColor(base, tint tplwtRGB, strength float64) tplwtRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 0.01 {
		scale = tplwtClamp(baseLuma/tintLuma, 0.35, 1.85)
	}
	matched := tplwtRGB{
		r: tplwtClamp(tint.r*scale, 0, 1),
		g: tplwtClamp(tint.g*scale, 0, 1),
		b: tplwtClamp(tint.b*scale, 0, 1),
	}
	return tplwtLerpRGB(base, matched, strength)
}

func tplwtHash01(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tplwtWrap01(x float64) float64 {
	return x - math.Floor(x)
}

func tplwtSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tplwtToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tplwtLerpRGB(a, b tplwtRGB, t float64) tplwtRGB {
	t = tplwtClamp(t, 0, 1)
	return tplwtRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tplwtSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tplwtClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tplwtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tplwtToByte(v float64) uint8 {
	v = tplwtClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tplwtRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
