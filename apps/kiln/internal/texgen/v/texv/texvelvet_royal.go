package texv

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
	tfbvlMinSize     = 16
	tfbvlMaxSize     = 4096
	tfbvlDefaultSize = 512

	tfbvlMinRepeat     = 1
	tfbvlMaxRepeat     = 16
	tfbvlDefaultRepeat = 3

	tfbvlMinWear     = 0.0
	tfbvlMaxWear     = 1.0
	tfbvlDefaultWear = 0.15

	tfbvlDefaultSeed int64 = 42

	tfbvlStyleRoyal   = "royal"
	tfbvlStyleDamask  = "burgundy-damask"
	tfbvlStyleCrushed = "crushed-indigo"
)

var tfbvlStyles = []string{tfbvlStyleRoyal, tfbvlStyleDamask, tfbvlStyleCrushed}

// tfbvlVariant is the generator kiln gen tex fabricvelvet ran before it was merged into velvet: these values draw what it drew, with the defaults and ranges it had.
var tfbvlVariant = clikit.Variant{Command: &clikit.Command{Define: tfbvlDefine, Out: clikit.OutMaps}, Values: tfbvlStyles}

type tfbvlRGB struct {
	r, g, b float64
}

type tfbvlOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tfbvlRGB
	Wear    float64
	Seed    int64
}

type tfbvlSample struct {
	albedo    tfbvlRGB
	height    float64
	roughness float64
	crevice   float64
	anisoX    float64
	anisoY    float64
}

type tfbvlMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	SeamlessEdgeDiff float64
}

type tfbvlReport struct {
	Out              string  `json:"out"`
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
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tfbvlResult struct {
	clikit.Result
	tfbvlReport
}

func tfbvlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "style", tfbvlStyleRoyal, "velvet fabric `style` ("+strings.Join(tfbvlStyles, ", ")+")")
	size := clikit.SizeVar(fs, tfbvlDefaultSize, tfbvlMinSize, tfbvlMaxSize)
	fs.IntVar(&repeat, "repeat", tfbvlDefaultRepeat, fmt.Sprintf("pattern tiling `repeat` count per tile (%d..%d)", tfbvlMinRepeat, tfbvlMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional hex color `override` (e.g. #8B1A2B or 1A6B3C)")
	fs.Float64Var(&wear, "wear", tfbvlDefaultWear, fmt.Sprintf("fabric rubbing, fray, and aging `wear` intensity (%g..%g)", tfbvlMinWear, tfbvlMaxWear))
	fs.Int64Var(&seed, "seed", tfbvlDefaultSeed, "deterministic integer `seed` for pile, mottling, and crease variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex velvet takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex velvet requires -o <folder or albedo.png>")
		}

		style, err := tfbvlParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tfbvlMinRepeat || repeat > tfbvlMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tfbvlMinRepeat, tfbvlMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tfbvlMinWear || wear > tfbvlMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tfbvlMinWear, tfbvlMaxWear, wear)
		}

		var hasTint bool
		var tintRGB tfbvlRGB
		normalizedTint := ""
		if strings.TrimSpace(tintStr) != "" {
			rgb, norm, err := tfbvlParseHexColor(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = rgb
			normalizedTint = norm
		}

		opts := tfbvlOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			Tint:    normalizedTint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tfbvlGenerateDir(outDir, opts)
		if err != nil {
			return err
		}

		doc := tfbvlResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texvelvet"},
			tfbvlReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Out, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfbvlParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case tfbvlStyleRoyal:
		return tfbvlStyleRoyal, nil
	case tfbvlStyleDamask:
		return tfbvlStyleDamask, nil
	case tfbvlStyleCrushed:
		return tfbvlStyleCrushed, nil
	default:
		return "", fmt.Errorf("unknown style %q (want %s)", s, strings.Join(tfbvlStyles, ", "))
	}
}

func tfbvlParseHexColor(s string) (tfbvlRGB, string, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tfbvlRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tfbvlRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tfbvlRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(raw), nil
}

