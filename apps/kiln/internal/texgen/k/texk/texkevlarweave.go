package texk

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
	tkvlwDefaultSize   = 512
	tkvlwMinSize       = 16
	tkvlwMaxSize       = 4096
	tkvlwDefaultRepeat = 4
	tkvlwMinRepeat     = 1
	tkvlwMaxRepeat     = 64
	tkvlwDefaultWear   = 0.20
	tkvlwMinWear       = 0.0
	tkvlwMaxWear       = 1.0
	tkvlwDefaultSeed   = int64(42)
)

var tkvlwStyles = []string{"ballistic", "aramid", "ripstop"}

var TexkevlarweaveCommand = &clikit.Command{
	Name:    "texkevlarweave",
	Summary: "Synthesize seamless procedural tactical Kevlar weave, aramid composite twill, and military ripstop nylon PBR textures",
	Define:  tkvlwDefine,
}

type tkvlwResult struct {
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
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tkvlwOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tkvlwMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	AO               *image.Gray
	Height           *image.Gray
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	SeamlessEdgeDiff float64
}

type tkvlwRGB struct {
	r, g, b float64
}

type tkvlwPalette struct {
	warpBase   tkvlwRGB
	warpSheen  tkvlwRGB
	weftBase   tkvlwRGB
	weftSheen  tkvlwRGB
	crevice    tkvlwRGB
	scuff      tkvlwRGB
	dust       tkvlwRGB
	roughLo    float64
	roughHi    float64
	resinGloss float64
}

type tkvlwOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func tkvlwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output `directory` or file prefix for 5-map PBR PNG output (required)")
	fs.StringVar(&style, "style", "ballistic", "tactical fabric weave `style` ("+strings.Join(tkvlwStyles, ", ")+")")
	size := clikit.SizeVar(fs, tkvlwDefaultSize, tkvlwMinSize, tkvlwMaxSize)
	fs.IntVar(&repeat, "repeat", tkvlwDefaultRepeat, fmt.Sprintf("periodic weave pattern `repeats` per tile (%d..%d)", tkvlwMinRepeat, tkvlwMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional hex color `override` (#RRGGBB) for primary fabric fibers")
	fs.Float64Var(&wear, "wear", tkvlwDefaultWear, fmt.Sprintf("tactical scuffing, crest abrasion, and dust `intensity` (%g..%g)", tkvlwMinWear, tkvlwMaxWear))
	fs.Int64Var(&seed, "seed", tkvlwDefaultSeed, "deterministic integer `seed` for fiber striations, dye jitter, and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex kevlarweave takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex kevlarweave requires -o <dir|prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tkvlwIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tkvlwStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tkvlwMinRepeat || repeat > tkvlwMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tkvlwMinRepeat, tkvlwMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tkvlwMinWear || wear > tkvlwMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tkvlwMinWear, tkvlwMaxWear, wear)
		}

		normTint, _, err := tkvlwResolvePalette(style, tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tkvlwOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   normTint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tkvlwSynthesize(opts)
		paths := tkvlwResolvePaths(outPrefix)

		if err := tkvlwWritePNG(paths.albedo, maps.Albedo); err != nil {
			return err
		}
		if err := tkvlwWritePNG(paths.normal, maps.Normal); err != nil {
			return err
		}
		if err := tkvlwWritePNG(paths.roughness, maps.Roughness); err != nil {
			return err
		}
		if err := tkvlwWritePNG(paths.ao, maps.AO); err != nil {
			return err
		}
		if err := tkvlwWritePNG(paths.height, maps.Height); err != nil {
			return err
		}

		doc := tkvlwResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texkevlarweave"},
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
			MeanHeight:       maps.MeanHeight,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			tintLabel := opts.Tint
			if tintLabel == "" {
				tintLabel = "default"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, tintLabel, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tkvlwIsValidStyle(s string) bool {
	for _, v := range tkvlwStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tkvlwDefaultPalette(style string) tkvlwPalette {
	switch style {
	case "aramid":
		// Golden-amber Kevlar weft paired with dark graphite-carbon warp in resin-coated 2x2 twill.
		return tkvlwPalette{
			warpBase:   tkvlwRGB{0.11, 0.12, 0.14},
			warpSheen:  tkvlwRGB{0.25, 0.27, 0.31},
			weftBase:   tkvlwRGB{0.76, 0.56, 0.14},
			weftSheen:  tkvlwRGB{0.93, 0.76, 0.29},
			crevice:    tkvlwRGB{0.04, 0.04, 0.045},
			scuff:      tkvlwRGB{0.68, 0.62, 0.48},
			dust:       tkvlwRGB{0.16, 0.14, 0.11},
			roughLo:    0.16,
			roughHi:    0.66,
			resinGloss: 1.0,
		}
	case "ripstop":
		// Olive-drab military ripstop nylon uniform/tent fabric.
		return tkvlwPalette{
			warpBase:   tkvlwRGB{0.27, 0.31, 0.20},
			warpSheen:  tkvlwRGB{0.37, 0.42, 0.28},
			weftBase:   tkvlwRGB{0.25, 0.29, 0.19},
			weftSheen:  tkvlwRGB{0.35, 0.40, 0.26},
			crevice:    tkvlwRGB{0.11, 0.13, 0.085},
			scuff:      tkvlwRGB{0.47, 0.50, 0.38},
			dust:       tkvlwRGB{0.28, 0.25, 0.19},
			roughLo:    0.58,
			roughHi:    0.90,
			resinGloss: 0.0,
		}
	default: // ballistic
		// Dense matte-black Cordura / Kevlar ballistic body-armor weave.
		return tkvlwPalette{
			warpBase:   tkvlwRGB{0.105, 0.112, 0.125},
			warpSheen:  tkvlwRGB{0.205, 0.218, 0.240},
			weftBase:   tkvlwRGB{0.095, 0.102, 0.114},
			weftSheen:  tkvlwRGB{0.190, 0.202, 0.224},
			crevice:    tkvlwRGB{0.032, 0.035, 0.040},
			scuff:      tkvlwRGB{0.30, 0.31, 0.33},
			dust:       tkvlwRGB{0.18, 0.175, 0.16},
			roughLo:    0.54,
			roughHi:    0.92,
			resinGloss: 0.15,
		}
	}
}

func tkvlwResolvePalette(style, rawTint string) (string, tkvlwPalette, error) {
	pal := tkvlwDefaultPalette(style)
	trimmed := strings.TrimSpace(rawTint)
	if trimmed == "" {
		return "", pal, nil
	}

	rgb, ok := tkvlwParseHex(trimmed)
	if !ok {
		return "", tkvlwPalette{}, fmt.Errorf("must be a hex color #RRGGBB, got %q", rawTint)
	}
	normHex := fmt.Sprintf("#%02x%02x%02x", tkvlwToByte(rgb.r), tkvlwToByte(rgb.g), tkvlwToByte(rgb.b))

	switch style {
	case "aramid":
		// Keep dark carbon warp contrast while tinting the aramid composite weft to the requested color.
		pal.weftBase = rgb
		pal.weftSheen = tkvlwLerpRGB(rgb, tkvlwRGB{0.97, 0.96, 0.92}, 0.34)
		pal.warpBase = tkvlwLerpRGB(tkvlwRGB{0.09, 0.10, 0.11}, tkvlwScaleRGB(rgb, 0.22), 0.30)
		pal.warpSheen = tkvlwLerpRGB(tkvlwRGB{0.22, 0.24, 0.27}, tkvlwScaleRGB(rgb, 0.42), 0.30)
		pal.crevice = tkvlwScaleRGB(pal.warpBase, 0.38)
		pal.scuff = tkvlwLerpRGB(rgb, tkvlwRGB{0.78, 0.76, 0.72}, 0.45)
	case "ripstop":
		pal.warpBase = rgb
		pal.warpSheen = tkvlwLerpRGB(rgb, tkvlwRGB{0.92, 0.93, 0.88}, 0.26)
		pal.weftBase = tkvlwScaleRGB(rgb, 0.92)
		pal.weftSheen = tkvlwLerpRGB(pal.weftBase, tkvlwRGB{0.90, 0.91, 0.86}, 0.24)
		pal.crevice = tkvlwScaleRGB(rgb, 0.34)
		pal.scuff = tkvlwLerpRGB(rgb, tkvlwRGB{0.74, 0.73, 0.68}, 0.42)
	default: // ballistic
		pal.warpBase = rgb
		pal.warpSheen = tkvlwLerpRGB(rgb, tkvlwRGB{0.90, 0.92, 0.96}, 0.28)
		pal.weftBase = tkvlwScaleRGB(rgb, 0.90)
		pal.weftSheen = tkvlwLerpRGB(pal.weftBase, tkvlwRGB{0.88, 0.90, 0.94}, 0.26)
		pal.crevice = tkvlwScaleRGB(rgb, 0.28)
		pal.scuff = tkvlwLerpRGB(rgb, tkvlwRGB{0.68, 0.70, 0.74}, 0.40)
	}
	return normHex, pal, nil
}

func tkvlwParseHex(s string) (tkvlwRGB, bool) {
	hex := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "#")
	if len(hex) != 6 {
		return tkvlwRGB{}, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return tkvlwRGB{}, false
	}
	return tkvlwRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, true
}

func tkvlwResolvePaths(outPrefix string) tkvlwOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tkvlwOutputPaths{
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
	return tkvlwOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tkvlwSynthesize(opts tkvlwOptions) tkvlwMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	_, pal, err := tkvlwResolvePalette(opts.Style, opts.Tint)
	if err != nil {
		pal = tkvlwDefaultPalette(opts.Style)
	}

	heights := make([]float64, total)
	albedoBuf := make([]tkvlwRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "aramid":
		tkvlwSynthesizeAramid(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	case "ripstop":
		tkvlwSynthesizeRipstop(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		tkvlwSynthesizeBallistic(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 3.4
	switch opts.Style {
	case "aramid":
		normalStrength = 3.0
	case "ripstop":
		normalStrength = 3.2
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

	// Compute toroidal AO radius proportional to resolution.
	aoRadius := min(w, h) / 64
	if aoRadius < 1 {
		aoRadius = 1
	}
	if aoRadius > 6 {
		aoRadius = 6
	}

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := row + x

			// 3x3 toroidal Sobel height gradient for crisp, seamless tangent-space normals.
			hTL := heights[ym*w+xm]
			hTC := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hML := heights[y*w+xm]
			hMR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hBC := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)) * 0.25 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tkvlwToByte(nx*0.5 + 0.5),
				G: tkvlwToByte(ny*0.5 + 0.5),
				B: tkvlwToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine analytical weave-gap cavity with toroidal local neighborhood height horizon.
			hC := heights[idx]
			var occ float64
			for _, d := range [][2]int{
				{-aoRadius, 0}, {aoRadius, 0}, {0, -aoRadius}, {0, aoRadius},
				{-aoRadius, -aoRadius}, {aoRadius, -aoRadius}, {-aoRadius, aoRadius}, {aoRadius, aoRadius},
			} {
				sx := (x + d[0] + w) % w
				sy := (y + d[1] + h) % h
				dh := heights[sy*w+sx] - hC
				if dh > 0 {
					occ += dh
				}
			}
			horizonAO := tkvlwClamp01(1.0 - occ*0.42)
			ao := tkvlwClamp01(cavityBuf[idx]*0.68 + horizonAO*0.32)

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tkvlwToByte(c.r),
				G: tkvlwToByte(c.g),
				B: tkvlwToByte(c.b),
				A: 255,
			})

			rough := tkvlwClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tkvlwToByte(rough)})
			aoImg.SetGray(x, y, color.Gray{Y: tkvlwToByte(ao)})
			hClamped := tkvlwClamp01(hC)
			heightImg.SetGray(x, y, color.Gray{Y: tkvlwToByte(hClamped)})

			luma := 0.2126*tkvlwClamp01(c.r) + 0.7152*tkvlwClamp01(c.g) + 0.0722*tkvlwClamp01(c.b)
			sumLuma += luma
			sumRough += rough
			sumAO += ao
			sumHeight += hClamped
		}
	}

	invTotal := 1.0 / float64(total)
	return tkvlwMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: tkvlwSeamlessEdgeDiff(albedoImg),
	}
}

// tkvlwSynthesizeBallistic generates a dense matte-black 2x2 basket-weave ballistic Cordura/Kevlar body-armor fabric.
func tkvlwSynthesizeBallistic(opts tkvlwOptions, pal tkvlwPalette, heights []float64, albedo []tkvlwRGB, rough, cavity []float64) {
	w, hgt := opts.Width, opts.Height
	// Each repeat holds one full 2x2 basket-weave macro-tile (2x2 basket blocks = 4x4 individual yarns).
	macroCells := opts.Repeat
	strands := macroCells * 2 // number of 2x2 basket blocks per axis (even for periodic parity)

	wear := opts.Wear
	seed := opts.Seed

	for y := 0; y < hgt; y++ {
		v := float64(y) / float64(hgt)
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := row + x

			// Subtle organic tension distortion (strictly periodic on torus).
			warpJit := (tkvlwPeriodicNoise2D(u, v, macroCells, macroCells, seed+101) - 0.5) * 0.012
			weftJit := (tkvlwPeriodicNoise2D(u, v, macroCells, macroCells, seed+211) - 0.5) * 0.012

			// Offset by +0.25 block so the tile edge slices through a smooth sub-strand crown (avoiding both block borders and the 0.5 twin-yarn split).
			su := (u+warpJit)*float64(strands) + 0.25
			sv := (v+weftJit)*float64(strands) + 0.25

			bu := int(math.Floor(su))
			bv := int(math.Floor(sv))
			fu := su - math.Floor(su) // [0, 1) within a 2-yarn basket block
			fv := sv - math.Floor(sv)

			// 2x2 basket weave parity: alternating blocks of warp-over and weft-over.
			warpOver := ((bu + bv) & 1) == 0

			// Evaluate both warp (vertical, running along v) and weft (horizontal, running along u) yarn bundles.
			// Each basket block contains a pair of tightly packed parallel filament bundles.
			warpHeight, warpFil, warpSplit, warpGap := tkvlwBasketBundleProfile(fu, fv, warpOver)
			weftHeight, weftFil, weftSplit, weftGap := tkvlwBasketBundleProfile(fv, fu, !warpOver)

			// Add high-frequency directional micro-filament striations along the yarn axis.
			warpStriation := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*float64(strands)*14.0+0.15*tkvlwPeriodicNoise2D(u, v, strands*2, strands, seed+307)))
			weftStriation := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*float64(strands)*14.0+0.15*tkvlwPeriodicNoise2D(u, v, strands, strands*2, seed+409)))

			warpFine := tkvlwPeriodicNoise2D(u, v, strands*8, strands*2, seed+503)
			weftFine := tkvlwPeriodicNoise2D(u, v, strands*2, strands*8, seed+607)

			hWarp := warpHeight + (warpStriation-0.5)*0.045*warpFil + (warpFine-0.5)*0.025*warpFil
			hWeft := weftHeight + (weftStriation-0.5)*0.045*weftFil + (weftFine-0.5)*0.025*weftFil

			isWarp := hWarp >= hWeft
			h := hWarp
			filMask := warpFil
			splitCrevice := warpSplit
			gapCrevice := warpGap
			striation := warpStriation
			fineNoise := warpFine
			if !isWarp {
				h = hWeft
				filMask = weftFil
				splitCrevice = weftSplit
				gapCrevice = weftGap
				striation = weftStriation
				fineNoise = weftFine
			}

			// Deep gap between crossing bundles.
			baseGap := math.Min(warpGap, weftGap)
			heightVal := tkvlwClamp01(0.14 + h*0.78)

			// Tactical scuff & abrasion masks (periodic FBM so tileability is exact).
			scuffMacro := tkvlwPeriodicFBM(u, v, opts.Repeat, opts.Repeat, 4, seed+701)
			scuffMicro := tkvlwPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat*4, 3, seed+811)
			crestMask := tkvlwSmoothstep(0.52, 0.88, heightVal)
			scuffAmt := tkvlwClamp01(wear * tkvlwSmoothstep(0.46, 0.78, scuffMacro*0.72+scuffMicro*0.28) * (0.35 + 0.65*crestMask))

			// Dust and grime accumulate in weave crevices when wear > 0.
			dustNoise := tkvlwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 3, seed+919)
			creviceDepth := tkvlwClamp01(1.0 - tkvlwSmoothstep(0.16, 0.56, heightVal))
			dustAmt := tkvlwClamp01(wear * 0.75 * creviceDepth * tkvlwSmoothstep(0.32, 0.76, dustNoise))

			// Per-block subtle dye lot variation.
			cellU := ((bu % strands) + strands) % strands
			cellV := ((bv % strands) + strands) % strands
			yarnTone := (tkvlwHash2D(cellU, cellV, seed+1031) - 0.5) * 0.08

			// Directional anisotropic fiber sheen: crest + filament alignment.
			anisoSheen := tkvlwClamp01(crestMask * filMask * (0.45 + 0.55*striation) * (1.0 - splitCrevice*0.65))
			var col tkvlwRGB
			if isWarp {
				col = tkvlwLerpRGB(pal.warpBase, pal.warpSheen, anisoSheen*0.72)
			} else {
				col = tkvlwLerpRGB(pal.weftBase, pal.weftSheen, anisoSheen*0.64)
			}

			// Apply subtle micro-fiber variation and dye jitter.
			col = tkvlwScaleRGB(col, 1.0+yarnTone+(fineNoise-0.5)*0.10)

			// Darken deep basket gaps and twin-yarn split grooves.
			grooveShadow := tkvlwClamp01(gapCrevice*0.70 + splitCrevice*0.35 + baseGap*0.25)
			col = tkvlwLerpRGB(col, pal.crevice, grooveShadow*0.78)

			// Apply tactical scuffing (frayed lighter fibers on high crests) and crevice dust.
			col = tkvlwLerpRGB(col, pal.scuff, scuffAmt*0.72)
			col = tkvlwLerpRGB(col, pal.dust, dustAmt*0.42)

			// Roughness: synthetic ballistic nylon has subtle satin crest sheen, rougher in crevices and scuffs.
			rVal := tkvlwLerp(pal.roughHi, pal.roughLo, anisoSheen*(1.0-grooveShadow))
			rVal += (fineNoise - 0.5) * 0.05
			rVal += scuffAmt * 0.16
			rVal += dustAmt * 0.10
			rVal = tkvlwClamp(rVal, 0.30, 0.96)

			// Slight height fuzz on scuffed crests.
			heightVal = tkvlwClamp01(heightVal - scuffAmt*0.035 + (scuffMicro-0.5)*0.03*scuffAmt)

			// Cavity AO: dark in deep basket-weave intersections and twin-yarn splits.
			aoVal := tkvlwClamp01(1.0 - grooveShadow*0.68 - creviceDepth*0.22)

			heights[idx] = heightVal
			albedo[idx] = col
			rough[idx] = rVal
			cavity[idx] = aoVal
		}
	}
}

