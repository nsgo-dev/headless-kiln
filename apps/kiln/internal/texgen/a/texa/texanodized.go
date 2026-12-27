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
	tandzMinSize     = 16
	tandzMaxSize     = 4096
	tandzDefaultSize = 512

	tandzMinRepeat     = 1
	tandzMaxRepeat     = 16
	tandzDefaultRepeat = 3

	tandzMinWear     = 0.0
	tandzMaxWear     = 1.0
	tandzDefaultWear = 0.35

	tandzDefaultSeed  = int64(42)
	tandzDefaultStyle = "gunmetal"

	tandzStyleGunmetal = "gunmetal"
	tandzStyleTitanium = "titanium"
	tandzStyleCobalt   = "cobalt"
)

var tandzStyles = []string{
	tandzStyleGunmetal,
	tandzStyleTitanium,
	tandzStyleCobalt,
}

var TexanodizedCommand = &clikit.Command{
	Name:    "texanodized",
	Summary: "Synthesize seamless procedural brushed anodized gunmetal aluminum, bead-blasted tactical titanium, and satin cobalt anodized alloy PBR texture sets",
	Define:  tandzDefine,
	Out:     clikit.OutMaps,
}

type tandzRGB struct {
	r, g, b float64
}

type tandzOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB tandzRGB
	Wear    float64
	Seed    int64
}

type tandzSample struct {
	albedo    tandzRGB
	height    float64
	roughness float64
	crevice   float64
}

type tandzMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanHeight       float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tandzReport struct {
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
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tandzResult struct {
	clikit.Result
	tandzReport
}

func tandzDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "style", tandzDefaultStyle, "anodized metal `style` (gunmetal, titanium, cobalt); kiln gen tex brushedtitanium has more titanium finishes")
	size := clikit.SizeVar(fs, tandzDefaultSize, tandzMinSize, tandzMaxSize)
	fs.IntVar(&repeat, "repeat", tandzDefaultRepeat, fmt.Sprintf("machined panel or rib tiling `repeat` count (%d..%d)", tandzMinRepeat, tandzMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for the anodized alloy dye")
	fs.Float64Var(&wear, "wear", tandzDefaultWear, fmt.Sprintf("edge abrasion and micro-scratch `wear` intensity (%g..%g)", tandzMinWear, tandzMaxWear))
	fs.Int64Var(&seed, "seed", tandzDefaultSeed, "deterministic integer `seed` for grain, scratches, and heat-tint variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex anodized takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex anodized requires -o <folder or albedo.png>")
		}

		style, err := tandzParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tandzCheckIntRange("repeat", repeat, tandzMinRepeat, tandzMaxRepeat); err != nil {
			return err
		}
		if err := tandzCheckFloatRange("wear", wear, tandzMinWear, tandzMaxWear); err != nil {
			return err
		}

		var hasTint bool
		var tintRGB tandzRGB
		var normalizedTint string
		if strings.TrimSpace(tintHex) != "" {
			var parseErr error
			tintRGB, normalizedTint, parseErr = tandzParseHexColor(tintHex)
			if parseErr != nil {
				return clikit.Usagef("-tint: %v", parseErr)
			}
			hasTint = true
		}

		opts := tandzOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			TintHex: normalizedTint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tandzGenerateDir(outDir, opts)
		if err != nil {
			return err
		}

		doc := tandzResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texanodized"},
			tandzReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style,
				report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tandzParseStyle(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case tandzStyleGunmetal:
		return tandzStyleGunmetal, nil
	case tandzStyleTitanium:
		return tandzStyleTitanium, nil
	case tandzStyleCobalt:
		return tandzStyleCobalt, nil
	default:
		return "", fmt.Errorf("unknown style %q (want gunmetal, titanium, cobalt)", raw)
	}
}

