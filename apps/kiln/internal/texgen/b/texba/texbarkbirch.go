package texba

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
	tbrkbDefaultSize   = 512
	tbrkbMinSize       = 16
	tbrkbMaxSize       = 4096
	tbrkbDefaultRepeat = 3
	tbrkbMinRepeat     = 1
	tbrkbMaxRepeat     = 32
	tbrkbDefaultWear   = 0.35
	tbrkbMinWear       = 0.0
	tbrkbMaxWear       = 1.0
	tbrkbDefaultSeed   = int64(42)

	tbrkbStylePaper   = "paper"
	tbrkbStylePeeling = "peeling"
	tbrkbStyleMature  = "mature"
)

var tbrkbValidStyles = []string{tbrkbStylePaper, tbrkbStylePeeling, tbrkbStyleMature}

var TexbarkbirchCommand = &clikit.Command{
	Name:    "texbarkbirch",
	Summary: "Synthesize seamless procedural white paper-birch, peeling silver-birch, mature fissured, chalk-white peeling, silver, and mossy boreal birch bark PBR texture maps",
	Define:  tbrkbDefine,
}

type tbrkbOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrkbReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbrkbResult struct {
	clikit.Result
	tbrkbReport
}

type tbrkbMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanHeight       float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tbrkbRGB struct {
	r, g, b float64
}

type tbrkbSample struct {
	col       tbrkbRGB
	height    float64
	roughness float64
	creviceAO float64
}

func tbrkbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo, normal, roughness, ao, height), or with the boreal birch styles an albedo PNG path with suffixed companions, a directory, or a prefix (required)")
	fs.StringVar(&styleStr, "style", tbrkbStylePaper, "birch bark `style` ("+strings.Join(tbrkbValidStyles, ", ")+"), or the boreal birch styles "+strings.Join(tbrchStyleNames, ", "))
	size := clikit.SizeVar(fs, tbrkbDefaultSize, tbrkbMinSize, tbrkbMaxSize)
	fs.IntVar(&repeat, "repeat", tbrkbDefaultRepeat, fmt.Sprintf("seamless pattern `repeat` count per tile (%d..%d; %d..%d, default %d, with the boreal birch styles)", tbrkbMinRepeat, tbrkbMaxRepeat, tbrchMinRepeat, tbrchMaxRepeat, tbrchDefaultRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for bark tint, or with the boreal birch styles a named tint ("+strings.Join(tbrchTintList, ", ")+"; default "+tbrchDefaultTint+")")
	fs.Float64Var(&wear, "wear", tbrkbDefaultWear, fmt.Sprintf("weathering, peel, and fissure `wear` intensity (%g..%g; the style's own default with the boreal birch styles)", tbrkbMinWear, tbrkbMaxWear))
	fs.Int64Var(&seed, "seed", tbrkbDefaultSeed, "deterministic integer `seed` for lenticels, scars, and bark variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex barkbirch takes no positional arguments, got %d", len(args))
		}
		key := strings.ToLower(strings.TrimSpace(styleStr))
		if birch, ok := tbrchStyleValues[key]; ok {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tbrchRun(a, set, birch, tbrkbArgs{style: key, out: outDir, size: size, repeat: repeat, tint: tintHex, wear: wear, seed: seed, asJSON: asJSON})
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex barkbirch requires -o <directory>")
		}
		style, err := tbrkbParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tbrkbMinRepeat || repeat > tbrkbMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbrkbMinRepeat, tbrkbMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tbrkbMinWear || wear > tbrkbMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tbrkbMinWear, tbrkbMaxWear, wear)
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tbrkbParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tbrkbOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		maps, err := tbrkbSynthesize(opts)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		roughPath := filepath.Join(outDir, "roughness.png")
		aoPath := filepath.Join(outDir, "ao.png")
		heightPath := filepath.Join(outDir, "height.png")

		outputs := []struct {
			path string
			img  image.Image
		}{
			{albedoPath, maps.albedo},
			{normalPath, maps.normal},
			{roughPath, maps.roughness},
			{aoPath, maps.ao},
			{heightPath, maps.height},
		}
		for _, item := range outputs {
			if err := tbrkbWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		rep := tbrkbReport{
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.meanLuminance,
			MeanRoughness:    maps.meanRoughness,
			MeanHeight:       maps.meanHeight,
			MeanAO:           maps.meanAO,
			SeamlessEdgeDiff: maps.seamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			rep.Size = opts.Width
		}

		doc := tbrkbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbarkbirch"},
			tbrkbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				outDir, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.meanLuminance, maps.meanRoughness, maps.meanAO, maps.seamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tbrkbArgs are the barkbirch flags the boreal birch styles read.
type tbrkbArgs struct {
	style, out, tint string
	size             *clikit.Size
	repeat           int
	wear             float64
	seed             int64
	asJSON           bool
}

func tbrkbPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tbrkbParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case tbrkbStylePaper, tbrkbStylePeeling, tbrkbStyleMature:
		return s, nil
	default:
		return "", fmt.Errorf("expected %s, or %s, got %q", strings.Join(tbrkbValidStyles, ", "), strings.Join(tbrchStyleNames, ", "), raw)
	}
}

