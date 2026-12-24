package texf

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
	tflceDefaultSize   = 512
	tflceMinSize       = 16
	tflceMaxSize       = 4096
	tflceDefaultRepeat = 4
	tflceMinRepeat     = 1
	tflceMaxRepeat     = 32
	tflceDefaultWear   = 0.25
	tflceDefaultSeed   = int64(42)
)

const (
	tflceStyleSherpa = "sherpa"
	tflceStyleFelt   = "felt"
	tflceStylePolar  = "polar"
)

var tflceStyles = []string{tflceStyleSherpa, tflceStyleFelt, tflceStylePolar}
var tflceNamedTints = []string{"natural", "cream", "oatmeal", "charcoal", "forest", "navy", "burgundy", "camel"}

var TexfleeceCommand = &clikit.Command{
	Name:    "texfleece",
	Summary: "Synthesize seamless procedural sherpa fleece, brushed wool felt, and polar microfleece PBR texture sets",
	Define:  tflceDefine,
}

type tflceResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tflceOptions struct {
	Width     int
	Height    int
	Style     string
	Repeat    int
	Tint      string
	TintRGB   tflceRGB
	HasCustom bool
	Wear      float64
	Seed      int64
}

type tflceMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tflceOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tflceRGB struct {
	r, g, b float64
}

type tflcePalette struct {
	base    tflceRGB
	tip     tflceRGB
	pocket  tflceRGB
	heather tflceRGB
}

type tflceFiber struct {
	cx, cy float64
	cosA   float64
	sinA   float64
	halfL  float64
	radius float64
	bend   float64
	elev   float64
	tone   float64
}

type tflcePill struct {
	cx, cy float64
	radius float64
	elev   float64
	tone   float64
}

type tflceWorleyHit struct {
	f1   float64
	f2   float64
	dx   float64
	dy   float64
	id   uint64
	hVal float64
}

func tflceDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output directory, file prefix, or PNG `path` for synthesized PBR maps (required)")
	fs.StringVar(&style, "style", tflceStyleSherpa, "fleece and wool fabric `style` ("+strings.Join(tflceStyles, ", ")+")")
	size := clikit.SizeVar(fs, tflceDefaultSize, tflceMinSize, tflceMaxSize)
	fs.IntVar(&repeat, "repeat", tflceDefaultRepeat, fmt.Sprintf("periodic pattern `repeats` per tile (%d..%d)", tflceMinRepeat, tflceMaxRepeat))
	fs.StringVar(&tint, "tint", "natural", "wool dye `tint` ("+strings.Join(tflceNamedTints, ", ")+", or #RRGGBB hex)")
	fs.Float64Var(&wear, "wear", tflceDefaultWear, "surface matting, pilling, and wear `intensity` (0..1)")
	fs.Int64Var(&seed, "seed", tflceDefaultSeed, "deterministic integer `seed` for tufts, fibers, and pilling")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex fleece takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex fleece requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tflceIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tflceStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tflceMinRepeat || repeat > tflceMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tflceMinRepeat, tflceMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		normTint, tintRGB, hasCustom, err := tflceParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tflceOptions{
			Width:     size.W,
			Height:    size.H,
			Style:     style,
			Repeat:    repeat,
			Tint:      normTint,
			TintRGB:   tintRGB,
			HasCustom: hasCustom,
			Wear:      wear,
			Seed:      seed,
		}

		maps := tflceSynthesize(opts)
		paths := tflceResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tflceWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tflceResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texfleece"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tflceIsValidStyle(s string) bool {
	for _, v := range tflceStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tflceParseTint(raw string) (string, tflceRGB, bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "natural" {
		return "natural", tflceRGB{}, false, nil
	}
	switch s {
	case "cream":
		return s, tflceRGB{0.89, 0.85, 0.77}, true, nil
	case "oatmeal":
		return s, tflceRGB{0.78, 0.72, 0.62}, true, nil
	case "charcoal":
		return s, tflceRGB{0.23, 0.24, 0.26}, true, nil
	case "forest":
		return s, tflceRGB{0.18, 0.31, 0.22}, true, nil
	case "navy":
		return s, tflceRGB{0.16, 0.23, 0.36}, true, nil
	case "burgundy":
		return s, tflceRGB{0.44, 0.14, 0.19}, true, nil
	case "camel":
		return s, tflceRGB{0.69, 0.52, 0.34}, true, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		r, errR := strconv.ParseUint(s[1:3], 16, 8)
		g, errG := strconv.ParseUint(s[3:5], 16, 8)
		b, errB := strconv.ParseUint(s[5:7], 16, 8)
		if errR == nil && errG == nil && errB == nil {
			return s, tflceRGB{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}, true, nil
		}
	}
	return "", tflceRGB{}, false, fmt.Errorf("must be one of %s or #RRGGBB hex, got %q", strings.Join(tflceNamedTints, ", "), raw)
}