func tandzParseHexColor(raw string) (tandzRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tandzRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tandzRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tandzRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tandzCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tandzCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tandzGenerateDir(outDir string, opts tandzOptions) (tandzReport, error) {
	cleanDir := filepath.Clean(outDir)
	if err := os.MkdirAll(clikit.MapDir(cleanDir), 0o755); err != nil {
		return tandzReport{}, fmt.Errorf("create output directory %q: %w", clikit.MapDir(cleanDir), err)
	}

	maps := tandzSynthesize(opts)

	albedoPath := clikit.MapPath(cleanDir, "albedo")
	normalPath := clikit.MapPath(cleanDir, "normal")
	roughPath := clikit.MapPath(cleanDir, "roughness")
	aoPath := clikit.MapPath(cleanDir, "ao")
	heightPath := clikit.MapPath(cleanDir, "height")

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
		if err := tandzWritePNG(f.path, f.img); err != nil {
			return tandzReport{}, err
		}
	}

	report := tandzReport{
		OutDir:           clikit.MapDir(cleanDir),
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughPath,
		AO:               aoPath,
		Height:           heightPath,
		Resolution:       [2]int{opts.Width, opts.Height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.TintHex,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tandzRound4(maps.meanLuminance),
		MeanHeight:       tandzRound4(maps.meanHeight),
		MeanRoughness:    tandzRound4(maps.meanRoughness),
		MeanAO:           tandzRound4(maps.meanAO),
		SeamlessEdgeDiff: tandzRound4(maps.seamlessEdgeDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tandzWritePNG(path string, img *image.NRGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode %q: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %q: %w", path, closeErr)
	}
	return nil
}

func tandzSynthesize(opts tandzOptions) tandzMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoBuf := make([]tandzRGB, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	var lumaSum, heightSum, roughSum float64

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := tandzEvalPixel(u, v, opts)
			idx := row + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			creviceBuf[idx] = s.crevice

			lumaSum += 0.2126*s.albedo.r + 0.7152*s.albedo.g + 0.0722*s.albedo.b
			heightSum += s.height
			roughSum += s.roughness
		}
	}

	// Derive seamless toroidal cavity ambient occlusion from multi-radius height differences and crevices.
	aoBuf := make([]float64, total)
	var aoSum float64
	r1 := 1
	r2 := 2
	// The AO sampling radius is in pixels on both axes, so it follows the shorter side.
	if min(w, h) >= 256 {
		r2 = 3
	}
	for y := 0; y < h; y++ {
		ym1 := (y - r1 + h) % h
		yp1 := (y + r1) % h
		ym2 := (y - r2 + h) % h
		yp2 := (y + r2) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - r1 + w) % w
			xp1 := (x + r1) % w
			xm2 := (x - r2 + w) % w
			xp2 := (x + r2) % w

			hc := heightBuf[row+x]
			avg1 := 0.25 * (heightBuf[row+xm1] + heightBuf[row+xp1] + heightBuf[ym1*w+x] + heightBuf[yp1*w+x])
			avg2 := 0.25 * (heightBuf[row+xm2] + heightBuf[row+xp2] + heightBuf[ym2*w+x] + heightBuf[yp2*w+x])
			cavity := math.Max(0.0, (0.58*avg1+0.42*avg2)-hc)
			ao := tandzClamp01(1.0 - cavity*3.4 - creviceBuf[row+x]*0.42)
			aoBuf[row+x] = ao
			aoSum += ao
		}
	}

	// Derive seamless toroidal tangent-space normal map via 3x3 Sobel filter.
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	normStrengthX := max(tandzNormalStrength(opts.Style)*(float64(w)/512.0), 1.2)
	normStrengthY := max(tandzNormalStrength(opts.Style)*(float64(h)/512.0), 1.2)

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := row + x

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tandzFloatToByte(c.r),
				G: tandzFloatToByte(c.g),
				B: tandzFloatToByte(c.b),
				A: 255,
			})

			rb := tandzFloatToByte(roughBuf[idx])
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			ab := tandzFloatToByte(aoBuf[idx])
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})

			hb := tandzFloatToByte(heightBuf[idx])
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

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

			nx := -dx * normStrengthX
			ny := dy * normStrengthY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tandzFloatToByte(nx*0.5 + 0.5),
				G: tandzFloatToByte(ny*0.5 + 0.5),
				B: tandzFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}

	invTotal := 1.0 / float64(total)
	return tandzMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    lumaSum * invTotal,
		meanHeight:       heightSum * invTotal,
		meanRoughness:    roughSum * invTotal,
		meanAO:           aoSum * invTotal,
		seamlessEdgeDiff: tandzSeamlessEdgeDiff(albedoImg),
	}
}