func tbrkbParseHexColor(s string) (tbrkbRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tbrkbRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tbrkbRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tbrkbRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tbrkbWritePNG(path string, img image.Image) error {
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

func tbrkbSynthesize(opts tbrkbOptions) (*tbrkbMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintCol tbrkbRGB
	if opts.Tint != "" {
		c, err := tbrkbParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	var sumLuma, sumRough, sumHeight float64

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			samp := tbrkbEvalPixel(u, v, opts.Style, opts.Repeat, opts.Wear, hasTint, tintCol, seedBase)

			hVal := tbrkbClamp(samp.height, 0, 1)
			rVal := tbrkbClamp(samp.roughness, 0.05, 0.99)
			col := tbrkbRGB{
				r: tbrkbClamp(samp.col.r, 0, 1),
				g: tbrkbClamp(samp.col.g, 0, 1),
				b: tbrkbClamp(samp.col.b, 0, 1),
			}

			heightBuf[idx] = hVal
			creviceBuf[idx] = tbrkbClamp(samp.creviceAO, 0, 1)

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrkbToByte(col.r),
				G: tbrkbToByte(col.g),
				B: tbrkbToByte(col.b),
				A: 255,
			})

			rb := tbrkbToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			hb := tbrkbToByte(hVal)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			sumLuma += tbrkbLuminance(col)
			sumRough += rVal
			sumHeight += hVal
		}
	}

	normalStrength := 3.2
	switch opts.Style {
	case tbrkbStylePeeling:
		normalStrength = 4.6
	case tbrkbStyleMature:
		normalStrength = 6.2
	}

	normalImg := tbrkbBuildNormalMap(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tbrkbBuildAOMap(heightBuf, creviceBuf, w, h)

	invTotal := 1.0 / float64(total)
	return &tbrkbMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanHeight:       sumHeight * invTotal,
		meanAO:           meanAO,
		seamlessEdgeDiff: tbrkbSeamlessEdgeDiff(albedoImg),
	}, nil
}

func tbrkbEvalPixel(u, v float64, style string, repeat int, wear float64, hasTint bool, tintCol tbrkbRGB, seed uint64) tbrkbSample {
	switch style {
	case tbrkbStylePeeling:
		return tbrkbSamplePeeling(u, v, repeat, wear, hasTint, tintCol, seed)
	case tbrkbStyleMature:
		return tbrkbSampleMature(u, v, repeat, wear, hasTint, tintCol, seed)
	default:
		return tbrkbSamplePaper(u, v, repeat, wear, hasTint, tintCol, seed)
	}
}