func tfbvlGenerateDir(outDir string, opts tfbvlOptions) (tfbvlReport, error) {
	if err := os.MkdirAll(clikit.MapDir(outDir), 0o755); err != nil {
		return tfbvlReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(outDir), err)
	}

	maps := tfbvlSynthesize(opts)

	albedoPath := clikit.MapPath(outDir, "albedo")
	normalPath := clikit.MapPath(outDir, "normal")
	roughPath := clikit.MapPath(outDir, "roughness")
	aoPath := clikit.MapPath(outDir, "ao")
	heightPath := clikit.MapPath(outDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.Albedo},
		{normalPath, maps.Normal},
		{roughPath, maps.Roughness},
		{aoPath, maps.AO},
		{heightPath, maps.Height},
	}
	for _, f := range files {
		if err := tfbvlWritePNG(f.path, f.img); err != nil {
			return tfbvlReport{}, err
		}
	}

	report := tfbvlReport{
		Out:              clikit.MapDir(outDir),
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughPath,
		AO:               aoPath,
		Height:           heightPath,
		Resolution:       [2]int{opts.Width, opts.Height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    maps.MeanLuminance,
		MeanRoughness:    maps.MeanRoughness,
		MeanAO:           maps.MeanAO,
		MeanHeight:       maps.MeanHeight,
		SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tfbvlSynthesize(opts tfbvlOptions) tfbvlMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoBuf := make([]tfbvlRGB, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)
	anisoXBuf := make([]float64, total)
	anisoYBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := tfbvlEvalPixel(u, v, opts)
			idx := row + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			creviceBuf[idx] = s.crevice
			anisoXBuf[idx] = s.anisoX
			anisoYBuf[idx] = s.anisoY
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.2
	anisoScale := 0.16
	switch opts.Style {
	case tfbvlStyleDamask:
		normalStrength = 3.1
		anisoScale = 0.12
	case tfbvlStyleCrushed:
		normalStrength = 2.8
		anisoScale = 0.22
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := normalStrength * (float64(w) / 512.0)
	if gradScaleX < 0.85 {
		gradScaleX = 0.85
	}
	gradScaleY := normalStrength * (float64(h) / 512.0)
	if gradScaleY < 0.85 {
		gradScaleY = 0.85
	}

	var sumLuma, sumRough, sumAO, sumHeight float64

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
			idx := row + x

			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[row+xm]
			hC := heightBuf[idx]
			hR := heightBuf[row+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			// Periodic 3x3 Sobel gradient for strictly seamless tangent-space normals.
			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx + anisoXBuf[idx]*anisoScale
			ny := -dy + anisoYBuf[idx]*anisoScale
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tfbvlToByte(nx*0.5 + 0.5),
				G: tfbvlToByte(ny*0.5 + 0.5),
				B: tfbvlToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Seamless multi-ring toroidal cavity AO combined with analytical crevice term.
			avg1 := 0.25 * (hL + hR + hT + hB)
			avg2 := 0.25 * (heightBuf[row+xm2] + heightBuf[row+xp2] + heightBuf[ym2*w+x] + heightBuf[yp2*w+x])
			cavity := math.Max(0, (0.6*avg1+0.4*avg2)-hC)
			ao := tfbvlClamp01(1.0 - cavity*2.4 - creviceBuf[idx]*0.42)
			aoByte := tfbvlToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += ao

			hVal := tfbvlClamp01(hC)
			hByte := tfbvlToByte(hVal)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})
			sumHeight += hVal

			rVal := tfbvlClamp01(roughBuf[idx])
			rByte := tfbvlToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tfbvlClamp01(c.r)
			gC := tfbvlClamp01(c.g)
			bC := tfbvlClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tfbvlToByte(rC),
				G: tfbvlToByte(gC),
				B: tfbvlToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return tfbvlMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: tfbvlSeamlessEdgeDiff(albedoImg),
	}
}

func tfbvlEvalPixel(u, v float64, opts tfbvlOptions) tfbvlSample {
	switch opts.Style {
	case tfbvlStyleDamask:
		return tfbvlEvalDamask(u, v, opts)
	case tfbvlStyleCrushed:
		return tfbvlEvalCrushed(u, v, opts)
	default:
		return tfbvlEvalRoyal(u, v, opts)
	}
}

