package texo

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
	tobsnDefaultStyle  = "conchoidal"
	tobsnDefaultSize   = 512
	tobsnMinSize       = 16
	tobsnMaxSize       = 4096
	tobsnDefaultRepeat = 4
	tobsnMinRepeat     = 1
	tobsnMaxRepeat     = 32
	tobsnDefaultTint   = "jet"
	tobsnDefaultWear   = 0.25
	tobsnDefaultSeed   = int64(42)
)

var tobsnValidStyles = []string{"conchoidal", "snowflake", "monolith"}
var tobsnValidTints = []string{"jet", "indigo", "mahogany", "emerald", "silver"}

var TexobsidianCommand = &clikit.Command{
	Name:    "texobsidian",
	Summary: "Synthesize seamless procedural volcanic obsidian glass, snowflake obsidian, and carved monolith PBR textures",
	Define:  tobsnDefine,
}

type tobsnRGB struct {
	r, g, b float64
}

type tobsnOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tobsnOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tobsnReport struct {
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tobsnResult struct {
	clikit.Result
	tobsnReport
}

type tobsnMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	meanLuma  float64
	meanRough float64
	meanAO    float64
	seamDiff  float64
}

type tobsnSample struct {
	albedo    tobsnRGB
	height    float64
	roughness float64
	cavity    float64
}

type tobsnTintSpec struct {
	glassDark   tobsnRGB
	glassSheen  tobsnRGB
	edgeGlint   tobsnRGB
	iridescence tobsnRGB
}

func tobsnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output directory or file `prefix` for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tobsnDefaultStyle, "obsidian volcanic glass `style` ("+strings.Join(tobsnValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tobsnDefaultSize, tobsnMinSize, tobsnMaxSize)
	fs.IntVar(&repeat, "repeat", tobsnDefaultRepeat, fmt.Sprintf("tileable pattern `repeat` density (%d..%d)", tobsnMinRepeat, tobsnMaxRepeat))
	fs.StringVar(&tint, "tint", tobsnDefaultTint, "volcanic mineral sheen `tint` ("+strings.Join(tobsnValidTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tobsnDefaultWear, "volcanic ash dust, edge chipping, and abrasion `wear` (0..1)")
	fs.Int64Var(&seed, "seed", tobsnDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex obsidian takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex obsidian requires -o <dir-or-prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tobsnIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tobsnValidStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tobsnIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tobsnValidTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if err := tobsnCheckIntRange("repeat", repeat, tobsnMinRepeat, tobsnMaxRepeat); err != nil {
			return err
		}
		if err := tobsnCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		opts := tobsnOptions{
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tobsnSynthesize(opts)
		paths := tobsnResolvePaths(outPrefix)

		if err := tobsnWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tobsnWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tobsnWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tobsnWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tobsnWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tobsnReport{
			OutPrefix:        outPrefix,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tobsnRound4(maps.meanLuma),
			MeanRoughness:    tobsnRound4(maps.meanRough),
			MeanAO:           tobsnRound4(maps.meanAO),
			SeamlessEdgeDiff: tobsnRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tobsnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texobsidian"},
			tobsnReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Tint, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tobsnIsValidStyle(s string) bool {
	for _, v := range tobsnValidStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tobsnIsValidTint(t string) bool {
	for _, v := range tobsnValidTints {
		if t == v {
			return true
		}
	}
	return false
}

func tobsnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tobsnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tobsnResolvePaths(outPrefix string) tobsnOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tobsnOutputPaths{
			Albedo:    filepath.Join(outPrefix, "albedo.png"),
			Normal:    filepath.Join(outPrefix, "normal.png"),
			Roughness: filepath.Join(outPrefix, "roughness.png"),
			AO:        filepath.Join(outPrefix, "ao.png"),
			Height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tobsnOutputPaths{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func tobsnTintPalette(tint string) tobsnTintSpec {
	switch tint {
	case "indigo":
		return tobsnTintSpec{
			glassDark:   tobsnRGB{0.025, 0.024, 0.045},
			glassSheen:  tobsnRGB{0.095, 0.085, 0.175},
			edgeGlint:   tobsnRGB{0.26, 0.22, 0.42},
			iridescence: tobsnRGB{0.34, 0.17, 0.56},
		}
	case "mahogany":
		return tobsnTintSpec{
			glassDark:   tobsnRGB{0.042, 0.022, 0.018},
			glassSheen:  tobsnRGB{0.185, 0.072, 0.045},
			edgeGlint:   tobsnRGB{0.36, 0.17, 0.11},
			iridescence: tobsnRGB{0.42, 0.15, 0.09},
		}
	case "emerald":
		return tobsnTintSpec{
			glassDark:   tobsnRGB{0.018, 0.036, 0.030},
			glassSheen:  tobsnRGB{0.065, 0.145, 0.115},
			edgeGlint:   tobsnRGB{0.16, 0.34, 0.27},
			iridescence: tobsnRGB{0.14, 0.40, 0.30},
		}
	case "silver":
		return tobsnTintSpec{
			glassDark:   tobsnRGB{0.035, 0.038, 0.044},
			glassSheen:  tobsnRGB{0.16, 0.175, 0.195},
			edgeGlint:   tobsnRGB{0.38, 0.41, 0.46},
			iridescence: tobsnRGB{0.32, 0.35, 0.44},
		}
	default: // jet
		return tobsnTintSpec{
			glassDark:   tobsnRGB{0.022, 0.024, 0.030},
			glassSheen:  tobsnRGB{0.085, 0.092, 0.112},
			edgeGlint:   tobsnRGB{0.24, 0.26, 0.30},
			iridescence: tobsnRGB{0.26, 0.14, 0.42},
		}
	}
}

func tobsnNormalStrength(style string) float64 {
	switch style {
	case "monolith":
		return 3.8
	case "snowflake":
		return 2.0
	default: // conchoidal
		return 3.2
	}
}

func tobsnSynthesize(opts tobsnOptions) tobsnMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	var sumLuma, sumRough float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tobsnEvaluatePixel(u, v, opts)

			idx := y*w + x
			heightBuf[idx] = s.height
			cavityBuf[idx] = s.cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tobsnToByte(s.albedo.r),
				G: tobsnToByte(s.albedo.g),
				B: tobsnToByte(s.albedo.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tobsnToByte(s.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tobsnToByte(s.height)})

			sumLuma += tobsnLuma(s.albedo)
			sumRough += s.roughness
		}
	}

	normalImg := tobsnComputeNormals(heightBuf, w, h, tobsnNormalStrength(opts.Style))
	aoImg, meanAO := tobsnComputeAO(heightBuf, cavityBuf, w, h)
	seamDiff := tobsnComputeSeamDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return tobsnMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		meanLuma:  sumLuma * invTotal,
		meanRough: sumRough * invTotal,
		meanAO:    meanAO,
		seamDiff:  seamDiff,
	}
}

// tobsnEvaluatePixel evaluates a strictly 1-periodic procedural obsidian surface sample on [0, 1) x [0, 1).
func tobsnEvaluatePixel(u, v float64, opts tobsnOptions) tobsnSample {
	u = tobsnWrap01(u)
	v = tobsnWrap01(v)
	palette := tobsnTintPalette(opts.Tint)

	switch opts.Style {
	case "snowflake":
		return tobsnEvalSnowflake(u, v, opts, palette)
	case "monolith":
		return tobsnEvalMonolith(u, v, opts, palette)
	default:
		return tobsnEvalConchoidal(u, v, opts, palette)
	}
}

// tobsnEvalConchoidal synthesizes razor-sharp glossy volcanic obsidian glass with sweeping
// concentric shell-like conchoidal fracture ripples and matte ash-dusted fracture ridges.
func tobsnEvalConchoidal(u, v float64, opts tobsnOptions, pal tobsnTintSpec) tobsnSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	if rep < 1 {
		rep = 1
	}

	// Organic periodic domain warp for curved volcanic glass cleavage fronts.
	warpFreq := tobsnMaxInt(2, rep)
	wx := tobsnPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := tobsnPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	wu := tobsnWrap01(u + wx*0.045)
	wv := tobsnWrap01(v + wy*0.045)

	// Primary cleaved obsidian scallops.
	f1, f2, cHash, dx, dy := tobsnPeriodicVoronoi(wu, wv, rep, rep, 0.86, seed^0x0b51d1a1)
	edgeDist := math.Max(0, f2-f1)

	// Secondary finer cleavage facets for layered fracture steps.
	subRep := rep * 2
	sf1, sf2, sHash, sdx, sdy := tobsnPeriodicVoronoi(wu, wv, subRep, subRep, 0.82, seed^0x0b51d2b2)
	subEdge := math.Max(0, sf2-sf1)

	h1 := tobsnHashUnit(cHash ^ 0x11111111)
	h2 := tobsnHashUnit(cHash ^ 0x22222222)
	h3 := tobsnHashUnit(cHash ^ 0x33333333)
	h4 := tobsnHashUnit(cHash ^ 0x44444444)
	sh1 := tobsnHashUnit(sHash ^ 0x55555555)

	// Concentric shell-like Wallner fracture ripples radiating from an off-center focus in each scallop.
	focusX := (h1 - 0.5) * 0.72
	focusY := (h2 - 0.5) * 0.72
	radial := math.Hypot(dx-focusX, dy-focusY)
	rippleFreq := 5.5 + h3*5.0
	ripplePhase := h4 * 2.0 * math.Pi
	// Asymmetric scalloped wave profile: steeper leading crest, smoother trailing trough.
	waveArg := 2.0*math.Pi*radial*rippleFreq + ripplePhase
	conchWave := 0.5 + 0.5*math.Sin(waveArg+0.35*math.Sin(waveArg))

	// Secondary fine hackle ripples inside sub-facets.
	subRadial := math.Hypot(sdx, sdy)
	subWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*subRadial*(7.0+sh1*4.0)+sh1*6.28)

	// Smooth cleaved scallop bowl + stepped elevation per fracture plate.
	plateElev := 0.42 + 0.34*h3
	bowl := 1.0 - tobsnClamp01(f1*0.95)
	slope := (h1-0.5)*dx*0.24 + (h2-0.5)*dy*0.24

	// Sharp ridge crests along primary and secondary cleavage boundaries.
	ridgeMask := 1.0 - tobsnSmoothstep(0.0, 0.085, edgeDist)
	subRidgeMask := (1.0 - tobsnSmoothstep(0.0, 0.065, subEdge)) * 0.55
	ridgeCrest := tobsnSmoothstep(0.015, 0.045, edgeDist) * (1.0 - tobsnSmoothstep(0.045, 0.11, edgeDist))

	// Micro-scale volcanic glass flow bands & hairline stress marks.
	flowNoise := tobsnPeriodicFBM(u, v, rep*3, rep*3, 3, seed^0x6a09e667)
	fineNoise := tobsnPeriodicFBM(u, v, tobsnMaxInt(8, rep*6), tobsnMaxInt(8, rep*6), 3, seed^0xbb67ae85)

	// Height synthesis: cleaved plate + conchoidal shell ripples + sharp ridge step-downs.
	height := plateElev +
		slope +
		0.11*(bowl-0.5) +
		0.075*(conchWave-0.5)*(1.0-0.4*ridgeMask) +
		0.025*(subWave-0.5) +
		0.045*ridgeCrest -
		0.16*ridgeMask -
		0.055*subRidgeMask +
		0.02*(flowNoise-0.5)

	// Edge micro-chipping & abrasion controlled by wear.
	chipMask := 0.0
	if opts.Wear > 0.001 {
		chipField := tobsnPeriodicFBM(u, v, tobsnMaxInt(8, rep*8), tobsnMaxInt(8, rep*8), 3, seed^0x3c6ef372)
		chipMask = tobsnClamp01((ridgeMask + subRidgeMask*0.7) * tobsnSmoothstep(0.55-0.22*opts.Wear, 0.85, chipField) * opts.Wear * 1.4)
		height -= chipMask * 0.09
	}

	// Albedo: deep glossy jet-black obsidian with sweeping specular sheen bands on ripple crests.
	sheenFactor := tobsnClamp01(0.20 + 0.55*conchWave*bowl + 0.25*flowNoise)
	col := tobsnMixRGB(pal.glassDark, pal.glassSheen, sheenFactor)

	// Razor-sharp silver-gray glint along freshly cleaved conchoidal lips.
	col = tobsnMixRGB(col, pal.edgeGlint, ridgeCrest*0.58)
	// Subtle dark fracture valley inside sharp steps.
	col = tobsnScaleRGB(col, 1.0-0.45*ridgeMask)

	// Matte volcanic ash dust settling into fracture ridges and abraded crevices.
	ashColor := tobsnRGB{0.26, 0.25, 0.24}
	ashNoise := tobsnPeriodicFBM(u, v, tobsnMaxInt(6, rep*5), tobsnMaxInt(6, rep*5), 3, seed^0xa54ff53a)
	ashMask := tobsnClamp01((ridgeMask*0.85 + subRidgeMask*0.5 + chipMask*0.7) *
		tobsnSmoothstep(0.32-0.18*opts.Wear, 0.78, ashNoise) *
		(0.25 + 0.85*opts.Wear))
	col = tobsnMixRGB(col, ashColor, ashMask*0.62)

	// Roughness: glassy low roughness on cleaved faces, matte on ash-dusted fracture ridges.
	glassRough := 0.065 + 0.045*(1.0-conchWave) + 0.025*fineNoise + 0.08*opts.Wear*fineNoise
	ridgeRough := 0.42 + 0.36*opts.Wear + 0.14*ashNoise
	rough := tobsnLerp(glassRough, ridgeRough, tobsnClamp01(ridgeMask*0.78+ashMask*0.65+chipMask*0.5))

	// Cavity for AO in deep fracture junctions.
	cavity := tobsnClamp01(ridgeMask*0.75 + subRidgeMask*0.35 + chipMask*0.4)

	return tobsnSample{
		albedo:    tobsnClampRGB(col),
		height:    tobsnClamp01(height),
		roughness: tobsnClamp(rough, 0.04, 0.96),
		cavity:    cavity,
	}
}

// tobsnEvalSnowflake synthesizes dark volcanic obsidian studded with pale radiating white-gray
// cristobalite snowflake crystal blooms, sleek satin-gloss surface, and fine micro-fractures.
func tobsnEvalSnowflake(u, v float64, opts tobsnOptions, pal tobsnTintSpec) tobsnSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	if rep < 1 {
		rep = 1
	}

	// Subtle volcanic glass flow bands in the dark obsidian matrix.
	flowFreqX := tobsnMaxInt(2, rep)
	flowFreqY := tobsnMaxInt(4, rep*2)
	flowBand := tobsnPeriodicFBM(u, v, flowFreqX, flowFreqY, 3, seed^0x510e527f)
	microNoise := tobsnPeriodicFBM(u, v, tobsnMaxInt(8, rep*6), tobsnMaxInt(8, rep*6), 3, seed^0x9b05688c)

	// Evaluate two periodic layers of radiating cristobalite spherulite blooms.
	bloom1, fiber1, core1 := tobsnSampleSnowflakeLayer(u, v, tobsnMaxInt(2, rep), 0.62, 0.44, seed^0x5f001122)
	bloom2, fiber2, core2 := tobsnSampleSnowflakeLayer(u, v, tobsnMaxInt(4, rep*2), 0.48, 0.34, seed^0x5f003344)

	bloomMask := tobsnClamp01(math.Max(bloom1, bloom2*0.88))
	bloomFiber := fiber1
	bloomCore := core1
	if bloom2*0.88 > bloom1 {
		bloomFiber = fiber2
		bloomCore = core2
	}

	// Fine hairline devitrification micro-fractures across the glassy matrix.
	crackFreq := tobsnMaxInt(4, rep*3)
	cNoise := tobsnPeriodicFBM(u, v, crackFreq, crackFreq, 4, seed^0x1f83d9ab)
	crackRidge := 1.0 - math.Abs(2.0*cNoise-1.0)
	crackMask := math.Pow(tobsnClamp01(crackRidge), 14.0-4.0*opts.Wear)
	crackMask = tobsnClamp01(crackMask * (0.45 + 0.85*opts.Wear))

	// Base satin-gloss volcanic obsidian matrix color.
	matrixCol := tobsnMixRGB(pal.glassDark, pal.glassSheen, 0.25+0.45*flowBand+0.12*microNoise)

	// Pale white-gray radiating cristobalite crystal color with feathered needles and brighter core.
	crystalOuter := tobsnRGB{0.56, 0.58, 0.61}
	crystalMid := tobsnRGB{0.76, 0.78, 0.80}
	crystalCore := tobsnRGB{0.88, 0.89, 0.90}
	crystalCol := tobsnMixRGB(crystalOuter, crystalMid, tobsnClamp01(0.35+0.65*bloomFiber))
	crystalCol = tobsnMixRGB(crystalCol, crystalCore, bloomCore*0.65)
	// Slight warm-gray aging tint under higher wear.
	crystalCol = tobsnMixRGB(crystalCol, tobsnRGB{0.66, 0.65, 0.62}, opts.Wear*0.22)

	col := tobsnMixRGB(matrixCol, crystalCol, bloomMask)

	// Subtle pale ash/dust inside hairline micro-fractures.
	crackCol := tobsnMixRGB(pal.glassDark, tobsnRGB{0.30, 0.31, 0.32}, 0.25+0.55*opts.Wear)
	col = tobsnMixRGB(col, crackCol, crackMask*0.72)

	// Height: smooth glassy matrix with subtle radial crystal relief and incised hairline micro-fractures.
	height := 0.56 +
		0.035*(flowBand-0.5) +
		0.015*(microNoise-0.5) +
		bloomMask*(0.055+0.035*bloomFiber+0.025*bloomCore) -
		crackMask*0.14

	// Roughness: sleek satin-gloss obsidian matrix vs rougher crystalline matte-satin snowflake blooms.
	matrixRough := 0.11 + 0.05*flowBand + 0.03*microNoise + 0.10*opts.Wear*(0.4+0.6*microNoise)
	bloomRough := 0.48 + 0.18*(1.0-bloomCore) + 0.10*(1.0-bloomFiber) + 0.10*opts.Wear
	rough := tobsnLerp(matrixRough, bloomRough, bloomMask)
	rough = tobsnLerp(rough, 0.72+0.18*opts.Wear, crackMask*0.8)

	cavity := tobsnClamp01(crackMask*0.78 + (1.0-bloomMask)*0.04)

	return tobsnSample{
		albedo:    tobsnClampRGB(col),
		height:    tobsnClamp01(height),
		roughness: tobsnClamp(rough, 0.05, 0.96),
		cavity:    cavity,
	}
}