// tbrkbSamplePaper synthesizes chalky creamy-white smooth birch bark with
// horizontal charcoal-brown lenticels, dark triangular branch-scar knots,
// and subtle papery micro-striations.
func tbrkbSamplePaper(u, v float64, repeat int, wear float64, hasTint bool, tintCol tbrkbRGB, seed uint64) tbrkbSample {
	// Horizontal papery grain and broad tonal variation.
	macro := tbrkbTileFBM(u, v, 2*repeat, 3*repeat, 4, seed^0x1101)
	horizBands := tbrkbTileFBM(u, v, 2*repeat, 14*repeat, 4, seed^0x1202)
	fineGrain := tbrkbTileFBM(u, v, 6*repeat, 36*repeat, 3, seed^0x1303)
	chalkMicro := tbrkbTileFBM(u, v, 18*repeat, 18*repeat, 3, seed^0x1404)

	// Smooth creamy-white birch palette.
	chalkWhite := tbrkbRGB{0.91, 0.89, 0.84}
	warmCream := tbrkbRGB{0.83, 0.78, 0.70}
	silverGray := tbrkbRGB{0.73, 0.73, 0.71}
	if hasTint {
		chalkWhite = tbrkbApplyTint(chalkWhite, tintCol, 0.72)
		warmCream = tbrkbApplyTint(warmCream, tintCol, 0.65)
		silverGray = tbrkbApplyTint(silverGray, tintCol, 0.55)
	}

	col := tbrkbLerpRGB(warmCream, chalkWhite, tbrkbSmoothstep(0.25, 0.78, macro*0.6+horizBands*0.4))
	col = tbrkbLerpRGB(col, silverGray, tbrkbSmoothstep(0.55, 0.92, chalkMicro)*0.24)
	// Subtle horizontal paper-ring striations.
	col = tbrkbScaleRGB(col, 0.95+0.09*fineGrain)

	height := 0.56 + (macro-0.5)*0.08 + (horizBands-0.5)*0.06 + (fineGrain-0.5)*0.04
	rough := 0.48 + (1.0-fineGrain)*0.08 + (chalkMicro-0.5)*0.06
	crevice := 0.0

	// Horizontal charcoal-brown lenticel dashes.
	lentMask, lentDepth := tbrkbLenticelField(u, v, repeat, seed^0x2101)
	lentCol := tbrkbRGB{0.19, 0.15, 0.12}
	lentEdgeCol := tbrkbRGB{0.44, 0.34, 0.25}
	if lentMask > 0.001 {
		edgeBand := tbrkbSmoothstep(0.05, 0.55, lentMask) * (1.0 - tbrkbSmoothstep(0.55, 0.95, lentMask))
		col = tbrkbLerpRGB(col, lentEdgeCol, edgeBand*0.55)
		col = tbrkbLerpRGB(col, lentCol, tbrkbSmoothstep(0.30, 0.85, lentMask)*0.92)
		height -= lentDepth * 0.14
		rough = tbrkbLerp(rough, 0.84, lentMask*0.85)
		crevice = math.Max(crevice, lentDepth*0.62)
	}

	// Dark triangular branch-scar knots (birch "eye" / chevron scars).
	scarCore, scarRidge := tbrkbBranchScarField(u, v, repeat, seed^0x2202)
	if scarRidge > 0.001 {
		ridgeCol := tbrkbRGB{0.34, 0.29, 0.25}
		col = tbrkbLerpRGB(col, ridgeCol, scarRidge*0.72)
		height += scarRidge * 0.11
		rough = tbrkbLerp(rough, 0.78, scarRidge*0.7)
	}
	if scarCore > 0.001 {
		coreCol := tbrkbRGB{0.10, 0.08, 0.07}
		col = tbrkbLerpRGB(col, coreCol, scarCore*0.95)
		height -= scarCore * 0.24
		rough = tbrkbLerp(rough, 0.92, scarCore*0.9)
		crevice = math.Max(crevice, scarCore*0.88)
	}

	// Weathering: subtle dusty moss/lichen mottling and darkened scuffing.
	if wear > 0.001 {
		weatherNoise := tbrkbTileFBM(u, v, 4*repeat, 4*repeat, 4, seed^0x2303)
		lichenMask := tbrkbSmoothstep(0.66-0.22*wear, 0.88-0.12*wear, weatherNoise) * wear
		lichenCol := tbrkbRGB{0.46, 0.50, 0.41}
		col = tbrkbLerpRGB(col, lichenCol, lichenMask*0.48)
		rough = tbrkbLerp(rough, 0.86, lichenMask*0.6)
		height += lichenMask * 0.025

		scuff := tbrkbSmoothstep(0.58-0.18*wear, 0.85, tbrkbTileFBM(u, v, 8*repeat, 20*repeat, 3, seed^0x2404)) * wear
		col = tbrkbScaleRGB(col, 1.0-0.18*scuff)
		rough = tbrkbLerp(rough, 0.76, scuff*0.45)
	}

	return tbrkbSample{col: col, height: height, roughness: rough, creviceAO: crevice}
}