// tkvlwBasketBundleProfile returns (height, filamentMask, twinSplitCrevice, edgeGap) for a 2-yarn basket-weave bundle.
// across is [0,1) perpendicular to the bundle, along is [0,1) along the bundle travel axis.
func tkvlwBasketBundleProfile(across, along float64, isOver bool) (float64, float64, float64, float64) {
	// Outer margin between adjacent perpendicular basket blocks.
	outerDist := math.Abs(across-0.5) * 2.0 // 0 at center, 1 at block border
	outerMask := 1.0 - tkvlwSmoothstep(0.84, 0.99, outerDist)

	// Two parallel sub-strands inside each 2x2 basket block (split at across = 0.5).
	subPos := math.Mod(across*2.0, 1.0)
	subDist := math.Abs(subPos-0.5) * 2.0 // 0 at sub-strand center, 1 at sub-strand edge
	crown := math.Sqrt(math.Max(0.0, 1.0-subDist*subDist*0.92))
	splitGroove := tkvlwSmoothstep(0.76, 1.0, subDist)

	// Smooth weave arch along the bundle's travel direction: peaks in the middle of an over-crossing, dips at boundaries.
	archPhase := math.Sin(math.Pi * along)
	var arch float64
	if isOver {
		arch = 0.54 + 0.46*math.Pow(archPhase, 0.65)
	} else {
		arch = 0.12 + 0.24*math.Pow(archPhase, 1.2)
	}

	h := outerMask * crown * arch
	edgeGap := tkvlwSmoothstep(0.78, 0.99, outerDist)
	return h, outerMask * crown, splitGroove * outerMask, edgeGap
}