func tandzNormalStrength(style string) float64 {
	switch style {
	case tandzStyleTitanium:
		return 2.6
	case tandzStyleCobalt:
		return 3.4
	default:
		return 3.8
	}
}

func tandzEvalPixel(u, v float64, opts tandzOptions) tandzSample {
	u = tandzWrap01(u)
	v = tandzWrap01(v)
	switch opts.Style {
	case tandzStyleTitanium:
		return tandzEvalTitanium(u, v, opts)
	case tandzStyleCobalt:
		return tandzEvalCobalt(u, v, opts)
	default:
		return tandzEvalGunmetal(u, v, opts)
	}
}

// tandzEvalGunmetal synthesizes dark charcoal brushed anodized aluminum machined housing
// with fine linear directional micro-scratches, precision CNC panel seams with hex countersunk
// screws, and bright silver edge-wear along bevels.
func tandzEvalGunmetal(u, v float64, opts tandzOptions) tandzSample {
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	baseColor := tandzRGB{0.18, 0.20, 0.23}
	darkColor := tandzRGB{0.11, 0.13, 0.15}
	brightColor := tandzRGB{0.27, 0.30, 0.34}
	if opts.HasTint {
		baseColor, darkColor, brightColor = tandzTintPalette(opts.TintRGB, 0.55, 1.32)
	}
	bareAluminum := tandzRGB{0.79, 0.82, 0.86}
	screwMetal := tandzRGB{0.25, 0.27, 0.30}

	// Fine linear directional brushed aluminum grain along U.
	brush := tandzAnisoBrush(u, v, rep*2, rep*36, seed+11)
	mottle := tandzFBM(u, v, rep*2, rep*2, 3, seed+29)
	dirScratch := tandzMicroScratches(u, v, rep*4, seed+47, true)

	// Machined panel grid with chamfered bevels and CNC seam grooves.
	// Shift by +0.5 cell so tile boundaries (u=0, v=0) fall cleanly across flat panel centers.
	gu := u*float64(rep) + 0.5
	gv := v*float64(rep) + 0.5
	cellX := tandzMod(int(math.Floor(gu)), rep)
	cellY := tandzMod(int(math.Floor(gv)), rep)
	fx := gu - math.Floor(gu)
	fy := gv - math.Floor(gv)

	// Per-panel subtle anodized batch shade variation.
	panelVar := (tandzHash2(cellX, cellY, seed+71) - 0.5) * 0.08

	// Distance to nearest panel border in cell space [0, 0.5].
	edgeX := math.Min(fx, 1.0-fx)
	edgeY := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(edgeX, edgeY)

	const seamHalf = 0.016
	const bevelOuter = 0.056

	seamMask := 1.0 - tandzSmoothstep(seamHalf*0.6, seamHalf*1.4, edgeDist)
	bevelSlope := tandzSmoothstep(seamHalf, bevelOuter, edgeDist)
	bevelBand := tandzSmoothstep(seamHalf*0.9, seamHalf*1.8, edgeDist) * (1.0 - tandzSmoothstep(bevelOuter*0.65, bevelOuter*1.25, edgeDist))

	height := 0.72 + (brush-0.5)*0.032 + (mottle-0.5)*0.014
	height = height - (1.0-bevelSlope)*0.16 - seamMask*0.30
	crevice := seamMask * 0.92

	// Hex countersunk screws at the four corners of each CNC panel.
	screwOffset := 0.145
	cornerDistX := math.Min(math.Abs(fx-screwOffset), math.Abs(fx-(1.0-screwOffset)))
	cornerDistY := math.Min(math.Abs(fy-screwOffset), math.Abs(fy-(1.0-screwOffset)))
	sx := fx - screwOffset
	if math.Abs(fx-(1.0-screwOffset)) < math.Abs(sx) {
		sx = fx - (1.0 - screwOffset)
	}
	sy := fy - screwOffset
	if math.Abs(fy-(1.0-screwOffset)) < math.Abs(sy) {
		sy = fy - (1.0 - screwOffset)
	}
	sr := math.Hypot(cornerDistX, cornerDistY)

	const countersinkR = 0.068
	const headR = 0.048
	const hexR = 0.023

	inCountersink := 1.0 - tandzSmoothstep(countersinkR*0.86, countersinkR*1.08, sr)
	inHead := 1.0 - tandzSmoothstep(headR*0.88, headR*1.04, sr)
	ringGap := tandzSmoothstep(headR*0.92, headR*1.02, sr) * (1.0 - tandzSmoothstep(headR*1.04, headR*1.16, sr))

	// Deterministic per-screw hex rotation.
	cornerIdx := 0
	if fx > 0.5 {
		cornerIdx |= 1
	}
	if fy > 0.5 {
		cornerIdx |= 2
	}
	hexAngle := tandzHash2(cellX*4+cornerIdx, cellY*4+cornerIdx, seed+103) * (math.Pi / 3.0)
	ca, sa := math.Cos(hexAngle), math.Sin(hexAngle)
	rx := sx*ca - sy*sa
	ry := sx*sa + sy*ca
	hexDist := tandzHexSDF(rx, ry, hexR)
	inHex := 1.0 - tandzSmoothstep(-0.004, 0.004, hexDist)

	// Carve countersink bevel, seated screw head, and deep hex socket.
	if inCountersink > 0.0 {
		csChamfer := tandzSmoothstep(headR, countersinkR, sr)
		csHeight := 0.56 + csChamfer*0.16
		height = tandzLerp(height, csHeight, inCountersink)
		crevice = math.Max(crevice, inCountersink*(1.0-csChamfer)*0.45)
	}
	if inHead > 0.0 {
		headCrown := 0.64 + (1.0-tandzClamp01(sr/headR))*0.04
		height = tandzLerp(height, headCrown, inHead)
	}
	if ringGap > 0.0 {
		height -= ringGap * 0.14
		crevice = math.Max(crevice, ringGap*0.75)
	}
	if inHex > 0.0 {
		height = tandzLerp(height, 0.30, inHex)
		crevice = math.Max(crevice, inHex*0.95)
	}

	// Organic edge-wear mask along panel bevels and countersink rims, plus directional micro-scratches.
	wearNoise := tandzFBM(u, v, rep*4, rep*4, 4, seed+137)
	bevelWear := bevelBand * tandzSmoothstep(0.30-wear*0.26, 0.72-wear*0.28, wearNoise) * (0.25 + 0.95*wear)
	countersinkRim := tandzSmoothstep(countersinkR*0.78, countersinkR*0.95, sr) * (1.0 - tandzSmoothstep(countersinkR*0.98, countersinkR*1.16, sr))
	screwWear := countersinkRim * (0.18 + 0.75*wear) * (0.5 + 0.5*wearNoise)
	scratchWear := dirScratch * (0.12 + 0.88*wear) * (1.0 - seamMask) * (1.0 - inHex)

	totalWear := tandzClamp01(math.Max(math.Max(bevelWear, screwWear), scratchWear*0.85))
	height -= scratchWear * 0.035

	// Compose albedo.
	col := tandzLerpRGB(darkColor, brightColor, tandzClamp01(0.5+(brush-0.5)*0.85+(mottle-0.5)*0.35+panelVar))
	col = tandzLerpRGB(col, baseColor, 0.25)
	if inHead > 0.0 {
		col = tandzLerpRGB(col, screwMetal, inHead*0.85)
	}
	col = tandzLerpRGB(col, bareAluminum, totalWear*0.92)
	// Darken recessed CNC seams and hex sockets.
	darkCrevice := tandzRGB{0.04, 0.045, 0.055}
	col = tandzLerpRGB(col, darkCrevice, tandzClamp01(seamMask*0.88+inHex*0.90+ringGap*0.65))

	// Roughness: satin brushed anodized body (~0.34-0.44), shiny exposed silver wear (~0.19), rough crevices (~0.78).
	rough := 0.36 + (0.5-brush)*0.08 + (mottle-0.5)*0.06
	rough = tandzLerp(rough, 0.19, totalWear)
	rough = tandzLerp(rough, 0.78, tandzClamp01(seamMask*0.85+inHex*0.90+ringGap*0.55))

	return tandzSample{
		albedo:    tandzClampRGB(col),
		height:    tandzClamp01(height),
		roughness: tandzClamp01(rough),
		crevice:   tandzClamp01(crevice),
	}
}