// tfbvlEvalRoyal synthesizes plush royal crimson silk velvet with ultra-fine directional
// micro-pile fiber grain, soft brushing-direction tonal sheen mottling, and velvety roughness.
func tfbvlEvalRoyal(u, v float64, opts tfbvlOptions) tfbvlSample {
	rep := opts.Repeat
	seed := uint64(opts.Seed)

	// Base plush royal crimson palette (or user hex tint override).
	deepCol := tfbvlRGB{0.26, 0.024, 0.044}
	midCol := tfbvlRGB{0.50, 0.048, 0.082}
	sheenCol := tfbvlRGB{0.76, 0.135, 0.175}
	wornCol := tfbvlRGB{0.40, 0.16, 0.17}
	if opts.HasTint {
		deepCol, midCol, sheenCol, wornCol = tfbvlTintPalette(opts.TintRGB)
	}

	// Low-frequency periodic brush flow field creates soft tonal clouding/mottling.
	wx := tfbvlPeriodicFBM(u, v, rep, rep, 3, seed^0x1101) - 0.5
	wy := tfbvlPeriodicFBM(u, v, rep, rep, 3, seed^0x2202) - 0.5
	wu := tfbvlWrap01(u + wx*0.14)
	wv := tfbvlWrap01(v + wy*0.14)

	brushAngle := tfbvlPeriodicFBM(wu, wv, rep, rep, 3, seed^0x3303) * 2.0 * math.Pi
	brushPressure := tfbvlPeriodicFBM(wu, wv, rep*2, rep*2, 3, seed^0x4404)
	mottle := tfbvlPeriodicFBM(u, v, rep, rep, 4, seed^0x5505)

	// Grazing velvet sheen factor driven by brush alignment and gentle fabric wave.
	bx := math.Cos(brushAngle)
	by := math.Sin(brushAngle)
	// Directional sheen catches light at a soft diagonal grazing angle.
	sheenAlign := 0.5 + 0.5*(bx*0.76+by*0.65)
	sheen := tfbvlClamp01(0.55*sheenAlign + 0.30*mottle + 0.15*brushPressure)
	sheen = tfbvlSmoothstep(0.18, 0.88, sheen)

	// Ultra-fine directional micro-pile fiber grain (strictly periodic integer grids).
	fineX := rep * 28
	fineY := rep * 10
	fiberA := tfbvlPeriodicValueNoise(wu, wv, fineX, fineY, seed^0x6606)
	fiberB := tfbvlPeriodicValueNoise(wv, wu, fineX, fineY, seed^0x7707)
	blendDir := 0.5 + 0.5*bx
	dirFiber := tfbvlLerp(fiberB, fiberA, blendDir)

	// Sub-millimeter upright velvet tuft fuzz.
	tuftFine := tfbvlPeriodicValueNoise(u, v, rep*40, rep*40, seed^0x8808)
	tuftMed := tfbvlPeriodicValueNoise(u, v, rep*18, rep*18, seed^0x9909)
	microPile := 0.50*dirFiber + 0.32*tuftFine + 0.18*tuftMed

	// Soft drape pillow undulation.
	pillow := tfbvlPeriodicFBM(u, v, rep, rep, 2, seed^0xAA0A)

	// Optional wear: rubbed threadbare patches exposing fine woven linen backing.
	wearMask := 0.0
	backingWeave := 0.0
	if opts.Wear > 0 {
		wn := tfbvlPeriodicFBM(u, v, rep*2, rep*2, 4, seed^0xBB0B)
		thresh := 0.72 - opts.Wear*0.42
		wearMask = tfbvlSmoothstep(thresh, thresh+0.26, wn) * opts.Wear
		warp := 0.5 + 0.5*math.Sin(2.0*math.Pi*u*float64(rep*24))
		weft := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*float64(rep*24))
		backingWeave = 0.5 * (warp + weft)
	}

	// Albedo: deep upright velvet shadows -> rich mid crimson -> luminous brushed sheen.
	var col tfbvlRGB
	if sheen < 0.5 {
		col = tfbvlLerpRGB(deepCol, midCol, sheen*2.0)
	} else {
		col = tfbvlLerpRGB(midCol, sheenCol, (sheen-0.5)*2.0)
	}
	// Subtle micro-pile tonal modulation so velvet has tactile fiber sparkle without noise clutter.
	pileTint := 0.90 + 0.20*microPile
	col = tfbvlScaleRGB(col, pileTint)
	if wearMask > 0 {
		wornTint := tfbvlScaleRGB(wornCol, 0.88+0.24*backingWeave)
		col = tfbvlLerpRGB(col, wornTint, wearMask*0.65)
	}

	// Height: dense plush pile with subtle brush pillows, fine fiber tufts, and flattened wear areas.
	height := 0.58 + 0.14*(pillow-0.5) + 0.16*(microPile-0.5) + 0.06*(brushPressure-0.5)
	height = tfbvlLerp(height, 0.34+0.08*backingWeave, wearMask*0.75)
	height = tfbvlClamp01(height)

	// Roughness: velvety high-to-mid (0.64 on brushed sheen highlights, 0.89 in deep upright nap).
	rough := 0.88 - 0.22*sheen + 0.05*(0.5-microPile)
	// Worn rubbed velvet loses plush fuzz and settles to slightly flatter mid-high roughness.
	rough = tfbvlLerp(rough, 0.72+0.06*(1.0-backingWeave), wearMask*0.60)
	rough = tfbvlClamp01(rough)

	// Crevice AO: gentle occlusion in deep upright nap troughs and micro-tuft valleys.
	crevice := tfbvlClamp01((1.0-sheen)*0.22 + (1.0-microPile)*0.18 + wearMask*0.10)

	// Anisotropic tangent tilt follows brush direction modulated by fine pile fiber.
	fiberOsc := (dirFiber - 0.5) * 2.0
	anisoX := bx * (0.45 + 0.55*fiberOsc) * (1.0 - 0.5*wearMask)
	anisoY := by * (0.45 + 0.55*fiberOsc) * (1.0 - 0.5*wearMask)

	return tfbvlSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		crevice:   crevice,
		anisoX:    anisoX,
		anisoY:    anisoY,
	}
}