// tkvlwSynthesizeAramid generates a golden-amber and dark-carbon hybrid 2x2 twill aramid aerospace composite cloth.
func tkvlwSynthesizeAramid(opts tkvlwOptions, pal tkvlwPalette, heights []float64, albedo []tkvlwRGB, rough, cavity []float64) {
	w, hgt := opts.Width, opts.Height
	// 2x2 twill period is 4 yarns per axis per repeat.
	yarns := opts.Repeat * 4

	wear := opts.Wear
	seed := opts.Seed

	for y := 0; y < hgt; y++ {
		v := float64(y) / float64(hgt)
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := row + x

			// Very tight aerospace composite alignment with minimal periodic fiber wander.
			jitterU := (tkvlwPeriodicNoise2D(u, v, yarns/2, yarns/2, seed+131) - 0.5) * 0.005
			jitterV := (tkvlwPeriodicNoise2D(u, v, yarns/2, yarns/2, seed+257) - 0.5) * 0.005

			// Offset by +0.5 tow so tile boundaries cross smooth tow crowns with identical twill parity.
			su := (u+jitterU)*float64(yarns) + 0.5
			sv := (v+jitterV)*float64(yarns) + 0.5

			iu := int(math.Floor(su))
			iv := int(math.Floor(sv))
			fu := su - math.Floor(su) // [0,1) across warp tow
			fv := sv - math.Floor(sv) // [0,1) across weft tow

			// 2x2 twill rule: phase = (iu - iv) mod 4.
			// 0, 1 => warp (dark carbon) over weft (golden aramid); 2, 3 => weft (golden aramid) over warp (dark carbon).
			phase := ((iu-iv)%4 + 4) % 4
			warpOver := phase == 0 || phase == 1

			// Compute continuous arch along the 2-cell over-span for crisp diagonal twill bands.
			var warpAlong, weftAlong float64
			if warpOver {
				// Warp runs along v; in 2x2 twill, warp is over for 2 consecutive iv cells (phase 1 then phase 0 as iv increases).
				if phase == 1 {
					warpAlong = fv * 0.5
				} else {
					warpAlong = 0.5 + fv*0.5
				}
				weftAlong = 0.0
			} else {
				// Weft runs along u; weft is over for 2 consecutive iu cells (phase 2 then phase 3 as iu increases).
				if phase == 2 {
					weftAlong = fu * 0.5
				} else {
					weftAlong = 0.5 + fu*0.5
				}
				warpAlong = 0.0
			}

			warpH, warpCrown, warpGap := tkvlwTwillTowProfile(fu, warpAlong, warpOver)
			weftH, weftCrown, weftGap := tkvlwTwillTowProfile(fv, weftAlong, !warpOver)

			// Crisp micro-filament bundles inside each carbon/aramid tow.
			warpFil := 0.5 + 0.5*math.Sin(2.0*math.Pi*u*float64(yarns)*10.0)
			weftFil := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*float64(yarns)*10.0)
			warpMicro := tkvlwPeriodicNoise2D(u, v, yarns*4, yarns, seed+349)
			weftMicro := tkvlwPeriodicNoise2D(u, v, yarns, yarns*4, seed+461)

			hWarp := warpH + (warpFil-0.5)*0.032*warpCrown + (warpMicro-0.5)*0.015*warpCrown
			hWeft := weftH + (weftFil-0.5)*0.032*weftCrown + (weftMicro-0.5)*0.015*weftCrown

			isWarp := hWarp >= hWeft
			h := hWarp
			crown := warpCrown
			gap := warpGap
			fil := warpFil
			micro := warpMicro
			alongPos := warpAlong
			if !isWarp {
				h = hWeft
				crown = weftCrown
				gap = weftGap
				fil = weftFil
				micro = weftMicro
				alongPos = weftAlong
			}

			// Epoxy resin clear-coat slightly smooths the deepest valleys while keeping crisp tow relief.
			heightVal := tkvlwClamp01(0.20 + h*0.74)

			// Directional anisotropic specular band along each curved twill tow.
			anisoBand := math.Pow(math.Sin(math.Pi*tkvlwClamp01(alongPos)), 1.6) * crown
			filSheen := tkvlwClamp01(anisoBand*(0.65+0.35*fil) + (fil-0.5)*0.12*crown)

			var col tkvlwRGB
			if isWarp {
				col = tkvlwLerpRGB(pal.warpBase, pal.warpSheen, filSheen*0.85)
			} else {
				col = tkvlwLerpRGB(pal.weftBase, pal.weftSheen, filSheen*0.88)
			}

			// Subtle per-tow tonal variation.
			towIdx := ((iu % yarns) + yarns) % yarns
			if !isWarp {
				towIdx = ((iv % yarns) + yarns) % yarns
			}
			towVar := (tkvlwHash2D(towIdx, tkvlwBoolToInt(isWarp), seed+571) - 0.5) * 0.06
			col = tkvlwScaleRGB(col, 1.0+towVar+(micro-0.5)*0.06)

			// Darken inter-tow micro-crevices.
			crevice := tkvlwClamp01(gap*0.75 + (1.0-tkvlwSmoothstep(0.22, 0.55, heightVal))*0.45)
			col = tkvlwLerpRGB(col, pal.crevice, crevice*0.72)

			// Resin surface wear: micro-scratches and matte haze on exposed clear-coat.
			hazeNoise := tkvlwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+683)
			scratchA := tkvlwPeriodicNoise2D(u+v, u-v, opts.Repeat*10, opts.Repeat*2, seed+797)
			scratchB := tkvlwPeriodicNoise2D(u-2.0*v, 2.0*u+v, opts.Repeat*8, opts.Repeat*2, seed+881)
			scratchLine := math.Max(tkvlwSmoothstep(0.84, 0.96, scratchA), tkvlwSmoothstep(0.86, 0.97, scratchB))
			wearMask := tkvlwClamp01(wear * (tkvlwSmoothstep(0.45, 0.80, hazeNoise)*0.55 + scratchLine*0.75))

			col = tkvlwLerpRGB(col, pal.scuff, wearMask*0.36)

			// Roughness: glossy resin-coated twill bands (low roughness), matte in crevices and scratched/hazed areas.
			rVal := tkvlwLerp(pal.roughHi, pal.roughLo, crown*(1.0-crevice*0.85))
			rVal -= anisoBand * 0.04 * pal.resinGloss
			rVal += (1.0 - fil) * 0.03
			rVal += wearMask * 0.42
			rVal = tkvlwClamp(rVal, 0.12, 0.90)

			// Fine resin micro-scratch relief.
			heightVal = tkvlwClamp01(heightVal - scratchLine*wear*0.04)

			aoVal := tkvlwClamp01(1.0 - crevice*0.58)

			heights[idx] = heightVal
			albedo[idx] = col
			rough[idx] = rVal
			cavity[idx] = aoVal
		}
	}
}

