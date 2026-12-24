package texmu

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
	tmdgdDefaultStyle  = "ruts"
	tmdgdDefaultSize   = 512
	tmdgdMinSize       = 32
	tmdgdMaxSize       = 4096
	tmdgdDefaultRepeat = 2
	tmdgdMinRepeat     = 1
	tmdgdMaxRepeat     = 16
	tmdgdDefaultWear   = 0.50
	tmdgdMinWear       = 0.0
	tmdgdMaxWear       = 1.0
	tmdgdDefaultSeed   = int64(42)
)

var tmdgdStyles = []string{"ruts", "trench", "marsh"}
var tmdgdNamedTints = []string{"brown", "clay", "peat", "silt", "ochre"}

var TexmuddygroundCommand = &clikit.Command{
	Name:    "texmuddyground",
	Summary: "Synthesize seamless procedural muddy ground PBR texture sets (ruts, trench, marsh: albedo, normal, roughness, ao, height)",
	Define:  tmdgdDefine,
}

type tmdgdResult struct {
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
	PuddleCoverage   float64 `json:"puddleCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmdgdOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	Tint    string
	TintRGB tmdgdRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tmdgdMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	PuddleCoverage   float64
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tmdgdOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tmdgdRGB struct {
	r, g, b float64
}

type tmdgdBootprint struct {
	u, v   float64
	cosA   float64
	sinA   float64
	length float64
	width  float64
	depth  float64
	lugN   float64
}

type tmdgdStick struct {
	u, v    float64
	cosA    float64
	sinA    float64
	halfLen float64
	radius  float64
	bend    float64
	tone    float64
	isReed  bool
}

type tmdgdStyleSpec struct {
	name           string
	mudDryA        tmdgdRGB
	mudDryB        tmdgdRGB
	mudWet         tmdgdRGB
	puddleWater    tmdgdRGB
	pebbleA        tmdgdRGB
	pebbleB        tmdgdRGB
	debrisA        tmdgdRGB
	debrisB        tmdgdRGB
	waterLevelBase float64
	normalStrength float64
	dryRoughMin    float64
	dryRoughMax    float64
	wetRoughMin    float64
	wetRoughMax    float64
	puddleRough    float64
}

func tmdgdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&style, "style", tmdgdDefaultStyle, "muddy ground `style` ("+strings.Join(tmdgdStyles, ", ")+")")
	size := clikit.SizeVar(fs, tmdgdDefaultSize, tmdgdMinSize, tmdgdMaxSize)
	fs.IntVar(&repeat, "repeat", tmdgdDefaultRepeat, fmt.Sprintf("integer tile `repeat` count for ruts, churn, and drainage features (%d..%d)", tmdgdMinRepeat, tmdgdMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional soil color `tint` ("+strings.Join(tmdgdNamedTints, ", ")+", or #RRGGBB hex)")
	fs.Float64Var(&wear, "wear", tmdgdDefaultWear, fmt.Sprintf("rain saturation, puddle depth, and churn `wear` (%g..%g)", tmdgdMinWear, tmdgdMaxWear))
	fs.Int64Var(&seed, "seed", tmdgdDefaultSeed, "deterministic integer `seed` for mud relief, footprints, puddles, and debris")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex muddyground takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex muddyground requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tmdgdIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tmdgdStyles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tmdgdMinRepeat || repeat > tmdgdMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tmdgdMinRepeat, tmdgdMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tmdgdMinWear || wear > tmdgdMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tmdgdMinWear, tmdgdMaxWear, wear)
		}

		tintNorm, tintRGB, hasTint, err := tmdgdParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tmdgdOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			Tint:    tintNorm,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tmdgdSynthesize(opts)
		paths := tmdgdResolvePaths(outPrefix)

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
			if err := tmdgdWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tmdgdResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texmuddyground"},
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
			PuddleCoverage:   maps.PuddleCoverage,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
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
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, puddles=%.3f, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, tintLabel, opts.Wear, opts.Seed,
				maps.PuddleCoverage, maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmdgdIsValidStyle(s string) bool {
	for _, v := range tmdgdStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tmdgdParseTint(raw string) (string, tmdgdRGB, bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "default" {
		return "", tmdgdRGB{}, false, nil
	}
	switch s {
	case "brown":
		return "brown", tmdgdRGB{0.34, 0.24, 0.16}, true, nil
	case "clay":
		return "clay", tmdgdRGB{0.44, 0.25, 0.17}, true, nil
	case "peat":
		return "peat", tmdgdRGB{0.17, 0.14, 0.11}, true, nil
	case "silt":
		return "silt", tmdgdRGB{0.25, 0.26, 0.21}, true, nil
	case "ochre":
		return "ochre", tmdgdRGB{0.47, 0.34, 0.18}, true, nil
	}
	if strings.HasPrefix(s, "#") {
		hexStr := s[1:]
		if len(hexStr) == 3 {
			hexStr = string([]byte{hexStr[0], hexStr[0], hexStr[1], hexStr[1], hexStr[2], hexStr[2]})
		}
		if len(hexStr) != 6 {
			return "", tmdgdRGB{}, false, fmt.Errorf("invalid hex color %q (expected #RRGGBB or #RGB)", raw)
		}
		rv, errR := strconv.ParseUint(hexStr[0:2], 16, 8)
		gv, errG := strconv.ParseUint(hexStr[2:4], 16, 8)
		bv, errB := strconv.ParseUint(hexStr[4:6], 16, 8)
		if errR != nil || errG != nil || errB != nil {
			return "", tmdgdRGB{}, false, fmt.Errorf("invalid hex color %q", raw)
		}
		return "#" + hexStr, tmdgdRGB{float64(rv) / 255.0, float64(gv) / 255.0, float64(bv) / 255.0}, true, nil
	}
	return "", tmdgdRGB{}, false, fmt.Errorf("must be one of %s or #RRGGBB, got %q", strings.Join(tmdgdNamedTints, ", "), raw)
}

func tmdgdResolvePaths(outPrefix string) tmdgdOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tmdgdOutputPaths{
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
	return tmdgdOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tmdgdStyleDefaults(style string) tmdgdStyleSpec {
	switch style {
	case "trench":
		return tmdgdStyleSpec{
			name:           "trench",
			mudDryA:        tmdgdRGB{0.31, 0.23, 0.17},
			mudDryB:        tmdgdRGB{0.23, 0.17, 0.12},
			mudWet:         tmdgdRGB{0.13, 0.095, 0.07},
			puddleWater:    tmdgdRGB{0.10, 0.085, 0.065},
			pebbleA:        tmdgdRGB{0.44, 0.41, 0.37},
			pebbleB:        tmdgdRGB{0.32, 0.30, 0.27},
			debrisA:        tmdgdRGB{0.26, 0.19, 0.12},
			debrisB:        tmdgdRGB{0.18, 0.13, 0.08},
			waterLevelBase: 0.31,
			normalStrength: 3.4,
			dryRoughMin:    0.58,
			dryRoughMax:    0.84,
			wetRoughMin:    0.16,
			wetRoughMax:    0.36,
			puddleRough:    0.055,
		}
	case "marsh":
		return tmdgdStyleSpec{
			name:           "marsh",
			mudDryA:        tmdgdRGB{0.22, 0.21, 0.15},
			mudDryB:        tmdgdRGB{0.16, 0.15, 0.11},
			mudWet:         tmdgdRGB{0.095, 0.095, 0.075},
			puddleWater:    tmdgdRGB{0.08, 0.095, 0.085},
			pebbleA:        tmdgdRGB{0.39, 0.38, 0.34},
			pebbleB:        tmdgdRGB{0.26, 0.26, 0.23},
			debrisA:        tmdgdRGB{0.32, 0.33, 0.17},
			debrisB:        tmdgdRGB{0.21, 0.23, 0.12},
			waterLevelBase: 0.38,
			normalStrength: 2.6,
			dryRoughMin:    0.56,
			dryRoughMax:    0.80,
			wetRoughMin:    0.13,
			wetRoughMax:    0.30,
			puddleRough:    0.05,
		}
	default: // ruts
		return tmdgdStyleSpec{
			name:           "ruts",
			mudDryA:        tmdgdRGB{0.37, 0.27, 0.19},
			mudDryB:        tmdgdRGB{0.28, 0.20, 0.14},
			mudWet:         tmdgdRGB{0.16, 0.11, 0.075},
			puddleWater:    tmdgdRGB{0.13, 0.105, 0.075},
			pebbleA:        tmdgdRGB{0.50, 0.47, 0.42},
			pebbleB:        tmdgdRGB{0.36, 0.34, 0.30},
			debrisA:        tmdgdRGB{0.30, 0.24, 0.15},
			debrisB:        tmdgdRGB{0.22, 0.17, 0.11},
			waterLevelBase: 0.33,
			normalStrength: 3.6,
			dryRoughMin:    0.66,
			dryRoughMax:    0.90,
			wetRoughMin:    0.18,
			wetRoughMax:    0.38,
			puddleRough:    0.05,
		}
	}
}

func tmdgdSynthesize(opts tmdgdOptions) tmdgdMaps {
	width, height := opts.Width, opts.Height
	total := width * height
	spec := tmdgdStyleDefaults(opts.Style)

	rawHeight := make([]float64, total)
	finalHeight := make([]float64, total)
	cavityBuf := make([]float64, total)
	albedoBuf := make([]tmdgdRGB, total)
	roughBuf := make([]float64, total)
	puddleMask := make([]float64, total)

	var boots []tmdgdBootprint
	var sticks []tmdgdStick
	var bootGrid [][]int
	var stickGrid [][]int
	const gridRes = 8

	switch opts.Style {
	case "trench":
		boots = tmdgdGenerateBootprints(opts.Repeat, opts.Wear, opts.Seed)
		bootGrid = tmdgdBinBootprints(boots, gridRes)
		sticks = tmdgdGenerateSticks(opts.Repeat, opts.Wear, opts.Seed+7919, false)
		stickGrid = tmdgdBinSticks(sticks, gridRes)
	case "marsh":
		sticks = tmdgdGenerateSticks(opts.Repeat, opts.Wear, opts.Seed+104729, true)
		stickGrid = tmdgdBinSticks(sticks, gridRes)
	case "ruts":
		sticks = tmdgdGenerateSticks(opts.Repeat, opts.Wear*0.45, opts.Seed+31337, false)
		stickGrid = tmdgdBinSticks(sticks, gridRes)
	}

	// Pass 1: evaluate base mud relief, style features, pebbles, and debris.
	minH := math.MaxFloat64
	maxH := -math.MaxFloat64

	pebbleMaskBuf := make([]float64, total)
	pebbleToneBuf := make([]float64, total)
	debrisMaskBuf := make([]float64, total)
	debrisToneBuf := make([]float64, total)
	slickMaskBuf := make([]float64, total)
	soilToneBuf := make([]float64, total)

	invW := 1.0 / float64(width)
	invH := 1.0 / float64(height)
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) * invH
		gy := int(v*gridRes) % gridRes
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) * invW
			gx := int(u*gridRes) % gridRes
			idx := y*width + x

			var h, cavity, pebbleM, pebbleT, debrisM, debrisT, slickM, soilT float64
			switch opts.Style {
			case "trench":
				h, cavity, pebbleM, pebbleT, debrisM, debrisT, slickM, soilT = tmdgdEvalTrench(
					u, v, rep, wear, seed, boots, bootGrid, sticks, stickGrid, gx, gy, gridRes,
				)
			case "marsh":
				h, cavity, pebbleM, pebbleT, debrisM, debrisT, slickM, soilT = tmdgdEvalMarsh(
					u, v, rep, wear, seed, sticks, stickGrid, gx, gy, gridRes,
				)
			default: // ruts
				h, cavity, pebbleM, pebbleT, debrisM, debrisT, slickM, soilT = tmdgdEvalRuts(
					u, v, rep, wear, seed, sticks, stickGrid, gx, gy, gridRes,
				)
			}

			rawHeight[idx] = h
			cavityBuf[idx] = cavity
			pebbleMaskBuf[idx] = pebbleM
			pebbleToneBuf[idx] = pebbleT
			debrisMaskBuf[idx] = debrisM
			debrisToneBuf[idx] = debrisT
			slickMaskBuf[idx] = slickM
			soilToneBuf[idx] = soilT

			if h < minH {
				minH = h
			}
			if h > maxH {
				maxH = h
			}
		}
	}

	span := maxH - minH
	if span < 1e-6 {
		span = 1.0
	}
	invSpan := 1.0 / span

	// Water level increases with wear (rain saturation).
	waterLevel := spec.waterLevelBase + (wear-0.5)*0.22
	waterLevel = tmdgdClamp(waterLevel, 0.08, 0.58)
	if wear <= 0.01 {
		waterLevel = 0.06
	}

	var puddleCount int
	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*width + x

			hNorm := (rawHeight[idx] - minH) * invSpan
			pebbleM := pebbleMaskBuf[idx]
			pebbleT := pebbleToneBuf[idx]
			debrisM := debrisMaskBuf[idx]
			debrisT := debrisToneBuf[idx]
			slickM := slickMaskBuf[idx]
			soilT := soilToneBuf[idx]

			// Base dry-to-damp mud color.
			baseMud := tmdgdLerpRGB(spec.mudDryA, spec.mudDryB, soilT)

			// Apply optional tint while preserving natural dark/light contrast.
			if opts.HasTint {
				baseMud = tmdgdApplyTint(baseMud, opts.TintRGB)
			}

			// Standing puddle and capillary wet rim calculation.
			depth := waterLevel - hNorm
			puddle := 0.0
			wetRim := 0.0
			if depth > 0 {
				puddle = tmdgdSmoothstep(0.0, 0.035, depth)
				puddleCount++
				// Very subtle periodic wind micro-ripple on open puddles.
				ripple := (tmdgdPeriodicNoise(u, v, 12*rep, 12*rep, seed+9901) - 0.5) * 0.0022 * puddle
				finalHeight[idx] = tmdgdLerp(hNorm, waterLevel+ripple, puddle)
			} else {
				finalHeight[idx] = hNorm
				// Capillary moisture absorption band above waterline.
				capBand := 0.14 + 0.12*wear
				wetRim = 1.0 - tmdgdSmoothstep(0.0, capBand, -depth)
			}
			puddleMask[idx] = puddle

			// Combine wetness from capillary rim, slick clay slop, and style moisture.
			moisture := tmdgdClamp01(math.Max(wetRim*(0.75+0.25*wear), slickM*(0.45+0.45*wear)))
			wetMudColor := spec.mudWet
			if opts.HasTint {
				wetMudColor = tmdgdApplyTint(wetMudColor, opts.TintRGB)
			}
			col := tmdgdLerpRGB(baseMud, wetMudColor, moisture*0.78)

			// Blend pebbles (mineral stone color, slightly darkened when wet).
			if pebbleM > 0.001 {
				pCol := tmdgdLerpRGB(spec.pebbleA, spec.pebbleB, pebbleT)
				pCol = tmdgdScaleRGB(pCol, 1.0-moisture*0.28)
				col = tmdgdLerpRGB(col, pCol, pebbleM)
			}

			// Blend twigs / matted reeds.
			if debrisM > 0.001 {
				dCol := tmdgdLerpRGB(spec.debrisA, spec.debrisB, debrisT)
				dCol = tmdgdScaleRGB(dCol, 1.0-moisture*0.25)
				col = tmdgdLerpRGB(col, dCol, debrisM)
			}

			// Blend murky standing rainwater in puddles (shallow edges show mud beneath).
			if puddle > 0.001 {
				turbidity := tmdgdSmoothstep(0.0, 0.14, depth)
				puddleCol := spec.puddleWater
				if opts.HasTint {
					puddleCol = tmdgdLerpRGB(puddleCol, tmdgdScaleRGB(opts.TintRGB, 0.35), 0.35)
				}
				// Subtle muddy sediment swirl in standing water.
				swirl := tmdgdFBM(u, v, 4*rep, 4*rep, 2, seed+5519)
				puddleCol = tmdgdLerpRGB(puddleCol, tmdgdScaleRGB(wetMudColor, 0.92), swirl*0.35)
				col = tmdgdLerpRGB(col, puddleCol, puddle*(0.45+0.48*turbidity))
			}

			// Subtle cavity darkening in deep treads and boot crevices.
			col = tmdgdScaleRGB(col, 1.0-cavityBuf[idx]*0.26)
			albedoBuf[idx] = col

			// Physically plausible roughness map.
			microRough := tmdgdPeriodicNoise(u, v, 16*rep, 16*rep, seed+6133)
			dryRough := tmdgdLerp(spec.dryRoughMin, spec.dryRoughMax, microRough)
			wetRough := tmdgdLerp(spec.wetRoughMin, spec.wetRoughMax, microRough)
			rVal := tmdgdLerp(dryRough, wetRough, moisture)

			// Pebbles and twigs have distinct roughness.
			if pebbleM > 0.001 {
				pebRough := tmdgdLerp(0.76, 0.34, moisture)
				rVal = tmdgdLerp(rVal, pebRough, pebbleM)
			}
			if debrisM > 0.001 {
				debRough := tmdgdLerp(0.84, 0.44, moisture)
				rVal = tmdgdLerp(rVal, debRough, debrisM)
			}

			// Mirror-smooth rainwater surface in puddles.
			if puddle > 0.001 {
				rVal = tmdgdLerp(rVal, spec.puddleRough+(microRough-0.5)*0.02, puddle)
			}
			roughBuf[idx] = tmdgdClamp(rVal, 0.04, 0.96)
		}
	}

	// Pass 2: assemble 5 seamless PBR maps (albedo, normal, roughness, ao, height).
	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	normalImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	aoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	heightImg := image.NewNRGBA(image.Rect(0, 0, width, height))

	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(spec.normalStrength*(float64(width)/512.0), 0.85)
	gradScaleY := max(spec.normalStrength*(float64(height)/512.0), 0.85)

	var sumLuma, sumRough float64

	for y := 0; y < height; y++ {
		ym := (y - 1 + height) % height
		yp := (y + 1) % height
		ym2 := (y - 2 + height) % height
		yp2 := (y + 2) % height
		for x := 0; x < width; x++ {
			xm := (x - 1 + width) % width
			xp := (x + 1) % width
			xm2 := (x - 2 + width) % width
			xp2 := (x + 2) % width
			idx := y*width + x

			// Periodic Sobel finite differences on final height (puddles are flat).
			hTL := finalHeight[ym*width+xm]
			hT := finalHeight[ym*width+x]
			hTR := finalHeight[ym*width+xp]
			hL := finalHeight[y*width+xm]
			hC := finalHeight[idx]
			hR := finalHeight[y*width+xp]
			hBL := finalHeight[yp*width+xm]
			hB := finalHeight[yp*width+x]
			hBR := finalHeight[yp*width+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tmdgdToByte(nx*0.5 + 0.5),
				G: tmdgdToByte(ny*0.5 + 0.5),
				B: tmdgdToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Ambient occlusion from local 3x3 + 5x5 periodic neighborhood + feature cavities.
			localMean3 := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			ring5 := (finalHeight[ym2*width+x] + finalHeight[yp2*width+x] + finalHeight[y*width+xm2] + finalHeight[y*width+xp2]) * 0.25
			crevice := tmdgdClamp01((localMean3-hC)*3.8 + (ring5-hC)*1.8)
			macroOcc := tmdgdClamp01((0.55 - hC) * 0.55)
			ao := tmdgdClamp(1.0-cavityBuf[idx]*0.42-crevice*0.36-macroOcc*0.22, 0.14, 1.0)
			// Standing water slightly softens micro-crevice AO on the water plane.
			ao = tmdgdLerp(ao, math.Min(1.0, ao+0.12), puddleMask[idx]*0.5)
			aoByte := tmdgdToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tmdgdToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := roughBuf[idx]
			rByte := tmdgdToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmdgdToByte(c.r),
				G: tmdgdToByte(c.g),
				B: tmdgdToByte(c.b),
				A: 255,
			})
			sumLuma += 0.2126*tmdgdClamp01(c.r) + 0.7152*tmdgdClamp01(c.g) + 0.0722*tmdgdClamp01(c.b)
		}
	}

	invTotal := 1.0 / float64(total)
	return tmdgdMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		PuddleCoverage:   float64(puddleCount) * invTotal,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: tmdgdSeamlessEdgeDiff(albedoImg),
	}
}

// tmdgdEvalRuts synthesizes twin chevron tire ruts, displaced muddy berms, pebbles, and puddles.
func tmdgdEvalRuts(
	u, v float64,
	rep int,
	wear float64,
	seed int64,
	sticks []tmdgdStick,
	stickGrid [][]int,
	gx, gy, gridRes int,
) (h, cavity, pebbleM, pebbleT, debrisM, debrisT, slickM, soilT float64) {
	// Periodic lateral wobble along V so tire ruts meander naturally while tiling seamlessly.
	phase1 := 2.0 * math.Pi * float64(rep) * v
	phase2 := 4.0 * math.Pi * float64(rep) * v
	wobbleAmp := (0.018 + 0.014*wear) / float64(rep)
	uWobble := u + wobbleAmp*(math.Sin(phase1+tmdgdHashFloat(seed, 11)*6.283)+0.45*math.Cos(phase2+tmdgdHashFloat(seed, 17)*6.283))

	// Local coordinate within one twin-track repeat cell [0, 1).
	cellU := tmdgdFract(uWobble * float64(rep))

	// Twin wheel tracks centered at 0.27 and 0.73 within each road repeat.
	trackCenters := [2]float64{0.27, 0.73}
	halfWidth := 0.115 + 0.025*wear

	rutDepth := 0.0
	bermLift := 0.0
	treadRelief := 0.0
	rutCavity := 0.0

	for ti, tc := range trackCenters {
		du := cellU - tc
		absDU := math.Abs(du)
		normD := absDU / halfWidth

		if normD < 1.15 {
			// U-shaped rut trough.
			trough := 1.0 - tmdgdSmoothstep(0.35, 1.08, normD)
			d := trough * (0.38 + 0.22*wear)
			if d > rutDepth {
				rutDepth = d
			}
			// Chevron tire tread lugs inside the track.
			treadFreq := float64(rep) * 14.0
			vSign := 1.0
			if ti == 1 {
				vSign = -1.0
			}
			chevronPhase := (v*treadFreq + vSign*absDU*5.2) * 2.0 * math.Pi
			lug := 0.5 + 0.5*math.Sin(chevronPhase)
			lugSharp := tmdgdSmoothstep(0.32, 0.78, lug)
			// Center rib split in tire tread.
			centerGroove := tmdgdSmoothstep(0.06, 0.20, normD)
			lugMask := (1.0 - tmdgdSmoothstep(0.55, 0.98, normD)) * centerGroove
			// Heavy wear partially smears tread lugs into slop.
			smear := 1.0 - 0.35*wear
			treadRelief += (lugSharp - 0.5) * 0.085 * lugMask * smear
			rutCavity = math.Max(rutCavity, (1.0-lugSharp)*0.55*lugMask+trough*0.42)
		}

		// Displaced muddy berm ridges pushed out on both shoulders of each rut.
		bermDist := math.Abs(normD - 1.24)
		if bermDist < 0.65 {
			b := (1.0 - tmdgdSmoothstep(0.0, 0.65, bermDist)) * (0.16 + 0.12*wear)
			if b > bermLift {
				bermLift = b
			}
		}
	}

	// Domain-warped periodic mud macro + clod relief.
	wx := (tmdgdFBM(u, v, 3*rep, 3*rep, 2, seed+101) - 0.5) * 0.08
	wy := (tmdgdFBM(u, v, 3*rep, 3*rep, 2, seed+202) - 0.5) * 0.08
	macro := tmdgdFBM(u+wx, v+wy, 4*rep, 4*rep, 4, seed+303)
	clodF1, clodF2, _, _, _ := tmdgdWorley(u+wx*0.4, v+wy*0.4, 8*rep, 8*rep, seed+404)
	clods := tmdgdSmoothstep(0.05, 0.45, clodF2-clodF1) * 0.11
	micro := tmdgdFBM(u, v, 16*rep, 16*rep, 3, seed+505) * 0.055

	h = 0.52 + (macro-0.5)*0.28 + bermLift - rutDepth + treadRelief + clods*(0.65+0.5*bermLift) + micro
	cavity = tmdgdClamp01(rutCavity + (1.0-tmdgdSmoothstep(0.0, 0.22, clodF2-clodF1))*0.28)

	// Scattered pebbles concentrated on berms and road crown (fewer inside deep tire ruts).
	pF1, _, pID, _, _ := tmdgdWorley(u, v, 14*rep, 14*rep, seed+606)
	pebChance := tmdgdHashFloat(seed+707, int64(pID))
	pebThreshold := 0.24 + 0.16*wear
	if pebChance < pebThreshold && rutDepth < 0.22 {
		rad := 0.16 + 0.18*tmdgdHashFloat(seed+808, int64(pID))
		if pF1 < rad {
			pm := 1.0 - tmdgdSmoothstep(rad*0.55, rad, pF1)
			pebbleM = pm
			pebbleT = tmdgdHashFloat(seed+909, int64(pID))
			h += pm * 0.055
			// Subtle socket ring around pebble.
			cavity = math.Max(cavity, tmdgdSmoothstep(rad*0.65, rad, pF1)*(1.0-tmdgdSmoothstep(rad, rad*1.2, pF1))*0.35)
		}
	}

	// Sparse small embedded twigs.
	dM, dH, dT := tmdgdSampleSticks(u, v, sticks, stickGrid, gx, gy, gridRes)
	if dM > 0.001 && rutDepth < 0.28 {
		debrisM = dM * 0.85
		debrisT = dT
		h += dH * 0.035
	}

	// Slickness is higher inside tire ruts and lower on dry berms.
	slickM = tmdgdClamp01(rutDepth*1.7 + (1.0-macro)*0.35 + (1.0-clodF1)*0.15)
	soilT = tmdgdClamp01(macro*0.65 + micro*4.0 + bermLift*1.1)
	return
}

// tmdgdEvalTrench synthesizes churned battlefield/construction wet clay with overlapping bootprints, slop, and twigs/gravel.
func tmdgdEvalTrench(
	u, v float64,
	rep int,
	wear float64,
	seed int64,
	boots []tmdgdBootprint,
	bootGrid [][]int,
	sticks []tmdgdStick,
	stickGrid [][]int,
	gx, gy, gridRes int,
) (h, cavity, pebbleM, pebbleT, debrisM, debrisT, slickM, soilT float64) {
	// Heavy domain-warped churned clay mounds and wallows.
	wx := (tmdgdFBM(u, v, 3*rep, 3*rep, 3, seed+1101) - 0.5) * (0.14 + 0.08*wear)
	wy := (tmdgdFBM(u, v, 3*rep, 3*rep, 3, seed+1202) - 0.5) * (0.14 + 0.08*wear)
	churn := tmdgdFBM(u+wx, v+wy, 4*rep, 4*rep, 4, seed+1303)

	// Sticky clay ridges from Worley cellular lumps.
	cF1, cF2, _, _, _ := tmdgdWorley(u+wx*0.5, v+wy*0.5, 6*rep, 6*rep, seed+1404)
	clayLumps := (1.0 - tmdgdSmoothstep(0.0, 0.72, cF1)) * 0.16
	clayCreases := (1.0 - tmdgdSmoothstep(0.0, 0.20, cF2-cF1)) * 0.10
	micro := tmdgdFBM(u, v, 18*rep, 18*rep, 3, seed+1505) * 0.05

	// Evaluate overlapping bootprint stamps from 3x3 periodic spatial bins.
	bootDep, bootRim, bootCav := tmdgdSampleBootprints(u, v, boots, bootGrid, gx, gy, gridRes)

	h = 0.50 + (churn-0.5)*0.34 + clayLumps - clayCreases + bootRim - bootDep + micro
	cavity = tmdgdClamp01(bootCav + clayCreases*3.2)

	// Embedded angular gravel chips.
	gF1, _, gID, _, _ := tmdgdWorley(u, v, 18*rep, 18*rep, seed+1606)
	if tmdgdHashFloat(seed+1707, int64(gID)) < (0.20 + 0.15*wear) {
		rad := 0.14 + 0.14*tmdgdHashFloat(seed+1808, int64(gID))
		if gF1 < rad {
			gm := 1.0 - tmdgdSmoothstep(rad*0.45, rad, gF1)
			pebbleM = gm
			pebbleT = tmdgdHashFloat(seed+1909, int64(gID))
			h += gm * 0.042
		}
	}

	// Embedded broken twigs pressed into the churned clay.
	dM, dH, dT := tmdgdSampleSticks(u, v, sticks, stickGrid, gx, gy, gridRes)
	if dM > 0.001 {
		debrisM = dM
		debrisT = dT
		h += dH * 0.04
		cavity = math.Max(cavity, dM*0.25)
	}

	// Trench clay has strong wet slick glossy slop in churned hollows and footprints.
	slopNoise := tmdgdFBM(u-wx*0.4, v+wy*0.4, 5*rep, 5*rep, 3, seed+2010)
	slickM = tmdgdClamp01(0.32 + bootDep*1.8 + (1.0-churn)*0.55 + slopNoise*0.25*wear)
	soilT = tmdgdClamp01(churn*0.72 + clayLumps*1.4 + micro*3.0)
	return
}

// tmdgdEvalMarsh synthesizes dark organic riverbank/swamp silt, wet tide flats, pebble beds, and matted reeds.
func tmdgdEvalMarsh(
	u, v float64,
	rep int,
	wear float64,
	seed int64,
	sticks []tmdgdStick,
	stickGrid [][]int,
	gx, gy, gridRes int,
) (h, cavity, pebbleM, pebbleT, debrisM, debrisT, slickM, soilT float64) {
	// Broad sinuous riverbank channels and gentle silt tide flats.
	wx := (tmdgdFBM(u, v, 2*rep, 2*rep, 3, seed+3101) - 0.5) * 0.22
	wy := (tmdgdFBM(u, v, 2*rep, 2*rep, 3, seed+3202) - 0.5) * 0.22
	banks := tmdgdFBM(u+wx, v+wy, 2*rep, 2*rep, 4, seed+3303)

	// Sinuous drainage rivulet carving across the flats.
	rivWave := math.Abs(math.Sin((u*float64(rep)+wx*1.6)*math.Pi*2.0) + 0.45*math.Cos((v*float64(rep)+wy*1.4)*math.Pi*2.0))
	rivulet := (1.0 - tmdgdSmoothstep(0.0, 0.52, rivWave)) * (0.20 + 0.10*wear)

	// Fine ripples and silt sediment bars.
	siltRipple := math.Sin((v*float64(rep)*10.0+wx*5.0)*2.0*math.Pi) * 0.014
	fineSilt := tmdgdFBM(u, v, 14*rep, 14*rep, 3, seed+3404) * 0.045

	h = 0.46 + (banks-0.5)*0.40 - rivulet + siltRipple*(1.0-banks) + fineSilt
	cavity = tmdgdClamp01(rivulet*1.6 + (1.0-banks)*0.25)

	// Water-worn river pebble beds clustered along mid-elevation bank margins.
	bankMask := tmdgdSmoothstep(0.36, 0.54, banks) * (1.0 - tmdgdSmoothstep(0.68, 0.88, banks))
	pF1, _, pID, _, _ := tmdgdWorley(u+wx*0.15, v+wy*0.15, 16*rep, 16*rep, seed+3505)
	if bankMask > 0.08 && tmdgdHashFloat(seed+3606, int64(pID)) < (0.35+0.25*bankMask) {
		rad := 0.18 + 0.20*tmdgdHashFloat(seed+3707, int64(pID))
		if pF1 < rad {
			pm := (1.0 - tmdgdSmoothstep(rad*0.50, rad, pF1)) * tmdgdSmoothstep(0.08, 0.45, bankMask)
			pebbleM = pm
			pebbleT = tmdgdHashFloat(seed+3808, int64(pID))
			h += pm * 0.048
			cavity = math.Max(cavity, pm*0.18)
		}
	}

	// Matted reed and grass stalks pressed into damp silt banks.
	dM, dH, dT := tmdgdSampleSticks(u, v, sticks, stickGrid, gx, gy, gridRes)
	if dM > 0.001 {
		reedWeight := tmdgdSmoothstep(0.28, 0.56, banks)
		debrisM = dM * (0.35 + 0.65*reedWeight)
		debrisT = dT
		h += dH * 0.028 * (0.4 + 0.6*reedWeight)
	}

	// Strong wet-vs-damp roughness variation between glossy tide flats and damp humus banks.
	tideFlat := 1.0 - tmdgdSmoothstep(0.35, 0.64, banks)
	slickM = tmdgdClamp01(tideFlat*0.92 + rivulet*2.2 + wear*0.15)
	soilT = tmdgdClamp01(banks*0.75 + fineSilt*4.0)
	return
}

func tmdgdGenerateBootprints(rep int, wear float64, seed int64) []tmdgdBootprint {
	count := (8 + int(math.Round(wear*14.0))) * rep
	if count > 48 {
		count = 48
	}
	rng := tmdgdSeedState(seed ^ 0x51a7f319)
	boots := make([]tmdgdBootprint, 0, count)
	scale := 1.0 / math.Sqrt(float64(rep))
	for i := 0; i < count; i++ {
		u := tmdgdRand(&rng)
		v := tmdgdRand(&rng)
		angle := tmdgdRand(&rng) * 2.0 * math.Pi
		length := (0.068 + 0.026*tmdgdRand(&rng)) * scale
		width := length * (0.40 + 0.08*tmdgdRand(&rng))
		depth := (0.16 + 0.14*tmdgdRand(&rng)) * (0.65 + 0.55*wear)
		lugN := 5.0 + math.Floor(tmdgdRand(&rng)*3.0)
		boots = append(boots, tmdgdBootprint{
			u:      u,
			v:      v,
			cosA:   math.Cos(angle),
			sinA:   math.Sin(angle),
			length: length,
			width:  width,
			depth:  depth,
			lugN:   lugN,
		})
	}
	return boots
}

func tmdgdBinBootprints(boots []tmdgdBootprint, gridRes int) [][]int {
	grid := make([][]int, gridRes*gridRes)
	for i, b := range boots {
		gx := int(b.u*float64(gridRes)) % gridRes
		gy := int(b.v*float64(gridRes)) % gridRes
		if gx < 0 {
			gx += gridRes
		}
		if gy < 0 {
			gy += gridRes
		}
		grid[gy*gridRes+gx] = append(grid[gy*gridRes+gx], i)
	}
	return grid
}

func tmdgdSampleBootprints(u, v float64, boots []tmdgdBootprint, grid [][]int, gx, gy, gridRes int) (dep, rim, cav float64) {
	for oy := -1; oy <= 1; oy++ {
		ny := (gy + oy + gridRes) % gridRes
		for ox := -1; ox <= 1; ox++ {
			nx := (gx + ox + gridRes) % gridRes
			for _, bi := range grid[ny*gridRes+nx] {
				b := boots[bi]
				du := tmdgdWrapDelta(u - b.u)
				dv := tmdgdWrapDelta(v - b.v)
				// Quick bounding box rejection.
				maxR := b.length * 1.45
				if math.Abs(du) > maxR || math.Abs(dv) > maxR {
					continue
				}
				// Rotate into bootprint local space (lx along length, ly across width).
				lx := du*b.cosA + dv*b.sinA
				ly := -du*b.sinA + dv*b.cosA

				nxL := lx / b.length
				// Slight waist taper between forefoot and heel.
				waist := 1.0 - 0.24*math.Exp(-((nxL+0.12)*(nxL+0.12))/0.06)
				nyL := ly / (b.width * waist)
				r := math.Sqrt(nxL*nxL + nyL*nyL)
				if r > 1.38 {
					continue
				}

				if r < 1.02 {
					inside := 1.0 - tmdgdSmoothstep(0.76, 1.02, r)
					// Transverse boot tread lugs + arch gap.
					arch := 1.0 - 0.55*math.Exp(-((nxL+0.14)*(nxL+0.14))/0.025)
					lug := 0.5 + 0.5*math.Sin(nxL*b.lugN*math.Pi*2.0)
					d := inside * b.depth * arch * (0.72 + 0.28*lug)
					if d > dep {
						dep = d
					}
					c := inside * (0.45 + 0.35*(1.0-lug))
					if c > cav {
						cav = c
					}
				}
				// Squeezed mud rim displaced around boot edge.
				if r > 0.85 && r < 1.38 {
					rimDist := math.Abs(r - 1.08)
					rm := (1.0 - tmdgdSmoothstep(0.0, 0.30, rimDist)) * b.depth * 0.42
					if rm > rim {
						rim = rm
					}
				}
			}
		}
	}
	return dep, rim, cav
}

func tmdgdGenerateSticks(rep int, wear float64, seed int64, isReed bool) []tmdgdStick {
	baseCount := 14
	if isReed {
		baseCount = 34
	}
	count := int(math.Round(float64(baseCount) * (0.55 + 0.65*wear) * math.Sqrt(float64(rep))))
	if count > 72 {
		count = 72
	}
	rng := tmdgdSeedState(seed ^ 0x2c9d71b3)
	sticks := make([]tmdgdStick, 0, count)
	scale := 1.0 / math.Sqrt(float64(rep))
	baseFlowAngle := tmdgdRand(&rng) * math.Pi

	for i := 0; i < count; i++ {
		u := tmdgdRand(&rng)
		v := tmdgdRand(&rng)
		var angle, halfLen, radius, bend float64
		if isReed {
			// Matted reeds share a loose flow alignment with natural scatter.
			angle = baseFlowAngle + (tmdgdRand(&rng)-0.5)*1.45
			halfLen = (0.045 + 0.055*tmdgdRand(&rng)) * scale
			radius = (0.0028 + 0.0022*tmdgdRand(&rng)) * scale
			bend = (tmdgdRand(&rng) - 0.5) * 0.018 * scale
		} else {
			angle = tmdgdRand(&rng) * 2.0 * math.Pi
			halfLen = (0.022 + 0.028*tmdgdRand(&rng)) * scale
			radius = (0.0032 + 0.0028*tmdgdRand(&rng)) * scale
			bend = (tmdgdRand(&rng) - 0.5) * 0.008 * scale
		}
		sticks = append(sticks, tmdgdStick{
			u:       u,
			v:       v,
			cosA:    math.Cos(angle),
			sinA:    math.Sin(angle),
			halfLen: halfLen,
			radius:  radius,
			bend:    bend,
			tone:    tmdgdRand(&rng),
			isReed:  isReed,
		})
	}
	return sticks
}

func tmdgdBinSticks(sticks []tmdgdStick, gridRes int) [][]int {
	grid := make([][]int, gridRes*gridRes)
	for i, s := range sticks {
		gx := int(s.u*float64(gridRes)) % gridRes
		gy := int(s.v*float64(gridRes)) % gridRes
		if gx < 0 {
			gx += gridRes
		}
		if gy < 0 {
			gy += gridRes
		}
		grid[gy*gridRes+gx] = append(grid[gy*gridRes+gx], i)
	}
	return grid
}

func tmdgdSampleSticks(u, v float64, sticks []tmdgdStick, grid [][]int, gx, gy, gridRes int) (mask, height, tone float64) {
	for oy := -1; oy <= 1; oy++ {
		ny := (gy + oy + gridRes) % gridRes
		for ox := -1; ox <= 1; ox++ {
			nx := (gx + ox + gridRes) % gridRes
			for _, si := range grid[ny*gridRes+nx] {
				s := sticks[si]
				du := tmdgdWrapDelta(u - s.u)
				dv := tmdgdWrapDelta(v - s.v)
				maxR := s.halfLen + s.radius*3.0 + math.Abs(s.bend)
				if math.Abs(du) > maxR || math.Abs(dv) > maxR {
					continue
				}
				lx := du*s.cosA + dv*s.sinA
				ly := -du*s.sinA + dv*s.cosA
				if math.Abs(lx) > s.halfLen+s.radius {
					continue
				}
				t := lx / s.halfLen
				// Slight parabolic curve along stalk/twig.
				curveY := s.bend * (1.0 - t*t)
				dy := math.Abs(ly - curveY)
				endTaper := 1.0 - 0.35*t*t
				effR := s.radius * endTaper
				if dy < effR*1.4 {
					endMask := 1.0 - tmdgdSmoothstep(s.halfLen*0.85, s.halfLen, math.Abs(lx))
					m := (1.0 - tmdgdSmoothstep(effR*0.45, effR*1.35, dy)) * endMask
					if m > mask {
						mask = m
						// Rounded cylindrical cross-section height.
						normY := tmdgdClamp01(dy / (effR * 1.35))
						height = math.Sqrt(math.Max(0, 1.0-normY*normY)) * endMask
						tone = s.tone
					}
				}
			}
		}
	}
	return mask, height, tone
}

func tmdgdWrapDelta(d float64) float64 {
	if d > 0.5 {
		return d - 1.0
	}
	if d < -0.5 {
		return d + 1.0
	}
	return d
}

func tmdgdSeedState(seed int64) uint64 {
	s := uint64(seed) + 0x9e3779b97f4a7c15
	return tmdgdSplitMix64(s)
}

func tmdgdSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tmdgdRand(state *uint64) float64 {
	*state = tmdgdSplitMix64(*state)
	return float64(*state>>11) * (1.0 / (1 << 53))
}

func tmdgdHash2D(ix, iy int, seed int64) uint64 {
	h := uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	return tmdgdSplitMix64(h)
}

func tmdgdHashFloat(seed, k int64) float64 {
	h := tmdgdSplitMix64(uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(k)*0xbf58476d1ce4e5b9)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmdgdMod(v, p int) int {
	m := v % p
	if m < 0 {
		m += p
	}
	return m
}

func tmdgdQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tmdgdPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := tmdgdFract(u) * float64(px)
	fy := tmdgdFract(v) * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := tmdgdQuintic(fx - float64(ix))
	ty := tmdgdQuintic(fy - float64(iy))

	x0 := tmdgdMod(ix, px)
	x1 := tmdgdMod(ix+1, px)
	y0 := tmdgdMod(iy, py)
	y1 := tmdgdMod(iy+1, py)

	v00 := float64(tmdgdHash2D(x0, y0, seed)>>11) * (1.0 / (1 << 53))
	v10 := float64(tmdgdHash2D(x1, y0, seed)>>11) * (1.0 / (1 << 53))
	v01 := float64(tmdgdHash2D(x0, y1, seed)>>11) * (1.0 / (1 << 53))
	v11 := float64(tmdgdHash2D(x1, y1, seed)>>11) * (1.0 / (1 << 53))

	a := v00 + (v10-v00)*tx
	b := v01 + (v11-v01)*tx
	return a + (b-a)*ty
}

func tmdgdFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	curX := px
	curY := py
	for o := 0; o < octaves; o++ {
		sum += amp * tmdgdPeriodicNoise(u, v, curX, curY, seed+int64(o)*131)
		norm += amp
		amp *= 0.5
		curX *= 2
		curY *= 2
	}
	if norm <= 0 {
		return 0.5
	}
	return sum / norm
}

func tmdgdWorley(u, v float64, px, py int, seed int64) (f1, f2 float64, cellID uint64, dxOut, dyOut float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := tmdgdFract(u) * float64(px)
	fy := tmdgdFract(v) * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := tmdgdMod(ix+ox, px)
			cy := tmdgdMod(iy+oy, py)
			h1 := tmdgdHash2D(cx, cy, seed)
			h2 := tmdgdHash2D(cx, cy, seed+7919)
			jx := float64(h1>>11) * (1.0 / (1 << 53))
			jy := float64(h2>>11) * (1.0 / (1 << 53))
			pxPos := float64(ix+ox) + jx
			pyPos := float64(iy+oy) + jy
			dx := pxPos - fx
			dy := pyPos - fy
			d := math.Sqrt(dx*dx + dy*dy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellID = h1
				dxOut = dx
				dyOut = dy
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellID, dxOut, dyOut
}

func tmdgdApplyTint(base, tint tmdgdRGB) tmdgdRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	if tintLuma < 0.02 {
		tintLuma = 0.02
	}
	scale := baseLuma / tintLuma
	recolored := tmdgdRGB{
		r: tmdgdClamp01(tint.r * scale),
		g: tmdgdClamp01(tint.g * scale),
		b: tmdgdClamp01(tint.b * scale),
	}
	return tmdgdLerpRGB(base, recolored, 0.72)
}

func tmdgdSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		i0 := img.PixOffset(b.Min.X, b.Min.Y+y)
		i1 := img.PixOffset(b.Max.X-1, b.Min.Y+y)
		sum += math.Abs(float64(img.Pix[i0])-float64(img.Pix[i1])) / 255.0
		sum += math.Abs(float64(img.Pix[i0+1])-float64(img.Pix[i1+1])) / 255.0
		sum += math.Abs(float64(img.Pix[i0+2])-float64(img.Pix[i1+2])) / 255.0
		count += 3
	}
	for x := 0; x < w; x++ {
		i0 := img.PixOffset(b.Min.X+x, b.Min.Y)
		i1 := img.PixOffset(b.Min.X+x, b.Max.Y-1)
		sum += math.Abs(float64(img.Pix[i0])-float64(img.Pix[i1])) / 255.0
		sum += math.Abs(float64(img.Pix[i0+1])-float64(img.Pix[i1+1])) / 255.0
		sum += math.Abs(float64(img.Pix[i0+2])-float64(img.Pix[i1+2])) / 255.0
		count += 3
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tmdgdWritePNG(path string, img image.Image) error {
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
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tmdgdFract(x float64) float64 {
	return x - math.Floor(x)
}

func tmdgdClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmdgdClamp01(v float64) float64 {
	return tmdgdClamp(v, 0, 1)
}

func tmdgdLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmdgdSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmdgdClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmdgdLerpRGB(a, b tmdgdRGB, t float64) tmdgdRGB {
	return tmdgdRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tmdgdScaleRGB(c tmdgdRGB, s float64) tmdgdRGB {
	return tmdgdRGB{
		r: tmdgdClamp01(c.r * s),
		g: tmdgdClamp01(c.g * s),
		b: tmdgdClamp01(c.b * s),
	}
}

func tmdgdToByte(v float64) uint8 {
	v = tmdgdClamp01(v)
	return uint8(math.Round(v * 255.0))
}
