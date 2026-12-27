package texr

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	ttrcrDefaultSize   = 512
	ttrcrMinSize       = 16
	ttrcrMaxSize       = 4096
	ttrcrDefaultRepeat = 4
	ttrcrMinRepeat     = 1
	ttrcrMaxRepeat     = 32
	ttrcrDefaultStyle  = "spanish-barrel"
	ttrcrDefaultWear   = 0.35
	ttrcrMinWear       = 0.0
	ttrcrMaxWear       = 1.0
	ttrcrDefaultSeed   = int64(42)
)

var ttrcrStyles = []string{"spanish-barrel", "tuscan-barrel", "imperial-barrel"}

// ttrcrVariant is the generator kiln gen tex terracottaroof ran before it was merged into roof: these values draw what it drew, with the defaults and ranges it had.
var ttrcrVariant = clikit.Variant{Command: &clikit.Command{Define: ttrcrDefine, Out: clikit.OutMaps}, Values: ttrcrStyles, Usage: map[string]string{
	"repeat": "tile courses per tile, 1..32",
	"tint":   "clay or glaze base #RRGGBB hex color override",
}}

type ttrcrOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type ttrcrResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"mode"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type ttrcrRGB struct {
	r, g, b float64
}

type ttrcrMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	ContrastStdDev   float64
	SeamlessEdgeDiff float64
}

func ttrcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "mode", ttrcrDefaultStyle, "terracotta roof tile `style` ("+strings.Join(ttrcrStyles, ", ")+")")
	size := clikit.SizeVar(fs, ttrcrDefaultSize, ttrcrMinSize, ttrcrMaxSize)
	fs.IntVar(&repeat, "repeat", ttrcrDefaultRepeat, fmt.Sprintf("tile course `repeats` per seamless texture (%d..%d)", ttrcrMinRepeat, ttrcrMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for clay or glaze base")
	fs.Float64Var(&wear, "wear", ttrcrDefaultWear, fmt.Sprintf("weathering, dust, lichen, moss, and glaze wear `intensity` (%g..%g)", ttrcrMinWear, ttrcrMaxWear))
	fs.Int64Var(&seed, "seed", ttrcrDefaultSeed, "deterministic integer `seed` for tile variation and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex roof takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex roof requires -o <folder or albedo.png>")
		}

		style, err := ttrcrParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < ttrcrMinRepeat || repeat > ttrcrMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", ttrcrMinRepeat, ttrcrMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < ttrcrMinWear || wear > ttrcrMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", ttrcrMinWear, ttrcrMaxWear, wear)
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := ttrcrParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := ttrcrOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		maps, err := ttrcrSynthesize(opts)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(clikit.MapDir(outDir), 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", clikit.MapDir(outDir), err)
		}

		albedoPath := clikit.MapPath(outDir, "albedo")
		normalPath := clikit.MapPath(outDir, "normal")
		roughnessPath := clikit.MapPath(outDir, "roughness")
		aoPath := clikit.MapPath(outDir, "ao")
		heightPath := clikit.MapPath(outDir, "height")

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{albedoPath, maps.Albedo},
			{normalPath, maps.Normal},
			{roughnessPath, maps.Roughness},
			{aoPath, maps.AO},
			{heightPath, maps.Height},
		}
		for _, item := range toWrite {
			if err := ttrcrWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := ttrcrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texroof"},
			OutDir:           clikit.MapDir(outDir),
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughnessPath,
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
			ContrastStdDev:   maps.ContrastStdDev,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				outDir, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttrcrParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "spanish-barrel", "tuscan-barrel", "imperial-barrel":
		return v, nil
	default:
		return "", fmt.Errorf("expected %s, got %q", strings.Join(ttrcrStyles, ", "), s)
	}
}