// tandzEvalTitanium synthesizes warm grey bead-blasted matte tactical titanium alloy
// with ultra-fine isotropic micro-sparkle pitting, subtle heat-tint iridescence patches,
// and clean recessed panel grooves.
func tandzEvalTitanium(u, v float64, opts tandzOptions) tandzSample {
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	baseColor := tandzRGB{0.49, 0.47, 0.44}
	pitColor := tandzRGB{0.39, 0.37, 0.35}
	sparkleColor := tandzRGB{0.62, 0.60, 0.57}
	if opts.HasTint {
		baseColor, pitColor, sparkleColor = tandzTintPalette(opts.TintRGB, 0.76, 1.24)
	}
	burnishedEdge := tandzRGB{0.73, 0.72, 0.69}

	// Ultra-fine isotropic bead-blasted micro-pitting across multiple high-frequency periodic layers.
	pitFine := tandzValueNoise2D(u, v, rep*32, rep*32, seed+17)
	pitMid := tandzValueNoise2D(u, v, rep*16, rep*16, seed+31)
	pitBroad := tandzFBM(u, v, rep*3, rep*3, 3, seed+53)
	microGrain := 0.55*pitFine + 0.30*pitMid + 0.15*pitBroad

	// Isotropic micro-sparkle glint facets from glass-bead peening.
	glintRaw := tandzValueNoise2D(u, v, rep*48, rep*48, seed+79)
	sparkle := tandzSmoothstep(0.84, 0.97, glintRaw)

	// Clean recessed tactical panel grooves (staggered chassis layout).
	// Offset by +0.5 in V and 0.25/0.75 in U so tile edges always cross smooth panel interiors.
	gv := v*float64(rep) + 0.5
	rowIdx := tandzMod(int(math.Floor(gv)), rep)
	rowOffset := 0.25
	if rowIdx%2 == 1 {
		rowOffset = 0.75
	}
	gu := u*float64(rep) + rowOffset
	fx := gu - math.Floor(gu)
	fy := gv - math.Floor(gv)

	edgeX := math.Min(fx, 1.0-fx)
	edgeY := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(edgeX, edgeY)

	// Add a secondary clean recessed alignment slot along the horizontal midline of alternating panels.
	slotDist := math.Abs(fy - 0.5)
	inSlotSpan := tandzSmoothstep(0.18, 0.22, fx) * (1.0 - tandzSmoothstep(0.78, 0.82, fx))
	slotGroove := (1.0 - tandzSmoothstep(0.012, 0.026, slotDist)) * inSlotSpan * 0.7

	const grooveHalf = 0.014
	const chamferOuter = 0.044
	grooveMask := 1.0 - tandzSmoothstep(grooveHalf*0.65, grooveHalf*1.35, edgeDist)
	chamferSlope := tandzSmoothstep(grooveHalf, chamferOuter, edgeDist)
	edgeLip := tandzSmoothstep(grooveHalf*1.0, grooveHalf*1.7, edgeDist) * (1.0 - tandzSmoothstep(chamferOuter*0.7, chamferOuter*1.2, edgeDist))

	height := 0.74 + (microGrain-0.5)*0.055 - (1.0-chamferSlope)*0.12 - grooveMask*0.26 - slotGroove*0.14
	crevice := tandzClamp01(grooveMask*0.88 + slotGroove*0.65)

	// Subtle heat-tint iridescence patches (straw-gold -> bronze-violet -> cool steel-blue).
	heatField := tandzFBM(u, v, rep*2, rep*2, 4, seed+113)
	heatBand := tandzSmoothstep(0.46, 0.78, heatField) * (0.28 + 0.34*wear)
	heatPhase := tandzFBM(u+0.31, v+0.19, rep*3, rep*3, 3, seed+149)
	strawGold := tandzRGB{0.64, 0.56, 0.40}
	bronzeViolet := tandzRGB{0.49, 0.42, 0.51}
	steelBlue := tandzRGB{0.39, 0.48, 0.57}
	var heatTint tandzRGB
	if heatPhase < 0.5 {
		heatTint = tandzLerpRGB(strawGold, bronzeViolet, heatPhase*2.0)
	} else {
		heatTint = tandzLerpRGB(bronzeViolet, steelBlue, (heatPhase-0.5)*2.0)
	}

	// Edge burnishing and fine scuff wear.
	wearNoise := tandzFBM(u, v, rep*5, rep*5, 3, seed+181)
	scuffs := tandzMicroScratches(u, v, rep*3, seed+211, false) * wear * 0.55
	burnish := tandzClamp01(edgeLip*tandzSmoothstep(0.32-wear*0.24, 0.72-wear*0.25, wearNoise)*(0.2+0.8*wear) + scuffs)

	// Compose albedo.
	col := tandzLerpRGB(pitColor, baseColor, tandzClamp01(0.25+microGrain*0.85))
	col = tandzLerpRGB(col, sparkleColor, sparkle*0.48)
	col = tandzLerpRGB(col, heatTint, heatBand*0.42)
	col = tandzLerpRGB(col, burnishedEdge, burnish*0.72)
	grooveDark := tandzRGB{0.15, 0.145, 0.14}
	col = tandzLerpRGB(col, grooveDark, tandzClamp01(grooveMask*0.82+slotGroove*0.62))

	// Matte bead-blasted roughness (~0.52-0.64), lower on micro-sparkles and burnished worn edges.
	rough := 0.56 + (0.5-microGrain)*0.12 - sparkle*0.18
	rough = tandzLerp(rough, 0.27, burnish)
	rough = tandzLerp(rough, 0.80, tandzClamp01(grooveMask*0.80+slotGroove*0.55))

	return tandzSample{
		albedo:    tandzClampRGB(col),
		height:    tandzClamp01(height),
		roughness: tandzClamp01(rough),
		crevice:   crevice,
	}
}