// tfbvlEvalDamask synthesizes an ornate symmetrical Baroque floral medallion damask pattern
// woven in low-pile gold-and-burgundy brocade raised slightly above a deep matte velvet backing.
func tfbvlEvalDamask(u, v float64, opts tfbvlOptions) tfbvlSample {
	rep := opts.Repeat
	seed := uint64(opts.Seed)

	// Deep matte burgundy velvet backing + antique gold and wine-burgundy brocade threads.
	backDeep := tfbvlRGB{0.19, 0.022, 0.042}
	backMid := tfbvlRGB{0.31, 0.040, 0.068}
	brocadeBurgundy := tfbvlRGB{0.48, 0.085, 0.115}
	goldDark := tfbvlRGB{0.62, 0.45, 0.15}
	goldBright := tfbvlRGB{0.88, 0.72, 0.32}
	if opts.HasTint {
		backDeep, backMid, brocadeBurgundy, _ = tfbvlTintPalette(opts.TintRGB)
		// Keep gold brocade harmonizing with the tinted velvet backing.
		goldDark = tfbvlLerpRGB(tfbvlRGB{0.62, 0.45, 0.15}, opts.TintRGB, 0.18)
		goldBright = tfbvlLerpRGB(tfbvlRGB{0.88, 0.72, 0.32}, opts.TintRGB, 0.10)
	}

	// Evaluate primary medallion lattice and half-drop (0.5, 0.5) interlocking Baroque ogee lattice.
	fu := u * float64(rep)
	fv := v * float64(rep)
	m1, g1, o1 := tfbvlBaroqueMedallion(fu, fv)
	m2, g2, o2 := tfbvlBaroqueMedallion(fu+0.5, fv+0.5)

	motif := tfbvlSmoothMax(m1, m2, 0.06)
	goldMask := tfbvlSmoothMax(g1, g2, 0.05)
	ogeeFrame := tfbvlSmoothMax(o1, o2, 0.04)

	// Combined raised brocade mask (motif + filigree ogee lattice).
	raised := tfbvlClamp01(tfbvlSmoothMax(motif, ogeeFrame, 0.04))
	// Crisp embossed bevel along motif perimeter.
	bevel := tfbvlSmoothstep(0.18, 0.58, raised)
	edgeBand := tfbvlClamp01(bevel * (1.0 - bevel) * 4.0)

	// Fine woven brocade warp/weft thread structure on raised motifs (band-limited to avoid Nyquist aliasing).
	threadFreq := float64(rep * 24)
	// Warp threads run across u and are sampled by the width, weft threads across v by the height, and the diagonal twill by the shorter side.
	threadAAX := 1.0 - tfbvlSmoothstep(float64(opts.Width)*0.15, float64(opts.Width)*0.40, threadFreq)
	threadAAY := 1.0 - tfbvlSmoothstep(float64(opts.Height)*0.15, float64(opts.Height)*0.40, threadFreq)
	twillFreq := float64(rep * 18)
	twillSide := float64(min(opts.Width, opts.Height))
	twillAA := 1.0 - tfbvlSmoothstep(twillSide*0.15, twillSide*0.40, twillFreq)
	warp := 0.5 + 0.5*threadAAX*math.Sin(2.0*math.Pi*u*threadFreq)
	weft := 0.5 + 0.5*threadAAY*math.Sin(2.0*math.Pi*v*threadFreq)
	// Satin twill rib weave for brocade silk threads.
	twill := 0.5 + 0.5*twillAA*math.Sin(2.0*math.Pi*(u+v)*twillFreq)
	brocadeWeave := 0.45*warp + 0.30*weft + 0.25*twill

	// Soft matte velvet micro-pile on recessed backing.
	mottle := tfbvlPeriodicFBM(u, v, rep, rep, 3, seed^0x1357)
	pileFine := tfbvlPeriodicValueNoise(u, v, rep*32, rep*32, seed^0x2468)
	pileGrain := 0.65*pileFine + 0.35*tfbvlPeriodicValueNoise(u, v, rep*16, rep*24, seed^0x3579)

	// Wear: tarnish on gold threads, frayed erosion on raised edges, antique crevice dust.
	wearMask := 0.0
	tarnish := 0.0
	if opts.Wear > 0 {
		wn := tfbvlPeriodicFBM(u, v, rep*2, rep*2, 4, seed^0x468A)
		wearMask = tfbvlSmoothstep(0.65-opts.Wear*0.38, 0.90-opts.Wear*0.25, wn) * opts.Wear
		tarnish = tfbvlPeriodicFBM(u, v, rep*3, rep*3, 3, seed^0x579B) * opts.Wear
	}

	// Backing velvet color.
	backCol := tfbvlLerpRGB(backDeep, backMid, tfbvlClamp01(0.45*mottle+0.55*pileGrain))
	backCol = tfbvlScaleRGB(backCol, 0.92+0.16*pileFine)

	// Raised brocade color: burgundy silk damask body accented with luminous gold embroidery.
	goldThread := tfbvlLerpRGB(goldDark, goldBright, tfbvlClamp01(0.35+0.50*brocadeWeave+0.15*mottle))
	if tarnish > 0 {
		tarnishCol := tfbvlRGB{0.34, 0.26, 0.14}
		goldThread = tfbvlLerpRGB(goldThread, tarnishCol, tfbvlClamp01(tarnish*0.65))
	}
	burgundyThread := tfbvlScaleRGB(brocadeBurgundy, 0.85+0.30*brocadeWeave)

	goldMix := tfbvlClamp01(tfbvlSmoothstep(0.25, 0.65, goldMask) + ogeeFrame*0.85)
	raisedCol := tfbvlLerpRGB(burgundyThread, goldThread, goldMix)

	// Blend backing and raised brocade; wear slightly erodes raised height & fades motifs.
	effectiveBevel := tfbvlClamp01(bevel * (1.0 - wearMask*0.32))
	col := tfbvlLerpRGB(backCol, raisedCol, effectiveBevel)
	if wearMask > 0 {
		patina := tfbvlRGB{0.28, 0.18, 0.16}
		col = tfbvlLerpRGB(col, patina, wearMask*0.28)
	}

	// Crisp motif relief height: recessed velvet (~0.30..0.42) vs raised brocade (~0.70..0.90).
	backH := 0.32 + 0.08*pileGrain + 0.04*(mottle-0.5)
	raisedH := 0.74 + 0.10*brocadeWeave + 0.06*goldMix
	height := tfbvlLerp(backH, raisedH, effectiveBevel)
	height = tfbvlClamp01(height)

	// Roughness: deep matte velvet backing (~0.84..0.93) vs smoother silk-gold brocade (~0.34..0.54).
	backRough := 0.87 + 0.06*(1.0-pileGrain) - 0.03*mottle
	brocadeRough := tfbvlLerp(0.54, 0.35, goldMix) + 0.07*(1.0-brocadeWeave) + tarnish*0.18
	rough := tfbvlLerp(backRough, brocadeRough, effectiveBevel)
	rough = tfbvlClamp01(rough)

	// Strong crevice AO tucked right around the embossed motif perimeter.
	crevice := tfbvlClamp01(edgeBand*0.55 + (1.0-effectiveBevel)*0.18 + (1.0-pileGrain)*0.10 + wearMask*0.12)

	// Anisotropic normal detail: velvet pile on backing, directional satin weave on brocade.
	anisoX := tfbvlLerp((pileFine-0.5)*0.6, (warp-0.5)*1.1, effectiveBevel)
	anisoY := tfbvlLerp((pileGrain-0.5)*0.6, (weft-0.5)*1.1, effectiveBevel)

	return tfbvlSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		crevice:   crevice,
		anisoX:    anisoX,
		anisoY:    anisoY,
	}
}