func tkvlwTwillTowProfile(across, along float64, isOver bool) (float64, float64, float64) {
	dist := math.Abs(across-0.5) * 2.0
	edgeMask := 1.0 - tkvlwSmoothstep(0.82, 0.99, dist)
	// Flat-topped elliptical composite tow cross-section.
	crown := math.Pow(math.Max(0.0, 1.0-math.Pow(dist, 2.4)*0.88), 0.55) * edgeMask

	var arch float64
	if isOver {
		arch = 0.56 + 0.44*math.Pow(math.Sin(math.Pi*tkvlwClamp01(along)), 0.55)
	} else {
		arch = 0.14
	}
	gap := tkvlwSmoothstep(0.78, 0.99, dist)
	return crown * arch, crown, gap
}

// tkvlwSynthesizeRipstop generates rugged olive-drab military ripstop nylon fabric with fine plain weave
// reinforced by a crisp raised square grid of thicker ripstop threads.
func tkvlwSynthesizeRipstop(opts tkvlwOptions, pal tkvlwPalette, heights []float64, albedo []tkvlwRGB, rough, cavity []float64) {
	w, hgt := opts.Width, opts.Height
	// Ripstop reinforcement grid repeats `opts.Repeat` times per tile; fine plain weave is 8x finer.
	gridCells := opts.Repeat
	fineCells := gridCells * 8

	wear := opts.Wear
	seed := opts.Seed

	for y := 0; y < hgt; y++ {
		v := float64(y) / float64(hgt)
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := row + x

			// Subtle fabric tension wave (strictly periodic).
			tensionU := (tkvlwPeriodicNoise2D(u, v, gridCells, gridCells, seed+149) - 0.5) * 0.008
			tensionV := (tkvlwPeriodicNoise2D(u, v, gridCells, gridCells, seed+263) - 0.5) * 0.008
			tu := u + tensionU
			tv := v + tensionV

			// 1. Fine 1x1 plain weave nylon base (offset +0.5 thread so tile edges cross smooth thread crowns).
			fuFull := tu*float64(fineCells) + 0.5
			fvFull := tv*float64(fineCells) + 0.5
			iu := int(math.Floor(fuFull))
			iv := int(math.Floor(fvFull))
			fu := fuFull - math.Floor(fuFull)
			fv := fvFull - math.Floor(fvFull)

			plainWarpOver := ((iu + iv) & 1) == 0
			pWarpH, pWarpCrown, pWarpGap := tkvlwPlainThreadProfile(fu, fv, plainWarpOver)
			pWeftH, pWeftCrown, pWeftGap := tkvlwPlainThreadProfile(fv, fu, !plainWarpOver)

			plainIsWarp := pWarpH >= pWeftH
			plainH := pWarpH
			plainCrown := pWarpCrown
			plainGap := pWarpGap
			if !plainIsWarp {
				plainH = pWeftH
				plainCrown = pWeftCrown
				plainGap = pWeftGap
			}

			// 2. Crisp raised square ripstop reinforcement threads centered at gu/gv = 0.5.
			guFull := tu * float64(gridCells)
			gvFull := tv * float64(gridCells)
			gu := guFull - math.Floor(guFull)
			gv := gvFull - math.Floor(gvFull)

			// Distance to nearest reinforcement thread centered at cell midline (0.5).
			distVThread := math.Abs(gu - 0.5) // vertical reinforcement thread running along v
			distHThread := math.Abs(gv - 0.5) // horizontal reinforcement thread running along u

			// Half-width of thick ripstop thread (~7.5% of grid square).
			ribHalfW := 0.075
			ribVProfile := tkvlwRipstopRibProfile(distVThread, ribHalfW, v*float64(fineCells))
			ribHProfile := tkvlwRipstopRibProfile(distHThread, ribHalfW, u*float64(fineCells))

			// Reinforcement threads overlap into a distinct raised knot at square intersections.
			ribMax := math.Max(ribVProfile, ribHProfile)
			ribKnot := ribVProfile * ribHProfile
			ribHeight := ribMax*0.42 + ribKnot*0.14

			// Subtle trench immediately beside thick reinforcement threads where the fine weave pulls tight.
			trenchV := tkvlwSmoothstep(ribHalfW*0.95, ribHalfW*1.35, distVThread) * (1.0 - tkvlwSmoothstep(ribHalfW*1.35, ribHalfW*2.0, distVThread))
			trenchH := tkvlwSmoothstep(ribHalfW*0.95, ribHalfW*1.35, distHThread) * (1.0 - tkvlwSmoothstep(ribHalfW*1.35, ribHalfW*2.0, distHThread))
			trench := math.Max(trenchV, trenchH)

			// Micro-fiber weave noise.
			microNoise := tkvlwPeriodicNoise2D(u, v, fineCells*2, fineCells*2, seed+379)
			macroDye := tkvlwPeriodicFBM(u, v, gridCells, gridCells, 4, seed+491)

			// Combine fine plain weave + raised ripstop grid.
			baseH := 0.16 + plainH*0.36 - trench*0.05
			heightVal := tkvlwClamp01(baseH + ribHeight + (microNoise-0.5)*0.025)

			// Color: base plain weave slightly darker than raised ripstop reinforcement grid.
			var col tkvlwRGB
			if plainIsWarp {
				col = tkvlwLerpRGB(pal.warpBase, pal.warpSheen, plainCrown*0.45)
			} else {
				col = tkvlwLerpRGB(pal.weftBase, pal.weftSheen, plainCrown*0.42)
			}

			// Highlight the thicker ripstop reinforcement ribs with subtle twisted-yarn sheen.
			ribColor := tkvlwLerpRGB(pal.warpBase, pal.warpSheen, 0.72+ribKnot*0.25)
			col = tkvlwLerpRGB(col, ribColor, tkvlwClamp01(ribMax*0.85))

			// Organic military dye variation & micro-texture.
			col = tkvlwScaleRGB(col, 0.94+macroDye*0.12+(microNoise-0.5)*0.06)

			// Darken plain-weave pinholes and ripstop rib trenches.
			crevice := tkvlwClamp01(plainGap*0.45*(1.0-ribMax*0.8) + trench*0.38)
			col = tkvlwLerpRGB(col, pal.crevice, crevice*0.62)

			// Field wear: fading & abrasion on raised ripstop grid and knots, dust in fine weave valleys.
			wearPatch := tkvlwPeriodicFBM(u, v, gridCells, gridCells, 4, seed+613)
			highPoint := tkvlwClamp01(ribMax*0.75 + ribKnot*0.35 + plainCrown*0.25)
			scuffAmt := tkvlwClamp01(wear * tkvlwSmoothstep(0.40, 0.78, wearPatch) * (0.30 + 0.70*highPoint))
			dustAmt := tkvlwClamp01(wear * 0.65 * (1.0 - ribMax*0.75) * tkvlwSmoothstep(0.42, 0.80, 1.0-wearPatch))

			col = tkvlwLerpRGB(col, pal.scuff, scuffAmt*0.58)
			col = tkvlwLerpRGB(col, pal.dust, dustAmt*0.38)

			// Roughness: matte tactical nylon, slightly lower on taut ripstop ribs, rougher when faded/dusty.
			rVal := tkvlwLerp(pal.roughHi, pal.roughLo, plainCrown*0.5+ribMax*0.45)
			rVal += (microNoise - 0.5) * 0.06
			rVal += scuffAmt*0.14 + dustAmt*0.12
			rVal = tkvlwClamp(rVal, 0.42, 0.96)

			aoVal := tkvlwClamp01(1.0 - crevice*0.55 - (1.0-tkvlwSmoothstep(0.18, 0.48, heightVal))*0.20)

			heights[idx] = heightVal
			albedo[idx] = col
			rough[idx] = rVal
			cavity[idx] = aoVal
		}
	}
}