func tflceStylePalette(opts tflceOptions) tflcePalette {
	if opts.HasCustom {
		c := opts.TintRGB
		return tflcePalette{
			base:    c,
			tip:     tflceLerpRGB(c, tflceRGB{0.97, 0.96, 0.94}, 0.28),
			pocket:  tflceScaleRGB(c, 0.42),
			heather: tflceLerpRGB(c, tflceRGB{0.62, 0.60, 0.57}, 0.22),
		}
	}
	switch opts.Style {
	case tflceStyleFelt:
		// Warm heather charcoal-olive winter wool felt.
		return tflcePalette{
			base:    tflceRGB{0.34, 0.37, 0.34},
			tip:     tflceRGB{0.47, 0.50, 0.46},
			pocket:  tflceRGB{0.18, 0.20, 0.19},
			heather: tflceRGB{0.58, 0.57, 0.52},
		}
	case tflceStylePolar:
		// Outdoor alpine slate-blue brushed polar microfleece.
		return tflcePalette{
			base:    tflceRGB{0.24, 0.33, 0.41},
			tip:     tflceRGB{0.39, 0.49, 0.58},
			pocket:  tflceRGB{0.12, 0.18, 0.24},
			heather: tflceRGB{0.48, 0.55, 0.61},
		}
	default: // sherpa
		// Warm cream / oatmeal curly sheepskin sherpa fleece.
		return tflcePalette{
			base:    tflceRGB{0.84, 0.79, 0.70},
			tip:     tflceRGB{0.95, 0.92, 0.85},
			pocket:  tflceRGB{0.46, 0.40, 0.32},
			heather: tflceRGB{0.76, 0.69, 0.58},
		}
	}
}