func ttrcrParseHexColor(s string) (ttrcrRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return ttrcrRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return ttrcrRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return ttrcrRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func ttrcrWritePNG(path string, img *image.NRGBA) error {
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

func ttrcrSynthesize(opts ttrcrOptions) (*ttrcrMaps, error) {
	var (
		hasTint bool
		tintRGB ttrcrRGB
	)
	if opts.Tint != "" {
		c, err := ttrcrParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		hasTint = true
		tintRGB = c
	}

	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, w*h)

	// Two barrel columns per course repeat yields authentic ~2:1 barrel tile aspect ratios.
	cols := opts.Repeat * 2
	rows := opts.Repeat
	seedU := uint64(opts.Seed) ^ 0x9E3779B97F4A7C15

	var (
		sumLuma    float64
		sumLumaSq  float64
		sumRough   float64
		sumAO      float64
		sumHeight  float64
		totalCount = float64(w * h)
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)

			colRGB, hVal, roughVal, aoVal := ttrcrEvalPixel(
				u, v, cols, rows, opts.Style, opts.Wear, hasTint, tintRGB, seedU,
			)

			hVal = ttrcrClamp01(hVal)
			roughVal = ttrcrClamp01(roughVal)
			aoVal = ttrcrClamp01(aoVal)
			colRGB = ttrcrClampRGB(colRGB)

			heights[y*w+x] = hVal

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = ttrcrFloatToByte(colRGB.r)
			albedoImg.Pix[off+1] = ttrcrFloatToByte(colRGB.g)
			albedoImg.Pix[off+2] = ttrcrFloatToByte(colRGB.b)
			albedoImg.Pix[off+3] = 255

			rb := ttrcrFloatToByte(roughVal)
			roughImg.Pix[off] = rb
			roughImg.Pix[off+1] = rb
			roughImg.Pix[off+2] = rb
			roughImg.Pix[off+3] = 255

			ab := ttrcrFloatToByte(aoVal)
			aoImg.Pix[off] = ab
			aoImg.Pix[off+1] = ab
			aoImg.Pix[off+2] = ab
			aoImg.Pix[off+3] = 255

			hb := ttrcrFloatToByte(hVal)
			heightImg.Pix[off] = hb
			heightImg.Pix[off+1] = hb
			heightImg.Pix[off+2] = hb
			heightImg.Pix[off+3] = 255

			luma := 0.2126*colRGB.r + 0.7152*colRGB.g + 0.0722*colRGB.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumRough += roughVal
			sumAO += aoVal
			sumHeight += hVal
		}
	}

	// Derive seamless tangent-space normal map from height field via periodic Sobel filter.
	// Each axis spans one tile, so its slope scales with its own side.
	normalStrengthX := min(max(3.4*math.Sqrt(float64(w)/256.0), 1.8), 6.5)
	normalStrengthY := min(max(3.4*math.Sqrt(float64(h)/256.0), 1.8), 6.5)
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heights[ym*w+xm]
			tc := heights[ym*w+x]
			tr := heights[ym*w+xp]
			ml := heights[y*w+xm]
			mr := heights[y*w+xp]
			bl := heights[yp*w+xm]
			bc := heights[yp*w+x]
			br := heights[yp*w+xp]

			dhdx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dhdy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dhdx * normalStrengthX
			ny := -dhdy * normalStrengthY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := normalImg.PixOffset(x, y)
			normalImg.Pix[off] = ttrcrFloatToByte(nx*0.5 + 0.5)
			normalImg.Pix[off+1] = ttrcrFloatToByte(ny*0.5 + 0.5)
			normalImg.Pix[off+2] = ttrcrFloatToByte(nz*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	meanLuma := sumLuma / totalCount
	variance := sumLumaSq/totalCount - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	return &ttrcrMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    ttrcrRound4(meanLuma),
		MeanRoughness:    ttrcrRound4(sumRough / totalCount),
		MeanAO:           ttrcrRound4(sumAO / totalCount),
		MeanHeight:       ttrcrRound4(sumHeight / totalCount),
		ContrastStdDev:   ttrcrRound4(math.Sqrt(variance)),
		SeamlessEdgeDiff: ttrcrRound4(ttrcrSeamlessEdgeDiff(albedoImg)),
	}, nil
}