// tfbvlBaroqueMedallion evaluates one periodic cell of a 4-way symmetrical Baroque floral
// damask medallion and its enclosing curved ogee lattice. Returns (motif, goldAccent, ogeeFrame).
func tfbvlBaroqueMedallion(fu, fv float64) (float64, float64, float64) {
	// Wrap into [-0.5, 0.5) for exact tile periodicity.
	dx := fu - math.Floor(fu) - 0.5
	dy := fv - math.Floor(fv) - 0.5
	ax := math.Abs(dx)
	ay := math.Abs(dy)

	r := math.Hypot(dx, dy)
	phi := math.Atan2(dy, dx)

	// 1. Curved ogee diamond frame enclosing the medallion.
	ogeeCurve := 0.5 * math.Pow(math.Sin(math.Pi*ay), 1.35)
	ogeeDist := math.Abs(ax - (0.5 - ogeeCurve))
	ogeeBand := 1.0 - tfbvlSmoothstep(0.016, 0.042, ogeeDist)
	// Fine secondary inner pinstripe parallel to the ogee frame.
	ogeeInner := 1.0 - tfbvlSmoothstep(0.008, 0.022, math.Abs(ogeeDist-0.046))
	// Filigree beading dots along the ogee curve.
	beadPhase := math.Abs(math.Sin(ay * math.Pi * 8.0))
	ogeeBeads := (1.0 - tfbvlSmoothstep(0.010, 0.026, math.Abs(ogeeDist-0.024))) * tfbvlSmoothstep(0.65, 0.92, beadPhase)
	ogeeFrame := tfbvlClamp01(math.Max(ogeeBand*0.92, math.Max(ogeeInner*0.65, ogeeBeads*0.85)))

	// 2. Central 8-petal Baroque floral rosette.
	petalRadius := 0.145 + 0.042*math.Cos(8.0*phi) + 0.026*math.Cos(4.0*phi)
	rosette := 1.0 - tfbvlSmoothstep(petalRadius-0.024, petalRadius+0.014, r)
	// Carved inner jewel ring inside the rosette.
	innerCut := tfbvlSmoothstep(0.042, 0.068, r) * (1.0 - tfbvlSmoothstep(0.072, 0.098, r))
	centerGem := 1.0 - tfbvlSmoothstep(0.032, 0.052, r)
	rosetteEmbossed := tfbvlClamp01(math.Max(rosette*(1.0-0.55*innerCut), centerGem))

	// 3. Vertical crown / fleur-de-lis finial at top and bottom of medallion.
	// Narrow stem flaring into scrolled volute tips around ay = 0.25..0.38.
	finialWidth := 0.032 + 0.055*math.Exp(-math.Pow((ay-0.29)/0.075, 2.0)) - 0.018*math.Exp(-math.Pow((ay-0.20)/0.04, 2.0))
	finialMaskY := tfbvlSmoothstep(0.11, 0.16, ay) * (1.0 - tfbvlSmoothstep(0.36, 0.42, ay))
	finial := (1.0 - tfbvlSmoothstep(finialWidth-0.015, finialWidth+0.015, ax)) * finialMaskY

	// 4. Symmetrical flanking S-scroll acanthus leaves curving outward along the waist.
	leafX := 0.17 + 0.065*math.Sin(ay*math.Pi*4.0)
	leafY := 0.12 + 0.055*math.Cos(ax*math.Pi*4.0)
	leafDist := math.Hypot((ax-leafX)*1.35, (ay-leafY)*1.05)
	acanthus := 1.0 - tfbvlSmoothstep(0.042, 0.078, leafDist)
	// Secondary outer scroll curl.
	curlDist := math.Hypot((ax-0.24)*1.4, (ay-0.23)*1.4)
	curl := 1.0 - tfbvlSmoothstep(0.028, 0.056, curlDist)

	motif := tfbvlClamp01(tfbvlSmoothMax(rosetteEmbossed, tfbvlSmoothMax(finial, tfbvlSmoothMax(acanthus, curl, 0.04), 0.04), 0.04))

	// Gold brocade highlights accentuate the rosette crown, center gem, finial ribs, and scroll tips.
	petalRim := tfbvlSmoothstep(petalRadius-0.048, petalRadius-0.016, r) * rosette
	goldAccent := tfbvlClamp01(math.Max(centerGem, math.Max(petalRim*0.95, math.Max(finial*0.85, curl*0.90))))

	return motif, goldAccent, ogeeFrame
}