func tflceResolvePaths(outPrefix string) tflceOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tflceOutputPaths{
			albedo:    filepath.Join(outPrefix, "albedo.png"),
			normal:    filepath.Join(outPrefix, "normal.png"),
			roughness: filepath.Join(outPrefix, "roughness.png"),
			ao:        filepath.Join(outPrefix, "ao.png"),
			height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tflceOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tflceSynthesize(opts tflceOptions) tflceMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]tflceRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case tflceStyleFelt:
		tflceSynthesizeFelt(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	case tflceStylePolar:
		tflceSynthesizePolar(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	default:
		tflceSynthesizeSherpa(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	cavityWeight := 0.56
	creviceWeight := 0.28
	switch opts.Style {
	case tflceStyleSherpa:
		normalStrength = 3.6
		cavityWeight = 0.68
		creviceWeight = 0.30
	case tflceStyleFelt:
		normalStrength = 1.85
		cavityWeight = 0.38
		creviceWeight = 0.22
	case tflceStylePolar:
		normalStrength = 2.25
		cavityWeight = 0.46
		creviceWeight = 0.26
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := normalStrength * (float64(w) / 512.0)
	if gradScaleX < 0.8 {
		gradScaleX = 0.8
	}
	gradScaleY := normalStrength * (float64(h) / 512.0)
	if gradScaleY < 0.8 {
		gradScaleY = 0.8
	}

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic Sobel finite differences for strictly seamless tangent-space normals.
			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx + anisoX[idx]*0.15
			ny := -dy + anisoY[idx]*0.15
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tflceToByte(nx*0.5 + 0.5),
				G: tflceToByte(ny*0.5 + 0.5),
				B: tflceToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tflceClamp01((localMean - hC) * 2.4)
			ao := tflceClamp01(1.0 - cavityBuf[idx]*cavityWeight - crevice*creviceWeight)
			aoByte := tflceToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += ao

			hByte := tflceToByte(tflceClamp01(hC))
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tflceClamp01(roughBuf[idx])
			rByte := tflceToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tflceClamp01(c.r)
			gC := tflceClamp01(c.g)
			bC := tflceClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tflceToByte(rC),
				G: tflceToByte(gC),
				B: tflceToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tflceSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tflceMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tflceSynthesizeSherpa generates plush curly sheepskin/sherpa fleece with
// domain-warped organic wool tuft clusters, deep soft shadow pockets,
// swirling curly lock ridges, and velvety high roughness.
func tflceSynthesizeSherpa(
	opts tflceOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []tflceRGB,
	roughBuf, cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	pal := tflceStylePalette(opts)
	seedU := uint64(opts.Seed)

	macroGrid := opts.Repeat * 2
	if macroGrid < 4 {
		macroGrid = 4
	}
	subGrid := macroGrid * 2
	warpPeriod := opts.Repeat * 2
	if warpPeriod < 2 {
		warpPeriod = 2
	}
	finePeriod := macroGrid * 3

	wear := opts.Wear

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)

			// Periodic domain warp so wool tufts have organic curly silhouettes instead of sharp Voronoi polygons.
			warpU := (tflcePeriodicFBM(u, v, warpPeriod, 3, seedU^0x1a2b) - 0.5) * 0.12 / float64(opts.Repeat)
			warpV := (tflcePeriodicFBM(u, v, warpPeriod, 3, seedU^0x3c4d) - 0.5) * 0.12 / float64(opts.Repeat)
			wu := tflceWrap01(u + warpU)
			wv := tflceWrap01(v + warpV)

			// Primary plush wool tuft clusters + secondary curly sub-locks.
			wMacro := tflcePeriodicWorley(wu, wv, macroGrid, seedU^0x55aa)
			wSub := tflcePeriodicWorley(wu, wv, subGrid, seedU^0xaa55)

			// Edge distance defines the deep soft shadow pockets between adjacent wool tufts.
			edgeMacro := tflceClamp01((wMacro.f2 - wMacro.f1) * 1.35)
			pocketMask := tflceSmoothstep(0.0, 0.55, edgeMacro)

			// Rounded tuft dome profile + individual tuft loft variation.
			// Keep subDome purely a function of continuous f1 so it has no step discontinuities across cell walls.
			tuftDome := math.Pow(tflceClamp01(1.0-wMacro.f1*0.88), 0.72) * (0.78 + 0.22*wMacro.hVal)
			subDome := math.Pow(tflceClamp01(1.0-wSub.f1*0.92), 0.85)

			// Swirling curly lock ribs radiating and twisting around each tuft center.
			angle := math.Atan2(wMacro.dy, wMacro.dx)
			rad := math.Hypot(wMacro.dx, wMacro.dy)
			curlDir := 1.0
			if (wMacro.id & 1) == 1 {
				curlDir = -1.0
			}
			curlPhase := tflceHash1(wMacro.id, seedU^0x7711) * 2.0 * math.Pi
			curlSpiral := 0.5 + 0.5*math.Sin(rad*7.5+curlDir*angle*2.0+curlPhase)

			// Fine wispy wool fiber grain.
			wisp := tflcePeriodicFBM(wu, wv, finePeriod, 3, seedU^0x91e3)
			macroMottle := tflcePeriodicFBM(u, v, warpPeriod, 2, seedU^0x44f9)

			// Combine tuft dome, sub-locks, curl ridges, and deep pockets.
			h := pocketMask*(0.58*tuftDome+0.24*subDome+0.10*curlSpiral+0.08*wisp) + (1.0-pocketMask)*(0.08+0.08*wisp)
			// Wear flattens the loftiest tuft tips slightly and compacts fibers.
			if wear > 0 {
				matPatch := tflceSmoothstep(0.35, 0.80, macroMottle)
				flatten := wear * (0.28 + 0.32*matPatch)
				h = tflceLerp(h, math.Min(h, 0.62)*0.86+0.08, flatten)
			}
			h = tflceClamp01(h)

			// Albedo: deep warm shadow pockets -> creamy oatmeal mid-tufts -> bright ivory tips.
			// Attenuate per-cell wMacro.hVal by pocketMask so color stays continuous across cell boundaries.
			tuftTint := tflceLerpRGB(pal.base, pal.heather, 0.26*pocketMask*(wMacro.hVal-0.5)+0.22*(macroMottle-0.5))
			col := tflceLerpRGB(pal.pocket, tuftTint, tflceClamp01(0.18+0.82*pocketMask))
			tipFactor := tflceSmoothstep(0.45, 0.92, h) * (0.65 + 0.35*curlSpiral)
			col = tflceLerpRGB(col, pal.tip, tipFactor*0.62)
			// Subtle fine wisp highlights.
			col = tflceLerpRGB(col, pal.tip, (wisp-0.5)*0.12*pocketMask)
			if wear > 0 {
				// Worn sherpa gathers subtle warm dust in pockets and slightly dulls matted crests.
				soil := tflceScaleRGB(pal.pocket, 0.82)
				col = tflceLerpRGB(col, soil, wear*(1.0-pocketMask)*0.35)
				col = tflceLerpRGB(col, pal.heather, wear*tflceSmoothstep(0.5, 0.9, macroMottle)*0.22)
			}

			// Velvety high roughness: plush wool scatters light diffusely; deep pockets are ultra-matte.
			rough := 0.86 + 0.09*(1.0-pocketMask) + 0.04*(wisp-0.5) - 0.03*tipFactor
			if wear > 0 {
				// Matted worn tips compress slightly, lowering roughness a touch on rubbed patches.
				rough -= wear * 0.07 * tflceSmoothstep(0.4, 0.85, macroMottle) * pocketMask
			}

			// Tangential swirl micro-anisotropy around each tuft curl.
			tangX := -math.Sin(angle) * curlDir * pocketMask * 0.65
			tangY := math.Cos(angle) * curlDir * pocketMask * 0.65

			idx := y*width + x
			heights[idx] = h
			anisoX[idx] = tangX
			anisoY[idx] = tangY
			albedoBuf[idx] = col
			roughBuf[idx] = tflceClamp01(rough)
			cavityBuf[idx] = tflceClamp01((1.0-pocketMask)*0.88 + (1.0-subDome)*0.18)
		}
	}
}

// tflceSynthesizeFelt generates dense matted wool felt with entangled
// multi-directional micro-fibers, subtle mottled heathering, and a soft matte sheen.
func tflceSynthesizeFelt(
	opts tflceOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []tflceRGB,
	roughBuf, cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	pal := tflceStylePalette(opts)
	seedU := uint64(opts.Seed)
	wear := opts.Wear

	// Build two periodic layers of entangled wool micro-fibers:
	// a coarser structural wool layer and a finer surface fuzz layer.
	coarseGrid := opts.Repeat * 4
	if coarseGrid < 6 {
		coarseGrid = 6
	}
	if coarseGrid > 36 {
		coarseGrid = 36
	}
	fineGrid := coarseGrid * 2
	if fineGrid > 56 {
		fineGrid = 56
	}

	coarseFibers := tflceBuildFibers(coarseGrid, 3, 0.42, 0.14, seedU^0x2468)
	fineFibers := tflceBuildFibers(fineGrid, 2, 0.38, 0.11, seedU^0x1357)

	// Optional sparse pilling flecks driven by wear.
	pillGrid := opts.Repeat * 3
	if pillGrid < 4 {
		pillGrid = 4
	}
	pills := tflceBuildPills(pillGrid, 2, seedU^0x88cc)

	heatherPeriod := opts.Repeat * 2
	if heatherPeriod < 2 {
		heatherPeriod = 2
	}
	grainPeriod := coarseGrid * 2

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)

			// Base matted wool body + mottled heathering.
			heatherMacro := tflcePeriodicFBM(u, v, heatherPeriod, 3, seedU^0x3311)
			heatherMid := tflcePeriodicFBM(u, v, heatherPeriod*3, 3, seedU^0x6622)
			fineGrain := tflcePeriodicValueNoise(u, v, grainPeriod, seedU^0x9933)

			// Evaluate entangled directional micro-fibers.
			cCov, cElev, cTone, cAx, cAy := tflceSampleFibers(u, v, coarseGrid, 3, coarseFibers)
			fCov, fElev, fTone, fAx, fAy := tflceSampleFibers(u, v, fineGrid, 2, fineFibers)

			// Felt has dense, relatively flat pressed relief with crisp micro-fiber entanglement.
			baseH := 0.36 + 0.14*heatherMacro + 0.08*heatherMid + 0.05*(fineGrain-0.5)
			h := baseH + cCov*cElev*0.24 + fCov*fElev*0.16

			// Wear adds fuzzy pilling flecks and subtle surface abrasion.
			pillH := 0.0
			pillTone := 0.5
			if wear > 0.02 {
				pCov, pElev, pTone := tflceSamplePills(u, v, pillGrid, 2, pills, 0.18+0.55*wear)
				pillH = pCov * pElev * wear * 0.22
				pillTone = pTone
				h += pillH
			}
			h = tflceClamp01(h)

			// Mottled heather color: blend base felt with lighter/darker heather wool flecks.
			col := tflceLerpRGB(pal.pocket, pal.base, tflceClamp01(0.45+0.55*heatherMacro))
			col = tflceLerpRGB(col, pal.heather, tflceSmoothstep(0.42, 0.85, heatherMid)*0.34)

			// Individual entangled fibers shift tone slightly lighter or darker for authentic wool melange.
			if cCov > 0 {
				fiberCol := tflceLerpRGB(pal.pocket, pal.tip, 0.25+0.70*cTone)
				col = tflceLerpRGB(col, fiberCol, cCov*0.42)
			}
			if fCov > 0 {
				fuzzCol := tflceLerpRGB(pal.base, pal.tip, 0.35+0.60*fTone)
				col = tflceLerpRGB(col, fuzzCol, fCov*0.30)
			}
			if pillH > 0 {
				pillCol := tflceLerpRGB(pal.heather, pal.tip, pillTone)
				col = tflceLerpRGB(col, pillCol, tflceClamp01(pillH*2.2))
			}
			if wear > 0 {
				// Subtle sun-fade / brushed chalkiness on high-wear patches.
				fadePatch := tflceSmoothstep(0.45, 0.85, heatherMacro)
				col = tflceLerpRGB(col, pal.tip, wear*fadePatch*0.14)
			}

			// Dense wool felt has a soft matte sheen (~0.76..0.90), smoother than deep sherpa.
			rough := 0.81 + 0.06*(1.0-heatherMacro) - 0.04*cCov + 0.05*fCov + 0.03*(fineGrain-0.5)
			if wear > 0 {
				rough += wear * (0.04*fCov + 0.06*tflceClamp01(pillH*3.0))
			}

			cavity := tflceClamp01((1.0-cCov)*0.45*(1.0-heatherMid) + (1.0-h)*0.30)

			idx := y*width + x
			heights[idx] = h
			anisoX[idx] = cAx*cCov*0.7 + fAx*fCov*0.45
			anisoY[idx] = cAy*cCov*0.7 + fAy*fCov*0.45
			albedoBuf[idx] = col
			roughBuf[idx] = tflceClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// tflceSynthesizePolar generates outdoor brushed polar microfleece with
// gentle directional nap anisotropy, spongy matte micro-grain, and fine pilling clusters.
func tflceSynthesizePolar(
	opts tflceOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []tflceRGB,
	roughBuf, cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	pal := tflceStylePalette(opts)
	seedU := uint64(opts.Seed)
	wear := opts.Wear

	napPeriodU := opts.Repeat * 10
	napPeriodV := opts.Repeat * 3
	if napPeriodU < 12 {
		napPeriodU = 12
	}
	if napPeriodV < 4 {
		napPeriodV = 4
	}
	porePeriod := opts.Repeat * 6
	if porePeriod < 6 {
		porePeriod = 6
	}
	pillGrid := opts.Repeat * 4
	if pillGrid < 6 {
		pillGrid = 6
	}
	if pillGrid > 40 {
		pillGrid = 40
	}

	pills := tflceBuildPills(pillGrid, 3, seedU^0x5a5a)
	warpPeriod := opts.Repeat * 2
	if warpPeriod < 2 {
		warpPeriod = 2
	}

	// Higher wear activates more pilling clusters across the polar fleece surface.
	pillThreshold := 0.25 + 0.65*wear

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)

			// Gentle organic waviness in the brushed nap direction.
			napWave := (tflcePeriodicFBM(u, v, warpPeriod, 2, seedU^0x11aa) - 0.5) * 0.08
			nu := tflceWrap01(u + napWave)
			nv := tflceWrap01(v + napWave*0.35)

			// Anisotropic brushed nap streaks (high U frequency, lower V frequency -> vertical nap brushing).
			napA := tflcePeriodicAnisoFBM(nu, nv, napPeriodU, napPeriodV, 3, seedU^0x22bb)
			napB := tflcePeriodicAnisoFBM(nu, nv, napPeriodU*2, napPeriodV*2, 2, seedU^0x33cc)
			nap := 0.65*napA + 0.35*napB

			// Soft spongy fleece micro-pores via periodic Worley cellular pockets.
			poreHit := tflcePeriodicWorley(nu, nv, porePeriod, seedU^0x44dd)
			poreRim := tflceSmoothstep(0.08, 0.55, poreHit.f1)
			microGrain := tflcePeriodicValueNoise(u, v, porePeriod*3, seedU^0x55ee)

			// Fine pilling clusters sitting atop the brushed nap.
			pCov, pElev, pTone := tflceSamplePills(u, v, pillGrid, 3, pills, pillThreshold)
			pillBoost := pCov * pElev * (0.16 + 0.24*wear)

			// Worn patch mask where nap gets slightly matted/rubbed.
			wearPatch := tflceSmoothstep(0.35, 0.80, tflcePeriodicFBM(u, v, warpPeriod, 3, seedU^0x66ff))

			h := 0.22 + 0.34*nap + 0.20*(1.0-poreRim*0.55) + 0.08*(microGrain-0.5) + pillBoost
			if wear > 0 {
				h = tflceLerp(h, h*0.86+0.06, wear*wearPatch*0.35)
			}
			h = tflceClamp01(h)

			// Albedo: deep pore shadow -> base polar dye -> frosted brushed nap tips -> pale pilling flecks.
			col := tflceLerpRGB(pal.pocket, pal.base, tflceClamp01(0.30+0.70*(1.0-poreRim*0.45)))
			napHighlight := tflceSmoothstep(0.45, 0.88, nap)
			col = tflceLerpRGB(col, pal.tip, napHighlight*0.48)
			col = tflceLerpRGB(col, pal.heather, (microGrain-0.5)*0.12)
			if pCov > 0 {
				pillCol := tflceLerpRGB(pal.heather, pal.tip, 0.35+0.55*pTone)
				col = tflceLerpRGB(col, pillCol, pCov*(0.38+0.32*wear))
			}
			if wear > 0 {
				col = tflceLerpRGB(col, pal.heather, wear*wearPatch*0.18)
			}

			// Matte brushed fleece roughness (~0.80..0.94); rubbed worn patches compress slightly.
			rough := 0.84 + 0.07*poreRim - 0.05*napHighlight + 0.04*(microGrain-0.5) + 0.05*pCov
			if wear > 0 {
				rough -= wear * wearPatch * 0.08
			}

			// Directional nap anisotropy tilted predominantly along the brushed V axis.
			ax := (napA - 0.5) * 0.45
			ay := 0.35 + (napB-0.5)*0.55

			idx := y*width + x
			heights[idx] = h
			anisoX[idx] = ax
			anisoY[idx] = ay
			albedoBuf[idx] = col
			roughBuf[idx] = tflceClamp01(rough)
			cavityBuf[idx] = tflceClamp01(poreRim*0.55 + (1.0-nap)*0.25)
		}
	}
}