// tbrkbSamplePeeling synthesizes curling exfoliating white outer paper-bark
// strips revealing warm cinnamon-orange and amber inner cambium bark with
// stepped curl shadows.
func tbrkbSamplePeeling(u, v float64, repeat int, wear float64, hasTint bool, tintCol tbrkbRGB, seed uint64) tbrkbSample {
	// Evaluate base paper birch for the outer intact bark layer.
	outer := tbrkbSamplePaper(u, v, repeat, wear*0.45, hasTint, tintCol, seed^0x3001)

	// Inner cambium bark (warm cinnamon-orange, copper-amber, fibrous horizontal striations).
	innerMacro := tbrkbTileFBM(u, v, 3*repeat, 8*repeat, 4, seed^0x3101)
	innerFibers := tbrkbTileFBM(u, v, 4*repeat, 28*repeat, 4, seed^0x3202)
	innerMicro := tbrkbTileFBM(u, v, 14*repeat, 42*repeat, 3, seed^0x3303)

	amberLight := tbrkbRGB{0.76, 0.44, 0.18}
	cinnamonMid := tbrkbRGB{0.58, 0.28, 0.11}
	cambiumDark := tbrkbRGB{0.34, 0.15, 0.07}
	if hasTint {
		amberLight = tbrkbApplyTint(amberLight, tintCol, 0.35)
		cinnamonMid = tbrkbApplyTint(cinnamonMid, tintCol, 0.30)
	}

	innerCol := tbrkbLerpRGB(cinnamonMid, amberLight, tbrkbSmoothstep(0.25, 0.78, innerMacro*0.55+innerFibers*0.45))
	innerCol = tbrkbLerpRGB(innerCol, cambiumDark, tbrkbSmoothstep(0.62, 0.92, 1.0-innerFibers)*0.55)
	innerCol = tbrkbScaleRGB(innerCol, 0.90+0.18*innerMicro)

	// Subtle dark inner lenticel scars on the exposed cambium.
	innerLent, innerLentDepth := tbrkbLenticelField(u, v, repeat, seed^0x3404)
	if innerLent > 0.001 {
		innerCol = tbrkbLerpRGB(innerCol, tbrkbRGB{0.18, 0.08, 0.04}, innerLent*0.65)
	}

	innerHeight := 0.26 + (innerMacro-0.5)*0.07 + (innerFibers-0.5)*0.06 - innerLentDepth*0.06
	innerRough := 0.68 + (1.0-innerFibers)*0.16 + wear*0.08

	// Compute horizontal peeling strip mask, lifted curl lip, and cast shadow underneath.
	exposedMask, curlLip, underShadow := tbrkbPeelStripField(u, v, repeat, wear, seed^0x3505)

	// Blend outer white paper layer and inner exposed cambium.
	col := tbrkbLerpRGB(outer.col, innerCol, exposedMask)
	height := tbrkbLerp(outer.height+0.12, innerHeight, exposedMask)
	rough := tbrkbLerp(outer.roughness, innerRough, exposedMask)
	crevice := tbrkbLerp(outer.creviceAO, innerLentDepth*0.35, exposedMask)

	// Curled papery edge lifts upward and catches warm tan underside tint.
	if curlLip > 0.001 {
		curlTint := tbrkbRGB{0.89, 0.79, 0.64}
		if hasTint {
			curlTint = tbrkbApplyTint(curlTint, tintCol, 0.45)
		}
		col = tbrkbLerpRGB(col, curlTint, curlLip*0.68)
		height += curlLip * 0.22
		rough = tbrkbLerp(rough, 0.56, curlLip*0.5)
	}

	// Stepped curl shadow tucked right underneath the peeling paper edge.
	if underShadow > 0.001 {
		col = tbrkbScaleRGB(col, 1.0-0.58*underShadow)
		height -= underShadow * 0.08
		rough = tbrkbLerp(rough, 0.90, underShadow*0.55)
		crevice = math.Max(crevice, underShadow*0.92)
	}

	return tbrkbSample{col: col, height: height, roughness: rough, creviceAO: crevice}
}

