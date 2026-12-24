package texbu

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
	tbrlpDefaultSize   = 512
	tbrlpMinSize       = 16
	tbrlpMaxSize       = 4096
	tbrlpDefaultRepeat = 8
	tbrlpMinRepeat     = 2
	tbrlpMaxRepeat     = 64
	tbrlpDefaultStyle  = "sack"
	tbrlpDefaultWear   = 0.35
	tbrlpMinWear       = 0.0
	tbrlpMaxWear       = 1.0
	tbrlpDefaultSeed   = int64(42)
)

var tbrlpStyles = []string{"sack", "sandbag", "striped"}

var TexburlapCommand = &clikit.Command{
	Name:    "texburlap",
	Summary: "Synthesize seamless procedural coarse woven jute burlap, coffee grain-sack, and hemp sandbag PBR textures",
	Define:  tbrlpDefine,
}

type tbrlpResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Style            string  `json:"style"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	GapFraction      float64 `json:"gapFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbrlpOptions struct {
	Width   int
	Height  int
	Repeat  int
	Style   string
	Tint    string
	TintRGB tbrlpRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tbrlpMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	GapFraction      float64
	SeamlessEdgeDiff float64
}

type tbrlpRGB struct {
	r, g, b float64
}

type tbrlpStyleSpec struct {
	name           string
	warpHighlight  tbrlpRGB
	warpMid        tbrlpRGB
	weftHighlight  tbrlpRGB
	weftMid        tbrlpRGB
	creviceColor   tbrlpRGB
	gapColor       tbrlpRGB
	dustColor      tbrlpRGB
	stainColor     tbrlpRGB
	stripePrimary  tbrlpRGB
	stripeAccent   tbrlpRGB
	yarnWidth      float64
	wanderAmp      float64
	slubAmp        float64
	twistFreq      float64
	twistRelief    float64
	fuzzIntensity  float64
	gapDepth       float64
	baseRoughness  float64
	roughSpread    float64
	normalStrength float64
	hasStripes     bool
}

type tbrlpOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func tbrlpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tbrlpDefaultStyle, "coarse burlap fabric `style` ("+strings.Join(tbrlpStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbrlpDefaultSize, tbrlpMinSize, tbrlpMaxSize)
	fs.IntVar(&repeat, "repeat", tbrlpDefaultRepeat, fmt.Sprintf("plain-weave cycle `repeats` per tile (%d..%d)", tbrlpMinRepeat, tbrlpMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RGB` or #RRGGBB hex color tint blended onto the fabric albedo")
	fs.Float64Var(&wear, "wear", tbrlpDefaultWear, fmt.Sprintf("fraying, stray fiber fuzz, dust, and age-stain `wear` (%g..%g)", tbrlpMinWear, tbrlpMaxWear))
	fs.Int64Var(&seed, "seed", tbrlpDefaultSeed, "deterministic integer `seed` for yarn slub, twist, stray fibers, and patina")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex burlap takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex burlap requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tbrlpIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tbrlpStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tbrlpMinRepeat || repeat > tbrlpMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbrlpMinRepeat, tbrlpMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tbrlpMinWear || wear > tbrlpMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tbrlpMinWear, tbrlpMaxWear, wear)
		}

		tint = strings.TrimSpace(tint)
		var tintRGB tbrlpRGB
		hasTint := false
		if tint != "" {
			parsed, normHex, err := tbrlpParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			tint = normHex
			hasTint = true
		}

		opts := tbrlpOptions{
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Style:   style,
			Tint:    tint,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tbrlpSynthesize(opts)
		paths := tbrlpResolvePaths(outPrefix)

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
			if err := tbrlpWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tbrlpResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texburlap"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Style:            opts.Style,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			GapFraction:      maps.GapFraction,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, gap=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.GapFraction, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrlpIsValidStyle(s string) bool {
	for _, v := range tbrlpStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tbrlpParseHexColor(s string) (tbrlpRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tbrlpRGB{}, "", fmt.Errorf("expected #RGB or #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tbrlpRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tbrlpRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(raw), nil
}

func tbrlpResolvePaths(outPrefix string) tbrlpOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tbrlpOutputPaths{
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
	return tbrlpOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tbrlpStyleProfile(style string) tbrlpStyleSpec {
	switch style {
	case "sandbag":
		return tbrlpStyleSpec{
			name:           "sandbag",
			warpHighlight:  tbrlpRGB{0.58, 0.54, 0.39},
			warpMid:        tbrlpRGB{0.43, 0.40, 0.29},
			weftHighlight:  tbrlpRGB{0.54, 0.50, 0.36},
			weftMid:        tbrlpRGB{0.39, 0.36, 0.26},
			creviceColor:   tbrlpRGB{0.21, 0.20, 0.14},
			gapColor:       tbrlpRGB{0.11, 0.10, 0.07},
			dustColor:      tbrlpRGB{0.66, 0.61, 0.48},
			stainColor:     tbrlpRGB{0.28, 0.24, 0.16},
			yarnWidth:      0.86,
			wanderAmp:      0.045,
			slubAmp:        0.10,
			twistFreq:      3.5,
			twistRelief:    0.13,
			fuzzIntensity:  0.22,
			gapDepth:       0.12,
			baseRoughness:  0.84,
			roughSpread:    0.11,
			normalStrength: 3.4,
			hasStripes:     false,
		}
	case "striped":
		return tbrlpStyleSpec{
			name:           "striped",
			warpHighlight:  tbrlpRGB{0.80, 0.74, 0.62},
			warpMid:        tbrlpRGB{0.66, 0.59, 0.47},
			weftHighlight:  tbrlpRGB{0.76, 0.70, 0.58},
			weftMid:        tbrlpRGB{0.62, 0.55, 0.43},
			creviceColor:   tbrlpRGB{0.36, 0.31, 0.23},
			gapColor:       tbrlpRGB{0.16, 0.13, 0.09},
			dustColor:      tbrlpRGB{0.75, 0.70, 0.59},
			stainColor:     tbrlpRGB{0.45, 0.37, 0.26},
			stripePrimary:  tbrlpRGB{0.52, 0.14, 0.13}, // Madder crimson grain-sack stripe
			stripeAccent:   tbrlpRGB{0.15, 0.23, 0.36}, // Indigo ticking pinstripe
			yarnWidth:      0.79,
			wanderAmp:      0.065,
			slubAmp:        0.16,
			twistFreq:      3.0,
			twistRelief:    0.14,
			fuzzIntensity:  0.30,
			gapDepth:       0.10,
			baseRoughness:  0.85,
			roughSpread:    0.12,
			normalStrength: 3.1,
			hasStripes:     true,
		}
	default: // "sack"
		return tbrlpStyleSpec{
			name:           "sack",
			warpHighlight:  tbrlpRGB{0.73, 0.57, 0.37},
			warpMid:        tbrlpRGB{0.56, 0.42, 0.25},
			weftHighlight:  tbrlpRGB{0.68, 0.52, 0.33},
			weftMid:        tbrlpRGB{0.51, 0.37, 0.22},
			creviceColor:   tbrlpRGB{0.26, 0.18, 0.10},
			gapColor:       tbrlpRGB{0.08, 0.055, 0.032},
			dustColor:      tbrlpRGB{0.72, 0.62, 0.46},
			stainColor:     tbrlpRGB{0.31, 0.21, 0.12},
			yarnWidth:      0.67,
			wanderAmp:      0.11,
			slubAmp:        0.22,
			twistFreq:      2.75,
			twistRelief:    0.18,
			fuzzIntensity:  0.52,
			gapDepth:       0.04,
			baseRoughness:  0.89,
			roughSpread:    0.10,
			normalStrength: 3.8,
			hasStripes:     false,
		}
	}
}

// tbrlpSynthesize generates all five seamless tileable PBR maps for a burlap fabric tile.
func tbrlpSynthesize(opts tbrlpOptions) tbrlpMaps {
	w, h := opts.Width, opts.Height
	spec := tbrlpStyleProfile(opts.Style)
	// Each weave repeat cycle has 2 warp and 2 weft yarns so plain-weave parity always wraps seamlessly.
	threads := opts.Repeat * 2
	threadsF := float64(threads)
	seedU := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95
	wear := tbrlpClamp01(opts.Wear)

	total := w * h
	heights := make([]float64, total)
	albedoBuf := make([]tbrlpRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	gapPixels := 0

	// Periodic noise periods kept as positive integers for guaranteed seamless wrapping.
	macroPeriod := max(2, opts.Repeat/2)
	dustPeriod := max(3, opts.Repeat)
	fiberPeriod := max(8, threads*2)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			// Evaluate warp (vertical) and weft (horizontal) yarns with periodic wander and slubbing.
			warpH, warpCover, warpTwist, warpUnder, warpID, warpAlong := tbrlpEvalYarn(
				u, v, threads, spec, wear, seedU^0x11a5c3, false,
			)
			weftH, weftCover, weftTwist, weftUnder, weftID, weftAlong := tbrlpEvalYarn(
				v, u, threads, spec, wear, seedU^0x77b2e9, true,
			)

			// Smoothly combine warp and weft heights at crossings.
			hasWarp := warpCover > 0.0
			hasWeft := weftCover > 0.0

			var baseH float64
			var yarnCover float64
			var isWarpTop bool
			var activeTwist float64
			var activeUnder float64
			var activeYarnID int
			var activeAlong float64

			if hasWarp || hasWeft {
				diff := warpH - weftH
				warpWeight := tbrlpSmoothstep(-0.08, 0.08, diff)
				if !hasWarp {
					warpWeight = 0
				} else if !hasWeft {
					warpWeight = 1
				}
				baseH = tbrlpLerp(weftH, warpH, warpWeight)
				yarnCover = math.Max(warpCover, weftCover)
				isWarpTop = warpWeight >= 0.5
				activeTwist = tbrlpLerp(weftTwist, warpTwist, warpWeight)
				activeUnder = tbrlpLerp(weftUnder, warpUnder, warpWeight)
				if isWarpTop {
					activeYarnID = warpID
					activeAlong = warpAlong
				} else {
					activeYarnID = weftID
					activeAlong = weftAlong
				}
			} else {
				baseH = spec.gapDepth
				yarnCover = 0.0
				gapPixels++
			}

			// Periodic stray fuzzy fibers bridging edges and gaps.
			fuzzScale := spec.fuzzIntensity * (0.55 + 0.85*wear)
			strayFuzz := tbrlpStrayFibers(u, v, fiberPeriod, seedU^0x44f1a9) * fuzzScale
			fineHair := tbrlpPeriodicNoise(u, v, threads*4, seedU^0x99d113)
			macroPatina := tbrlpPeriodicFBM(u, v, macroPeriod, 3, seedU^0x22c817)
			dustField := tbrlpPeriodicFBM(u, v, dustPeriod, 3, seedU^0x66e305)

			// Final height: yarns + twist + stray fibers in gaps and along edges.
			hVal := baseH
			if yarnCover > 0 {
				hVal += strayFuzz * 0.08
				hVal += (fineHair - 0.5) * 0.035 * (0.6 + 0.6*wear)
			} else {
				// Stray jute hairs slightly bridge dark pinhole gaps.
				hVal = spec.gapDepth + strayFuzz*0.26
			}
			hVal = tbrlpClamp01(hVal)
			heights[idx] = hVal

			// Per-yarn natural tone variation (each raw jute/flax strand differs slightly in hue/value).
			var yarnTone float64
			if isWarpTop {
				yarnTone = tbrlpHash1(uint64(warpID), seedU^0x3311a1)
			} else {
				yarnTone = tbrlpHash1(uint64(weftID), seedU^0x5522b2)
			}
			alongVar := tbrlpPeriodicNoise1D(activeAlong/threadsF, max(2, opts.Repeat), uint64(activeYarnID)^seedU^0x8844c4)

			var col tbrlpRGB
			if yarnCover > 0 {
				hiCol := spec.weftHighlight
				midCol := spec.weftMid
				if isWarpTop {
					hiCol = spec.warpHighlight
					midCol = spec.warpMid
				}

				// Blend between midtone and highlight across crown, twist ridges, and natural fiber variation.
				crownLit := tbrlpClamp01(0.20 + 0.55*baseH + 0.25*activeTwist + 0.18*(yarnTone-0.5) + 0.14*(alongVar-0.5))
				col = tbrlpLerpRGB(midCol, hiCol, crownLit)

				// Apply French grain-sack ticking woven stripes along warp yarns (and subtly visible through weft).
				if spec.hasStripes {
					stripeMask, stripeCol := tbrlpStripeDye(u, warpID, threads, spec)
					if stripeMask > 0 {
						// Warp carries the dyed yarn; weft threads show faint dye bleed at crossings.
						dyeWeight := stripeMask
						if !isWarpTop {
							dyeWeight *= 0.20
						}
						// Wear fades dyed ticking stripes slightly.
						dyeFade := 1.0 - wear*(0.28+0.25*macroPatina)
						col = tbrlpLerpRGB(col, stripeCol, tbrlpClamp01(dyeWeight*dyeFade))
					}
				}

				// Darken yarn shoulders and under-pass crevices.
				creviceAmt := tbrlpClamp01((1.0-yarnCover)*0.75 + activeUnder*0.42 + (1.0-activeTwist)*0.16)
				col = tbrlpLerpRGB(col, spec.creviceColor, creviceAmt*0.58)

				// Blend stray light-catching fuzz fibers on yarn surfaces.
				if strayFuzz > 0.05 {
					fuzzCol := tbrlpLerpRGB(hiCol, spec.dustColor, 0.35)
					col = tbrlpLerpRGB(col, fuzzCol, tbrlpClamp01(strayFuzz*0.35))
				}

				// Age staining and dusty grit driven by -wear.
				if wear > 0 {
					stainMask := tbrlpSmoothstep(0.46, 0.84, macroPatina) * wear * 0.48
					dustMask := tbrlpSmoothstep(0.52, 0.88, dustField) * wear * 0.38
					col = tbrlpLerpRGB(col, spec.stainColor, stainMask)
					col = tbrlpLerpRGB(col, spec.dustColor, dustMask)
				}
			} else {
				// Interstitial pinhole gap between loose warp and weft yarns.
				col = spec.gapColor
				if strayFuzz > 0.08 {
					fiberBridge := tbrlpLerpRGB(spec.creviceColor, spec.warpMid, 0.45)
					col = tbrlpLerpRGB(col, fiberBridge, tbrlpClamp01(strayFuzz*0.65))
				}
			}

			// Optional hex tint override blended softly to preserve yarn value hierarchy.
			if opts.HasTint {
				col = tbrlpApplyTint(col, opts.TintRGB, yarnCover)
			}

			albedoBuf[idx] = tbrlpClampRGB(col)

			// Roughness: burlap is inherently matte; stray fuzz, crevices, and dust push roughness toward 0.98.
			rough := spec.baseRoughness +
				(1.0-activeTwist)*spec.roughSpread*0.45 +
				strayFuzz*0.08 +
				(fineHair-0.5)*0.04 +
				wear*dustField*0.06
			if yarnCover == 0 {
				rough = 0.96
			}
			roughBuf[idx] = tbrlpClamp01(rough)

			// Cavity factor feeds into AO.
			var cavity float64
			if yarnCover == 0 {
				cavity = 0.92 - strayFuzz*0.20
			} else {
				cavity = (1.0-yarnCover)*0.55 + activeUnder*0.40 + (1.0-activeTwist)*0.12
			}
			cavityBuf[idx] = tbrlpClamp01(cavity)
		}
	}

	// Build output images.
	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	var sumLuma, sumRough, sumAO float64

	// Periodic Sobel normal generation and local horizon AO.
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	normalScaleX := max(spec.normalStrength*(float64(w)/512.0), 1.2)
	normalScaleY := max(spec.normalStrength*(float64(h)/512.0), 1.2)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Albedo.
			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrlpToByte(c.r),
				G: tbrlpToByte(c.g),
				B: tbrlpToByte(c.b),
				A: 255,
			})
			sumLuma += 0.2126*c.r + 0.7152*c.g + 0.0722*c.b

			// Height.
			hb := tbrlpToByte(heights[idx])
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			// Roughness.
			rVal := roughBuf[idx]
			rb := tbrlpToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			sumRough += rVal

			// Tangent-space normal via periodic 3x3 Sobel filter.
			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := (hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)
			dy := (hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)

			nx := -dx * normalScaleX
			ny := -dy * normalScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrlpToByte(0.5 + 0.5*nx),
				G: tbrlpToByte(0.5 + 0.5*ny),
				B: tbrlpToByte(0.5 + 0.5*nz),
				A: 255,
			})

			// Ambient occlusion combining local height concavity and weave crevice cavity.
			neighborMean := (hTL + hT + hTR + hL + hR + hBL + hB + hBR) * 0.125
			concavity := tbrlpClamp01((neighborMean - heights[idx]) * 3.0)
			aoVal := tbrlpClamp01(1.0 - cavityBuf[idx]*0.74 - concavity*0.24)
			ab := tbrlpToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
			sumAO += aoVal
		}
	}

	invTotal := 1.0 / float64(total)
	return tbrlpMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		GapFraction:      float64(gapPixels) * invTotal,
		SeamlessEdgeDiff: tbrlpSeamlessEdgeDiff(albedoImg),
	}
}

// tbrlpEvalYarn evaluates one set of parallel woven yarns (warp when isWeft=false, weft when isWeft=true).
// primary is the coordinate across yarns; secondary is the coordinate along the yarn length.
func tbrlpEvalYarn(primary, secondary float64, threads int, spec tbrlpStyleSpec, wear float64, seed uint64, isWeft bool) (
	height float64,
	cover float64,
	twist float64,
	under float64,
	yarnID int,
	along float64,
) {
	tf := float64(threads)
	// Gentle organic wander perpendicular to yarn length (strictly periodic in secondary).
	wanderPeriod := max(2, threads/2)
	wander := (tbrlpPeriodicNoise(primary, secondary, wanderPeriod, seed^0x12345) - 0.5) * 2.0 * spec.wanderAmp * (0.7 + 0.6*wear)

	pCoord := primary*tf + wander
	sCoord := secondary * tf

	baseIdx := int(math.Floor(pCoord))
	yarnID = ((baseIdx % threads) + threads) % threads
	localAcross := (pCoord - math.Floor(pCoord)) - 0.5 // [-0.5, 0.5)

	// Per-yarn slubbing: uneven thickness along the strand (periodic along secondary).
	slubPeriod := max(4, threads)
	slubN := tbrlpPeriodicNoise1D(secondary, slubPeriod, uint64(yarnID)^seed^0x54321)
	yarnBaseScale := 0.90 + 0.20*tbrlpHash1(uint64(yarnID), seed^0x77777)
	halfWidth := 0.5 * spec.yarnWidth * yarnBaseScale * (1.0 + (slubN-0.5)*2.0*spec.slubAmp*(0.75+0.5*wear))
	halfWidth = math.Max(0.18, math.Min(0.495, halfWidth))

	dist := math.Abs(localAcross) / halfWidth
	if dist >= 1.0 {
		return 0, 0, 0, 0, yarnID, sCoord
	}

	// Elliptical yarn cross-section crown and soft feathered coverage at the yarn edge.
	crown := math.Sqrt(math.Max(0.0, 1.0-dist*dist))
	cover = tbrlpSmoothstep(1.0, 0.72, dist)

	// Plain-weave over-under undulation:
	// Warp arches over when (yarnID + crossIdx) is even; weft arches over when odd.
	// Using cosine with integer frequency (threads/2) guarantees exact periodic continuity.
	phaseShift := 0.0
	if isWeft {
		phaseShift = math.Pi
	}
	if yarnID%2 != 0 {
		phaseShift += math.Pi
	}
	// Each yarn cell spans 1.0 in sCoord, so cos(pi * sCoord) alternates +1 / -1 at every crossing center (k + 0.5 -> sin or shifted cos).
	archWave := math.Cos(math.Pi*(sCoord-0.5) + phaseShift) // +1 at over-crossing, -1 at under-crossing
	arch := 0.5 + 0.5*archWave
	under = 1.0 - arch

	// Multi-ply helical yarn twist along the strand.
	// Use an integer twist cycle count per tile so twist wraps seamlessly at secondary=0/1.
	twistCycles := math.Max(1.0, math.Round(spec.twistFreq*tf))
	yarnPhase := tbrlpHash1(uint64(yarnID), seed^0xabcde) * 2.0 * math.Pi
	twistAngle := 2.0*math.Pi*twistCycles*secondary + localAcross*math.Pi*3.6 + yarnPhase
	plyRidge := 0.5 + 0.5*math.Sin(twistAngle)
	// Fine secondary fiber striations along twisted ply.
	finePly := 0.5 + 0.5*math.Sin(twistAngle*2.0+0.9)
	twist = 0.72*plyRidge + 0.28*finePly

	// Combine arch elevation, cross-section crown, ply twist, and slub thickness into height.
	slubBump := (slubN - 0.5) * 0.10
	height = 0.22 + 0.34*arch + 0.28*crown + spec.twistRelief*(twist-0.5)*crown + slubBump
	height = tbrlpClamp01(height)

	return height, cover, twist, under, yarnID, sCoord
}

// tbrlpStripeDye returns the woven ticking stripe mask [0..1] and dye color for the "striped" style.
// Stripes align to warp yarn indices so dyed yarns weave authentically over and under weft threads.
func tbrlpStripeDye(u float64, warpID, threads int, spec tbrlpStyleSpec) (float64, tbrlpRGB) {
	// Place a vintage French grain-sack ticking band centered in the tile (periodic in [0, 1)).
	// Express position in yarn-index units so stripe edges align cleanly to whole woven warp threads.
	pos := (float64(warpID) + 0.5) / float64(threads)
	d := math.Abs(pos - 0.5)
	if d > 0.5 {
		d = 1.0 - d
	}
	_ = u

	// Central wide crimson stripe flanked by two thin indigo pinstripes.
	if d < 0.085 {
		return 0.92, spec.stripePrimary
	}
	if d > 0.125 && d < 0.165 {
		return 0.88, spec.stripeAccent
	}
	return 0.0, tbrlpRGB{}
}

// tbrlpStrayFibers generates periodic hair-like stray jute fibers in [0..1].
func tbrlpStrayFibers(u, v float64, period int, seed uint64) float64 {
	if period < 2 {
		period = 2
	}
	pf := float64(period)
	gx := u * pf
	gy := v * pf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ((ix+dx)%period + period) % period
			cy := ((iy+dy)%period + period) % period
			cellSeed := uint64(cx)*0x9e3779b97f4a7c15 ^ uint64(cy)*0x517cc1b727220a95 ^ seed

			// Random fiber anchor, orientation, and length inside cell.
			ox := float64(ix+dx) + tbrlpHash1(cellSeed, 1)
			oy := float64(iy+dy) + tbrlpHash1(cellSeed, 2)
			angle := tbrlpHash1(cellSeed, 3) * math.Pi
			length := 0.35 + 0.55*tbrlpHash1(cellSeed, 4)

			rx := gx - ox
			ry := gy - oy
			ca := math.Cos(angle)
			sa := math.Sin(angle)

			along := rx*ca + ry*sa
			perp := math.Abs(-rx*sa + ry*ca)

			if math.Abs(along) < length && perp < 0.14 {
				tAlong := 1.0 - math.Abs(along)/length
				tPerp := 1.0 - perp/0.14
				val := tAlong * tPerp * tPerp
				if val > best {
					best = val
				}
			}
		}
	}
	return tbrlpClamp01(best)
}

func tbrlpApplyTint(base, tint tbrlpRGB, cover float64) tbrlpRGB {
	// Multiply-blend tint while preserving dark interstitial gaps.
	mult := tbrlpRGB{
		r: base.r * (0.35 + 0.95*tint.r),
		g: base.g * (0.35 + 0.95*tint.g),
		b: base.b * (0.35 + 0.95*tint.b),
	}
	strength := 0.35 + 0.45*cover
	return tbrlpLerpRGB(base, mult, strength)
}

func tbrlpPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	p := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tbrlpPeriodicNoise(u, v, p, seed+uint64(i)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tbrlpPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := u * pf
	y := v * pf
	x0 := ((int(math.Floor(x)) % period) + period) % period
	y0 := ((int(math.Floor(y)) % period) + period) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tbrlpHash2(uint64(x0), uint64(y0), seed)
	n10 := tbrlpHash2(uint64(x1), uint64(y0), seed)
	n01 := tbrlpHash2(uint64(x0), uint64(y1), seed)
	n11 := tbrlpHash2(uint64(x1), uint64(y1), seed)

	nx0 := tbrlpLerp(n00, n10, sx)
	nx1 := tbrlpLerp(n01, n11, sx)
	return tbrlpLerp(nx0, nx1, sy)
}

func tbrlpPeriodicNoise1D(t float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	x := t * float64(period)
	x0 := ((int(math.Floor(x)) % period) + period) % period
	x1 := (x0 + 1) % period
	fx := x - math.Floor(x)
	sx := fx * fx * (3 - 2*fx)
	return tbrlpLerp(tbrlpHash1(uint64(x0), seed), tbrlpHash1(uint64(x1), seed), sx)
}

func tbrlpHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tbrlpHash2(x, y, seed uint64) float64 {
	return tbrlpHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tbrlpSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += tbrlpRGBDiff(img.NRGBAAt(0, y), img.NRGBAAt(w-1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += tbrlpRGBDiff(img.NRGBAAt(x, 0), img.NRGBAAt(x, h-1))
		count++
	}
	return sum / float64(count)
}

func tbrlpRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tbrlpWritePNG(path string, img image.Image) error {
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
		return fmt.Errorf("encode png %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tbrlpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrlpLerpRGB(a, b tbrlpRGB, t float64) tbrlpRGB {
	return tbrlpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrlpClampRGB(c tbrlpRGB) tbrlpRGB {
	return tbrlpRGB{
		r: tbrlpClamp01(c.r),
		g: tbrlpClamp01(c.g),
		b: tbrlpClamp01(c.b),
	}
}

func tbrlpSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbrlpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tbrlpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbrlpToByte(v float64) uint8 {
	v = tbrlpClamp01(v)
	return uint8(math.Round(v * 255.0))
}