func tflceBuildFibers(grid, perCell int, maxHalfL, maxRadius float64, seed uint64) []tflceFiber {
	fibers := make([]tflceFiber, grid*grid*perCell)
	for cy := 0; cy < grid; cy++ {
		for cx := 0; cx < grid; cx++ {
			for k := 0; k < perCell; k++ {
				id := uint64((cy*grid+cx)*perCell + k)
				h1 := tflceHash1(id, seed^0x1011)
				h2 := tflceHash1(id, seed^0x2022)
				h3 := tflceHash1(id, seed^0x3033)
				h4 := tflceHash1(id, seed^0x4044)
				h5 := tflceHash1(id, seed^0x5055)
				h6 := tflceHash1(id, seed^0x6066)
				h7 := tflceHash1(id, seed^0x7077)

				angle := h3 * math.Pi
				fibers[id] = tflceFiber{
					cx:     float64(cx) + h1,
					cy:     float64(cy) + h2,
					cosA:   math.Cos(angle),
					sinA:   math.Sin(angle),
					halfL:  maxHalfL * (0.45 + 0.55*h4),
					radius: maxRadius * (0.50 + 0.50*h5),
					bend:   (h6 - 0.5) * 0.45,
					elev:   0.45 + 0.55*h7,
					tone:   h5,
				}
			}
		}
	}
	return fibers
}