// tbrkbSampleMature synthesizes lower-trunk aged silver birch where white
// lenticel bark transitions into rugged blackened diamond-shaped vertical cork
// fissures with high roughness contrast.
func tbrkbSampleMature(u, v float64, repeat int, wear float64, hasTint bool, tintCol tbrkbRGB, seed uint64) tbrkbSample {
	// Remnant white paper birch plateaus.
	whiteBark := tbrkbSamplePaper(u, v, repeat, wear*0.5, hasTint, tintCol, seed^0x4001)

	// Anisotropic diamond-shaped vertical cork fissure network.
	fissureDepth, ridgeMask, plateID := tbrkbCorkFissureField(u, v, repeat, wear, seed^0x4101)

	cragNoise := tbrkbTileFBM(u, v, 4*repeat, 6*repeat, 4, seed^0x4202)
	corkGrain := tbrkbTileFBM(u, v, 8*repeat, 12*repeat, 3, seed^0x4303)
	macroPatch := tbrkbTileFBM(u, v, 2*repeat, 2*repeat, 4, seed^0x4404)

	// Darkened cork shoulder and deep blackened charcoal fissure interior.
	corkOuter := tbrkbRGB{0.26, 0.24, 0.22}
	corkMid := tbrkbRGB{0.15, 0.14, 0.13}
	fissureBlack := tbrkbRGB{0.055, 0.052, 0.050}
	if hasTint {
		corkOuter = tbrkbApplyTint(corkOuter, tintCol, 0.25)
	}

	// Determine how much of each diamond cork plate retains white birch bark vs weathered cork.
	plateKeep := tbrkbSmoothstep(0.28+0.28*wear, 0.72+0.15*wear, plateID*0.55+macroPatch*0.45)
	plateCol := tbrkbLerpRGB(corkOuter, whiteBark.col, plateKeep)
	plateCol = tbrkbScaleRGB(plateCol, 0.88+0.20*cragNoise)

	// Cork shoulders transition from remnant white plate into rugged dark charcoal cork.
	col := tbrkbLerpRGB(plateCol, corkMid, tbrkbSmoothstep(0.18, 0.65, fissureDepth)*0.88)
	col = tbrkbLerpRGB(col, fissureBlack, tbrkbSmoothstep(0.45, 0.92, fissureDepth)*0.96)
	col = tbrkbScaleRGB(col, 0.92+0.14*corkGrain)

	// Subtle weathered olive-gray moss in deep crevices when wear is elevated.
	if wear > 0.15 {
		mossNoise := tbrkbTileFBM(u, v, 6*repeat, 6*repeat, 4, seed^0x4505)
		mossMask := tbrkbSmoothstep(0.55, 0.85, mossNoise) * tbrkbSmoothstep(0.25, 0.75, fissureDepth) * wear * 0.45
		col = tbrkbLerpRGB(col, tbrkbRGB{0.24, 0.28, 0.18}, mossMask)
	}

	// High relief: raised cork plates vs deeply carved vertical fissures.
	plateH := tbrkbLerp(0.66, 0.82, plateKeep) + (cragNoise-0.5)*0.09 + (corkGrain-0.5)*0.04 + ridgeMask*0.08
	fissureFloor := 0.16 - 0.08*wear + (corkGrain-0.5)*0.03
	height := tbrkbLerp(plateH, fissureFloor, fissureDepth)

	// High roughness contrast: smoother remnant white plates (~0.56) vs very rough cork/fissures (~0.92).
	plateRough := tbrkbLerp(0.82, whiteBark.roughness+0.04, plateKeep)
	rough := tbrkbLerp(plateRough, 0.95, tbrkbSmoothstep(0.15, 0.75, fissureDepth))
	rough += (corkGrain - 0.5) * 0.05

	crevice := math.Max(whiteBark.creviceAO*(1.0-fissureDepth), tbrkbSmoothstep(0.20, 0.88, fissureDepth)*0.94)

	return tbrkbSample{col: col, height: height, roughness: rough, creviceAO: crevice}
}

