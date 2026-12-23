package texsa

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
	tsndnDefaultStyle  = "sahara"
	tsndnDefaultSize   = 512
	tsndnMinSize       = 16
	tsndnMaxSize       = 4096
	tsndnDefaultRepeat = 6
	tsndnMinRepeat     = 2
	tsndnMaxRepeat     = 32
	tsndnDefaultWear   = 0.35
	tsndnDefaultSeed   = int64(42)
)

var tsndnStyles = []string{"sahara", "beach", "mars"}

var TexsandduneCommand = &clikit.Command{
	Name:    "texsanddune",
	Summary: "Synthesize seamless procedural wind-rippled desert sand dunes, wet beach tide ripples, and Martian red dune PBR textures",
	Define:  tsndnDefine,
}

type tsndnResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsndnOptions struct {
	Size    int
	Style   string
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tsndnRGB
	Wear    float64
	Seed    int64
}

type tsndnMaps struct {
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

type tsndnRGB struct {
	r, g, b float64
}

type tsndnOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tsndnStyleSpec struct {
	name           string
	crestColor     tsndnRGB
	midColor       tsndnRGB
	troughColor    tsndnRGB
	accentColor    tsndnRGB
	defaultWear    float64
	rippleSkew     float64
	warpAmp        float64
	normalStrength float64
	baseRoughness  float64
	troughRough    float64
}

func tsndnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		size      int
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tsndnDefaultStyle, "sand terrain `style` ("+strings.Join(tsndnStyles, ", ")+")")
	fs.IntVar(&size, "size", tsndnDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tsndnMinSize, tsndnMaxSize))
	fs.IntVar(&repeat, "repeat", tsndnDefaultRepeat, fmt.Sprintf("primary ripple wave `repeats` per tile (%d..%d)", tsndnMinRepeat, tsndnMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint blended over the style palette")
	fs.Float64Var(&wear, "wear", tsndnDefaultWear, "surface erosion, trough debris, or water-film `intensity` (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tsndnDefaultSeed, "deterministic integer `seed` for dune ripples and grain variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex sanddune takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex sanddune requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		spec, ok := tsndnLookupStyle(style)
		if !ok {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tsndnStyles, ", "), style)
		}

		if size < tsndnMinSize || size > tsndnMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tsndnMinSize, tsndnMaxSize, size)
		}
		if repeat < tsndnMinRepeat || repeat > tsndnMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tsndnMinRepeat, tsndnMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		var tintRGB tsndnRGB
		hasTint := false
		tint = strings.TrimSpace(tint)
		if tint != "" {
			parsed, norm, err := tsndnParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tint = norm
			tintRGB = parsed
			hasTint = true
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		if !wearExplicit {
			wear = spec.defaultWear
		}

		opts := tsndnOptions{
			Size:    size,
			Style:   spec.name,
			Repeat:  repeat,
			Tint:    tint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tsndnSynthesize(opts)
		paths := tsndnResolvePaths(outPrefix)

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
			if err := tsndnWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tsndnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texsanddune"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Size:             opts.Size,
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
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsndnLookupStyle(name string) (tsndnStyleSpec, bool) {
	switch name {
	case "sahara":
		return tsndnStyleSpec{
			name:           "sahara",
			crestColor:     tsndnRGB{0.89, 0.76, 0.51},
			midColor:       tsndnRGB{0.78, 0.61, 0.36},
			troughColor:    tsndnRGB{0.60, 0.44, 0.24},
			accentColor:    tsndnRGB{0.98, 0.94, 0.84}, // quartz sparkle
			defaultWear:    0.35,
			rippleSkew:     0.42,
			warpAmp:        0.55,
			normalStrength: 2.35,
			baseRoughness:  0.80,
			troughRough:    0.90,
		}, true
	case "beach":
		return tsndnStyleSpec{
			name:           "beach",
			crestColor:     tsndnRGB{0.80, 0.74, 0.62},
			midColor:       tsndnRGB{0.66, 0.58, 0.46},
			troughColor:    tsndnRGB{0.39, 0.33, 0.25}, // saturated wet sand
			accentColor:    tsndnRGB{0.93, 0.89, 0.82}, // tiny shell specks
			defaultWear:    0.50,
			rippleSkew:     0.12,
			warpAmp:        0.40,
			normalStrength: 1.75,
			baseRoughness:  0.66,
			troughRough:    0.12, // glossy water film in wave troughs
		}, true
	case "mars":
		return tsndnStyleSpec{
			name:           "mars",
			crestColor:     tsndnRGB{0.78, 0.36, 0.21},
			midColor:       tsndnRGB{0.61, 0.25, 0.14},
			troughColor:    tsndnRGB{0.42, 0.17, 0.10},
			accentColor:    tsndnRGB{0.25, 0.16, 0.14}, // dark basaltic pebble lag
			defaultWear:    0.45,
			rippleSkew:     0.32,
			warpAmp:        0.48,
			normalStrength: 2.55,
			baseRoughness:  0.90,
			troughRough:    0.64, // wind-polished trough pebbles
		}, true
	default:
		return tsndnStyleSpec{}, false
	}
}

func tsndnParseHexColor(raw string) (tsndnRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tsndnRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tsndnRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tsndnRGB{r, g, b}, "#" + strings.ToLower(s), nil
}

func tsndnResolvePaths(outPrefix string) tsndnOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tsndnOutputPaths{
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
	return tsndnOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tsndnSynthesize(opts tsndnOptions) tsndnMaps {
	spec, _ := tsndnLookupStyle(opts.Style)
	n := opts.Size
	total := n * n

	heights := make([]float64, total)
	albedoBuf := make([]tsndnRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	rep := opts.Repeat
	warpPeriodX := rep / 2
	if warpPeriodX < 2 {
		warpPeriodX = 2
	}
	warpPeriodY := rep / 2
	if warpPeriodY < 2 {
		warpPeriodY = 2
	}

	grainPeriod := rep * 10
	if grainPeriod < 32 {
		grainPeriod = 32
	}
	if grainPeriod > 192 {
		grainPeriod = 192
	}

	pebblePeriod := rep * 3
	if pebblePeriod < 10 {
		pebblePeriod = 10
	}
	if pebblePeriod > 64 {
		pebblePeriod = 64
	}

	seedBase := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95
	wear := tsndnClamp01(opts.Wear)

	for y := 0; y < n; y++ {
		v := float64(y) / float64(n)
		for x := 0; x < n; x++ {
			u := float64(x) / float64(n)
			idx := y*n + x

			// Broad dune undulation and organic meandering phase warp (strictly periodic).
			macroDune := tsndnPeriodicFBM(u, v, 2, 2, 3, seedBase^0x11)
			meander := tsndnPeriodicFBM(u, v, warpPeriodX, warpPeriodY, 3, seedBase^0x23) - 0.5
			crossDrift := tsndnPeriodicFBM(u, v, warpPeriodX*2, warpPeriodY, 2, seedBase^0x37) - 0.5

			// Bifurcation modulation varies local ripple amplitude and adds subtle Y-junction harmonics.
			bifurcMask := tsndnPeriodicFBM(u, v, warpPeriodX, warpPeriodY, 2, seedBase^0x49)
			phase := float64(rep)*v + meander*spec.warpAmp*(1.0+0.35*wear) + crossDrift*0.18
			primaryWave, leeSlope := tsndnAsymmetricWave(phase, spec.rippleSkew)

			// Secondary harmonic ripple creates subtle wind-sorted sub-ridges and bifurcations.
			secPhase := float64(rep*2)*v + meander*spec.warpAmp*1.4 + 0.35*math.Sin(2*math.Pi*float64(warpPeriodX)*u)
			secWave, _ := tsndnAsymmetricWave(secPhase, spec.rippleSkew*0.7)
			secWeight := 0.14 * tsndnSmoothstep(0.35, 0.78, bifurcMask)

			ripple := tsndnClamp01(primaryWave*(1.0-secWeight) + secWave*secWeight)

			// Fine sand grain texture (periodic multi-octave value noise + directional wind streak).
			grainFine := tsndnPeriodicFBM(u, v, grainPeriod, grainPeriod, 3, seedBase^0x61)
			windStreak := tsndnPeriodicFBM(u, v, rep, rep*4, 2, seedBase^0x73)

			var h float64
			var col tsndnRGB
			var rough float64
			var cavity float64

			switch spec.name {
			case "sahara":
				// Sharp aeolian crest with subtle wind-scoured striations and quartz micro-glints.
				crestHighlight := math.Pow(ripple, 1.55)
				troughMask := tsndnSmoothstep(0.45, 0.04, ripple)

				h = 0.12 + 0.62*ripple + 0.14*macroDune + 0.06*(grainFine-0.5) + 0.04*(windStreak-0.5)*wear
				// Sharpen slip-face edge slightly.
				h += 0.035 * leeSlope * ripple

				// Blend trough -> mid -> crest warm golden desert sand.
				col = tsndnMixRGB(spec.troughColor, spec.midColor, tsndnSmoothstep(0.05, 0.55, ripple))
				col = tsndnMixRGB(col, spec.crestColor, tsndnSmoothstep(0.48, 0.96, crestHighlight))

				// Wind-sorted darker heavy mineral bands settle in ripple troughs.
				mineralBand := troughMask * (0.20 + 0.35*wear) * tsndnSmoothstep(0.35, 0.85, windStreak)
				col = tsndnMixRGB(col, tsndnRGB{0.44, 0.30, 0.16}, mineralBand*0.55)

				// Subtle tonal macro variation across the dune field.
				col = tsndnScaleRGB(col, 0.94+0.12*macroDune+0.08*(grainFine-0.5))

				// Fine quartz sparkle glints on sunlit windward flanks and crests.
				f1, _, cellHash := tsndnPeriodicWorley(u, v, grainPeriod, grainPeriod, seedBase^0x89)
				sparkleChance := tsndnHashToUnit(cellHash ^ 0x55aa)
				sparkle := 0.0
				if sparkleChance > 0.86-0.08*wear {
					sparkle = tsndnSmoothstep(0.24, 0.03, f1) * (0.45 + 0.55*ripple)
				}
				col = tsndnMixRGB(col, spec.accentColor, sparkle*0.65)

				rough = tsndnLerp(spec.troughRough, spec.baseRoughness, tsndnSmoothstep(0.1, 0.9, ripple))
				rough += (grainFine - 0.5) * 0.08
				rough -= sparkle * 0.38
				cavity = troughMask*0.68 + leeSlope*0.24

			case "beach":
				// Rounded tide-washed sand ripples with glossy water films pooling in wave troughs.
				roundedRipple := tsndnSmoothstep(0.02, 0.98, ripple)
				waterLevel := 0.14 + 0.44*wear + 0.08*(macroDune-0.5)
				wetDepth := tsndnSmoothstep(waterLevel+0.14, waterLevel-0.06, roundedRipple)
				dampHalo := tsndnSmoothstep(waterLevel+0.28, waterLevel-0.02, roundedRipple)

				// Water surface flattens the very bottom of flooded troughs.
				sandH := 0.14 + 0.58*roundedRipple + 0.12*macroDune + 0.05*(grainFine-0.5)
				poolFloor := 0.14 + 0.58*waterLevel + 0.12*macroDune
				h = tsndnLerp(sandH, poolFloor, wetDepth*0.72)

				// Dry/damp crest to darkened water-saturated wet sand in troughs.
				col = tsndnMixRGB(spec.midColor, spec.crestColor, tsndnSmoothstep(0.45, 0.95, roundedRipple))
				col = tsndnMixRGB(col, spec.troughColor, dampHalo*0.88)
				// Cool sky-reflection sheen hint on pooled water film.
				col = tsndnMixRGB(col, tsndnRGB{0.34, 0.36, 0.38}, wetDepth*0.20)
				col = tsndnScaleRGB(col, 0.95+0.10*macroDune+0.07*(grainFine-0.5))

				// Tiny scattered shell specks resting along trough edges and damp flanks.
				f1, _, cellHash := tsndnPeriodicWorley(u, v, pebblePeriod*2, pebblePeriod*2, seedBase^0x9b)
				shellRoll := tsndnHashToUnit(cellHash ^ 0x1337)
				shellMask := 0.0
				if shellRoll > 0.78-0.12*wear {
					rad := 0.14 + 0.14*tsndnHashToUnit(cellHash^0x7777)
					shellMask = tsndnSmoothstep(rad, rad*0.25, f1) * (1.0 - wetDepth*0.55)
				}
				if shellMask > 0.01 {
					shellTint := spec.accentColor
					if tsndnHashToUnit(cellHash^0x9999) > 0.65 {
						shellTint = tsndnRGB{0.89, 0.79, 0.75} // subtle pink shell fragment
					}
					col = tsndnMixRGB(col, shellTint, shellMask*0.85)
					h += shellMask * 0.035
				}

				// Glossy low-roughness water film in troughs vs matte damp/dry crests.
				rough = tsndnLerp(spec.baseRoughness, 0.36, dampHalo)
				rough = tsndnLerp(rough, spec.troughRough, wetDepth)
				rough += (grainFine - 0.5) * 0.06 * (1.0 - wetDepth*0.85)
				rough = tsndnLerp(rough, 0.42, shellMask*0.6)

				cavity = tsndnSmoothstep(0.55, 0.05, roundedRipple) * (0.48 - 0.22*wetDepth)

			default: // mars
				// Wind-scoured iron-oxide sand waves with coarse basaltic pebble lag deposits in troughs.
				troughMask := tsndnSmoothstep(0.48, 0.06, ripple)
				scour := (windStreak - 0.5) * (0.08 + 0.10*wear)

				// Coarse pebble lag settled into ripple troughs.
				f1, f2, cellHash := tsndnPeriodicWorley(u, v, pebblePeriod, pebblePeriod, seedBase^0xab)
				pebRoll := tsndnHashToUnit(cellHash ^ 0x4242)
				pebbleMask := 0.0
				pebbleDome := 0.0
				if pebRoll > 0.52-0.28*wear {
					pebRad := 0.22 + 0.20*tsndnHashToUnit(cellHash^0x3141)
					edge := tsndnSmoothstep(pebRad, pebRad*0.35, f1)
					// Slight angularity from Worley edge distance.
					facet := tsndnClamp01((f2 - f1) * 2.2)
					pebbleMask = edge * troughMask * (0.55 + 0.45*facet)
					pebbleDome = math.Sqrt(tsndnClamp01(1.0-(f1/pebRad)*(f1/pebRad))) * pebbleMask
				}

				h = 0.10 + 0.58*ripple + 0.14*macroDune + scour + 0.06*(grainFine-0.5)
				h += pebbleDome * (0.14 + 0.08*wear)

				// Dusty iron-oxide crimson-rust crests to deeper rust troughs.
				col = tsndnMixRGB(spec.troughColor, spec.midColor, tsndnSmoothstep(0.08, 0.55, ripple))
				col = tsndnMixRGB(col, spec.crestColor, tsndnSmoothstep(0.46, 0.94, ripple))
				// Fine pale ochre dust accumulation on windward crests.
				dustMask := tsndnSmoothstep(0.55, 0.95, ripple) * tsndnSmoothstep(0.35, 0.85, macroDune)
				col = tsndnMixRGB(col, tsndnRGB{0.85, 0.48, 0.30}, dustMask*0.32)
				col = tsndnScaleRGB(col, 0.92+0.14*macroDune+0.09*(grainFine-0.5))

				// Dark basaltic/hematite pebbles settled in troughs with slight per-stone tone variation.
				if pebbleMask > 0.01 {
					stoneVar := 0.82 + 0.36*tsndnHashToUnit(cellHash^0xbeef)
					pebCol := tsndnScaleRGB(spec.accentColor, stoneVar)
					// Light rust dusting on top of pebbles.
					pebCol = tsndnMixRGB(pebCol, spec.midColor, 0.18*(1.0-wear))
					col = tsndnMixRGB(col, pebCol, tsndnClamp01(pebbleMask*1.15))
				}

				// Dusty high-roughness crests, wind-polished lower-roughness basalt pebbles in troughs.
				rough = tsndnLerp(0.84, spec.baseRoughness, tsndnSmoothstep(0.15, 0.90, ripple))
				rough += (grainFine - 0.5) * 0.07
				rough = tsndnLerp(rough, spec.troughRough, tsndnClamp01(pebbleMask*1.1))

				cavity = troughMask*0.64 + leeSlope*0.20 + pebbleMask*(1.0-pebbleDome)*0.35
			}

			if opts.HasTint {
				col = tsndnApplyTint(col, opts.TintRGB)
			}

			heights[idx] = tsndnClamp01(h)
			albedoBuf[idx] = tsndnRGB{
				r: tsndnClamp01(col.r),
				g: tsndnClamp01(col.g),
				b: tsndnClamp01(col.b),
			}
			roughBuf[idx] = tsndnClamp01(rough)
			cavityBuf[idx] = tsndnClamp01(cavity)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	aoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	heightImg := image.NewNRGBA(image.Rect(0, 0, n, n))

	gradScale := spec.normalStrength * (float64(n) / 512.0)
	if gradScale < 0.85 {
		gradScale = 0.85
	}

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			// Periodic 3x3 Sobel finite differences for strictly seamless tangent-space normals.
			hTL := heights[ym*n+xm]
			hT := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hL := heights[y*n+xm]
			hC := heights[idx]
			hR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hB := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScale
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScale

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tsndnToByte(nx*0.5 + 0.5),
				G: tsndnToByte(ny*0.5 + 0.5),
				B: tsndnToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Ambient occlusion combines ripple trough cavity with local wrapped height depression.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tsndnClamp01((localMean - hC) * 3.0)
			aoVal := tsndnClamp01(1.0 - cavityBuf[idx]*0.42 - crevice*0.26)
			aoByte := tsndnToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += aoVal

			hByte := tsndnToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := roughBuf[idx]
			rByte := tsndnToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tsndnToByte(c.r),
				G: tsndnToByte(c.g),
				B: tsndnToByte(c.b),
				A: 255,
			})
			sumLuma += 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tsndnSeamlessEdgeDiff(albedoImg)

	return tsndnMaps{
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

// tsndnAsymmetricWave evaluates a smooth, strictly 1-periodic asymmetric sand ripple profile
// in [0, 1] along with a leeward slip-face steepness factor in [0, 1].
func tsndnAsymmetricWave(phase, skew float64) (height float64, leeSlope float64) {
	p := phase - math.Floor(phase)
	theta := 2.0 * math.Pi * p
	// Harmonic skewing produces a gentle windward stoss slope and a steeper leeward slip face.
	w := math.Sin(theta) + skew*0.42*math.Sin(2.0*theta-0.35) + skew*0.16*math.Sin(3.0*theta-0.70)
	norm := 1.0 + skew*0.58
	h := tsndnClamp01(0.5 + 0.5*(w/norm))

	// Derivative sign identifies the steep leeward face (falling side of the wave).
	dw := math.Cos(theta) + skew*0.84*math.Cos(2.0*theta-0.35) + skew*0.48*math.Cos(3.0*theta-0.70)
	lee := tsndnClamp01(-dw / (1.0 + skew*1.1))
	return h, lee
}

func tsndnPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 1.0
	px, py := periodX, periodY
	for i := 0; i < octaves; i++ {
		sum += amp * tsndnPeriodicValueNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tsndnPeriodicValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	gx := u * float64(periodX)
	gy := v * float64(periodY)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	ux := tsndnFade(fx)
	uy := tsndnFade(fy)

	x0 := tsndnMod(ix, periodX)
	x1 := tsndnMod(ix+1, periodX)
	y0 := tsndnMod(iy, periodY)
	y1 := tsndnMod(iy+1, periodY)

	v00 := tsndnHash2DUnit(x0, y0, seed)
	v10 := tsndnHash2DUnit(x1, y0, seed)
	v01 := tsndnHash2DUnit(x0, y1, seed)
	v11 := tsndnHash2DUnit(x1, y1, seed)

	nx0 := tsndnLerp(v00, v10, ux)
	nx1 := tsndnLerp(v01, v11, ux)
	return tsndnLerp(nx0, nx1, uy)
}

func tsndnPeriodicWorley(u, v float64, periodX, periodY int, seed uint64) (f1, f2 float64, nearestHash uint64) {
	gx := u * float64(periodX)
	gy := v * float64(periodY)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		cy := tsndnMod(iy+dy, periodY)
		for dx := -1; dx <= 1; dx++ {
			cx := tsndnMod(ix+dx, periodX)
			h := tsndnHash2D(cx, cy, seed)
			ox := tsndnHashToUnit(h ^ 0x1a2b3c4d)
			oy := tsndnHashToUnit(h ^ 0x5e6f7a8b)
			px := float64(dx) + ox - fx
			py := float64(dy) + oy - fy
			d := math.Hypot(px, py)
			if d < f1 {
				f2 = f1
				f1 = d
				nearestHash = h
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, nearestHash
}

func tsndnApplyTint(base, tint tsndnRGB) tsndnRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tinted := tsndnRGB{
		r: tint.r * (0.45 + 0.85*luma),
		g: tint.g * (0.45 + 0.85*luma),
		b: tint.b * (0.45 + 0.85*luma),
	}
	return tsndnMixRGB(base, tinted, 0.55)
}

func tsndnSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	return (sum / count) / 255.0
}

func tsndnWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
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

func tsndnHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tsndnHashToUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(1<<53))
}

func tsndnHash2DUnit(x, y int, seed uint64) float64 {
	return tsndnHashToUnit(tsndnHash2D(x, y, seed))
}

func tsndnMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsndnFade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func tsndnSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsndnClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tsndnLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsndnMixRGB(a, b tsndnRGB, t float64) tsndnRGB {
	t = tsndnClamp01(t)
	return tsndnRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tsndnScaleRGB(c tsndnRGB, s float64) tsndnRGB {
	return tsndnRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tsndnClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsndnToByte(v float64) uint8 {
	v = tsndnClamp01(v)
	return uint8(math.Round(v * 255.0))
}