func tflceSampleFibers(u, v float64, grid, perCell int, fibers []tflceFiber) (cov, elev, tone, ax, ay float64) {
	gridF := float64(grid)
	px := u * gridF
	py := v * gridF
	cx0 := int(math.Floor(px)) % grid
	cy0 := int(math.Floor(py)) % grid

	bestScore := 0.0
	for dy := -1; dy <= 1; dy++ {
		ny := (cy0 + dy + grid) % grid
		for dx := -1; dx <= 1; dx++ {
			nx := (cx0 + dx + grid) % grid
			base := (ny*grid + nx) * perCell
			for k := 0; k < perCell; k++ {
				fb := fibers[base+k]
				ddx := tflceMinImage(px-fb.cx, gridF)
				ddy := tflceMinImage(py-fb.cy, gridF)

				// Rotate into fiber local frame (lu along fiber, lv across fiber).
				lu := ddx*fb.cosA + ddy*fb.sinA
				lv := -ddx*fb.sinA + ddy*fb.cosA

				// Gentle quadratic curvature along fiber length.
				lv -= fb.bend * lu * lu

				// Capsule distance to segment [-halfL, +halfL] along lu.
				clampedU := lu
				if clampedU < -fb.halfL {
					clampedU = -fb.halfL
				} else if clampedU > fb.halfL {
					clampedU = fb.halfL
				}
				dist := math.Hypot(lu-clampedU, lv)
				if dist >= fb.radius {
					continue
				}
				m := 1.0 - tflceSmoothstep(fb.radius*0.25, fb.radius, dist)
				score := m * fb.elev
				if score > bestScore {
					bestScore = score
					cov = m
					elev = fb.elev
					tone = fb.tone
					ax = fb.cosA
					ay = fb.sinA
				}
			}
		}
	}
	return cov, elev, tone, ax, ay
}