// tobsnSampleSnowflakeLayer evaluates a strictly periodic 3x3 neighborhood of radiating
// star-like cristobalite spherulite crystal clusters.
func tobsnSampleSnowflakeLayer(u, v float64, period int, spawnProb, maxRadius float64, seed uint64) (mask, fiber, core float64) {
	pf := float64(period)
	px := u * pf
	py := v * pf
	ix0 := int(math.Floor(px))
	iy0 := int(math.Floor(py))

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tobsnMod(ix0+dx, period)
			cy := tobsnMod(iy0+dy, period)
			h := tobsnHash2D(cx, cy, seed)
			if tobsnHashUnit(h^0x1234abcd) > spawnProb {
				continue
			}

			jx := 0.15 + 0.70*tobsnHashUnit(h^0x2345bcde)
			jy := 0.15 + 0.70*tobsnHashUnit(h^0x3456cdef)

			rx := px - (float64(ix0+dx) + jx)
			ry := py - (float64(iy0+dy) + jy)
			dist := math.Hypot(rx, ry)
			if dist > maxRadius*1.45 {
				continue
			}

			angle := math.Atan2(ry, rx)
			petals := float64(5 + int(h%4))        // 5..8 main radiating lobes
			needles := float64(13 + int((h>>4)%7)) // 13..19 fine needle rays
			phase1 := tobsnHashUnit(h^0x4567def0) * 2.0 * math.Pi
			phase2 := tobsnHashUnit(h^0x5678ef01) * 2.0 * math.Pi
			sizeScale := 0.60 + 0.55*tobsnHashUnit(h^0x6789f012)

			lobe := 1.0 + 0.24*math.Cos(petals*angle+phase1) + 0.14*math.Cos(needles*angle+phase2)
			radius := maxRadius * sizeScale * lobe
			if radius < 0.05 {
				radius = 0.05
			}

			normDist := dist / radius
			if normDist >= 1.15 {
				continue
			}

			// Radiating fibrous crystal needles inside the spherulite.
			ray := 0.5 + 0.5*math.Cos(needles*angle+phase2+dist*5.5)
			subRay := 0.5 + 0.5*math.Cos((needles*2.0+1.0)*angle-phase1)
			localFiber := 0.65*ray + 0.35*subRay

			// Soft feathery boundary that breaks into needle tips.
			edgeThreshold := 1.0 + 0.12*(localFiber-0.5)
			localMask := 1.0 - tobsnSmoothstep(edgeThreshold*0.58, edgeThreshold, normDist)
			localCore := 1.0 - tobsnSmoothstep(0.0, 0.38, normDist)

			if localMask > mask {
				mask = localMask
				fiber = localFiber
				core = localCore
			}
		}
	}
	return mask, fiber, core
}

