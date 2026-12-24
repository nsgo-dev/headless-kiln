package texsi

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
	tslvpDefaultSize   = 512
	tslvpMinSize       = 16
	tslvpMaxSize       = 4096
	tslvpDefaultRepeat = 3
	tslvpMinRepeat     = 1
	tslvpMaxRepeat     = 16
	tslvpDefaultWear   = 0.25
	tslvpMinWear       = 0.0
	tslvpMaxWear       = 1.0
	tslvpDefaultSeed   = int64(42)

	tslvpStyleSterling  = "sterling"
	tslvpStyleEngraved  = "engraved"
	tslvpStyleTarnished = "tarnished"
)

var tslvpStyles = []string{
	tslvpStyleSterling,
	tslvpStyleEngraved,
	tslvpStyleTarnished,
}

var TexsilverplateCommand = &clikit.Command{
	Name:    "texsilverplate",
	Summary: "Synthesize seamless procedural mirror-polished sterling silver, ornate chased Baroque silverware engraving, and tarnished antique pewter-silver armor plate PBR texture sets",
	Define:  tslvpDefine,
}

type tslvpOptions struct {
	OutDir  string
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tslvpRGB
	Wear    float64
	Seed    int64
}

type tslvpReport struct {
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
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tslvpResult struct {
	clikit.Result
	tslvpReport
}

type tslvpRGB struct {
	r, g, b float64
}

type tslvpSample struct {
	albedo    tslvpRGB
	height    float64
	roughness float64
	crevice   float64
}

type tslvpMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	seamlessEdgeDiff float64
}

type tslvpScratch struct {
	cx, cy float64
	cosA   float64
	sinA   float64
	halfL  float64
	width  float64
	curve  float64
	depth  float64
}

func tslvpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required)")
	fs.StringVar(&styleStr, "style", tslvpStyleSterling, "silver plate `style` ("+strings.Join(tslvpStyles, ", ")+")")
	size := clikit.SizeVar(fs, tslvpDefaultSize, tslvpMinSize, tslvpMaxSize)
	fs.IntVar(&repeat, "repeat", tslvpDefaultRepeat, fmt.Sprintf("integer periodic motif `repeat` across the tile (%d..%d)", tslvpMinRepeat, tslvpMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` or #RGB hex color override for the silver alloy")
	fs.Float64Var(&wear, "wear", tslvpDefaultWear, fmt.Sprintf("surface handling smudge, patina, and scratch `wear` (%g..%g)", tslvpMinWear, tslvpMaxWear))
	fs.Int64Var(&seed, "seed", tslvpDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex silverplate takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex silverplate requires -o <directory>")
		}

		style, err := tslvpParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tslvpMinRepeat || repeat > tslvpMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tslvpMinRepeat, tslvpMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tslvpMinWear || wear > tslvpMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tslvpMinWear, tslvpMaxWear, wear)
		}

		var tintNorm string
		var tintRGB tslvpRGB
		hasTint := false
		if strings.TrimSpace(tintStr) != "" {
			var parseErr error
			tintRGB, tintNorm, parseErr = tslvpParseHexColor(tintStr)
			if parseErr != nil {
				return clikit.Usagef("-tint: %v", parseErr)
			}
			hasTint = true
		}

		opts := tslvpOptions{
			OutDir:  outDir,
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tintNorm,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tslvpGenerateDir(opts)
		if err != nil {
			return err
		}

		doc := tslvpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texsilverplate"},
			tslvpReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tslvpParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case tslvpStyleSterling:
		return tslvpStyleSterling, nil
	case tslvpStyleEngraved:
		return tslvpStyleEngraved, nil
	case tslvpStyleTarnished:
		return tslvpStyleTarnished, nil
	default:
		return "", fmt.Errorf("unknown style %q (want %s)", s, strings.Join(tslvpStyles, ", "))
	}
}

func tslvpParseHexColor(s string) (tslvpRGB, string, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tslvpRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tslvpRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tslvpRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(raw), nil
}

func tslvpGenerateDir(opts tslvpOptions) (tslvpReport, error) {
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tslvpReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	maps := tslvpSynthesize(opts)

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
		if err := tslvpWritePNG(f.path, f.img); err != nil {
			return tslvpReport{}, err
		}
	}

	report := tslvpReport{
		OutDir:           opts.OutDir,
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
		MeanLuminance:    tslvpRound4(maps.meanLuminance),
		MeanRoughness:    tslvpRound4(maps.meanRoughness),
		MeanAO:           tslvpRound4(maps.meanAO),
		MeanHeight:       tslvpRound4(maps.meanHeight),
		SeamlessEdgeDiff: tslvpRound4(maps.seamlessEdgeDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tslvpBuildScratches(opts tslvpOptions) []tslvpScratch {
	var count int
	switch opts.Style {
	case tslvpStyleTarnished:
		count = 14 + int(math.Round(opts.Wear*22))
	case tslvpStyleEngraved:
		count = 4 + int(math.Round(opts.Wear*10))
	default:
		count = 3 + int(math.Round(opts.Wear*10))
	}
	scratches := make([]tslvpScratch, count)
	for i := 0; i < count; i++ {
		h0 := tslvpHash1D(int64(i)*7+1, opts.Seed+5113)
		h1 := tslvpHash1D(int64(i)*7+2, opts.Seed+5113)
		h2 := tslvpHash1D(int64(i)*7+3, opts.Seed+5113)
		h3 := tslvpHash1D(int64(i)*7+4, opts.Seed+5113)
		h4 := tslvpHash1D(int64(i)*7+5, opts.Seed+5113)
		h5 := tslvpHash1D(int64(i)*7+6, opts.Seed+5113)

		angle := h2 * math.Pi
		var halfL, width, depth float64
		if opts.Style == tslvpStyleTarnished {
			// Sword-scratch scars: longer, deeper diagonal gouges mixed with shorter nicks.
			if i%3 == 0 {
				halfL = 0.09 + h3*0.14
				width = 0.0028 + h4*0.0032
				depth = 0.65 + h5*0.35
			} else {
				halfL = 0.03 + h3*0.07
				width = 0.0014 + h4*0.0020
				depth = 0.35 + h5*0.35
			}
		} else {
			// Whisper-fine handling micro-scratches.
			halfL = 0.025 + h3*0.065
			width = 0.0009 + h4*0.0011
			depth = 0.20 + h5*0.30
		}

		scratches[i] = tslvpScratch{
			cx:    h0,
			cy:    h1,
			cosA:  math.Cos(angle),
			sinA:  math.Sin(angle),
			halfL: halfL,
			width: width,
			curve: (h5 - 0.5) * 0.22,
			depth: depth,
		}
	}
	return scratches
}

func tslvpSynthesize(opts tslvpOptions) tslvpMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoBuf := make([]tslvpRGB, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	scratches := tslvpBuildScratches(opts)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	var sumHeight, sumRough float64

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := tslvpEvalPixel(u, v, opts, scratches)
			idx := row + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			creviceBuf[idx] = s.crevice
			sumHeight += s.height
			sumRough += s.roughness
		}
	}

	// Derive seamless toroidal cavity ambient occlusion from heightfield and crevices.
	aoBuf := make([]float64, total)
	var sumAO float64
	aoStrength := 2.4
	creviceWeight := 0.38
	if opts.Style == tslvpStyleSterling {
		aoStrength = 1.4
		creviceWeight = 0.14
	} else if opts.Style == tslvpStyleEngraved {
		aoStrength = 3.2
		creviceWeight = 0.52
	}

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w

			hc := heightBuf[row+x]
			avg1 := 0.25 * (heightBuf[row+xm] + heightBuf[row+xp] + heightBuf[ym*w+x] + heightBuf[yp*w+x])
			avg2 := 0.25 * (heightBuf[row+xm2] + heightBuf[row+xp2] + heightBuf[ym2*w+x] + heightBuf[yp2*w+x])
			cavity := math.Max(0, (0.6*avg1+0.4*avg2)-hc)
			ao := tslvpClamp01(1.0 - cavity*aoStrength - creviceBuf[row+x]*creviceWeight)
			aoBuf[row+x] = ao
			sumAO += ao
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	baseNormalStr := 1.6
	switch opts.Style {
	case tslvpStyleSterling:
		baseNormalStr = 0.95
	case tslvpStyleEngraved:
		baseNormalStr = 3.4
	case tslvpStyleTarnished:
		baseNormalStr = 2.6
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	normalStrX := tslvpClamp(baseNormalStr*(float64(w)/256.0), 0.75, 10.0)
	normalStrY := tslvpClamp(baseNormalStr*(float64(h)/256.0), 0.75, 10.0)

	var sumLuma float64
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		row := y * w
		rowOff := y * albedoImg.Stride
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := row + x
			o := rowOff + x*4

			c := albedoBuf[idx]
			r8 := tslvpQuantizeU8(c.r)
			g8 := tslvpQuantizeU8(c.g)
			b8 := tslvpQuantizeU8(c.b)
			albedoImg.Pix[o+0] = r8
			albedoImg.Pix[o+1] = g8
			albedoImg.Pix[o+2] = b8
			albedoImg.Pix[o+3] = 255

			sumLuma += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0

			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[row+xm]
			mr := heightBuf[row+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normalStrX
			ny := -dy * normalStrY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			normalImg.Pix[o+0] = tslvpQuantizeU8(nx*invLen*0.5 + 0.5)
			normalImg.Pix[o+1] = tslvpQuantizeU8(ny*invLen*0.5 + 0.5)
			normalImg.Pix[o+2] = tslvpQuantizeU8(nz*invLen*0.5 + 0.5)
			normalImg.Pix[o+3] = 255

			rv := tslvpQuantizeU8(roughBuf[idx])
			roughImg.Pix[o+0] = rv
			roughImg.Pix[o+1] = rv
			roughImg.Pix[o+2] = rv
			roughImg.Pix[o+3] = 255

			av := tslvpQuantizeU8(aoBuf[idx])
			aoImg.Pix[o+0] = av
			aoImg.Pix[o+1] = av
			aoImg.Pix[o+2] = av
			aoImg.Pix[o+3] = 255

			hv := tslvpQuantizeU8(heightBuf[idx])
			heightImg.Pix[o+0] = hv
			heightImg.Pix[o+1] = hv
			heightImg.Pix[o+2] = hv
			heightImg.Pix[o+3] = 255
		}
	}

	invTotal := 1.0 / float64(total)
	return tslvpMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanAO:           sumAO * invTotal,
		meanHeight:       sumHeight * invTotal,
		seamlessEdgeDiff: tslvpSeamlessEdgeDiff(albedoImg),
	}
}

// tslvpEvalPixel evaluates a seamless toroidal silver-plate PBR sample at UV (u, v) in [0, 1).
func tslvpEvalPixel(u, v float64, opts tslvpOptions, scratches []tslvpScratch) tslvpSample {
	u = tslvpWrap01(u)
	v = tslvpWrap01(v)

	var s tslvpSample
	switch opts.Style {
	case tslvpStyleEngraved:
		s = tslvpEvalEngraved(u, v, opts, scratches)
	case tslvpStyleTarnished:
		s = tslvpEvalTarnished(u, v, opts, scratches)
	default:
		s = tslvpEvalSterling(u, v, opts, scratches)
	}

	if opts.HasTint {
		s.albedo = tslvpApplyTint(s.albedo, opts.TintRGB, s.crevice)
	}
	return s
}

// tslvpEvalSterling synthesizes mirror-polished cool-white sterling silver sheet
// with whisper-fine circular buffing swirl hairlines and subtle micro-handling smudges.
func tslvpEvalSterling(u, v float64, opts tslvpOptions, scratches []tslvpScratch) tslvpSample {
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	// Broad subtle sheet-rolling micro-undulation.
	sheetWave := tslvpFBM(u, v, rep*2, 3, seed+101) - 0.5

	// Circular buffing-wheel swirl hairlines.
	swirlCells := rep * 2
	if swirlCells < 2 {
		swirlCells = 2
	}
	swirl, swirlAniso := tslvpBuffingSwirls(u, v, swirlCells, seed+307)

	// Subtle micro-handling smudges (low-frequency oily film clouds).
	smudgeBase := tslvpFBM(u, v, rep+1, 4, seed+509)
	smudgeDetail := tslvpFBM(u, v, rep*3+1, 3, seed+701)
	smudgeRaw := 0.68*smudgeBase + 0.32*smudgeDetail
	smudge := tslvpSmoothstep(0.56-0.18*wear, 0.80-0.10*wear, smudgeRaw) * (0.30 + 0.70*wear)

	// Whisper-fine handling micro-scratches.
	scDepth, scRidge := tslvpEvalScratches(u, v, scratches)
	scFactor := scDepth * (0.20 + 0.80*wear)

	// High-frequency metallic grain shimmer.
	microGrain := tslvpValueNoise(u, v, rep*16, rep*16, seed+919) - 0.5

	height := 0.72 +
		sheetWave*0.045 +
		swirl*0.022 +
		microGrain*0.008 -
		scFactor*0.09 +
		scRidge*0.02*wear
	height = tslvpClamp01(height)

	// Cool-white sterling silver base with subtle buffing luster variation.
	brightSilver := tslvpRGB{0.945, 0.955, 0.972}
	coolSilver := tslvpRGB{0.895, 0.910, 0.935}
	smudgeSilver := tslvpRGB{0.785, 0.790, 0.805}
	scratchDark := tslvpRGB{0.640, 0.655, 0.680}

	albedo := tslvpMixRGB(coolSilver, brightSilver, tslvpClamp01(0.55+swirlAniso*0.35+sheetWave*0.3))
	albedo = tslvpMixRGB(albedo, smudgeSilver, smudge*0.55)
	albedo = tslvpMixRGB(albedo, scratchDark, tslvpClamp01(scFactor*0.75))

	// Ultra-low mirror roughness raised gently by buffing hairlines, smudges, and micro-scratches.
	roughness := 0.065 +
		math.Abs(swirl)*0.038 +
		smudge*0.165 +
		scFactor*0.18 +
		wear*0.045 +
		microGrain*0.012
	roughness = tslvpClamp(roughness, 0.04, 0.55)

	crevice := tslvpClamp01(scFactor*0.65 + smudge*0.08)

	return tslvpSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		crevice:   crevice,
	}
}

// tslvpEvalEngraved synthesizes ornate Victorian/Baroque chased silver plate with
// recessed symmetrical acanthus scrollwork, floral filigree grooves, and deep sulfide patina.
func tslvpEvalEngraved(u, v float64, opts tslvpOptions, scratches []tslvpScratch) tslvpSample {
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	// Subtle hand-chased organic wobble (strictly periodic).
	wobbleX := (tslvpFBM(u, v, rep*2, 3, seed+131) - 0.5) * 0.008
	wobbleY := (tslvpFBM(u, v, rep*2, 3, seed+257) - 0.5) * 0.008

	// Periodic local tile coordinates in [-0.5, 0.5].
	lu := tslvpWrap01(u*float64(rep) + wobbleX)
	lv := tslvpWrap01(v*float64(rep) + wobbleY)
	cx := lu - 0.5
	cy := lv - 0.5

	// 4-fold mirror symmetry guarantees seamless periodic tile joins.
	ax := math.Abs(cx)
	ay := math.Abs(cy)

	// 1. Central Baroque floral rosette medallion.
	rCenter := math.Hypot(cx, cy)
	theta := math.Atan2(cy, cx)
	petalLobe := 0.215 + 0.042*math.Cos(8.0*theta) + 0.016*math.Cos(16.0*theta)
	rosetteFill := 1.0 - tslvpSmoothstep(petalLobe-0.025, petalLobe+0.012, rCenter)
	rosetteRing := 1.0 - tslvpSmoothstep(0.010, 0.026, math.Abs(rCenter-petalLobe))
	innerBoss := 1.0 - tslvpSmoothstep(0.055, 0.085, rCenter)
	innerGroove := 1.0 - tslvpSmoothstep(0.008, 0.020, math.Abs(rCenter-0.095))
	petalVeins := (1.0 - tslvpSmoothstep(0.08, 0.22, math.Abs(math.Sin(4.0*theta)))) *
		tslvpSmoothstep(0.085, 0.11, rCenter) * (1.0 - tslvpSmoothstep(petalLobe-0.04, petalLobe, rCenter))

	// 2. Corner quatrefoil medallions centered at tile corners (ax=0.5, ay=0.5) for interlocking repeat.
	dxCorner := 0.5 - ax
	dyCorner := 0.5 - ay
	rCorner := math.Hypot(dxCorner, dyCorner)
	thetaCorner := math.Atan2(dyCorner, dxCorner)
	cornerLobe := 0.165 + 0.032*math.Cos(4.0*thetaCorner) + 0.012*math.Cos(8.0*thetaCorner)
	cornerFill := 1.0 - tslvpSmoothstep(cornerLobe-0.022, cornerLobe+0.010, rCorner)
	cornerBoss := 1.0 - tslvpSmoothstep(0.042, 0.068, rCorner)
	cornerRing := 1.0 - tslvpSmoothstep(0.009, 0.022, math.Abs(rCorner-cornerLobe))

	// 3. Symmetrical S-scroll acanthus tendrils arching between center medallion and borders.
	// Fold across diagonal for 8-fold ornate symmetry.
	px, py := ax, ay
	if py > px {
		px, py = py, px
	}
	// Primary sweeping acanthus stem curve: y = 0.095*sin(pi*(x-0.16)/0.34) + 0.055*(x-0.16)
	tStem := tslvpClamp01((px - 0.15) / 0.35)
	stemY := 0.095*math.Sin(math.Pi*tStem) + 0.075*tStem
	dStem := math.Abs(py - stemY)
	stemWidth := 0.022 + 0.012*math.Sin(math.Pi*tStem)
	acanthusStem := (1.0 - tslvpSmoothstep(stemWidth*0.55, stemWidth*1.25, dStem)) *
		tslvpSmoothstep(0.13, 0.18, px) * (1.0 - tslvpSmoothstep(0.47, 0.50, px))

	// Curled volute scroll flourish branching from the stem.
	vx := px - 0.33
	vy := py - 0.155
	vr := math.Hypot(vx, vy)
	vAng := math.Atan2(vy, vx)
	// Archimedean spiral lobe for Baroque scroll curl.
	spiralPhase := math.Mod(vAng+math.Pi, 2.0*math.Pi)
	spiralTarget := 0.038 + 0.042*(spiralPhase/(2.0*math.Pi))
	dVolute := math.Abs(vr - spiralTarget)
	volute := (1.0 - tslvpSmoothstep(0.010, 0.024, dVolute)) * (1.0 - tslvpSmoothstep(0.095, 0.125, vr))

	// Filigree beaded border frame straddling tile edges (ax == 0.5 or ay == 0.5) symmetrically.
	dEdge := math.Min(0.5-ax, 0.5-ay)
	borderBead := 0.5 + 0.5*math.Cos((ax+ay)*2.0*math.Pi*4.0)
	borderBand := (1.0 - tslvpSmoothstep(0.036, 0.072, dEdge)) * (0.86 + 0.14*borderBead)

	// Combine raised chased silver relief motifs.
	raisedRelief := math.Max(rosetteFill*0.82+innerBoss*0.18, cornerFill*0.80+cornerBoss*0.20)
	raisedRelief = math.Max(raisedRelief, acanthusStem*0.92)
	raisedRelief = math.Max(raisedRelief, volute*0.88)
	raisedRelief = math.Max(raisedRelief, borderBand*0.85)
	raisedRelief = tslvpClamp01(raisedRelief)

	// Engraved chisel grooves carving fine channels into the medallions and borders.
	engravedGroove := math.Max(rosetteRing*0.75, cornerRing*0.70)
	engravedGroove = math.Max(engravedGroove, innerGroove*0.85)
	engravedGroove = math.Max(engravedGroove, petalVeins*0.65)
	engravedGroove = tslvpClamp01(engravedGroove)

	// Chased stippled "matting" texture in recessed pockets.
	stipple := tslvpValueNoise(u, v, rep*24, rep*24, seed+419)
	fineGrain := tslvpFBM(u, v, rep*6, 3, seed+613) - 0.5

	// Circular polish lines on raised silver crests.
	swirl, _ := tslvpBuffingSwirls(u, v, rep*2, seed+823)
	scDepth, _ := tslvpEvalScratches(u, v, scratches)

	// Compute heightfield: raised gleaming scrollwork (~0.68..0.92), deep chased pockets (~0.16..0.32).
	pocketBase := 0.22 + stipple*0.075 + fineGrain*0.03
	scrollTop := 0.72 + raisedRelief*0.18 + swirl*0.012 - engravedGroove*0.36
	height := tslvpMix(pocketBase, scrollTop, raisedRelief)
	height -= scDepth * 0.07 * (0.25 + 0.75*wear)
	height = tslvpClamp01(height)

	// Sulfide patina gathers deeply in recessed pockets and engraved grooves.
	patinaNoise := tslvpFBM(u, v, rep*3, 4, seed+997)
	recessMask := tslvpClamp01((1.0 - raisedRelief) + engravedGroove*0.85)
	patina := tslvpClamp01(recessMask*(0.72+0.28*wear) + (patinaNoise-0.45)*0.22*wear)

	// High-contrast chased silverware palette.
	gleamSilver := tslvpRGB{0.935, 0.945, 0.965}
	burnishedSilver := tslvpRGB{0.820, 0.832, 0.858}
	sulfideDark := tslvpRGB{0.135, 0.138, 0.162}
	patinaMid := tslvpRGB{0.310, 0.305, 0.345}

	raisedColor := tslvpMixRGB(burnishedSilver, gleamSilver, tslvpClamp01(0.55+raisedRelief*0.35+swirl*0.20))
	recessColor := tslvpMixRGB(patinaMid, sulfideDark, tslvpClamp01(0.55+0.45*patina+stipple*0.15))

	albedo := tslvpMixRGB(raisedColor, recessColor, patina)
	albedo = tslvpMixRGB(albedo, tslvpRGB{0.45, 0.46, 0.50}, tslvpClamp01(scDepth*0.55*wear))

	// Gleaming low-roughness raised scrollwork vs matte sulfide-oxidized grooves.
	roughness := tslvpMix(0.11+math.Abs(swirl)*0.03+wear*0.06, 0.62+stipple*0.14+wear*0.10, patina)
	roughness += scDepth * 0.15 * wear
	roughness = tslvpClamp(roughness, 0.08, 0.88)

	crevice := tslvpClamp01(recessMask*0.85 + engravedGroove*0.45)

	return tslvpSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		crevice:   crevice,
	}
}

// tslvpEvalTarnished synthesizes aged knightly silver-pewter armor plate with
// hammered dings, sword-scratch scars, smoky grey-purple sulfide tarnish clouds,
// and worn bright metal crests.
func tslvpEvalTarnished(u, v float64, opts tslvpOptions, scratches []tslvpScratch) tslvpSample {
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	// Two scales of hammered armor peen dings via periodic Worley cellular distance.
	cellsPrimary := rep * 2
	if cellsPrimary < 2 {
		cellsPrimary = 2
	}
	f1a, f2a, cellValA := tslvpWorley(u, v, cellsPrimary, seed+211)
	f1b, f2b, _ := tslvpWorley(u, v, cellsPrimary*2, seed+433)

	// Concave hammer bowl inside each ding, subtle raised ridge at cell boundary.
	bowlA := 1.0 - tslvpSmoothstep(0.06, 0.72, f1a)
	crestA := 1.0 - tslvpSmoothstep(0.0, 0.22, f2a-f1a)
	bowlB := 1.0 - tslvpSmoothstep(0.08, 0.65, f1b)
	crestB := 1.0 - tslvpSmoothstep(0.0, 0.20, f2b-f1b)

	hammerBowl := 0.72*bowlA + 0.28*bowlB
	hammerCrest := tslvpClamp01(0.75*crestA + 0.25*crestB)

	// Broad armor plate warpage and forging micro-pitting.
	plateWarp := tslvpFBM(u, v, rep, 3, seed+607) - 0.5
	forgingGrain := tslvpFBM(u, v, rep*4, 4, seed+811) - 0.5

	// Sword-scratch scars: deep gouges with bright exposed metal burrs along the rim.
	scDepth, scRidge := tslvpEvalScratches(u, v, scratches)
	scScale := 0.45 + 0.55*wear

	// Heightfield: recessed hammer bowls and sword gouges vs raised bright crests.
	height := 0.56 +
		plateWarp*0.10 +
		hammerCrest*0.16 -
		hammerBowl*0.20 +
		(cellValA-0.5)*0.05 +
		forgingGrain*0.04 -
		scDepth*0.24*scScale +
		scRidge*0.06*scScale
	height = tslvpClamp01(height)

	// Smoky grey-purple sulfide tarnish clouds concentrated in recesses and bowls.
	cloudA := tslvpFBM(u, v, rep+1, 4, seed+1013)
	cloudB := tslvpRidgedFBM(u, v, rep*2+1, 4, seed+1223)
	recessFactor := tslvpClamp01(hammerBowl*0.65 + (0.58-height)*1.15)
	tarnishRaw := 0.45*cloudA + 0.25*cloudB + 0.48*recessFactor - hammerCrest*0.35
	tarnish := tslvpSmoothstep(0.32-0.20*wear, 0.78-0.14*wear, tarnishRaw)
	tarnish = tslvpClamp01(tarnish*(0.55+0.45*wear) + scDepth*0.30*scScale)

	// Worn bright metal crests rubbed clean by armor contact, plus fresh scratch burrs.
	brightCrest := tslvpClamp01(hammerCrest*(0.70+0.30*(1.0-tarnish)) + scRidge*0.75*scScale)

	// Knightly silver-pewter & smoky grey-purple sulfide palette.
	pewterBase := tslvpRGB{0.585, 0.595, 0.625}
	brightWorn := tslvpRGB{0.815, 0.830, 0.860}
	smokyTarnish := tslvpRGB{0.265, 0.250, 0.295}
	deepSulfide := tslvpRGB{0.155, 0.142, 0.178}
	gougeInterior := tslvpRGB{0.195, 0.190, 0.215}

	tarnishColor := tslvpMixRGB(smokyTarnish, deepSulfide, tslvpClamp01(cloudB*0.65+recessFactor*0.45))
	albedo := tslvpMixRGB(pewterBase, tarnishColor, tarnish)
	albedo = tslvpMixRGB(albedo, brightWorn, brightCrest*0.75)
	albedo = tslvpMixRGB(albedo, gougeInterior, tslvpClamp01(scDepth*0.75*scScale))

	// Roughness: worn crests stay semi-polished (~0.20), smoky tarnish clouds are dull (~0.62..0.78).
	roughness := 0.26 +
		tarnish*0.42 -
		brightCrest*0.10 +
		scDepth*0.20*scScale +
		forgingGrain*0.06 +
		wear*0.08
	roughness = tslvpClamp(roughness, 0.15, 0.88)

	crevice := tslvpClamp01(hammerBowl*0.42 + scDepth*0.85*scScale + tarnish*0.25)

	return tslvpSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		crevice:   crevice,
	}
}

func tslvpApplyTint(base, tint tslvpRGB, crevice float64) tslvpRGB {
	// Preserve silver luminance modulation while shifting chromatic hue toward tint,
	// keeping deep crevices/patina darker for realistic metallic contrast.
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tinted := tslvpRGB{
		r: tslvpClamp01(luma * (0.25 + 0.95*tint.r)),
		g: tslvpClamp01(luma * (0.25 + 0.95*tint.g)),
		b: tslvpClamp01(luma * (0.25 + 0.95*tint.b)),
	}
	strength := 0.82 * (1.0 - 0.35*crevice)
	return tslvpMixRGB(base, tinted, strength)
}

func tslvpEvalScratches(u, v float64, scratches []tslvpScratch) (depth, ridge float64) {
	for i := range scratches {
		sc := &scratches[i]
		dx := tslvpWrapSigned(u - sc.cx)
		dy := tslvpWrapSigned(v - sc.cy)

		along := dx*sc.cosA + dy*sc.sinA
		if math.Abs(along) > sc.halfL {
			continue
		}
		normAlong := along / sc.halfL
		perp := -dx*sc.sinA + dy*sc.cosA - sc.curve*normAlong*normAlong*sc.halfL
		taper := 1.0 - normAlong*normAlong
		if taper <= 0 {
			continue
		}
		absPerp := math.Abs(perp)
		w := sc.width * (0.45 + 0.55*taper)
		if absPerp < w*2.6 {
			d := (1.0 - tslvpSmoothstep(0.0, w, absPerp)) * taper * sc.depth
			if d > depth {
				depth = d
			}
			// Raised metallic burr just outside the scratch groove.
			r := (1.0 - tslvpSmoothstep(0.0, w*1.1, math.Abs(absPerp-w*1.35))) * taper * sc.depth
			if r > ridge {
				ridge = r
			}
		}
	}
	return depth, ridge
}

// tslvpBuffingSwirls computes periodic circular buffing-wheel hairline swirls on a toroidal grid.
func tslvpBuffingSwirls(u, v float64, cells int, seed int64) (swirl, aniso float64) {
	fc := float64(cells)
	gx := u * fc
	gy := v * fc
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	var sumSwirl, sumAniso, sumW float64
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			ox := tslvpHash2D(cx, cy, cells, cells, seed+17)
			oy := tslvpHash2D(cx, cy, cells, cells, seed+31)
			phase := tslvpHash2D(cx, cy, cells, cells, seed+53) * 2.0 * math.Pi
			freq := 34.0 + tslvpHash2D(cx, cy, cells, cells, seed+71)*24.0

			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy
			dist := math.Hypot(rx, ry)

			w := math.Exp(-dist * dist * 3.8)
			if w < 1e-4 {
				continue
			}
			ring := math.Sin(dist*freq + phase)
			// Emphasize ultra-fine hairlines via nonlinear shaping.
			hair := ring * math.Abs(ring)
			ang := math.Atan2(ry, rx)
			anisoTerm := math.Cos(2.0*ang + phase)

			sumSwirl += hair * w
			sumAniso += anisoTerm * w
			sumW += w
		}
	}
	if sumW > 0 {
		return sumSwirl / sumW, sumAniso / sumW
	}
	return 0, 0
}

// tslvpWorley computes periodic toroidal Worley cellular distances on a cells x cells grid.
func tslvpWorley(u, v float64, cells int, seed int64) (f1, f2, cellVal float64) {
	fc := float64(cells)
	gx := u * fc
	gy := v * fc
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			ox := tslvpHash2D(cx, cy, cells, cells, seed+101)
			oy := tslvpHash2D(cx, cy, cells, cells, seed+211)
			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellVal = tslvpHash2D(cx, cy, cells, cells, seed+307)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellVal
}

func tslvpFBM(u, v float64, baseFreq, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	freq := baseFreq
	if freq < 1 {
		freq = 1
	}
	for oct := 0; oct < octaves; oct++ {
		sum += amp * tslvpValueNoise(u, v, freq, freq, seed+int64(oct)*1009)
		ampSum += amp
		amp *= 0.5
		freq *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tslvpRidgedFBM(u, v float64, baseFreq, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	freq := baseFreq
	if freq < 1 {
		freq = 1
	}
	for oct := 0; oct < octaves; oct++ {
		n := tslvpValueNoise(u, v, freq, freq, seed+int64(oct)*1423)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		ampSum += amp
		amp *= 0.5
		freq *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tslvpValueNoise(u, v float64, px, py int, seed int64) float64 {
	gx := u * float64(px)
	gy := v * float64(py)
	x0 := int(math.Floor(gx))
	y0 := int(math.Floor(gy))
	fx := gx - float64(x0)
	fy := gy - float64(y0)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	n00 := tslvpHash2D(x0, y0, px, py, seed)
	n10 := tslvpHash2D(x0+1, y0, px, py, seed)
	n01 := tslvpHash2D(x0, y0+1, px, py, seed)
	n11 := tslvpHash2D(x0+1, y0+1, px, py, seed)

	nx0 := n00 + sx*(n10-n00)
	nx1 := n01 + sx*(n11-n01)
	return nx0 + sy*(nx1-nx0)
}

func tslvpHash2D(ix, iy, px, py int, seed int64) float64 {
	wx := ((ix % px) + px) % px
	wy := ((iy % py) + py) % py
	z := uint64(wx)*0x9E3779B97F4A7C15 ^ uint64(wy)*0xBF58476D1CE4E5B9 ^ uint64(seed)*0x94D049BB133111EB
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(uint64(1)<<53)
}

func tslvpHash1D(i, seed int64) float64 {
	z := uint64(i)*0x9E3779B97F4A7C15 ^ uint64(seed)*0x94D049BB133111EB
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(uint64(1)<<53)
}

func tslvpSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count float64
	for y := 0; y < h; y++ {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		sum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
		count += 3.0
	}
	for x := 0; x < w; x++ {
		oT := x * 4
		oB := (h-1)*img.Stride + x*4
		sum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
		count += 3.0
	}
	return sum / (count * 255.0)
}

func tslvpWritePNG(path string, img *image.NRGBA) error {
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

func tslvpWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v >= 1.0 || v < 0.0 {
		return 0.0
	}
	return v
}

func tslvpWrapSigned(d float64) float64 {
	d = d - math.Round(d)
	return d
}

func tslvpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tslvpClamp01(v float64) float64 {
	return tslvpClamp(v, 0.0, 1.0)
}

func tslvpSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tslvpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tslvpMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tslvpMixRGB(a, b tslvpRGB, t float64) tslvpRGB {
	return tslvpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tslvpQuantizeU8(v float64) uint8 {
	q := math.Round(tslvpClamp01(v) * 255.0)
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func tslvpRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