func tflceBuildPills(grid, perCell int, seed uint64) []tflcePill {
	pills := make([]tflcePill, grid*grid*perCell)
	for cy := 0; cy < grid; cy++ {
		for cx := 0; cx < grid; cx++ {
			for k := 0; k < perCell; k++ {
				id := uint64((cy*grid+cx)*perCell + k)
				h1 := tflceHash1(id, seed^0xa111)
				h2 := tflceHash1(id, seed^0xb222)
				h3 := tflceHash1(id, seed^0xc333)
				h4 := tflceHash1(id, seed^0xd444)
				h5 := tflceHash1(id, seed^0xe555)
				pills[id] = tflcePill{
					cx:     float64(cx) + h1,
					cy:     float64(cy) + h2,
					radius: 0.11 + 0.16*h3,
					elev:   h4,
					tone:   h5,
				}
			}
		}
	}
	return pills
}

func tflceSamplePills(u, v float64, grid, perCell int, pills []tflcePill, activeProb float64) (cov, elev, tone float64) {
	gridF := float64(grid)
	px := u * gridF
	py := v * gridF
	cx0 := int(math.Floor(px)) % grid
	cy0 := int(math.Floor(py)) % grid

	for dy := -1; dy <= 1; dy++ {
		ny := (cy0 + dy + grid) % grid
		for dx := -1; dx <= 1; dx++ {
			nx := (cx0 + dx + grid) % grid
			base := (ny*grid + nx) * perCell
			for k := 0; k < perCell; k++ {
				pl := pills[base+k]
				// Gate pill density smoothly using its deterministic tone hash.
				if pl.tone > activeProb {
					continue
				}
				ddx := tflceMinImage(px-pl.cx, gridF)
				ddy := tflceMinImage(py-pl.cy, gridF)
				d := math.Hypot(ddx, ddy)
				if d >= pl.radius {
					continue
				}
				m := math.Pow(1.0-d/pl.radius, 0.75)
				if m > cov {
					cov = m
					elev = 0.45 + 0.55*pl.elev
					tone = pl.tone
				}
			}
		}
	}
	return cov, elev, tone
}