// tobsnEvalMonolith synthesizes ancient carved polygonal obsidian masonry blocks with beveled
// mirror-black faces, purple-indigo iridescent edge sheen, carved glyph grooves, and deep recessed joints.
func tobsnEvalMonolith(u, v float64, opts tobsnOptions, pal tobsnTintSpec) tobsnSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	if rep < 1 {
		rep = 1
	}

	// Slight periodic warp so ancient carved edges have subtle organic chisel character.
	warpFreq := tobsnMaxInt(2, rep*2)
	wx := tobsnPeriodicFBM(u, v, warpFreq, warpFreq, 2, seed^0x243f6a88) - 0.5
	wy := tobsnPeriodicFBM(u, v, warpFreq, warpFreq, 2, seed^0x85a308d3) - 0.5
	warpAmt := 0.004 + 0.008*opts.Wear
	wu := tobsnWrap01(u + wx*warpAmt)
	wv := tobsnWrap01(v + wy*warpAmt)

	// Polygonal megalithic obsidian blocks via periodic Voronoi with controlled jitter.
	// Shift by half a cell so tile seams cross block interiors instead of straddling joints.
	halfCell := 0.5 / float64(rep)
	f1, f2, blockHash, dx, dy := tobsnPeriodicVoronoi(tobsnWrap01(wu+halfCell), tobsnWrap01(wv+halfCell), rep, rep, 0.58, seed^0x4d040117)
	edgeDist := math.Max(0, f2-f1)

	bh1 := tobsnHashUnit(blockHash ^ 0x13579bdf)
	bh2 := tobsnHashUnit(blockHash ^ 0x2468ace0)
	bh3 := tobsnHashUnit(blockHash ^ 0x369cf258)
	bh4 := tobsnHashUnit(blockHash ^ 0x48bf369c)

	jointW := 0.042
	bevelW := 0.085
	blockMask := tobsnSmoothstep(jointW*0.75, jointW*1.25, edgeDist)
	bevelRamp := tobsnSmoothstep(jointW*0.8, jointW+bevelW, edgeDist)
	// Crisp chamfered bevel zone where purple-indigo iridescent sheen catches grazing light.
	bevelBand := tobsnSmoothstep(jointW*0.85, jointW+bevelW*0.45, edgeDist) *
		(1.0 - tobsnSmoothstep(jointW+bevelW*0.55, jointW+bevelW*1.35, edgeDist))

	// Carved inset runic border channel on ~65% of monolith blocks.
	runeGroove := 0.0
	if bh4 > 0.35 {
		grooveCenter := jointW + bevelW + 0.065
		grooveDist := math.Abs(edgeDist - grooveCenter)
		runeGroove = 1.0 - tobsnSmoothstep(0.006, 0.022, grooveDist)
		// Interrupt the border groove cleanly in deterministic glyph segments using local angle.
		angle := math.Atan2(dy, dx)
		seg := 0.5 + 0.5*math.Sin(angle*6.0+bh1*6.28318)
		runeGroove *= tobsnSmoothstep(0.18, 0.38, seg)
	}

	// Surface micro-variation & subtle glassy polish bands.
	macroNoise := tobsnPeriodicFBM(u, v, tobsnMaxInt(4, rep*2), tobsnMaxInt(4, rep*2), 3, seed^0x13198a2e)
	microNoise := tobsnPeriodicFBM(u, v, tobsnMaxInt(8, rep*6), tobsnMaxInt(8, rep*6), 3, seed^0x03707344)

	// Per-block elevation and slight planar facet tilt.
	blockElev := 0.74 + (bh1-0.5)*0.12 + (bh2-0.5)*dx*0.08 + (bh3-0.5)*dy*0.08
	blockH := blockElev + (macroNoise-0.5)*0.03 + (microNoise-0.5)*0.015 - runeGroove*0.13

	// Edge chipping along block bevels driven by wear.
	chipMask := 0.0
	if opts.Wear > 0.001 {
		chipNoise := tobsnPeriodicFBM(u, v, tobsnMaxInt(8, rep*6), tobsnMaxInt(8, rep*6), 3, seed^0xa4093822)
		chipMask = bevelBand * tobsnSmoothstep(0.56-0.20*opts.Wear, 0.84, chipNoise) * opts.Wear
		blockH -= chipMask * 0.11
	}

	// Deep recessed ash/magma joint floor.
	jointH := 0.12 + (microNoise-0.5)*0.05
	height := tobsnLerp(jointH, blockH, bevelRamp)

	// Mirror-black carved obsidian face albedo.
	faceCol := tobsnMixRGB(pal.glassDark, pal.glassSheen, 0.18+0.34*bh2+0.20*macroNoise)
	// Purple-indigo iridescent sheen along beveled edges and carved runic groove rims.
	iridStrength := tobsnClamp01(bevelBand*0.82 + runeGroove*0.65)
	faceCol = tobsnMixRGB(faceCol, pal.iridescence, iridStrength*0.68)
	// Crisp specular highlight on outer bevel lip.
	faceCol = tobsnMixRGB(faceCol, pal.edgeGlint, bevelBand*0.24)
	// Slight ash dusting in carved grooves & chipped spots.
	ashCol := tobsnRGB{0.18, 0.17, 0.19}
	faceCol = tobsnMixRGB(faceCol, ashCol, tobsnClamp01((runeGroove*0.45+chipMask*0.75)*opts.Wear))

	// Deep recessed volcanic ash joints with subtle ember/magma mineral flecks in deepest seams.
	jointAsh := tobsnRGB{0.11, 0.10, 0.12}
	magmaNoise := tobsnPeriodicFBM(u, v, tobsnMaxInt(6, rep*4), tobsnMaxInt(6, rep*4), 3, seed^0x299f31d0)
	magmaFleck := tobsnSmoothstep(0.68, 0.92, magmaNoise) * (1.0 - blockMask)
	magmaCol := tobsnRGB{0.42, 0.13, 0.06}
	jointCol := tobsnMixRGB(tobsnScaleRGB(jointAsh, 0.85+0.30*microNoise), magmaCol, magmaFleck*0.55)

	col := tobsnMixRGB(jointCol, faceCol, blockMask)

	// Roughness: mirror-black polished faces, satin iridescent bevels, rough ash-packed joints.
	faceRough := 0.055 + 0.045*bh3 + 0.025*microNoise + 0.12*opts.Wear*microNoise
	faceRough = tobsnLerp(faceRough, 0.22+0.08*opts.Wear, bevelBand*0.7)
	faceRough = tobsnLerp(faceRough, 0.45+0.25*opts.Wear, tobsnClamp01(runeGroove*0.8+chipMask))
	jointRough := 0.82 + 0.12*microNoise
	rough := tobsnLerp(jointRough, faceRough, blockMask)

	cavity := tobsnClamp01((1.0-blockMask)*0.92 + runeGroove*0.58 + chipMask*0.35)

	return tobsnSample{
		albedo:    tobsnClampRGB(col),
		height:    tobsnClamp01(height),
		roughness: tobsnClamp(rough, 0.04, 0.96),
		cavity:    cavity,
	}
}

func tobsnComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tobsnMod(y, h)*w+tobsnMod(x, w)]
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := max(strength*(float64(w)/512.0), strength*0.5)
	scaleY := max(strength*(float64(h)/512.0), strength*0.5)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tl := sample(x-1, y-1)
			tc := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			bc := sample(x, y+1)
			br := sample(x+1, y+1)

			gx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			gy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -gx * scaleX
			ny := gy * scaleY // OpenGL +Y up convention
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tobsnToByte(nx*0.5 + 0.5),
				G: tobsnToByte(ny*0.5 + 0.5),
				B: tobsnToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tobsnComputeAO(heightBuf, cavityBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tobsnMod(y, h)*w+tobsnMod(x, w)]
	}

	// The horizon rings reach the same fraction of the tile along each axis.
	r1x, r1y := tobsnMaxInt(1, w/128), tobsnMaxInt(1, h/128)
	r2x, r2y := tobsnMaxInt(2, w/48), tobsnMaxInt(2, h/48)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1x, y+off[1]*r1y) - hc
				if dh1 > 0 {
					occ += math.Min(dh1*2.4, 0.45)
				}
				dh2 := sample(x+off[0]*r2x, y+off[1]*r2y) - hc
				if dh2 > 0 {
					occ += math.Min(dh2*1.6, 0.35)
				}
			}
			occ = occ / float64(len(offsets))
			ao := tobsnClamp01(1.0 - occ*0.75 - cavityBuf[idx]*0.42)
			img.SetGray(x, y, color.Gray{Y: tobsnToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tobsnComputeSeamDiff(img image.Image) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		r0, g0, b0, _ := img.At(b.Min.X, b.Min.Y+y).RGBA()
		r1, g1, b1, _ := img.At(b.Max.X-1, b.Min.Y+y).RGBA()
		sum += (math.Abs(float64(r0)-float64(r1)) +
			math.Abs(float64(g0)-float64(g1)) +
			math.Abs(float64(b0)-float64(b1))) / (3.0 * 65535.0)
		count++
	}
	for x := 0; x < w; x++ {
		r0, g0, b0, _ := img.At(b.Min.X+x, b.Min.Y).RGBA()
		r1, g1, b1, _ := img.At(b.Min.X+x, b.Max.Y-1).RGBA()
		sum += (math.Abs(float64(r0)-float64(r1)) +
			math.Abs(float64(g0)-float64(g1)) +
			math.Abs(float64(b0)-float64(b1))) / (3.0 * 65535.0)
		count++
	}
	return sum / float64(count)
}

func tobsnPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, bestDX, bestDY float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	xf := u * float64(px)
	yf := v * float64(py)
	ix := int(math.Floor(xf))
	iy := int(math.Floor(yf))

	f1 = 1e9
	f2 = 1e9
	halfJ := 0.5 * (1.0 - jitter)

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tobsnMod(ix+dx, px)
			cy := tobsnMod(iy+dy, py)
			h := tobsnHash2D(cx, cy, seed)
			ox := halfJ + jitter*tobsnHashUnit(h^0x9e3779b9)
			oy := halfJ + jitter*tobsnHashUnit(h^0x85ebca6b)

			rx := xf - (float64(ix+dx) + ox)
			ry := yf - (float64(iy+dy) + oy)
			d := math.Hypot(rx, ry)

			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
				bestDX = rx
				bestDY = ry
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash, bestDX, bestDY
}

func tobsnPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tobsnPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tobsnPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := tobsnMod(int(math.Floor(x)), px)
	y0 := tobsnMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	// Quintic C2 smoothstep for artifact-free derivatives.
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := tobsnHashUnit(tobsnHash2D(x0, y0, seed))
	n10 := tobsnHashUnit(tobsnHash2D(x1, y0, seed))
	n01 := tobsnHashUnit(tobsnHash2D(x0, y1, seed))
	n11 := tobsnHashUnit(tobsnHash2D(x1, y1, seed))

	nx0 := tobsnLerp(n00, n10, sx)
	nx1 := tobsnLerp(n01, n11, sx)
	return tobsnLerp(nx0, nx1, sy)
}

func tobsnHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b97f4a7c15) ^ (uint64(uint32(y)) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tobsnHashUnit(h uint64) float64 {
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tobsnWritePNG(path string, img image.Image) error {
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
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tobsnMixRGB(a, b tobsnRGB, t float64) tobsnRGB {
	t = tobsnClamp01(t)
	return tobsnRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tobsnScaleRGB(c tobsnRGB, s float64) tobsnRGB {
	return tobsnRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tobsnClampRGB(c tobsnRGB) tobsnRGB {
	return tobsnRGB{r: tobsnClamp01(c.r), g: tobsnClamp01(c.g), b: tobsnClamp01(c.b)}
}

func tobsnLuma(c tobsnRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tobsnLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tobsnSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tobsnClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tobsnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tobsnClamp01(v float64) float64 {
	return tobsnClamp(v, 0, 1)
}

func tobsnWrap01(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tobsnMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tobsnMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tobsnToByte(v float64) uint8 {
	v = tobsnClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tobsnRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