// tbrkbLenticelField evaluates strictly periodic horizontal birch lenticel dashes
// using wrapped toroidal neighbor cells.
func tbrkbLenticelField(u, v float64, repeat int, seed uint64) (mask, depth float64) {
	// Two layers: primary long crisp dashes + secondary fine short dashes.
	layers := [2]struct {
		gx, gy     int
		halfLenMin float64
		halfLenMax float64
		halfHMin   float64
		halfHMax   float64
		density    float64
		salt       uint64
	}{
		{
			gx:         2 * repeat,
			gy:         10 * repeat,
			halfLenMin: 0.18,
			halfLenMax: 0.44,
			halfHMin:   0.045,
			halfHMax:   0.105,
			density:    0.72,
			salt:       0x101,
		},
		{
			gx:         4 * repeat,
			gy:         20 * repeat,
			halfLenMin: 0.14,
			halfLenMax: 0.36,
			halfHMin:   0.04,
			halfHMax:   0.085,
			density:    0.58,
			salt:       0x202,
		},
	}

	// Slight organic horizontal undulation (periodic).
	warpV := (tbrkbTileFBM(u, v, 2*repeat, 4*repeat, 2, seed^0x771) - 0.5) * (0.012 / float64(repeat))
	vw := v - math.Floor(v+warpV)
	if vw < 0 {
		vw += 1
	}

	for _, lyr := range layers {
		su := u * float64(lyr.gx)
		sv := vw * float64(lyr.gy)
		cu := int(math.Floor(su))
		cv := int(math.Floor(sv))

		for oy := -1; oy <= 1; oy++ {
			for ox := -1; ox <= 1; ox++ {
				nx := tbrkbWrapInt(cu+ox, lyr.gx)
				ny := tbrkbWrapInt(cv+oy, lyr.gy)
				h := tbrkbHash2D(nx, ny, seed^lyr.salt)
				if tbrkbHashFloat(h, 0) > lyr.density {
					continue
				}
				jx := 0.15 + 0.70*tbrkbHashFloat(h, 1)
				jy := 0.20 + 0.60*tbrkbHashFloat(h, 2)
				dx := (su - float64(cu+ox)) - jx
				dy := (sv - float64(cv+oy)) - jy

				halfLen := tbrkbLerp(lyr.halfLenMin, lyr.halfLenMax, tbrkbHashFloat(h, 3))
				halfH := tbrkbLerp(lyr.halfHMin, lyr.halfHMax, tbrkbHashFloat(h, 4))
				// Subtle tapered boat/dash shape: thicker in middle, pointed at tips.
				ax := math.Abs(dx) / halfLen
				if ax >= 1.0 {
					continue
				}
				taper := math.Sqrt(math.Max(0, 1.0-ax*ax))
				ay := math.Abs(dy) / (halfH * (0.28 + 0.72*taper))
				dist := math.Sqrt(ax*ax*0.35 + ay*ay)
				if dist >= 1.0 {
					continue
				}
				m := tbrkbSmoothstep(1.0, 0.22, dist)
				d := tbrkbSmoothstep(1.0, 0.10, dist) * (0.55 + 0.45*tbrkbHashFloat(h, 5))
				if m > mask {
					mask = m
				}
				if d > depth {
					depth = d
				}
			}
		}
	}
	return mask, depth
}

// tbrkbBranchScarField evaluates periodic dark triangular / chevron branch-scar
// knots typical of white paper birch trunks.
func tbrkbBranchScarField(u, v float64, repeat int, seed uint64) (core, ridge float64) {
	gx := repeat
	gy := 2 * repeat
	if gx < 1 {
		gx = 1
	}
	su := u * float64(gx)
	sv := v * float64(gy)
	cu := int(math.Floor(su))
	cv := int(math.Floor(sv))

	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			nx := tbrkbWrapInt(cu+ox, gx)
			ny := tbrkbWrapInt(cv+oy, gy)
			h := tbrkbHash2D(nx, ny, seed^0x511)
			if tbrkbHashFloat(h, 0) > 0.45 {
				continue
			}
			jx := 0.22 + 0.56*tbrkbHashFloat(h, 1)
			jy := 0.22 + 0.56*tbrkbHashFloat(h, 2)
			dx := (su - float64(cu+ox)) - jx
			dy := (sv - float64(cv+oy)) - jy

			scale := tbrkbLerp(0.10, 0.18, tbrkbHashFloat(h, 3))
			px := dx / (scale * 1.45)
			py := dy / scale

			// Upward-curving chevron brow ridge + dark triangular knot below.
			arch := 0.35 * px * px
			adjY := py - arch
			// Triangular / diamond knot envelope.
			triDist := math.Abs(px)*0.85 + math.Max(0, adjY)*1.35 + math.Max(0, -adjY)*2.2
			if triDist < 1.35 {
				c := tbrkbSmoothstep(0.72, 0.22, triDist)
				r := tbrkbSmoothstep(1.28, 0.72, triDist) * (1.0 - c*0.85)
				if c > core {
					core = c
				}
				if r > ridge {
					ridge = r
				}
			}
		}
	}
	return core, ridge
}