func tflcePeriodicWorley(u, v float64, grid int, seed uint64) tflceWorleyHit {
	if grid < 1 {
		grid = 1
	}
	gf := float64(grid)
	px := u * gf
	py := v * gf
	cx0 := int(math.Floor(px)) % grid
	cy0 := int(math.Floor(py)) % grid
	if cx0 < 0 {
		cx0 += grid
	}
	if cy0 < 0 {
		cy0 += grid
	}

	f1 := 1e9
	f2 := 1e9
	var bestDX, bestDY, bestH float64
	var bestID uint64

	for dy := -1; dy <= 1; dy++ {
		ny := (cy0 + dy + grid) % grid
		for dx := -1; dx <= 1; dx++ {
			nx := (cx0 + dx + grid) % grid
			cid := uint64(ny*grid + nx)
			jx := 0.12 + 0.76*tflceHash1(cid, seed^0x13579)
			jy := 0.12 + 0.76*tflceHash1(cid, seed^0x2468a)
			fx := float64(nx) + jx
			fy := float64(ny) + jy

			ddx := tflceMinImage(px-fx, gf)
			ddy := tflceMinImage(py-fy, gf)
			d := math.Hypot(ddx, ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestDX = ddx
				bestDY = ddy
				bestID = cid
				bestH = tflceHash1(cid, seed^0x9b7d5)
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return tflceWorleyHit{
		f1:   f1,
		f2:   f2,
		dx:   bestDX,
		dy:   bestDY,
		id:   bestID,
		hVal: bestH,
	}
}

func tflcePeriodicValueNoise(u, v float64, period int, seed uint64) float64 {
	return tflcePeriodicAnisoValueNoise(u, v, period, period, seed)
}

func tflcePeriodicAnisoValueNoise(u, v float64, periodU, periodV int, seed uint64) float64 {
	if periodU < 1 {
		periodU = 1
	}
	if periodV < 1 {
		periodV = 1
	}
	x := u * float64(periodU)
	y := v * float64(periodV)
	x0 := int(math.Floor(x)) % periodU
	y0 := int(math.Floor(y)) % periodV
	if x0 < 0 {
		x0 += periodU
	}
	if y0 < 0 {
		y0 += periodV
	}
	x1 := (x0 + 1) % periodU
	y1 := (y0 + 1) % periodV

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tflceHash2(uint64(x0), uint64(y0), seed)
	n10 := tflceHash2(uint64(x1), uint64(y0), seed)
	n01 := tflceHash2(uint64(x0), uint64(y1), seed)
	n11 := tflceHash2(uint64(x1), uint64(y1), seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tflcePeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	return tflcePeriodicAnisoFBM(u, v, basePeriod, basePeriod, octaves, seed)
}

func tflcePeriodicAnisoFBM(u, v float64, periodU, periodV, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	pu := periodU
	pv := periodV
	for o := 0; o < octaves; o++ {
		sum += amp * tflcePeriodicAnisoValueNoise(u, v, pu, pv, seed+uint64(o)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		pu *= 2
		pv *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tflceMinImage(d, period float64) float64 {
	half := period * 0.5
	if d > half {
		d -= period
	} else if d < -half {
		d += period
	}
	return d
}

func tflceWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tflceHash1(x, seed uint64) float64 {
	z := x*0x9e3779b97f4a7c15 + seed*0xbf58476d1ce4e5b9 + 0x94d049bb133111eb
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) * (1.0 / (1 << 53))
}

func tflceHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ y*0xbf58476d1ce4e5b9 ^ seed*0x94d049bb133111eb
	return tflceHash1(h, seed^0x517cc1b727220a95)
}

func tflceClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tflceLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tflceSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tflceClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tflceLerpRGB(a, b tflceRGB, t float64) tflceRGB {
	t = tflceClamp01(t)
	return tflceRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tflceScaleRGB(c tflceRGB, s float64) tflceRGB {
	return tflceRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tflceToByte(v float64) uint8 {
	v = tflceClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tflceSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		l := img.NRGBAAt(0, y)
		r := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(l.R)-float64(r.R)) +
			math.Abs(float64(l.G)-float64(r.G)) +
			math.Abs(float64(l.B)-float64(r.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		t := img.NRGBAAt(x, 0)
		bt := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(t.R)-float64(bt.R)) +
			math.Abs(float64(t.G)-float64(bt.G)) +
			math.Abs(float64(t.B)-float64(bt.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tflceWritePNG(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}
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