func ttrcrEvalPixel(
	u, v float64,
	cols, rows int,
	style string,
	wear float64,
	hasTint bool,
	tintRGB ttrcrRGB,
	seed uint64,
) (ttrcrRGB, float64, float64, float64) {
	// Periodic micro-wobble for handmade clay imperfection (minimal on precision-molded imperial tiles).
	wobbleAmp := 0.014
	if style == "tuscan-barrel" {
		wobbleAmp = 0.022
	} else if style == "imperial-barrel" {
		wobbleAmp = 0.004
	}
	wobbleU := (ttrcrFBM(u, v, cols*2, rows*2, 2, seed+11) - 0.5) * wobbleAmp
	wobbleV := (ttrcrFBM(u, v, cols*2, rows*2, 2, seed+23) - 0.5) * wobbleAmp * 0.7

	// Shift by 0.5 tile so image edges fall on smooth barrel crowns rather than hard step seams.
	uf := (u+wobbleU)*float64(cols) + 0.5
	vf := (v+wobbleV)*float64(rows) + 0.5

	colIdx := ttrcrMod(int(math.Floor(uf)), cols)
	rowIdx := ttrcrMod(int(math.Floor(vf)), rows)
	lu := uf - math.Floor(uf)
	lv := vf - math.Floor(vf)

	// Per-tile deterministic attributes.
	tileHash := ttrcrHash2(colIdx, rowIdx, seed+101)
	tileRandA := ttrcrHashFloat(tileHash)
	tileRandB := ttrcrHashFloat(ttrcrMix64(tileHash ^ 0xA5A5A5A5A5A5A5A5))
	tileRandC := ttrcrHashFloat(ttrcrMix64(tileHash ^ 0x5A5A5A5A5A5A5A5A))
	tileRandD := ttrcrHashFloat(ttrcrMix64(tileHash ^ 0x3C3C3C3C3C3C3C3C))

	// Slight barrel taper: classic mission tiles are slightly wider at the downslope eaves lip.
	capHalf := 0.76 + 0.05*lv
	if style == "imperial-barrel" {
		capHalf = 0.73 + 0.02*lv
	}

	dx := (lu - 0.5) * 2.0 // [-1, 1]
	absDX := math.Abs(dx)

	// Cross-sectional profile: raised semi-cylindrical cap over concave pan valley.
	var (
		crossH      float64
		valleyMask  float64 // 1 in deep valley between barrels, 0 on crown
		crownFactor float64 // 1 at top center of barrel
	)
	if absDX < capHalf {
		t := absDX / capHalf
		// Smooth half-cylinder profile with softly beveled side skirt.
		arch := math.Sqrt(math.Max(0.0, 1.0-t*t*0.90))
		skirt := 1.0 - ttrcrSmoothstep(0.84, 1.0, t)*0.28
		crossH = 0.24 + 0.66*arch*skirt
		valleyMask = ttrcrSmoothstep(0.76, 1.0, t) * 0.75
		crownFactor = math.Pow(math.Max(0.0, 1.0-t*t), 1.3)
	} else {
		// Exposed concave pan channel between adjacent barrel tiles.
		panT := (absDX - capHalf) / math.Max(1e-5, 1.0-capHalf) // 0 at barrel edge, 1 at center of valley
		panCurve := 0.14 + 0.09*(1.0-math.Sin(panT*math.Pi*0.5))
		crossH = panCurve
		valleyMask = 0.75 + 0.25*math.Sin(panT*math.Pi*0.5)
		crownFactor = 0.0
	}

	// Longitudinal overlapping course ramp (lv=0 tucked under upper course, lv=1 raised eaves lip).
	courseRamp := 0.74 + 0.26*lv

	// Rounded downslope eaves lip drop at lv in [0.91, 1.0].
	lipRoll := ttrcrSmoothstep(0.91, 1.0, lv)
	lipDrop := lipRoll * lipRoll * 0.34

	// Subtle decorative double-beaded eaves ridge for glazed imperial roof tiles.
	imperialBead := 0.0
	if style == "imperial-barrel" && absDX < capHalf {
		beadA := math.Exp(-math.Pow((lv-0.88)/0.028, 2.0))
		beadB := math.Exp(-math.Pow((lv-0.81)/0.020, 2.0)) * 0.55
		imperialBead = (beadA + beadB) * 0.065 * (0.45 + 0.55*crownFactor)
	}

	// Per-tile hand-laid height offset and slight tilt.
	jitterScale := 0.045
	if style == "tuscan-barrel" {
		jitterScale = 0.075
	} else if style == "imperial-barrel" {
		jitterScale = 0.015
	}
	tileOffset := (tileRandA - 0.5) * jitterScale

	// Periodic multi-scale surface noise for fired clay porosity and mineral grain.
	fbmCoarse := ttrcrFBM(u, v, cols*2, rows*2, 3, seed+211)
	fbmFine := ttrcrFBM(u, v, cols*8, rows*8, 3, seed+307)
	microGrain := ttrcrValueNoise(u, v, cols*16, rows*16, seed+409)

	// Under-lip shadow trough cast by the overlapping upper course onto lv near 0.
	underLipShadow := math.Exp(-lv / 0.075)
	if style == "imperial-barrel" {
		// Crisper, tighter eaves shadow on glazed imperial courses.
		underLipShadow = math.Exp(-lv / 0.058)
	}
	lipSeam := math.Exp(-lv/0.022) + math.Exp(-(1.0-lv)/0.018)*0.65
	lipSeam = ttrcrClamp01(lipSeam)

	// Edge chipping along tile lips when worn (primarily on unglazed clay styles).
	chipMask := 0.0
	if style != "imperial-barrel" && wear > 0.01 && lv > 0.84 {
		chipNoise := ttrcrFBM(u, v, cols*10, rows*10, 2, seed+503)
		chipThresh := 0.78 - wear*0.24
		if chipNoise > chipThresh {
			chipMask = ttrcrSmoothstep(chipThresh, chipThresh+0.12, chipNoise) * ttrcrSmoothstep(0.84, 0.96, lv)
		}
	}

	// Base height assembly.
	height := crossH*courseRamp - lipDrop + imperialBead + tileOffset
	if style == "imperial-barrel" {
		height += (fbmCoarse - 0.5) * 0.012
	} else {
		height += (fbmCoarse-0.5)*0.032 + (fbmFine-0.5)*0.018 + (microGrain-0.5)*0.010
	}
	height -= chipMask * 0.075
	height -= lipSeam * 0.055

	// Ambient occlusion: deep in under-lip shadow troughs and inter-barrel valleys, bright on crowns.
	ao := 1.0 - 0.58*underLipShadow - 0.36*valleyMask - 0.16*lipSeam
	ao -= chipMask * 0.12
	ao += crownFactor * 0.06
	ao = ttrcrClamp(ao, 0.12, 1.0)

	// Style-specific albedo, roughness, and weathering layers.
	var (
		albedo    ttrcrRGB
		roughness float64
	)

	switch style {
	case "spanish-barrel":
		albedo, roughness = ttrcrShadeSpanish(
			u, v, cols, rows, wear, hasTint, tintRGB,
			tileRandA, tileRandB, tileRandC,
			crownFactor, valleyMask, underLipShadow, lipSeam, chipMask,
			fbmCoarse, fbmFine, microGrain, seed,
		)
	case "tuscan-barrel":
		var mossBump float64
		albedo, roughness, mossBump = ttrcrShadeTuscan(
			u, v, cols, rows, wear, hasTint, tintRGB,
			tileRandA, tileRandB, tileRandC, tileRandD,
			crownFactor, valleyMask, underLipShadow, lipSeam, chipMask,
			fbmCoarse, fbmFine, microGrain, seed,
		)
		height += mossBump
	case "imperial-barrel":
		var crazeGroove float64
		albedo, roughness, crazeGroove = ttrcrShadeImperial(
			u, v, cols, rows, wear, hasTint, tintRGB,
			tileRandA, tileRandB, tileRandC,
			crownFactor, valleyMask, underLipShadow, lipSeam,
			fbmCoarse, fbmFine, seed,
		)
		height -= crazeGroove
	}

	return albedo, height, roughness, ao
}