// tfbvlEvalCrushed synthesizes dramatic gothic midnight-indigo crushed velvet with organic
// irregular swirled fold-creases where flattened pile catches light differently from upright tufts.
func tfbvlEvalCrushed(u, v float64, opts tfbvlOptions) tfbvlSample {
	rep := opts.Repeat
	seed := uint64(opts.Seed)

	// Dramatic gothic midnight-indigo crushed velvet palette.
	tuftDeep := tfbvlRGB{0.032, 0.036, 0.110}
	midIndigo := tfbvlRGB{0.088, 0.098, 0.255}
	crushSheen := tfbvlRGB{0.31, 0.34, 0.62}
	wearSlate := tfbvlRGB{0.19, 0.21, 0.34}
	if opts.HasTint {
		tuftDeep, midIndigo, crushSheen, wearSlate = tfbvlTintPalette(opts.TintRGB)
	}

	// Swirling domain warp for organic irregular crushed patches and fold-creases.
	swirlX := tfbvlPeriodicFBM(u, v, rep, rep, 4, seed^0xC101) - 0.5
	swirlY := tfbvlPeriodicFBM(u, v, rep, rep, 4, seed^0xC202) - 0.5
	// Second rotational swirl octave for realistic twisted velvet folds.
	swirlX2 := tfbvlPeriodicFBM(tfbvlWrap01(u+swirlY*0.18), tfbvlWrap01(v-swirlX*0.18), rep*2, rep*2, 3, seed^0xC303) - 0.5
	swirlY2 := tfbvlPeriodicFBM(tfbvlWrap01(u-swirlX*0.18), tfbvlWrap01(v+swirlY*0.18), rep*2, rep*2, 3, seed^0xC404) - 0.5

	wu := tfbvlWrap01(u + swirlX*0.20 + swirlX2*0.07)
	wv := tfbvlWrap01(v + swirlY*0.20 + swirlY2*0.07)

	// Periodic Worley cellular patches give distinct crushed nap facets with sharp fold boundaries.
	f1, edgeDist, cellHash := tfbvlPeriodicWorley(wu, wv, rep*2, rep*2, seed^0xC505)

	// Organic swirled fold-creases from periodic ridged FBM + Worley cell boundaries.
	ridge1 := tfbvlPeriodicRidgedFBM(wu, wv, rep*2, rep*2, 4, seed^0xC606)
	ridge2 := tfbvlPeriodicRidgedFBM(u, v, rep, rep, 3, seed^0xC707)
	creaseValley := 1.0 - tfbvlSmoothstep(0.02, 0.20, edgeDist)
	foldCrease := tfbvlClamp01(0.55*creaseValley + 0.45*tfbvlSmoothstep(0.58, 0.92, ridge1))

	// Per-patch crushed pile orientation & flatness (flattened patches catch silvery sheen;
	// upright tufts stay deep velvety midnight-indigo).
	patchAngle := cellHash * 2.0 * math.Pi
	px := math.Cos(patchAngle)
	py := math.Sin(patchAngle)
	patchLight := 0.5 + 0.5*(px*0.80+py*0.60)

	// Continuous crush flatness blends patch orientation with swirled fold waves.
	flatness := tfbvlClamp01(0.52*patchLight + 0.30*ridge2 + 0.18*(1.0-f1))
	// Deep fold creases suppress flattened sheen so creases read dark and dramatic.
	sheen := tfbvlSmoothstep(0.28, 0.84, flatness) * (1.0 - 0.65*creaseValley)

	// Fine anisotropic crushed fiber streaks + upright tuft micro-fuzz.
	streakA := tfbvlPeriodicValueNoise(wu, wv, rep*32, rep*10, seed^0xC808)
	streakB := tfbvlPeriodicValueNoise(wv, wu, rep*32, rep*10, seed^0xC909)
	crushedFiber := tfbvlLerp(streakB, streakA, 0.5+0.5*px)
	uprightFuzz := tfbvlPeriodicValueNoise(u, v, rep*44, rep*44, seed^0xCA0A)
	microDetail := tfbvlLerp(uprightFuzz, crushedFiber, sheen)

	// Wear: abraded fold ridges and soft dusty aging in deep creases.
	wearMask := 0.0
	if opts.Wear > 0 {
		wn := tfbvlPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0xCB0B)
		wearMask = tfbvlClamp01((0.55*wn + 0.45*ridge1) * opts.Wear)
	}

	// Albedo: dramatic high-contrast gothic indigo shifting from ink-dark tufts to cool silvery sheen.
	var col tfbvlRGB
	if sheen < 0.45 {
		col = tfbvlLerpRGB(tuftDeep, midIndigo, sheen/0.45)
	} else {
		col = tfbvlLerpRGB(midIndigo, crushSheen, (sheen-0.45)/0.55)
	}
	// Deepen sharp fold troughs.
	col = tfbvlScaleRGB(col, (0.76+0.28*microDetail)*(1.0-0.38*creaseValley))
	if wearMask > 0 {
		col = tfbvlLerpRGB(col, wearSlate, wearMask*0.42)
	}

	// Height: billowing upright tufts (~0.72) vs compressed crushed facets (~0.48) and deep creases (~0.20).
	tuftHeight := 0.68 - 0.22*sheen + 0.14*(ridge2-0.5)
	height := tuftHeight - 0.30*foldCrease + 0.10*(microDetail-0.5)
	height = tfbvlClamp01(height)

	// Roughness: stark crushed-velvet specular contrast — flattened pile (~0.40..0.56) vs upright matte tufts (~0.84..0.94).
	rough := 0.90 - 0.46*sheen + 0.08*creaseValley + 0.05*(0.5-microDetail)
	if wearMask > 0 {
		rough = tfbvlLerp(rough, 0.76, wearMask*0.35)
	}
	rough = tfbvlClamp01(rough)

	// Crevice AO: strong occlusion inside irregular fold creases and between upright tufts.
	crevice := tfbvlClamp01(creaseValley*0.58 + foldCrease*0.26 + (1.0-microDetail)*0.12)

	// Strong per-patch anisotropic normal tilt so crushed facets catch directional light dramatically.
	anisoX := px * (0.40 + 0.60*sheen) * (0.65 + 0.70*(crushedFiber-0.5))
	anisoY := py * (0.40 + 0.60*sheen) * (0.65 + 0.70*(crushedFiber-0.5))

	return tfbvlSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		crevice:   crevice,
		anisoX:    anisoX,
		anisoY:    anisoY,
	}
}