// tandzEvalCobalt synthesizes deep saturated royal-cobalt anodized aerospace aluminum
// with satin-gloss directional hairlines, silver scratched micro-wear marks, and subtle
// milled geometric ribs.
func tandzEvalCobalt(u, v float64, opts tandzOptions) tandzSample {
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	baseColor := tandzRGB{0.09, 0.25, 0.56}
	darkColor := tandzRGB{0.045, 0.14, 0.36}
	sheenColor := tandzRGB{0.16, 0.38, 0.74}
	if opts.HasTint {
		baseColor, darkColor, sheenColor = tandzTintPalette(opts.TintRGB, 0.52, 1.35)
	}
	rawSilver := tandzRGB{0.83, 0.86, 0.90}

	// Satin-gloss directional hairlines along U.
	hairlines := tandzAnisoBrush(u, v, rep*2, rep*42, seed+23)
	dyeMottle := tandzFBM(u, v, rep*2, rep*2, 3, seed+41)

	// Milled geometric aerospace stiffening ribs (periodic along V with cross-rib structural lands along U).
	// Shift by +0.5 so tile boundaries fall cleanly on flat rib crests and panel centers.
	ribPhase := tandzWrap01(v*float64(rep*2) + 0.5)
	// Trapezoidal milled rib profile: flat crest around [0.22..0.78], chamfered walls, recessed trough near 0/1.
	ribWall := tandzSmoothstep(0.10, 0.24, ribPhase) * (1.0 - tandzSmoothstep(0.76, 0.90, ribPhase))
	ribCrestEdge := (tandzSmoothstep(0.16, 0.24, ribPhase)*(1.0-tandzSmoothstep(0.24, 0.32, ribPhase)) +
		tandzSmoothstep(0.68, 0.76, ribPhase)*(1.0-tandzSmoothstep(0.76, 0.84, ribPhase)))
	ribTrough := 1.0 - tandzSmoothstep(0.0, 0.14, math.Min(ribPhase, 1.0-ribPhase))

	// Subtle cross-milled geometric pockets along U.
	crossPhase := tandzWrap01(u*float64(rep) + 0.5)
	crossDist := math.Min(crossPhase, 1.0-crossPhase)
	crossSeam := 1.0 - tandzSmoothstep(0.010, 0.024, crossDist)

	height := 0.52 + ribWall*0.26 + (hairlines-0.5)*0.024 + (dyeMottle-0.5)*0.012 - crossSeam*0.18
	crevice := tandzClamp01(ribTrough*0.58 + crossSeam*0.78)

	// Silver scratched micro-wear marks and rib-crest abrasion.
	scratches := tandzMicroScratches(u, v, rep*5, seed+89, true)
	randomScratches := tandzMicroScratches(u, v, rep*3, seed+131, false)
	wearNoise := tandzFBM(u, v, rep*4, rep*4, 4, seed+167)

	crestWear := ribCrestEdge * tandzSmoothstep(0.32-wear*0.26, 0.74-wear*0.26, wearNoise) * (0.20 + 0.90*wear)
	scratchWear := math.Max(scratches, randomScratches*0.72) * (0.14 + 0.86*wear)
	silverWear := tandzClamp01(math.Max(crestWear, scratchWear))
	height -= scratchWear * 0.032

	// Compose albedo with vivid satin-anodized depth.
	col := tandzLerpRGB(darkColor, sheenColor, tandzClamp01(0.45+(hairlines-0.5)*0.75+ribWall*0.18+(dyeMottle-0.5)*0.22))
	col = tandzLerpRGB(col, baseColor, 0.28)
	col = tandzLerpRGB(col, rawSilver, silverWear*0.92)
	troughDark := tandzScaleRGB(darkColor, 0.55)
	col = tandzLerpRGB(col, troughDark, tandzClamp01(ribTrough*0.42+crossSeam*0.72))

	// Satin-gloss roughness (~0.24-0.33), bright specular bare-aluminum scratches (~0.17).
	rough := 0.27 + (0.5-hairlines)*0.07 + (1.0-ribWall)*0.06
	rough = tandzLerp(rough, 0.17, silverWear)
	rough = tandzLerp(rough, 0.68, tandzClamp01(crossSeam*0.75))

	return tandzSample{
		albedo:    tandzClampRGB(col),
		height:    tandzClamp01(height),
		roughness: tandzClamp01(rough),
		crevice:   crevice,
	}
}