func ttrcrShadeSpanish(
	u, v float64,
	cols, rows int,
	wear float64,
	hasTint bool,
	tintRGB ttrcrRGB,
	tileRandA, tileRandB, tileRandC float64,
	crownFactor, valleyMask, underLipShadow, lipSeam, chipMask float64,
	fbmCoarse, fbmFine, microGrain float64,
	seed uint64,
) (ttrcrRGB, float64) {
	// Classic warm burnt-sienna mission clay palette.
	clayWarm := ttrcrRGB{0.73, 0.33, 0.19}
	clayDeep := ttrcrRGB{0.56, 0.23, 0.13}
	claySun := ttrcrRGB{0.81, 0.42, 0.25}

	base := ttrcrLerpRGB(clayDeep, clayWarm, 0.35+0.65*tileRandA)
	base = ttrcrLerpRGB(base, claySun, tileRandB*0.35)
	if hasTint {
		base = ttrcrApplyTint(base, tintRGB, 0.78)
	}

	// Kiln-fired mottling and porous clay grain.
	mottle := (fbmCoarse-0.5)*0.16 + (fbmFine-0.5)*0.10 + (microGrain-0.5)*0.06
	base = ttrcrScaleRGB(base, 1.0+mottle)

	// Sun-warmed crown highlight & deeper clay tone on lower skirts.
	base = ttrcrLerpRGB(base, ttrcrScaleRGB(base, 1.12), crownFactor*0.38)

	// Freshly chipped edge reveals slightly paler raw terracotta interior.
	if chipMask > 0 {
		rawClay := ttrcrLerpRGB(base, ttrcrRGB{0.84, 0.54, 0.38}, 0.55)
		base = ttrcrLerpRGB(base, rawClay, chipMask*0.75)
	}

	// Weathering: soot/dust in valleys & under-lip shadows, chalky mineral efflorescence.
	dustNoise := ttrcrFBM(u, v, cols*3, rows*3, 3, seed+601)
	sootMask := ttrcrClamp01((valleyMask*0.65 + underLipShadow*0.75) * (0.45 + 0.55*dustNoise) * (0.25 + 0.75*wear))
	sootColor := ttrcrRGB{0.18, 0.13, 0.10}
	base = ttrcrLerpRGB(base, sootColor, sootMask*0.58)

	chalkNoise := ttrcrFBM(u, v, cols*5, rows*5, 2, seed+617)
	chalkMask := ttrcrSmoothstep(0.66, 0.86, chalkNoise) * wear * 0.26 * (0.5 + 0.5*crownFactor)
	base = ttrcrLerpRGB(base, ttrcrRGB{0.78, 0.72, 0.64}, chalkMask)

	// Deep dark under-lip shadow trough & seam darkening.
	shadowMul := 1.0 - 0.56*underLipShadow - 0.26*valleyMask - 0.22*lipSeam
	base = ttrcrScaleRGB(base, ttrcrClamp(shadowMul, 0.18, 1.0))

	// Porous fired-clay roughness: matte ceramic ~0.68..0.90.
	rough := 0.73 + (tileRandC-0.5)*0.08 + (fbmFine-0.5)*0.10 + (microGrain-0.5)*0.06
	rough -= crownFactor * 0.05
	rough += sootMask*0.12 + wear*0.08 + chipMask*0.09
	return base, ttrcrClamp(rough, 0.52, 0.96)
}