// tbrkbPeelStripField generates horizontal exfoliating birch-bark strips with
// organic torn boundaries, raised curled lips, and recessed cast shadows.
func tbrkbPeelStripField(u, v float64, repeat int, wear float64, seed uint64) (exposed, curlLip, underShadow float64) {
	// Horizontal peel bands modulated by periodic domain-warped fBM.
	warpU := (tbrkbTileFBM(u, v, 2*repeat, 3*repeat, 3, seed^0x611) - 0.5) * 0.12
	warpV := (tbrkbTileFBM(u, v, 3*repeat, 2*repeat, 3, seed^0x622) - 0.5) * 0.08

	uu := u + warpU - math.Floor(u+warpU)
	vv := v + warpV - math.Floor(v+warpV)

	stripField := tbrkbTileFBM(uu, vv, 2*repeat, 7*repeat, 4, seed^0x633)
	tearEdge := tbrkbTileFBM(uu, vv, 8*repeat, 16*repeat, 3, seed^0x644)
	combined := stripField*0.76 + tearEdge*0.24

	// Higher wear exposes more warm cinnamon-amber inner bark.
	thresh := tbrkbLerp(0.58, 0.34, wear)
	exposed = tbrkbSmoothstep(thresh-0.025, thresh+0.025, combined)

	// Raised curled paper lip sits just on the outer-bark side of the tear boundary.
	lipDist := thresh - combined
	if lipDist > 0 && lipDist < 0.11 {
		curlLip = math.Sin((lipDist / 0.11) * math.Pi)
	}

	// Cast shadow sits just inside the exposed inner-bark side of the tear boundary.
	shDist := combined - thresh
	if shDist > 0 && shDist < 0.085 {
		underShadow = (1.0 - shDist/0.085) * (1.0 - shDist/0.085)
	}

	return exposed, curlLip, underShadow
}

// tbrkbCorkFissureField generates vertically elongated diamond-shaped cork
// fissures characteristic of mature lower-trunk silver birch.
func tbrkbCorkFissureField(u, v float64, repeat int, wear float64, seed uint64) (fissureDepth, ridgeMask, plateID float64) {
	// Periodic domain warp for organic gnarled bark twist.
	wx := (tbrkbTileFBM(u, v, 2*repeat, 3*repeat, 3, seed^0x711) - 0.5) * (0.09 / float64(repeat))
	wy := (tbrkbTileFBM(u, v, 3*repeat, 2*repeat, 3, seed^0x722) - 0.5) * (0.06 / float64(repeat))

	uu := u + wx - math.Floor(u+wx)
	vv := v + wy - math.Floor(v+wy)

	// Vertically stretched cells (gx > gy) form diamond/rhomboid vertical fissures.
	gx1 := 3 * repeat
	gy1 := repeat
	f1a, f2a, id1 := tbrkbTileWorley(uu, vv, gx1, gy1, seed^0x733)
	edge1 := f2a - f1a

	// Secondary finer cracks branching off primary fissures.
	gx2 := 6 * repeat
	gy2 := 2 * repeat
	f1b, f2b, _ := tbrkbTileWorley(uu, vv, gx2, gy2, seed^0x744)
	edge2 := f2b - f1b

	width1 := tbrkbLerp(0.16, 0.30, wear)
	width2 := tbrkbLerp(0.08, 0.16, wear)

	cr1 := 1.0 - tbrkbSmoothstep(0.02, width1, edge1)
	cr2 := (1.0 - tbrkbSmoothstep(0.015, width2, edge2)) * 0.58

	fissureDepth = tbrkbClamp(math.Max(cr1, cr2)+0.18*cr1*cr2, 0, 1)
	// Raised cork ridges flank the primary fissure edges.
	ridgeMask = tbrkbSmoothstep(width1*0.6, width1*1.45, edge1) * (1.0 - tbrkbSmoothstep(width1*1.45, width1*2.4, edge1))
	plateID = id1
	return fissureDepth, ridgeMask, plateID
}

func tbrkbBuildNormalMap(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := tbrkbWrapInt(x, w)
		wy := tbrkbWrapInt(y, h)
		return heightBuf[wy*w+wx]
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// 3x3 Sobel kernel on periodic heightfield.
			tl := sample(x-1, y-1)
			t0 := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			b0 := sample(x, y+1)
			br := sample(x+1, y+1)

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*b0 + br) - (tl + 2*t0 + tr)

			nx := -dx * strength * 0.5
			ny := -dy * strength * 0.5
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrkbToByte(nx*0.5 + 0.5),
				G: tbrkbToByte(ny*0.5 + 0.5),
				B: tbrkbToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return normalImg
}

