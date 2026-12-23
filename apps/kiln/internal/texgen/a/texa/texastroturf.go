package texa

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
	"strconv"
	"strings"
)

const (
	tatrfDefaultSize   = 512
	tatrfMinSize       = 16
	tatrfMaxSize       = 4096
	tatrfDefaultStyle  = "stadium"
	tatrfDefaultRepeat = 4
	tatrfMinRepeat     = 1
	tatrfMaxRepeat     = 64
	tatrfDefaultWear   = 0.25
	tatrfMinWear       = 0.0
	tatrfMaxWear       = 1.0
	tatrfDefaultSeed   = int64(42)
)

var tatrfStyles = []string{"stadium", "golf", "backyard"}

var TexastroturfCommand = &clikit.Command{
	Name:    "texastroturf",
	Summary: "Synthesize seamless procedural stadium striped artificial football turf, manicured golf putting-green turf, and worn backyard synthetic grass PBR maps",
	Define:  tatrfDefine,
}

type tatrfOptions struct {
	OutDir string
	Style  string
	Size   int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tatrfReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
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

type tatrfResult struct {
	clikit.Result
	tatrfReport
}

type tatrfRGB struct {
	r, g, b float64
}

type tatrfSample struct {
	albedo    tatrfRGB
	height    float64
	roughness float64
	aoBias    float64
}

type tatrfMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tatrfReport
}

func tatrfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		size     int
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tatrfDefaultStyle, "synthetic turf `style` ("+strings.Join(tatrfStyles, ", ")+")")
	fs.IntVar(&size, "size", tatrfDefaultSize, fmt.Sprintf("square texture `size` in pixels (%d..%d)", tatrfMinSize, tatrfMaxSize))
	fs.IntVar(&repeat, "repeat", tatrfDefaultRepeat, fmt.Sprintf("pattern tiling `repeat` count per tile (%d..%d)", tatrfMinRepeat, tatrfMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex grass color tint override")
	fs.Float64Var(&wear, "wear", tatrfDefaultWear, fmt.Sprintf("surface foot-traffic and scuff `wear` intensity (%g..%g)", tatrfMinWear, tatrfMaxWear))
	fs.Int64Var(&seed, "seed", tatrfDefaultSeed, "deterministic integer `seed` for blade, infill, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex astroturf takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex astroturf requires -o <directory>")
		}

		style, err := tatrfParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := tatrfCheckIntRange("size", size, tatrfMinSize, tatrfMaxSize); err != nil {
			return err
		}
		if err := tatrfCheckIntRange("repeat", repeat, tatrfMinRepeat, tatrfMaxRepeat); err != nil {
			return err
		}
		if err := tatrfCheckFloatRange("wear", wear, tatrfMinWear, tatrfMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tatrfParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tatrfOptions{
			OutDir: outDir,
			Style:  style,
			Size:   size,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tatrfGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tatrfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texastroturf"},
			tatrfReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Size, report.Size, report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tatrfParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "stadium", "golf", "backyard":
		return strings.ToLower(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("expected stadium, golf, or backyard, got %q", s)
	}
}

func tatrfCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tatrfCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tatrfParseHexColor(s string) (tatrfRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tatrfRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tatrfRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tatrfRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tatrfGenerateFiles(opts tatrfOptions) (tatrfReport, error) {
	maps, err := tatrfSynthesize(opts)
	if err != nil {
		return tatrfReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tatrfReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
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
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := tatrfWritePNG(f.path, f.img); err != nil {
			return tatrfReport{}, err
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

func tatrfWritePNG(path string, img image.Image) error {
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

func tatrfSynthesize(opts tatrfOptions) (*tatrfMaps, error) {
	size := opts.Size
	total := size * size

	hasTint := false
	var tintRGB tatrfRGB
	if opts.Tint != "" {
		c, err := tatrfParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintRGB = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	roughImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	heightImg := image.NewNRGBA(image.Rect(0, 0, size, size))

	var (
		sumLuma   float64
		sumLumaSq float64
		sumHeight float64
		sumRough  float64
	)

	invSize := 1.0 / float64(size)
	for y := 0; y < size; y++ {
		v := float64(y) * invSize
		for x := 0; x < size; x++ {
			u := float64(x) * invSize
			s := tatrfEvalSurface(u, v, opts, hasTint, tintRGB, seedBase)

			idx := y*size + x
			hVal := tatrfClamp01(s.height)
			rVal := tatrfClamp01(s.roughness)
			heightBuf[idx] = hVal
			roughBuf[idx] = rVal
			aoBiasBuf[idx] = tatrfClamp01(s.aoBias)

			col := tatrfRGB{
				r: tatrfClamp01(s.albedo.r),
				g: tatrfClamp01(s.albedo.g),
				b: tatrfClamp01(s.albedo.b),
			}
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tatrfToByte(col.r),
				G: tatrfToByte(col.g),
				B: tatrfToByte(col.b),
				A: 255,
			})

			rb := tatrfToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			hb := tatrfToByte(hVal)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			luma := tatrfLuminance(col)
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rVal
		}
	}

	normalStrength := 3.4
	aoStrength := 1.45
	switch opts.Style {
	case "golf":
		normalStrength = 1.65
		aoStrength = 0.85
	case "backyard":
		normalStrength = 3.85
		aoStrength = 1.60
	}

	normalImg := tatrfBuildNormalMap(heightBuf, size, normalStrength)
	aoImg, meanAO := tatrfBuildAOMap(heightBuf, aoBiasBuf, size, aoStrength)
	seamDiff := tatrfComputeSeamlessDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	variance := sumLumaSq*invTotal - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	rep := tatrfReport{
		OutDir:           opts.OutDir,
		Size:             size,
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    math.Round(meanLuma*10000) / 10000,
		ContrastStdDev:   math.Round(math.Sqrt(variance)*10000) / 10000,
		MeanHeight:       math.Round(sumHeight*invTotal*10000) / 10000,
		MeanRoughness:    math.Round(sumRough*invTotal*10000) / 10000,
		MeanAO:           math.Round(meanAO*10000) / 10000,
		SeamlessEdgeDiff: math.Round(seamDiff*10000) / 10000,
	}

	return &tatrfMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

func tatrfEvalSurface(u, v float64, opts tatrfOptions, hasTint bool, tintRGB tatrfRGB, seed uint64) tatrfSample {
	switch opts.Style {
	case "golf":
		return tatrfEvalGolf(u, v, opts, hasTint, tintRGB, seed)
	case "backyard":
		return tatrfEvalBackyard(u, v, opts, hasTint, tintRGB, seed)
	default:
		return tatrfEvalStadium(u, v, opts, hasTint, tintRGB, seed)
	}
}

// tatrfEvalStadium synthesizes pro stadium striped artificial football turf with
// alternating light/dark brushed emerald bands, dense synthetic blade fibers,
// dark black rubber-crumb infill pellets between tufts, and a crisp painted white yard-line.
func tatrfEvalStadium(u, v float64, opts tatrfOptions, hasTint bool, tintRGB tatrfRGB, seed uint64) tatrfSample {
	rep := opts.Repeat
	wear := opts.Wear

	// Alternating light/dark mower/brush stripes with an integer number of light+dark pairs
	// so the pattern tiles seamlessly across u=0 and u=1.
	stripePairs := (rep + 1) / 2
	if stripePairs < 1 {
		stripePairs = 1
	}
	stripeWave := math.Sin(2.0 * math.Pi * u * float64(stripePairs))
	// Crisp yet softly feathered transition between alternating brushed bands.
	stripeFactor := tatrfSmoothstep(-0.14, 0.14, stripeWave)

	// Dense synthetic blade tufts and backing stitch rows.
	tuftPeriod := rep * 12
	f1, _, cellHash := tatrfPeriodicWorley(u, v, tuftPeriod, tuftPeriod, seed^0x11A3)
	tuftCore := tatrfClamp01(1.0 - f1*1.45)

	// Fine anisotropic blade fibers aligned with the band brush direction.
	fiberAlongA := tatrfPeriodicAnisoNoise(u, v, rep*18, rep*42, seed^0x22B7)
	fiberAlongB := tatrfPeriodicAnisoNoise(u, v, rep*42, rep*18, seed^0x33C5)
	bladeFiber := tatrfLerp(fiberAlongB, fiberAlongA, stripeFactor)
	microTip := tatrfPeriodicValueNoise(u, v, rep*48, rep*48, seed^0x44D9)

	// Subtle backing stitch gauge lines.
	stitchRow := 0.5 + 0.5*math.Sin(2.0*math.Pi*u*float64(rep*16))

	// High-traffic wear zones flatten fibers slightly and expose more rubber crumb infill.
	wearNoise := tatrfPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x55E1)
	wearMask := tatrfClamp01(tatrfSmoothstep(0.32, 0.78, wearNoise) * wear)

	// Black SBR rubber-crumb infill pellets nestled in crevices between tufts.
	crumbF1, _, crumbHash := tatrfPeriodicWorley(u, v, rep*18, rep*18, seed^0x66F3)
	creviceMask := tatrfSmoothstep(0.30-0.14*wearMask, 0.72-0.12*wearMask, f1)
	pelletShape := tatrfClamp01(1.0 - crumbF1*1.65)
	crumbMask := tatrfClamp01(creviceMask * tatrfSmoothstep(0.18, 0.52, pelletShape+0.12*wearMask))

	// Base stadium emerald turf palette: light brushed band vs dark brushed band.
	lightEmerald := tatrfRGB{0.18, 0.46, 0.16}
	darkEmerald := tatrfRGB{0.09, 0.30, 0.10}
	tipHighlight := tatrfRGB{0.26, 0.56, 0.20}
	if hasTint {
		lightEmerald = tatrfApplyTint(lightEmerald, tintRGB, 0.75)
		darkEmerald = tatrfApplyTint(darkEmerald, tintRGB, 0.75)
		tipHighlight = tatrfApplyTint(tipHighlight, tintRGB, 0.70)
	}

	grassCol := tatrfLerpRGB(darkEmerald, lightEmerald, stripeFactor)
	// Per-tuft and per-blade tip variation.
	bladeVar := 0.45*bladeFiber + 0.35*microTip + 0.20*cellHash
	grassCol = tatrfLerpRGB(
		tatrfRGB{grassCol.r * 0.74, grassCol.g * 0.78, grassCol.b * 0.74},
		tatrfLerpRGB(grassCol, tipHighlight, 0.35),
		tatrfClamp01(bladeVar),
	)
	// Subtle dusty dulling in worn zones.
	if wearMask > 0 {
		wornTone := tatrfRGB{grassCol.r*0.86 + 0.05, grassCol.g*0.84 + 0.04, grassCol.b*0.82 + 0.03}
		grassCol = tatrfLerpRGB(grassCol, wornTone, wearMask*0.45)
	}

	// Dark charcoal-black rubber-crumb infill color.
	crumbShade := 0.06 + 0.05*crumbHash + 0.03*pelletShape
	crumbCol := tatrfRGB{crumbShade * 0.96, crumbShade * 0.98, crumbShade * 1.04}

	albedo := tatrfLerpRGB(grassCol, crumbCol, crumbMask)

	// Height: dense synthetic blades rise above recessed rubber-crumb infill pockets.
	bladeHeight := 0.48 + 0.26*tuftCore + 0.14*bladeFiber + 0.08*microTip + 0.03*stitchRow
	bladeHeight = tatrfLerp(bladeHeight, bladeHeight*0.76, wearMask*0.65)
	crumbHeight := 0.10 + 0.16*pelletShape + 0.04*crumbHash
	height := tatrfLerp(bladeHeight, crumbHeight, crumbMask)

	// Roughness: synthetic polyethylene blades have a subtle satin-matte plastic sheen;
	// rubber crumbs are rougher matte rubber.
	bladeRough := tatrfLerp(0.64, 0.53, stripeFactor) + (0.5-microTip)*0.08 + wearMask*0.09
	crumbRough := 0.84 + 0.08*crumbHash
	roughness := tatrfLerp(bladeRough, crumbRough, crumbMask)

	// AO bias: deeper shadows in rubber-crumb crevices between tufts.
	aoBias := 0.18*creviceMask + 0.28*crumbMask

	// Crisp painted white yard-line stripe centered at v = 0.5.
	lineDist := math.Abs(v - 0.5)
	edgeFeather := (bladeFiber - 0.5) * 0.0045
	lineMask := 1.0 - tatrfSmoothstep(0.024, 0.029, lineDist+edgeFeather)
	if lineMask > 0 {
		// Paint sits primarily on the upper blade tips; wear adds cleat scuffs.
		scuffNoise := tatrfPeriodicFBM(u, v, rep*6, rep*6, 3, seed^0x77A5)
		scuffCut := tatrfSmoothstep(0.45, 0.80, scuffNoise) * wear * 0.72
		paintCoverage := tatrfClamp01(lineMask * (1.0 - crumbMask*0.72) * (1.0 - scuffCut))
		paintWhite := tatrfRGB{
			r: 0.90 + 0.05*microTip,
			g: 0.91 + 0.04*microTip,
			b: 0.88 + 0.04*microTip,
		}
		albedo = tatrfLerpRGB(albedo, paintWhite, paintCoverage)
		roughness = tatrfLerp(roughness, 0.72+0.06*(1.0-microTip), paintCoverage)
		height = tatrfLerp(height, tatrfClamp01(height+0.025), paintCoverage)
	}

	return tatrfSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
	}
}

// tatrfEvalGolf synthesizes ultra-short velvet-dense putting-green synthetic turf
// with subtle alternating mower roller bands, uniform fine micro-pile height,
// and a smooth matte-satin sheen.
func tatrfEvalGolf(u, v float64, opts tatrfOptions, hasTint bool, tintRGB tatrfRGB, seed uint64) tatrfSample {
	rep := opts.Repeat
	wear := opts.Wear

	// Subtle alternating mower roller bands (integer pair count for seamless tiling).
	rollerPairs := (rep + 1) / 2
	if rollerPairs < 1 {
		rollerPairs = 1
	}
	rollerWave := math.Sin(2.0 * math.Pi * u * float64(rollerPairs))
	rollerBand := tatrfSmoothstep(-0.32, 0.32, rollerWave)

	// Ultra-dense uniform velvet micro-pile.
	pileA := tatrfPeriodicValueNoise(u, v, rep*22, rep*36, seed^0x19B1)
	pileB := tatrfPeriodicValueNoise(u, v, rep*36, rep*22, seed^0x2AC3)
	pileFiber := tatrfLerp(pileB, pileA, rollerBand)
	microVelvet := tatrfPeriodicValueNoise(u, v, rep*54, rep*54, seed^0x3BD5)
	fineF1, _, cellHash := tatrfPeriodicWorley(u, v, rep*24, rep*24, seed^0x4CE7)
	tuftUniform := tatrfClamp01(1.0 - fineF1*0.85)

	// Subtle footstep / ball-mark compression wear.
	wearField := tatrfPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x5DF9)
	wearMask := tatrfClamp01(tatrfSmoothstep(0.42, 0.82, wearField) * wear)

	// Refined putting-green jade/emerald palette with subtle band contrast.
	lightGreen := tatrfRGB{0.17, 0.45, 0.18}
	darkGreen := tatrfRGB{0.12, 0.36, 0.14}
	velvetSheen := tatrfRGB{0.23, 0.51, 0.22}
	if hasTint {
		lightGreen = tatrfApplyTint(lightGreen, tintRGB, 0.78)
		darkGreen = tatrfApplyTint(darkGreen, tintRGB, 0.78)
		velvetSheen = tatrfApplyTint(velvetSheen, tintRGB, 0.72)
	}

	albedo := tatrfLerpRGB(darkGreen, lightGreen, rollerBand)
	microVar := 0.45*pileFiber + 0.35*microVelvet + 0.20*cellHash
	albedo = tatrfLerpRGB(
		tatrfRGB{albedo.r * 0.88, albedo.g * 0.90, albedo.b * 0.88},
		tatrfLerpRGB(albedo, velvetSheen, 0.22),
		tatrfClamp01(microVar),
	)
	if wearMask > 0 {
		compTint := tatrfRGB{albedo.r*0.92 + 0.03, albedo.g*0.88 + 0.02, albedo.b*0.85 + 0.01}
		albedo = tatrfLerpRGB(albedo, compTint, wearMask*0.42)
	}

	// Uniform fine micro-pile height (narrow dynamic range for manicured putting green).
	height := 0.64 + 0.10*tuftUniform + 0.06*pileFiber + 0.05*microVelvet
	height -= wearMask * 0.08

	// Smooth matte-satin sheen (lower roughness than stadium/backyard).
	roughness := tatrfLerp(0.51, 0.43, rollerBand) + (0.5-microVelvet)*0.06 + wearMask*0.09

	// Gentle micro-pile AO.
	aoBias := 0.08*(1.0-tuftUniform) + 0.05*wearMask

	return tatrfSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
	}
}

// tatrfEvalBackyard synthesizes residential multi-tone green and tan-thatch synthetic
// lawn grass with organic tufted blade clusters, flattened foot-traffic wear patches,
// and slightly matted fibers.
func tatrfEvalBackyard(u, v float64, opts tatrfOptions, hasTint bool, tintRGB tatrfRGB, seed uint64) tatrfSample {
	rep := opts.Repeat
	wear := opts.Wear

	// Organic domain warp (strictly periodic) to break up grid regularity.
	warpX := (tatrfPeriodicFBM(u, v, rep*2, rep*2, 2, seed^0x1311) - 0.5) * (0.045 / float64(rep))
	warpY := (tatrfPeriodicFBM(u, v, rep*2, rep*2, 2, seed^0x2423) - 0.5) * (0.045 / float64(rep))
	wu := u + warpX
	wv := v + warpY

	// Multi-scale organic tufted blade clusters.
	macroF1, _, macroHash := tatrfPeriodicWorley(wu, wv, rep*6, rep*6, seed^0x3535)
	microF1, _, microHash := tatrfPeriodicWorley(wu, wv, rep*15, rep*15, seed^0x4647)
	tuftCrown := tatrfClamp01(1.0 - (0.55*microF1+0.45*macroF1)*1.32)

	// Slightly matted, multi-directional residential synthetic fibers.
	fiberX := tatrfPeriodicAnisoNoise(wu, wv, rep*14, rep*32, seed^0x5759)
	fiberY := tatrfPeriodicAnisoNoise(wu, wv, rep*32, rep*14, seed^0x686B)
	mattedFiber := tatrfLerp(fiberX, fiberY, macroHash)
	bladeGrain := tatrfPeriodicValueNoise(u, v, rep*38, rep*38, seed^0x797D)

	// Broad foot-traffic wear patches that flatten blades and expose root-zone tan thatch.
	trafficMacro := tatrfPeriodicFBM(u, v, rep, rep, 4, seed^0x8A8F)
	trafficDetail := tatrfPeriodicFBM(u, v, rep*3, rep*3, 3, seed^0x9BA1)
	wearField := 0.72*trafficMacro + 0.28*trafficDetail
	wearMask := tatrfClamp01(tatrfSmoothstep(0.36-0.18*wear, 0.74-0.14*wear, wearField) * (0.15 + 0.85*wear))
	if wear <= 0 {
		wearMask = 0
	}

	// Curled tan-thatch root zone nestled between organic tufts and exposed in worn patches.
	thatchNoise := tatrfPeriodicValueNoise(u, v, rep*28, rep*28, seed^0xACB3)
	crevice := tatrfSmoothstep(0.28, 0.72, microF1)
	thatchMask := tatrfClamp01(crevice*(0.52+0.38*thatchNoise) + wearMask*(0.32+0.25*thatchNoise))

	// Residential multi-tone green palette (olive, fresh lawn, deep forest) + golden-tan thatch.
	freshGreen := tatrfRGB{0.21, 0.43, 0.14}
	oliveGreen := tatrfRGB{0.27, 0.41, 0.15}
	deepGreen := tatrfRGB{0.11, 0.29, 0.09}
	tanThatch := tatrfRGB{0.53, 0.42, 0.24}
	darkThatch := tatrfRGB{0.34, 0.26, 0.15}

	if hasTint {
		freshGreen = tatrfApplyTint(freshGreen, tintRGB, 0.72)
		oliveGreen = tatrfApplyTint(oliveGreen, tintRGB, 0.65)
		deepGreen = tatrfApplyTint(deepGreen, tintRGB, 0.72)
	}

	// Blend multi-tone grass blades organically across clusters.
	bladeCol := tatrfLerpRGB(deepGreen, freshGreen, tatrfClamp01(0.45*tuftCrown+0.35*mattedFiber+0.20*microHash))
	bladeCol = tatrfLerpRGB(bladeCol, oliveGreen, tatrfClamp01(0.30+0.45*macroHash))
	bladeCol = tatrfLerpRGB(
		tatrfRGB{bladeCol.r * 0.84, bladeCol.g * 0.86, bladeCol.b * 0.82},
		tatrfRGB{bladeCol.r * 1.12, bladeCol.g * 1.10, bladeCol.b * 1.05},
		bladeGrain,
	)

	thatchCol := tatrfLerpRGB(darkThatch, tanThatch, tatrfClamp01(0.45*thatchNoise+0.55*bladeGrain))
	albedo := tatrfLerpRGB(bladeCol, thatchCol, tatrfClamp01(thatchMask*0.78))

	// Flattened foot-traffic zones slightly desaturate/warm the matted grass.
	if wearMask > 0 {
		mattedTint := tatrfRGB{albedo.r*0.92 + 0.07, albedo.g*0.86 + 0.05, albedo.b*0.76 + 0.03}
		albedo = tatrfLerpRGB(albedo, mattedTint, wearMask*0.45)
	}

	// Height: taller organic tuft clusters, recessed thatch pockets, flattened in wear paths.
	tuftHeight := 0.36 + 0.36*tuftCrown + 0.16*mattedFiber + 0.08*bladeGrain
	thatchHeight := 0.14 + 0.16*thatchNoise
	height := tatrfLerp(tuftHeight, thatchHeight, thatchMask*0.75)
	height = tatrfLerp(height, 0.28+0.14*mattedFiber, wearMask*0.62)

	// Roughness: matte residential turf & fibrous thatch, rougher when worn/matted.
	grassRough := 0.64 + 0.12*(1.0-bladeGrain) + 0.06*(1.0-tuftCrown)
	thatchRough := 0.82 + 0.08*thatchNoise
	roughness := tatrfLerp(grassRough, thatchRough, thatchMask*0.75) + wearMask*0.08

	// AO bias: deeper occlusion under dense tufts and in thatch root pockets.
	aoBias := 0.24*crevice + 0.16*thatchMask*(1.0-wearMask*0.5)

	return tatrfSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
	}
}

func tatrfBuildNormalMap(heightBuf []float64, size int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	sample := func(x, y int) float64 {
		xx := tatrfModInt(x, size)
		yy := tatrfModInt(y, size)
		return heightBuf[yy*size+xx]
	}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			tl := sample(x-1, y-1)
			t := sample(x, y-1)
			tr := sample(x+1, y-1)
			l := sample(x-1, y)
			r := sample(x+1, y)
			bl := sample(x-1, y+1)
			b := sample(x, y+1)
			br := sample(x+1, y+1)

			dx := (tr + 2.0*r + br) - (tl + 2.0*l + bl)
			dy := (bl + 2.0*b + br) - (tl + 2.0*t + tr)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tatrfToByte(nx*0.5 + 0.5),
				G: tatrfToByte(ny*0.5 + 0.5),
				B: tatrfToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tatrfBuildAOMap(heightBuf, aoBiasBuf []float64, size int, strength float64) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	sample := func(x, y int) float64 {
		return heightBuf[tatrfModInt(y, size)*size+tatrfModInt(x, size)]
	}

	offsets := [8][2]int{
		{-1, 0}, {1, 0}, {0, -1}, {0, 1},
		{-2, -2}, {2, -2}, {-2, 2}, {2, 2},
	}

	var sumAO float64
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			idx := y*size + x
			h := heightBuf[idx]
			var avg float64
			for _, off := range offsets {
				avg += sample(x+off[0], y+off[1])
			}
			avg /= float64(len(offsets))

			cavity := avg - h
			if cavity < 0 {
				cavity = 0
			}
			ao := tatrfClamp01(1.0 - cavity*strength*2.2 - aoBiasBuf[idx]*0.55)
			sumAO += ao
			b := tatrfToByte(ao)
			img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return img, sumAO / float64(size*size)
}

func tatrfComputeSeamlessDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

func tatrfHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9E3779B185EBCA87) ^ (uint64(uint32(y)) * 0xC2B2AE3D27D4EB4F)
	h ^= h >> 33
	h *= 0xFF51AFD7ED558CCD
	h ^= h >> 33
	h *= 0xC4CEB9FE1A85EC53
	h ^= h >> 33
	return h
}