func ttrcrShadeTuscan(
	u, v float64,
	cols, rows int,
	wear float64,
	hasTint bool,
	tintRGB ttrcrRGB,
	tileRandA, tileRandB, tileRandC, tileRandD float64,
	crownFactor, valleyMask, underLipShadow, lipSeam, chipMask float64,
	fbmCoarse, fbmFine, microGrain float64,
	seed uint64,
) (ttrcrRGB, float64, float64) {
	// Strong tile-to-tile Tuscan villa clay palette: terracotta, warm ochre, pale salmon, sun-bleached buff, aged umber.
	palette := [5]ttrcrRGB{
		{0.75, 0.37, 0.23}, // classic terracotta
		{0.81, 0.58, 0.33}, // warm ochre
		{0.84, 0.54, 0.42}, // sun-washed salmon
		{0.79, 0.67, 0.51}, // sun-bleached buff
		{0.56, 0.32, 0.22}, // aged roasted umber
	}
	idxF := tileRandA * float64(len(palette)-1)
	i0 := int(math.Floor(idxF))
	i1 := i0 + 1
	if i1 >= len(palette) {
		i1 = len(palette) - 1
	}
	base := ttrcrLerpRGB(palette[i0], palette[i1], idxF-float64(i0))
	// Extra per-tile warmth/lightness swing.
	base = ttrcrScaleRGB(base, 0.86+0.28*tileRandB)
	if hasTint {
		base = ttrcrApplyTint(base, tintRGB, 0.65)
	}

	// Sun-bleaching on exposed upper crowns.
	bleach := crownFactor * (0.18 + 0.32*wear) * (0.6 + 0.4*tileRandD)
	sunBleachColor := ttrcrRGB{0.86, 0.79, 0.68}
	base = ttrcrLerpRGB(base, sunBleachColor, bleach)

	// Clay mottling and weathering streaks.
	mottle := (fbmCoarse-0.5)*0.20 + (fbmFine-0.5)*0.12 + (microGrain-0.5)*0.07
	base = ttrcrScaleRGB(base, 1.0+mottle)

	if chipMask > 0 {
		base = ttrcrLerpRGB(base, ttrcrRGB{0.86, 0.66, 0.50}, chipMask*0.70)
	}

	// Lichen speckles via periodic Worley cells on exposed mid/upper tiles.
	f1, _, cellHash := ttrcrWorley(u, v, cols*5, rows*5, seed+701)
	cellProb := ttrcrHashFloat(cellHash)
	lichenActive := ttrcrSmoothstep(0.56-wear*0.34, 0.72-wear*0.26, cellProb)
	lichenRadius := 0.22 + 0.20*ttrcrHashFloat(ttrcrMix64(cellHash^0x123456789ABCDEF))
	lichenMask := (1.0 - ttrcrSmoothstep(lichenRadius*0.55, lichenRadius, f1)) * lichenActive * (0.25 + 0.75*wear) * (1.0 - underLipShadow*0.7)
	lichenColor := ttrcrLerpRGB(ttrcrRGB{0.76, 0.78, 0.56}, ttrcrRGB{0.85, 0.82, 0.62}, ttrcrHashFloat(ttrcrMix64(cellHash^0xF0F0F0F0)))
	base = ttrcrLerpRGB(base, lichenColor, lichenMask*0.78)

	// Dusty olive moss accumulating in overlapping valleys and under-lip shadow troughs.
	mossNoise := ttrcrFBM(u, v, cols*4, rows*4, 3, seed+733)
	mossCrevice := ttrcrClamp01(valleyMask*0.85 + underLipShadow*0.72)
	mossMask := ttrcrSmoothstep(0.46-wear*0.24, 0.72-wear*0.16, mossNoise*0.65+mossCrevice*0.55) * mossCrevice * (0.20 + 0.80*wear)
	mossColor := ttrcrLerpRGB(ttrcrRGB{0.27, 0.33, 0.18}, ttrcrRGB{0.40, 0.43, 0.25}, fbmFine)
	base = ttrcrLerpRGB(base, mossColor, mossMask*0.82)

	// Under-lip shadow trough and valley occlusion.
	shadowMul := 1.0 - 0.50*underLipShadow - 0.24*valleyMask - 0.20*lipSeam
	base = ttrcrScaleRGB(base, ttrcrClamp(shadowMul, 0.20, 1.0))

	// Weathered Tuscan clay is porous, chalky, and matte; moss/lichen push roughness even higher.
	rough := 0.78 + (tileRandC-0.5)*0.10 + (fbmFine-0.5)*0.10 + (microGrain-0.5)*0.06
	rough += wear*0.09 + lichenMask*0.10 + mossMask*0.14 + bleach*0.06
	mossBump := mossMask*0.028 + lichenMask*0.012
	return base, ttrcrClamp(rough, 0.58, 0.98), mossBump
}