func tbrkbBuildAOMap(heightBuf, creviceBuf []float64, w, h int) (*image.NRGBA, float64) {
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := tbrkbWrapInt(x, w)
		wy := tbrkbWrapInt(y, h)
		return heightBuf[wy*w+wx]
	}

	r1 := 1
	r2 := min(w, h) / 64
	if r2 < 2 {
		r2 = 2
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := heightBuf[idx]

			// Local cavity occlusion from two wrapped rings.
			occ := 0.0
			for _, rad := range [2]int{r1, r2} {
				avg := 0.25 * (sample(x-rad, y) + sample(x+rad, y) + sample(x, y-rad) + sample(x, y+rad))
				if avg > h0 {
					occ += (avg - h0) * 1.85
				}
			}
			ao := 1.0 - tbrkbClamp(occ*0.55+creviceBuf[idx]*0.58, 0, 0.88)
			sumAO += ao
			b := tbrkbToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return aoImg, sumAO / float64(w*h)
}

func tbrkbSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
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

func tbrkbTileFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	var total, ampSum float64
	amp := 1.0
	fx, fy := freqX, freqY
	for i := 0; i < octaves; i++ {
		total += amp * tbrkbTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B9)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return total / ampSum
}

func tbrkbTileValueNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	su := u * float64(freqX)
	sv := v * float64(freqY)
	x0 := int(math.Floor(su))
	y0 := int(math.Floor(sv))
	fx := su - float64(x0)
	fy := sv - float64(y0)

	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tbrkbWrapInt(x0, freqX)
	ix1 := tbrkbWrapInt(x0+1, freqX)
	iy0 := tbrkbWrapInt(y0, freqY)
	iy1 := tbrkbWrapInt(y0+1, freqY)

	v00 := tbrkbHashFloat(tbrkbHash2D(ix0, iy0, seed), 0)
	v10 := tbrkbHashFloat(tbrkbHash2D(ix1, iy0, seed), 0)
	v01 := tbrkbHashFloat(tbrkbHash2D(ix0, iy1, seed), 0)
	v11 := tbrkbHashFloat(tbrkbHash2D(ix1, iy1, seed), 0)

	a := tbrkbLerp(v00, v10, ux)
	b := tbrkbLerp(v01, v11, ux)
	return tbrkbLerp(a, b, uy)
}

func tbrkbTileWorley(u, v float64, freqX, freqY int, seed uint64) (f1, f2, cellID float64) {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	su := u * float64(freqX)
	sv := v * float64(freqY)
	cx := int(math.Floor(su))
	cy := int(math.Floor(sv))

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			nx := tbrkbWrapInt(cx+ox, freqX)
			ny := tbrkbWrapInt(cy+oy, freqY)
			h := tbrkbHash2D(nx, ny, seed)
			px := float64(cx+ox) + 0.12 + 0.76*tbrkbHashFloat(h, 0)
			py := float64(cy+oy) + 0.12 + 0.76*tbrkbHashFloat(h, 1)
			dx := su - px
			dy := sv - py
			d := math.Sqrt(dx*dx + dy*dy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellID = tbrkbHashFloat(h, 2)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellID
}

func tbrkbHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9E3779B185EBCA87) ^ (uint64(uint32(y)) * 0xC2B2AE3D27D4EB4F)
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tbrkbHashFloat(h uint64, stream uint64) float64 {
	z := h + stream*0x9E3779B97F4A7C15
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	z ^= z >> 31
	return float64(z>>11) * (1.0 / (1 << 53))
}

func tbrkbWrapInt(v, period int) int {
	r := v % period
	if r < 0 {
		r += period
	}
	return r
}

func tbrkbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tbrkbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrkbSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tbrkbClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tbrkbLerpRGB(a, b tbrkbRGB, t float64) tbrkbRGB {
	return tbrkbRGB{
		r: tbrkbLerp(a.r, b.r, t),
		g: tbrkbLerp(a.g, b.g, t),
		b: tbrkbLerp(a.b, b.b, t),
	}
}

func tbrkbScaleRGB(c tbrkbRGB, s float64) tbrkbRGB {
	return tbrkbRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tbrkbApplyTint(base, tint tbrkbRGB, strength float64) tbrkbRGB {
	tinted := tbrkbRGB{
		r: tbrkbClamp(base.r*(0.35+0.95*tint.r), 0, 1),
		g: tbrkbClamp(base.g*(0.35+0.95*tint.g), 0, 1),
		b: tbrkbClamp(base.b*(0.35+0.95*tint.b), 0, 1),
	}
	return tbrkbLerpRGB(base, tinted, strength)
}

func tbrkbToByte(v float64) uint8 {
	return uint8(math.Round(tbrkbClamp(v, 0, 1) * 255.0))
}

func tbrkbLuminance(c tbrkbRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}