func tkvlwPlainThreadProfile(across, along float64, isOver bool) (float64, float64, float64) {
	dist := math.Abs(across-0.5) * 2.0
	mask := 1.0 - tkvlwSmoothstep(0.78, 0.99, dist)
	crown := math.Sqrt(math.Max(0.0, 1.0-dist*dist*0.92)) * mask
	var arch float64
	if isOver {
		arch = 0.52 + 0.48*math.Sin(math.Pi*along)
	} else {
		arch = 0.18 + 0.22*math.Sin(math.Pi*along)
	}
	gap := tkvlwSmoothstep(0.74, 0.99, dist)
	return crown * arch, crown, gap
}

func tkvlwRipstopRibProfile(dist, halfW, alongFine float64) float64 {
	if dist >= halfW {
		return 0.0
	}
	t := dist / halfW
	// Crisp rounded-square profile for the thicker ripstop reinforcement thread.
	crown := math.Sqrt(math.Max(0.0, 1.0-t*t))
	// Subtle over-under undulation where fine threads cross the reinforcement rib.
	undul := 0.90 + 0.10*math.Cos(2.0*math.Pi*alongFine)
	return crown * undul
}

func tkvlwBoolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func tkvlwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tkvlwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tkvlwQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tkvlwHashU64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tkvlwHash2D(ix, iy int, seed int64) float64 {
	h := tkvlwHashU64(uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(seed))
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tkvlwPeriodicNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := tkvlwQuintic(fx - math.Floor(fx))
	ty := tkvlwQuintic(fy - math.Floor(fy))

	x0 := ((ix % periodX) + periodX) % periodX
	x1 := (x0 + 1) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	y1 := (y0 + 1) % periodY

	n00 := tkvlwHash2D(x0, y0, seed)
	n10 := tkvlwHash2D(x1, y0, seed)
	n01 := tkvlwHash2D(x0, y1, seed)
	n11 := tkvlwHash2D(x1, y1, seed)

	nx0 := tkvlwLerp(n00, n10, tx)
	nx1 := tkvlwLerp(n01, n11, tx)
	return tkvlwLerp(nx0, nx1, ty)
}

func tkvlwPeriodicFBM(u, v float64, baseX, baseY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px := baseX
	py := baseY
	for i := 0; i < octaves; i++ {
		sum += amp * tkvlwPeriodicNoise2D(u, v, px, py, seed+int64(i)*1013)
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

func tkvlwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tkvlwLerpRGB(a, b tkvlwRGB, t float64) tkvlwRGB {
	return tkvlwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tkvlwScaleRGB(c tkvlwRGB, s float64) tkvlwRGB {
	return tkvlwRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tkvlwClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tkvlwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tkvlwToByte(v float64) uint8 {
	v = tkvlwClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tkvlwSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

func tkvlwGraySeamlessEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		cL := img.GrayAt(0, y).Y
		cR := img.GrayAt(w-1, y).Y
		sum += math.Abs(float64(cL)-float64(cR)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.GrayAt(x, 0).Y
		cB := img.GrayAt(x, h-1).Y
		sum += math.Abs(float64(cT)-float64(cB)) / 255.0
		count++
	}
	return sum / float64(count)
}

func tkvlwWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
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
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}