func ttrcrShadeImperial(
	u, v float64,
	cols, rows int,
	wear float64,
	hasTint bool,
	tintRGB ttrcrRGB,
	tileRandA, tileRandB, tileRandC float64,
	crownFactor, valleyMask, underLipShadow, lipSeam float64,
	fbmCoarse, fbmFine float64,
	seed uint64,
) (ttrcrRGB, float64, float64) {
	// Glossy glazed imperial gold-amber ceramic roof tiles (override with -tint e.g. #2E7D5B for jade ceramic).
	glazeGold := ttrcrRGB{0.83, 0.59, 0.15}
	glazeAmber := ttrcrRGB{0.68, 0.42, 0.09}
	glazeHighlight := ttrcrRGB{0.94, 0.76, 0.30}

	base := ttrcrLerpRGB(glazeAmber, glazeGold, 0.35+0.65*tileRandA)
	if hasTint {
		base = ttrcrApplyTint(base, tintRGB, 0.88)
		glazeHighlight = ttrcrLerpRGB(base, ttrcrRGB{0.96, 0.96, 0.94}, 0.28)
	}

	// Glaze pooling: slightly deeper, richer color in valleys; brighter luminous glaze on barrel crowns.
	base = ttrcrLerpRGB(base, glazeHighlight, crownFactor*0.36)
	base = ttrcrScaleRGB(base, 1.0+(fbmCoarse-0.5)*0.08+(tileRandB-0.5)*0.06)

	// Subtle ceramic craze-crackle hairline network via periodic Worley F2 - F1 edge distance.
	f1, f2, _ := ttrcrWorley(u, v, cols*6, rows*6, seed+809)
	edgeDist := f2 - f1
	crazeMask := (1.0 - ttrcrSmoothstep(0.012, 0.045, edgeDist)) * (0.45 + 0.55*wear) * (1.0 - valleyMask*0.5)
	crazeDark := ttrcrScaleRGB(base, 0.58)
	base = ttrcrLerpRGB(base, crazeDark, crazeMask*0.55)

	// Subtle weathered dust settling only in deep crevices/eaves when wear > 0.
	dustNoise := ttrcrFBM(u, v, cols*4, rows*4, 2, seed+827)
	dustMask := ttrcrClamp01((valleyMask*0.7 + underLipShadow*0.8) * (0.4 + 0.6*dustNoise) * wear * 0.75)
	base = ttrcrLerpRGB(base, ttrcrRGB{0.24, 0.22, 0.19}, dustMask*0.52)

	// Crisp dark overlapping eaves shadows.
	shadowMul := 1.0 - 0.64*underLipShadow - 0.30*valleyMask - 0.26*lipSeam
	base = ttrcrScaleRGB(base, ttrcrClamp(shadowMul, 0.14, 1.0))

	// Glossy low-roughness ceramic glaze (~0.12..0.34), lowest on specular glaze ridges, higher in craze lines & dust.
	rough := 0.20 + (tileRandC-0.5)*0.05 + (fbmFine-0.5)*0.05
	rough -= crownFactor * 0.08
	rough += wear*0.14 + crazeMask*0.24 + dustMask*0.38 + lipSeam*0.18
	crazeGroove := crazeMask * 0.014
	return base, ttrcrClamp(rough, 0.08, 0.85), crazeGroove
}