func tandzTintPalette(tint tandzRGB, darkScale, brightScale float64) (base, dark, bright tandzRGB) {
	base = tandzClampRGB(tint)
	dark = tandzClampRGB(tandzScaleRGB(tint, darkScale))
	bright = tandzClampRGB(tandzRGB{
		r: math.Min(1.0, tint.r*brightScale+0.04),
		g: math.Min(1.0, tint.g*brightScale+0.04),
		b: math.Min(1.0, tint.b*brightScale+0.04),
	})
	return base, dark, bright
}

// tandzAnisoBrush evaluates a seamless periodic anisotropic brushed-metal hairline field.
func tandzAnisoBrush(u, v float64, px, py int, seed int64) float64 {
	n1 := tandzValueNoise2D(u, v, px, py, seed)
	n2 := tandzValueNoise2D(u, v, px*2, py*2, seed+19)
	n3 := tandzValueNoise2D(u, v, px*4, py*3, seed+37)
	return 0.55*n1 + 0.30*n2 + 0.15*n3
}

// tandzMicroScratches evaluates a seamless periodic line-segment micro-scratch field.
func tandzMicroScratches(u, v float64, density int, seed int64, directional bool) float64 {
	if density < 1 {
		density = 1
	}
	su := u * float64(density)
	sv := v * float64(density)
	ix := int(math.Floor(su))
	iy := int(math.Floor(sv))

	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tandzMod(ix+dx, density)
			cy := tandzMod(iy+dy, density)
			h := tandzHash2(cx, cy, seed)
			if h < 0.38 {
				continue
			}
			ox := float64(ix+dx) + tandzHash2(cx, cy, seed+7)
			oy := float64(iy+dy) + tandzHash2(cx, cy, seed+13)
			var angle float64
			if directional {
				// Mostly horizontal micro-scratches aligned with brushing direction.
				angle = (tandzHash2(cx, cy, seed+23) - 0.5) * 0.28
			} else {
				angle = tandzHash2(cx, cy, seed+23) * math.Pi * 2.0
			}
			halfLen := 0.16 + tandzHash2(cx, cy, seed+31)*0.34
			dirX := math.Cos(angle)
			dirY := math.Sin(angle)

			px := su - ox
			py := sv - oy
			proj := tandzClamp(px*dirX+py*dirY, -halfLen, halfLen)
			qx := px - proj*dirX
			qy := py - proj*dirY
			dist := math.Hypot(qx, qy)

			// Taper scratch ends smoothly so tips fade naturally.
			endTaper := 1.0 - math.Pow(math.Abs(proj)/halfLen, 2.0)
			width := 0.014 + tandzHash2(cx, cy, seed+43)*0.016
			val := (1.0 - tandzSmoothstep(width*0.35, width*1.4, dist)) * endTaper
			if val > best {
				best = val
			}
		}
	}
	return best
}