func tatrfHashFloat(x, y int, seed uint64) float64 {
	return float64(tatrfHash2D(x, y, seed)>>11) * (1.0 / float64(uint64(1)<<53))
}

func tatrfPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tatrfModInt(ix, px)
	x1 := tatrfModInt(ix+1, px)
	y0 := tatrfModInt(iy, py)
	y1 := tatrfModInt(iy+1, py)

	n00 := tatrfHashFloat(x0, y0, seed)
	n10 := tatrfHashFloat(x1, y0, seed)
	n01 := tatrfHashFloat(x0, y1, seed)
	n11 := tatrfHashFloat(x1, y1, seed)

	nx0 := tatrfLerp(n00, n10, sx)
	nx1 := tatrfLerp(n01, n11, sx)
	return tatrfLerp(nx0, nx1, sy)
}

func tatrfPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	curX := px
	curY := py
	for i := 0; i < octaves; i++ {
		sum += amp * tatrfPeriodicValueNoise(u, v, curX, curY, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		curX *= 2
		curY *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tatrfPeriodicAnisoNoise(u, v float64, px, py int, seed uint64) float64 {
	a := tatrfPeriodicValueNoise(u, v, px, py, seed)
	b := tatrfPeriodicValueNoise(u, v, px*2, py*2, seed^0x55555555)
	return 0.65*a + 0.35*b
}

func tatrfPeriodicWorley(u, v float64, px, py int, seed uint64) (float64, float64, float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	bestHash := 0.0

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tatrfModInt(ix+dx, px)
			cy := tatrfModInt(iy+dy, py)
			h := tatrfHash2D(cx, cy, seed)
			jx := float64(h&0xFFFF) / 65535.0
			jy := float64((h>>16)&0xFFFF) / 65535.0
			ddx := float64(dx) + jx - lx
			ddy := float64(dy) + jy - ly
			dist := math.Sqrt(ddx*ddx + ddy*ddy)
			if dist < f1 {
				f2 = f1
				f1 = dist
				bestHash = float64((h>>32)&0xFFFF) / 65535.0
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2, bestHash
}

func tatrfApplyTint(base, tint tatrfRGB, strength float64) tatrfRGB {
	baseLuma := tatrfLuminance(base)
	tintLuma := tatrfLuminance(tint)
	scale := 1.0
	if tintLuma > 0.02 {
		scale = tatrfLerp(1.0, baseLuma/tintLuma, 0.55)
	}
	scaled := tatrfRGB{
		r: tatrfClamp01(tint.r * scale),
		g: tatrfClamp01(tint.g * scale),
		b: tatrfClamp01(tint.b * scale),
	}
	return tatrfLerpRGB(base, scaled, strength)
}

func tatrfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tatrfLerpRGB(a, b tatrfRGB, t float64) tatrfRGB {
	return tatrfRGB{
		r: tatrfLerp(a.r, b.r, t),
		g: tatrfLerp(a.g, b.g, t),
		b: tatrfLerp(a.b, b.b, t),
	}
}

func tatrfClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tatrfSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tatrfClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tatrfLuminance(c tatrfRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tatrfToByte(v float64) uint8 {
	v = tatrfClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tatrfModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}