func ttrcrApplyTint(base, tint ttrcrRGB, strength float64) ttrcrRGB {
	// Preserve base luminance modulation while shifting chromaticity toward tint.
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 0.02 {
		scale = ttrcrClamp(baseLuma/tintLuma, 0.65, 1.35)
	}
	modulated := ttrcrRGB{
		r: tint.r * (0.55 + 0.45*scale),
		g: tint.g * (0.55 + 0.45*scale),
		b: tint.b * (0.55 + 0.45*scale),
	}
	return ttrcrLerpRGB(base, ttrcrClampRGB(modulated), strength)
}

func ttrcrSeamlessEdgeDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	return sum / float64((w+h)*3*255)
}

func ttrcrFBM(u, v float64, px, py int, octaves int, seed uint64) float64 {
	var (
		sum  float64
		amp  = 0.5
		norm float64
		curX = px
		curY = py
	)
	for i := 0; i < octaves; i++ {
		sum += amp * ttrcrValueNoise(u, v, curX, curY, seed+uint64(i)*1013)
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

func ttrcrValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := ttrcrMod(x0, px)
	iy0 := ttrcrMod(y0, py)
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	n00 := ttrcrHashFloat(ttrcrHash2(ix0, iy0, seed))
	n10 := ttrcrHashFloat(ttrcrHash2(ix1, iy0, seed))
	n01 := ttrcrHashFloat(ttrcrHash2(ix0, iy1, seed))
	n11 := ttrcrHashFloat(ttrcrHash2(ix1, iy1, seed))

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func ttrcrWorley(u, v float64, px, py int, seed uint64) (float64, float64, uint64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	f1 := 1e9
	f2 := 1e9
	var bestHash uint64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := ttrcrMod(nx, px)
			wy := ttrcrMod(ny, py)
			h := ttrcrHash2(wx, wy, seed)
			ox := ttrcrHashFloat(h)
			oy := ttrcrHashFloat(ttrcrMix64(h ^ 0x9E3779B97F4A7C15))

			pxPos := float64(nx) + ox
			pyPos := float64(ny) + oy
			ddx := pxPos - fx
			ddy := pyPos - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)

			if d < f1 {
				f2 = f1
				f1 = d
				bestHash = h
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestHash
}

func ttrcrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func ttrcrMix64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func ttrcrHash2(ix, iy int, seed uint64) uint64 {
	h := seed
	h ^= uint64(int64(ix)) * 0x9E3779B97F4A7C15
	h = ttrcrMix64(h)
	h ^= uint64(int64(iy)) * 0xBF58476D1CE4E5B9
	return ttrcrMix64(h)
}

func ttrcrHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func ttrcrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ttrcrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func ttrcrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ttrcrClamp01(v float64) float64 {
	return ttrcrClamp(v, 0.0, 1.0)
}

func ttrcrClampRGB(c ttrcrRGB) ttrcrRGB {
	return ttrcrRGB{
		r: ttrcrClamp01(c.r),
		g: ttrcrClamp01(c.g),
		b: ttrcrClamp01(c.b),
	}
}

func ttrcrLerpRGB(a, b ttrcrRGB, t float64) ttrcrRGB {
	t = ttrcrClamp01(t)
	return ttrcrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func ttrcrScaleRGB(c ttrcrRGB, s float64) ttrcrRGB {
	return ttrcrRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func ttrcrFloatToByte(v float64) uint8 {
	v = ttrcrClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func ttrcrRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