func tfbvlTintPalette(base tfbvlRGB) (deep, mid, sheen, worn tfbvlRGB) {
	deep = tfbvlRGB{
		r: tfbvlClamp01(base.r * 0.42),
		g: tfbvlClamp01(base.g * 0.42),
		b: tfbvlClamp01(base.b * 0.42),
	}
	mid = tfbvlRGB{
		r: tfbvlClamp01(base.r),
		g: tfbvlClamp01(base.g),
		b: tfbvlClamp01(base.b),
	}
	sheen = tfbvlRGB{
		r: tfbvlClamp01(base.r*0.72 + 0.34),
		g: tfbvlClamp01(base.g*0.72 + 0.34),
		b: tfbvlClamp01(base.b*0.72 + 0.34),
	}
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	desat := tfbvlRGB{luma, luma, luma}
	worn = tfbvlLerpRGB(base, desat, 0.48)
	worn = tfbvlScaleRGB(worn, 0.85)
	return deep, mid, sheen, worn
}

// --- Strictly Periodic Toroidal Noise Primitives ---

func tfbvlWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x >= 1.0 {
		return 0.0
	}
	return x
}

func tfbvlWrapInt(x, period int) int {
	r := x % period
	if r < 0 {
		r += period
	}
	return r
}

func tfbvlHash2(ix, iy int, seed uint64) float64 {
	h := uint64(ix)*0x9E3779B185EBCA87 ^ uint64(iy)*0xC2B2AE3D27D4EB4F ^ seed*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfbvlPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := tfbvlWrap01(u) * float64(px)
	fy := tfbvlWrap01(v) * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	// Quintic C2 fade curve.
	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tfbvlWrapInt(ix, px)
	x1 := tfbvlWrapInt(ix+1, px)
	y0 := tfbvlWrapInt(iy, py)
	y1 := tfbvlWrapInt(iy+1, py)

	n00 := tfbvlHash2(x0, y0, seed)
	n10 := tfbvlHash2(x1, y0, seed)
	n01 := tfbvlHash2(x0, y1, seed)
	n11 := tfbvlHash2(x1, y1, seed)

	nx0 := tfbvlLerp(n00, n10, sx)
	nx1 := tfbvlLerp(n01, n11, sx)
	return tfbvlLerp(nx0, nx1, sy)
}

func tfbvlPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		sum += amp * tfbvlPeriodicValueNoise(u, v, curPX, curPY, seed+uint64(i)*0x9E3779B9)
		ampSum += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tfbvlPeriodicRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		n := tfbvlPeriodicValueNoise(u, v, curPX, curPY, seed+uint64(i)*0x7F4A7C15)
		r := 1.0 - math.Abs(2.0*n-1.0)
		r *= r
		sum += amp * r
		ampSum += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tfbvlPeriodicWorley(u, v float64, px, py int, seed uint64) (f1, edgeDist, cellHash float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := tfbvlWrap01(u) * float64(px)
	fy := tfbvlWrap01(v) * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	d1 := 1e9
	d2 := 1e9
	bestHash := 0.0

	for oy := -1; oy <= 1; oy++ {
		cy := tfbvlWrapInt(iy+oy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := tfbvlWrapInt(ix+ox, px)
			jx := tfbvlHash2(cx, cy, seed^0x1337)
			jy := tfbvlHash2(cx, cy, seed^0x7331)
			dx := float64(ox) + jx - tx
			dy := float64(oy) + jy - ty
			d := math.Hypot(dx, dy)
			if d < d1 {
				d2 = d1
				d1 = d
				bestHash = tfbvlHash2(cx, cy, seed^0x5A5A)
			} else if d < d2 {
				d2 = d
			}
		}
	}
	return tfbvlClamp01(d1), tfbvlClamp01(d2 - d1), bestHash
}

// --- Math & Image Utilities ---

func tfbvlClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfbvlLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfbvlLerpRGB(a, b tfbvlRGB, t float64) tfbvlRGB {
	return tfbvlRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tfbvlScaleRGB(c tfbvlRGB, s float64) tfbvlRGB {
	return tfbvlRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tfbvlSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tfbvlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tfbvlSmoothMax(a, b, k float64) float64 {
	if k <= 0 {
		return math.Max(a, b)
	}
	h := math.Max(k-math.Abs(a-b), 0.0) / k
	return math.Max(a, b) + h*h*k*0.25
}

func tfbvlToByte(v float64) uint8 {
	v = tfbvlClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tfbvlSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0.0
	for y := 0; y < h; y++ {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		sum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
		count += 3.0 * 255.0
	}
	for x := 0; x < w; x++ {
		oT := x * 4
		oB := (h-1)*img.Stride + x*4
		sum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
		count += 3.0 * 255.0
	}
	if count == 0 {
		return 0
	}
	return sum / count
}

func tfbvlWritePNG(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create parent dir for %s: %w", path, err)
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