// tandzHexSDF returns the signed distance to a regular hexagon of circumradius r.
func tandzHexSDF(x, y, r float64) float64 {
	const kx = -0.8660254037844386
	const ky = 0.5
	const kz = 0.5773502691896257
	px := math.Abs(x)
	py := math.Abs(y)
	dot := kx*px + ky*py
	if dot < 0.0 {
		px -= 2.0 * dot * kx
		py -= 2.0 * dot * ky
	}
	px -= tandzClamp(px, -kz*r, kz*r)
	py -= r
	d := math.Hypot(px, py)
	if py < 0.0 {
		return -d
	}
	return d
}

func tandzFBM(u, v float64, basePX, basePY, octaves int, seed int64) float64 {
	if basePX < 1 {
		basePX = 1
	}
	if basePY < 1 {
		basePY = 1
	}
	var sum, norm float64
	amp := 0.5
	px, py := basePX, basePY
	for i := 0; i < octaves; i++ {
		sum += amp * tandzValueNoise2D(u, v, px, py, seed+int64(i)*97)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tandzValueNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := tandzMod(ix, periodX)
	x1 := tandzMod(ix+1, periodX)
	y0 := tandzMod(iy, periodY)
	y1 := tandzMod(iy+1, periodY)

	v00 := tandzHash2(x0, y0, seed)
	v10 := tandzHash2(x1, y0, seed)
	v01 := tandzHash2(x0, y1, seed)
	v11 := tandzHash2(x1, y1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tandzHash2(ix, iy int, seed int64) float64 {
	h := uint64(seed) ^ (uint64(ix) * 0x9e3779b97f4a7c15) ^ (uint64(iy) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tandzSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count float64
	for y := 0; y < h; y++ {
		iL := y*img.Stride + 0
		iR := y*img.Stride + (w-1)*4
		sum += (math.Abs(float64(img.Pix[iL])-float64(img.Pix[iR])) +
			math.Abs(float64(img.Pix[iL+1])-float64(img.Pix[iR+1])) +
			math.Abs(float64(img.Pix[iL+2])-float64(img.Pix[iR+2]))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		iT := x * 4
		iB := (h-1)*img.Stride + x*4
		sum += (math.Abs(float64(img.Pix[iT])-float64(img.Pix[iB])) +
			math.Abs(float64(img.Pix[iT+1])-float64(img.Pix[iB+1])) +
			math.Abs(float64(img.Pix[iT+2])-float64(img.Pix[iB+2]))) / (3.0 * 255.0)
		count++
	}
	return sum / count
}

func tandzMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tandzWrap01(v float64) float64 {
	f := v - math.Floor(v)
	if f < 0 {
		f += 1.0
	}
	return f
}

func tandzClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tandzClamp01(v float64) float64 {
	return tandzClamp(v, 0.0, 1.0)
}

func tandzLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tandzLerpRGB(a, b tandzRGB, t float64) tandzRGB {
	return tandzRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tandzScaleRGB(c tandzRGB, s float64) tandzRGB {
	return tandzRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tandzClampRGB(c tandzRGB) tandzRGB {
	return tandzRGB{
		r: tandzClamp01(c.r),
		g: tandzClamp01(c.g),
		b: tandzClamp01(c.b),
	}
}

func tandzSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tandzClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tandzFloatToByte(v float64) uint8 {
	clamped := tandzClamp01(v)
	return uint8(math.Round(clamped * 255.0))
}

func tandzRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
