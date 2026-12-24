package texi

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
	ticglDefaultStyle  = "glacier"
	ticglDefaultSize   = 512
	ticglMinSize       = 16
	ticglMaxSize       = 4096
	ticglDefaultRepeat = 4
	ticglMinRepeat     = 1
	ticglMaxRepeat     = 64
	ticglDefaultWear   = 0.35
	ticglDefaultSeed   = int64(42)
)

var ticglValidStyles = []string{"glacier", "frozenlake", "sastrugi"}

var TexiceglacierCommand = &clikit.Command{
	Name:    "texiceglacier",
	Summary: "Synthesize seamless procedural glacial ice wall, fractured frozen lake, and arctic sastrugi snow-ice crust PBR textures",
	Define:  ticglDefine,
}

type ticglRGB struct {
	r, g, b float64
}

type ticglStyleSpec struct {
	name           string
	baseColor      ticglRGB
	deepColor      ticglRGB
	highlightColor ticglRGB
	crackColor     ticglRGB
	frostColor     ticglRGB
	defaultWear    float64
	baseRoughness  float64
	normalStrength float64
}

type ticglOptions struct {
	Style     string
	Width     int
	Height    int
	Repeat    int
	TintHex   string
	TintColor ticglRGB
	HasTint   bool
	Wear      float64
	Seed      int64
}

type ticglOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type ticglReport struct {
	Output           string  `json:"output"`
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type ticglResult struct {
	clikit.Result
	ticglReport
}

type ticglMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.Gray
	ao               *image.Gray
	height           *image.Gray
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type ticglSample struct {
	albedo ticglRGB
	height float64
	rough  float64
	cavity float64
	anisoX float64
	anisoY float64
}

type ticglWorleyHit struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
	dx     float64
	dy     float64
}

func ticglDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		styleStr  string
		repeat    int
		tintStr   string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output directory or file `prefix` for 5-map PBR PNG set (required)")
	fs.StringVar(&styleStr, "style", ticglDefaultStyle, "ice/snow terrain `style` ("+strings.Join(ticglValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, ticglDefaultSize, ticglMinSize, ticglMaxSize)
	fs.IntVar(&repeat, "repeat", ticglDefaultRepeat, fmt.Sprintf("fracture, bubble, or sastrugi repeat `density` per tile (%d..%d)", ticglMinRepeat, ticglMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex color tint overriding style base ice tone")
	fs.Float64Var(&wear, "wear", ticglDefaultWear, "surface frost, crack crazing, and wind-scour `wear` factor (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", ticglDefaultSeed, "deterministic integer `seed` for fracture, bubble, and drift variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex iceglacier takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex iceglacier requires -o <dir-or-prefix>")
		}

		style := strings.ToLower(strings.TrimSpace(styleStr))
		spec, ok := ticglResolveStyle(style)
		if !ok {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(ticglValidStyles, ", "), styleStr)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < ticglMinRepeat || repeat > ticglMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", ticglMinRepeat, ticglMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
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

		var (
			tintCol ticglRGB
			tintHex string
			hasTint bool
		)
		tintStr = strings.TrimSpace(tintStr)
		if tintStr != "" {
			parsed, normHex, err := ticglParseHexRGB(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintCol = parsed
			tintHex = normHex
			hasTint = true
		} else {
			tintHex = ticglFormatHexRGB(spec.baseColor)
		}

		opts := ticglOptions{
			Style:     style,
			Width:     size.W,
			Height:    size.H,
			Repeat:    repeat,
			TintHex:   tintHex,
			TintColor: tintCol,
			HasTint:   hasTint,
			Wear:      wear,
			Seed:      seed,
		}

		maps := ticglSynthesize(opts, spec)
		paths := ticglResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.albedo, maps.albedo},
			{paths.normal, maps.normal},
			{paths.roughness, maps.roughness},
			{paths.ao, maps.ao},
			{paths.height, maps.height},
		}
		for _, item := range toWrite {
			if err := ticglWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := ticglResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "texiceglacier"},
			ticglReport: ticglReport{
				Output:           paths.albedo,
				OutPrefix:        outPrefix,
				Albedo:           paths.albedo,
				Normal:           paths.normal,
				Roughness:        paths.roughness,
				AO:               paths.ao,
				Height:           paths.height,
				Style:            opts.Style,
				Resolution:       [2]int{opts.Width, opts.Height},
				Repeat:           opts.Repeat,
				Tint:             opts.TintHex,
				Wear:             opts.Wear,
				Seed:             opts.Seed,
				MeanLuminance:    maps.meanLuminance,
				MeanRoughness:    maps.meanRoughness,
				MeanAO:           maps.meanAO,
				SeamlessEdgeDiff: maps.seamlessEdgeDiff,
			},
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.TintHex, opts.Wear, opts.Seed,
				maps.meanLuminance, maps.meanRoughness, maps.meanAO, maps.seamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ticglResolveStyle(style string) (ticglStyleSpec, bool) {
	switch style {
	case "glacier":
		return ticglStyleSpec{
			name:           "glacier",
			baseColor:      ticglRGB{0.26, 0.56, 0.78},
			deepColor:      ticglRGB{0.07, 0.25, 0.46},
			highlightColor: ticglRGB{0.72, 0.90, 0.98},
			crackColor:     ticglRGB{0.84, 0.94, 0.99},
			frostColor:     ticglRGB{0.89, 0.95, 0.99},
			defaultWear:    0.32,
			baseRoughness:  0.18,
			normalStrength: 2.9,
		}, true
	case "frozenlake":
		return ticglStyleSpec{
			name:           "frozenlake",
			baseColor:      ticglRGB{0.16, 0.28, 0.38},
			deepColor:      ticglRGB{0.07, 0.14, 0.22},
			highlightColor: ticglRGB{0.42, 0.58, 0.70},
			crackColor:     ticglRGB{0.84, 0.92, 0.98},
			frostColor:     ticglRGB{0.76, 0.85, 0.93},
			defaultWear:    0.42,
			baseRoughness:  0.14,
			normalStrength: 2.3,
		}, true
	case "sastrugi":
		return ticglStyleSpec{
			name:           "sastrugi",
			baseColor:      ticglRGB{0.88, 0.92, 0.96},
			deepColor:      ticglRGB{0.58, 0.72, 0.85},
			highlightColor: ticglRGB{0.97, 0.98, 1.00},
			crackColor:     ticglRGB{0.46, 0.64, 0.80},
			frostColor:     ticglRGB{0.95, 0.97, 0.99},
			defaultWear:    0.38,
			baseRoughness:  0.74,
			normalStrength: 2.6,
		}, true
	default:
		return ticglStyleSpec{}, false
	}
}

func ticglApplyTint(spec ticglStyleSpec, opts ticglOptions) ticglStyleSpec {
	if !opts.HasTint {
		return spec
	}
	out := spec
	t := opts.TintColor
	out.baseColor = t
	out.deepColor = ticglRGB{
		r: ticglClamp01(t.r * 0.42),
		g: ticglClamp01(t.g * 0.48),
		b: ticglClamp01(t.b * 0.56),
	}
	out.highlightColor = ticglLerpRGB(t, ticglRGB{0.95, 0.98, 1.0}, 0.55)
	out.crackColor = ticglLerpRGB(t, ticglRGB{0.92, 0.96, 1.0}, 0.72)
	out.frostColor = ticglLerpRGB(t, ticglRGB{0.94, 0.97, 1.0}, 0.78)
	return out
}

func ticglResolvePaths(outPrefix string) ticglOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return ticglOutputPaths{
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
	return ticglOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func ticglSynthesize(opts ticglOptions, baseSpec ticglStyleSpec) ticglMaps {
	spec := ticglApplyTint(baseSpec, opts)
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]ticglRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := ticglEvaluate(u, v, opts, spec)
			idx := y*w + x
			heights[idx] = s.height
			anisoX[idx] = s.anisoX
			anisoY[idx] = s.anisoY
			albedoBuf[idx] = s.albedo
			roughBuf[idx] = s.rough
			cavityBuf[idx] = s.cavity
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := spec.normalStrength * (float64(w) / 512.0)
	if gradScaleX < 0.85 {
		gradScaleX = 0.85
	}
	gradScaleY := spec.normalStrength * (float64(h) / 512.0)
	if gradScaleY < 0.85 {
		gradScaleY = 0.85
	}

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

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

			nx := -dx + anisoX[idx]*0.12
			ny := -dy + anisoY[idx]*0.12
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: ticglToByte(nx*0.5 + 0.5),
				G: ticglToByte(ny*0.5 + 0.5),
				B: ticglToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := ticglClamp01((localMean - hC) * 2.5)
			aoVal := ticglClamp01(1.0 - cavityBuf[idx]*0.52 - crevice*0.28)
			aoImg.SetGray(x, y, color.Gray{Y: ticglToByte(aoVal)})
			sumAO += aoVal

			heightImg.SetGray(x, y, color.Gray{Y: ticglToByte(hC)})

			rVal := ticglClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: ticglToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := ticglClamp01(c.r)
			gC := ticglClamp01(c.g)
			bC := ticglClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: ticglToByte(rC),
				G: ticglToByte(gC),
				B: ticglToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return ticglMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanAO:           sumAO * invTotal,
		seamlessEdgeDiff: ticglSeamlessEdgeDiff(albedoImg),
	}
}

// ticglEvaluate computes one strictly periodic [0,1)^2 glacial ice / frozen lake / sastrugi PBR sample.
func ticglEvaluate(u, v float64, opts ticglOptions, spec ticglStyleSpec) ticglSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	seedU := uint64(opts.Seed)

	switch opts.Style {
	case "frozenlake":
		return ticglEvaluateFrozenLake(u, v, opts, spec, seedU)
	case "sastrugi":
		return ticglEvaluateSastrugi(u, v, opts, spec, seedU)
	default:
		return ticglEvaluateGlacier(u, v, opts, spec, seedU)
	}
}

// ticglEvaluateGlacier synthesizes a translucent deep-blue glacial ice wall with
// conchoidal fracture facets, internal suspended air bubble layers, and meltwater flutes.
func ticglEvaluateGlacier(u, v float64, opts ticglOptions, spec ticglStyleSpec, seedU uint64) ticglSample {
	rep := opts.Repeat
	if rep < 1 {
		rep = 1
	}

	// Organic glacial flow domain warp (integer-periodic).
	warpU := (ticglPeriodicFBM(u, v, rep, 3, seedU^0x1101) - 0.5) * 0.075
	warpV := (ticglPeriodicFBM(u, v, rep, 3, seedU^0x2202) - 0.5) * 0.075
	uw := ticglWrap01(u + warpU)
	vw := ticglWrap01(v + warpV)

	// Primary conchoidal glacial fracture facets.
	facetA := ticglPeriodicWorley(uw, vw, rep, rep, seedU^0x3303)
	// Secondary scalloped ice cleavage facets.
	facetB := ticglPeriodicWorley(ticglWrap01(uw+0.31), ticglWrap01(vw+0.47), rep*2, rep*2, seedU^0x4404)

	// Facet step terrace height and beveled cleavage ridges.
	facetStep := 0.55*facetA.cellID + 0.45*(1.0-ticglClamp01(facetA.f1*0.95))
	ridgeA := 1.0 - ticglSmoothstep(0.0, 0.14, facetA.edge)
	ridgeB := 1.0 - ticglSmoothstep(0.0, 0.11, facetB.edge)

	// Vertical/diagonal glacial meltwater flutes (anisotropic stretched FBM).
	flutes := ticglPeriodicFBMAniso(u, v, rep*3, rep, 3, seedU^0x5505)
	microRipples := ticglPeriodicFBM(u, v, rep*4, 3, seedU^0x6606)

	// Internal trapped air bubbles at two parallax-offset depth layers.
	bubbleShallow := ticglPeriodicWorley(ticglWrap01(u+0.02*flutes), ticglWrap01(v-0.015*facetStep), rep*5, rep*7, seedU^0x7707)
	bubbleDeep := ticglPeriodicWorley(ticglWrap01(u-0.04*flutes+0.19), ticglWrap01(v+0.03*facetStep+0.61), rep*4, rep*6, seedU^0x8808)

	// Elongated vertically-rising trapped bubbles with stochastic presence per cell.
	shallowPresent := ticglSmoothstep(0.35, 0.75, bubbleShallow.cellID)
	shallowRadius := 0.16 + 0.14*ticglHash1(uint64(bubbleShallow.cellID*4096), seedU^0x7901)
	bubbleMask1 := (1.0 - ticglSmoothstep(shallowRadius*0.35, shallowRadius, bubbleShallow.f1)) * shallowPresent

	deepPresent := ticglSmoothstep(0.40, 0.80, bubbleDeep.cellID)
	deepRadius := 0.18 + 0.16*ticglHash1(uint64(bubbleDeep.cellID*4096), seedU^0x8902)
	bubbleMask2 := (1.0 - ticglSmoothstep(deepRadius*0.30, deepRadius, bubbleDeep.f1)) * deepPresent

	// Subsurface blue depth absorption field.
	depthField := ticglClamp01(0.42*facetStep + 0.32*flutes + 0.26*microRipples)

	// Surface frost/rime dusting and micro-abrasion driven by -wear.
	frostNoise := ticglPeriodicFBM(u, v, rep*3, 3, seedU^0x9909)
	frostMask := ticglSmoothstep(0.56-0.24*opts.Wear, 0.86-0.16*opts.Wear, frostNoise+0.25*ridgeA) * (0.18 + 0.82*opts.Wear)

	// Height synthesis: terraced conchoidal ice facets, beveled ridge seams, and melt flutes.
	heightVal := 0.24 + 0.44*facetStep + 0.14*flutes + 0.08*(microRipples-0.5)
	heightVal -= 0.12*ridgeA + 0.05*ridgeB
	heightVal += 0.04 * frostMask
	heightVal = ticglClamp01(heightVal)

	// Albedo: deep cerulean subsurface core -> glacial blue body -> bright cyan edge refraction & bubbles.
	pixelCol := ticglLerpRGB(spec.deepColor, spec.baseColor, ticglSmoothstep(0.12, 0.78, depthField))
	// Thin conchoidal ridges scatter cyan-white light.
	pixelCol = ticglLerpRGB(pixelCol, spec.highlightColor, ticglClamp01(0.30*ridgeA+0.16*ridgeB+0.18*ticglSmoothstep(0.62, 0.92, flutes)))
	// Internal deep bubbles glow soft glacial cyan; shallow bubbles scatter bright icy white.
	pixelCol = ticglLerpRGB(pixelCol, spec.highlightColor, bubbleMask2*0.42)
	pixelCol = ticglLerpRGB(pixelCol, spec.crackColor, bubbleMask1*0.68)
	// Surface frost rime & snow powder in worn/creviced areas.
	pixelCol = ticglLerpRGB(pixelCol, spec.frostColor, ticglClamp01(frostMask*0.75))

	// Roughness: glassy wet glacial ice on clean facets, frosty matte on rime/abraded seams.
	rough := spec.baseRoughness +
		0.07*(microRipples-0.5) +
		0.14*ridgeA +
		0.08*ridgeB +
		0.52*frostMask +
		0.10*opts.Wear*(1.0-flutes)
	rough = ticglClamp01(rough)

	cavity := ticglClamp01(ridgeA*0.58 + ridgeB*0.28 + (1.0-depthField)*0.22)

	return ticglSample{
		albedo: pixelCol,
		height: heightVal,
		rough:  rough,
		cavity: cavity,
		anisoX: facetA.dx * 0.45,
		anisoY: facetA.dy*0.45 + (flutes-0.5)*0.35,
	}
}

// ticglEvaluateFrozenLake synthesizes fractured clear black-blue lake ice with
// multi-scale white thermal stress cracks, trapped bubble discs, and frost seams.
func ticglEvaluateFrozenLake(u, v float64, opts ticglOptions, spec ticglStyleSpec, seedU uint64) ticglSample {
	rep := opts.Repeat
	if rep < 1 {
		rep = 1
	}

	// Jagged fracture domain warp so stress cracks look brittle and angular rather than straight.
	warpU := (ticglPeriodicFBM(u, v, rep, 2, seedU^0xa101) - 0.5) * 0.04
	warpV := (ticglPeriodicFBM(u, v, rep, 2, seedU^0xa202) - 0.5) * 0.04
	uw := ticglWrap01(u + warpU)
	vw := ticglWrap01(v + warpV)

	// Primary pressure fracture plates.
	plateA := ticglPeriodicWorley(uw, vw, rep, rep, seedU^0xa303)
	// Secondary intersecting thermal stress cracks at offset phase.
	plateB := ticglPeriodicWorley(ticglWrap01(uw+0.37), ticglWrap01(vw+0.61), rep, rep, seedU^0xa404)

	// Crack widths scale with -wear and transition smoothly across internal refraction halos.
	primaryWidth := 0.14 + 0.04*opts.Wear
	primaryCrack := 1.0 - ticglSmoothstep(0.0, primaryWidth, plateA.edge)
	// Soft internal-reflection white halo flanking primary pressure cracks.
	primaryHalo := (1.0 - ticglSmoothstep(0.0, primaryWidth*2.8, plateA.edge)) * (0.40 + 0.28*opts.Wear)

	secondaryWidth := 0.12 + 0.03*opts.Wear
	secondaryMask := ticglSmoothstep(0.32, 0.72, ticglPeriodicFBM(u, v, rep, 2, seedU^0xa606)+0.22*opts.Wear)
	secondaryCrack := (1.0 - ticglSmoothstep(0.0, secondaryWidth, plateB.edge)) * secondaryMask

	// Fine spiderweb crazing modulated by -wear.
	crazeField := 1.0 - math.Abs(ticglPeriodicFBM(u, v, rep, 2, seedU^0xa505)*2.0-1.0)
	tertiaryCrack := math.Pow(ticglClamp01(crazeField), 3.0) * ticglSmoothstep(0.25, 0.85, opts.Wear) * 0.32

	totalCrack := ticglClamp01(math.Max(primaryCrack, math.Max(secondaryCrack*0.60, tertiaryCrack)))

	// Trapped sub-surface methane/air bubble discs frozen in clear lake ice.
	bubbleHit := ticglPeriodicWorley(u, v, rep*2, rep*2, seedU^0xa707)
	bubbleChance := ticglSmoothstep(0.55, 0.88, bubbleHit.cellID)
	bubbleDisc := (1.0 - ticglSmoothstep(0.04, 0.28, bubbleHit.f1)) * bubbleChance * 0.42

	// Subtle dark lake-bed depth variation & skate/wind surface scuffs.
	depthCloud := ticglPeriodicFBM(u, v, rep, 3, seedU^0xa808)
	scuffStreak := ticglPeriodicFBMAniso(u, v, rep*3, rep, 2, seedU^0xa909)
	scuff := ticglSmoothstep(0.62-0.16*opts.Wear, 0.90-0.10*opts.Wear, scuffStreak) * (0.15 + 0.45*opts.Wear)

	// Frost powder accumulating inside primary crack grooves.
	frostGrain := ticglPeriodicNoise(u, v, rep*4, seedU^0xaa0a)
	frostSeam := ticglClamp01((primaryHalo*0.55 + scuff*0.45) * (0.65 + 0.35*frostGrain))

	// Fade per-plate ID near cell edges to prevent hard step discontinuities.
	plateInterior := ticglSmoothstep(0.0, 0.25, plateA.edge)

	// Height: flat glossy ice plates with gentle depth undulation, carved along stress cracks.
	plateTilt := 0.52 + 0.06*(depthCloud-0.5) + 0.04*(plateA.cellID-0.5)*plateInterior
	heightVal := plateTilt - 0.26*primaryCrack - 0.12*secondaryCrack - 0.05*tertiaryCrack + 0.025*frostSeam
	heightVal = ticglClamp01(heightVal)

	// Albedo: deep dark clear lake ice -> slate-blue plate sheen -> white thermal cracks & bubbles.
	pixelCol := ticglLerpRGB(spec.deepColor, spec.baseColor, 0.35+0.65*depthCloud)
	pixelCol = ticglLerpRGB(pixelCol, spec.highlightColor, ticglClamp01(0.10*plateA.cellID*plateInterior+0.30*primaryHalo))
	pixelCol = ticglLerpRGB(pixelCol, spec.frostColor, ticglClamp01(bubbleDisc*0.42+scuff*0.26))
	pixelCol = ticglLerpRGB(pixelCol, spec.crackColor, ticglClamp01(totalCrack*0.56+primaryHalo*0.22))

	// Roughness: mirror-smooth black ice on intact plates, rough inside fractured white cracks & frost.
	rough := spec.baseRoughness +
		0.05*(depthCloud-0.5) +
		0.64*totalCrack +
		0.26*primaryHalo +
		0.30*scuff +
		0.08*opts.Wear*(1.0-depthCloud)
	rough = ticglClamp01(rough)

	cavity := ticglClamp01(primaryCrack*0.82 + secondaryCrack*0.46 + tertiaryCrack*0.24)

	return ticglSample{
		albedo: pixelCol,
		height: heightVal,
		rough:  rough,
		cavity: cavity,
		anisoX: plateA.dx * 0.22,
		anisoY: plateA.dy * 0.22,
	}
}

// ticglEvaluateSastrugi synthesizes wind-scoured arctic sastrugi snow-ice crust with
// asymmetric directional snow ridges, undercut flutes, and exposed glazed ice hollows.
func ticglEvaluateSastrugi(u, v float64, opts ticglOptions, spec ticglStyleSpec, seedU uint64) ticglSample {
	rep := opts.Repeat
	if rep < 1 {
		rep = 1
	}

	// Wind blows predominantly along U with meandering lateral undulation.
	windWarpU := (ticglPeriodicFBMAniso(u, v, rep, rep*2, 3, seedU^0xb101) - 0.5) * 0.14
	windWarpV := (ticglPeriodicFBMAniso(u, v, rep, rep*2, 3, seedU^0xb202) - 0.5) * 0.11
	uw := ticglWrap01(u + windWarpU)
	vw := ticglWrap01(v + windWarpV)

	// Asymmetric sastrugi ridge waves (wind-carved crests aligned along U, stepped across V).
	phase := 2.0*math.Pi*vw*float64(rep) + 1.8*(ticglPeriodicFBMAniso(uw, vw, rep, rep*2, 2, seedU^0xb303)-0.5)
	// Sawtooth-like asymmetric dune profile: gentle windward ramp, steeper undercut leeward face.
	waveBase := 0.5 + 0.5*math.Sin(phase-0.42*math.Sin(phase))

	// Elongated ridged snow drifts & wind-scoured flutes.
	driftRaw := ticglPeriodicFBMAniso(uw, vw, rep, rep*3, 4, seedU^0xb404)
	ridgeField := 1.0 - math.Abs(driftRaw*2.0-1.0)
	ridgeSharp := math.Pow(ticglClamp01(ridgeField), 1.6+0.8*opts.Wear)

	// Fine wind-packed snow ripples and sparkling frost grain.
	ripples := ticglPeriodicFBMAniso(u, v, rep*2, rep*6, 3, seedU^0xb505)
	snowGrain := ticglPeriodicNoise(u, v, rep*12, seedU^0xb606)

	// Combined sastrugi relief height.
	heightVal := 0.18 + 0.42*waveBase + 0.28*ridgeSharp + 0.08*(ripples-0.5) + 0.04*(snowGrain-0.5)
	heightVal = ticglClamp01(heightVal)

	// Glazed melt-refreeze blue-ice crust exposed in wind-scoured troughs (amplified by -wear).
	scourThreshold := 0.46 + 0.22*opts.Wear
	glazedPatch := (1.0 - ticglSmoothstep(scourThreshold-0.18, scourThreshold, heightVal)) * (0.35 + 0.65*opts.Wear)

	// Sunlit crest highlights and cool blue-shadowed undercut troughs.
	crestMask := ticglSmoothstep(0.58, 0.90, heightVal)
	troughMask := 1.0 - ticglSmoothstep(0.22, 0.58, heightVal)

	// Albedo: bright snow-white crests, pale arctic blue troughs, and cool glazed ice hollows.
	pixelCol := ticglLerpRGB(spec.deepColor, spec.baseColor, ticglSmoothstep(0.18, 0.72, heightVal))
	pixelCol = ticglLerpRGB(pixelCol, spec.highlightColor, crestMask*0.65)
	pixelCol = ticglLerpRGB(pixelCol, spec.crackColor, glazedPatch*0.58)
	// Subtle sparkling frost grain highlights on wind-packed snow.
	sparkle := ticglSmoothstep(0.84, 0.98, snowGrain) * (1.0 - glazedPatch) * 0.25
	pixelCol = ticglLerpRGB(pixelCol, spec.frostColor, sparkle)

	// Roughness: powdery matte wind-packed snow on crests (~0.75-0.88), smoother glazed ice in scoured hollows (~0.25-0.38).
	rough := spec.baseRoughness +
		0.10*crestMask +
		0.06*(snowGrain-0.5) -
		0.46*glazedPatch
	rough = ticglClamp01(rough)

	cavity := ticglClamp01(troughMask*0.52 + (1.0-ridgeSharp)*0.22)

	return ticglSample{
		albedo: pixelCol,
		height: heightVal,
		rough:  rough,
		cavity: cavity,
		anisoX: (ripples - 0.5) * 0.25,
		anisoY: math.Cos(phase) * 0.45,
	}
}

func ticglPeriodicWorley(u, v float64, px, py int, seed uint64) ticglWorleyHit {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	f1 := 1e9
	f2 := 1e9
	var bestID, bestDX, bestDY float64

	for dy := -1; dy <= 1; dy++ {
		cy := ((iy+dy)%py + py) % py
		for dx := -1; dx <= 1; dx++ {
			cx := ((ix+dx)%px + px) % px
			ox := ticglHash2(uint64(cx), uint64(cy), seed)
			oy := ticglHash2(uint64(cx), uint64(cy), seed^0x5a5a5a5a5a5a5a5a)

			pxPos := float64(ix+dx) + 0.12 + 0.76*ox
			pyPos := float64(iy+dy) + 0.12 + 0.76*oy
			ddx := pxPos - gx
			ddy := pyPos - gy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)

			if dist < f1 {
				f2 = f1
				f1 = dist
				bestID = ticglHash2(uint64(cx), uint64(cy), seed^0xa5a5a5a5a5a5a5a5)
				bestDX = ddx
				bestDY = ddy
			} else if dist < f2 {
				f2 = dist
			}
		}
	}

	return ticglWorleyHit{
		f1:     f1,
		f2:     f2,
		edge:   f2 - f1,
		cellID: bestID,
		dx:     bestDX,
		dy:     bestDY,
	}
}

func ticglPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	return ticglPeriodicFBMAniso(u, v, basePeriod, basePeriod, octaves, seed)
}

func ticglPeriodicFBMAniso(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	curX := px
	curY := py
	for i := 0; i < octaves; i++ {
		sum += amp * ticglPeriodicNoiseAniso(u, v, curX, curY, seed+uint64(i)*0x9e3779b9)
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

func ticglPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	return ticglPeriodicNoiseAniso(u, v, period, period, seed)
}

func ticglPeriodicNoiseAniso(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := ((int(math.Floor(x)) % px) + px) % px
	y0 := ((int(math.Floor(y)) % py) + py) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := ticglHash2(uint64(x0), uint64(y0), seed)
	n10 := ticglHash2(uint64(x1), uint64(y0), seed)
	n01 := ticglHash2(uint64(x0), uint64(y1), seed)
	n11 := ticglHash2(uint64(x1), uint64(y1), seed)

	nx0 := ticglLerp(n00, n10, sx)
	nx1 := ticglLerp(n01, n11, sx)
	return ticglLerp(nx0, nx1, sy)
}

func ticglHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func ticglHash2(x, y, seed uint64) float64 {
	return ticglHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func ticglSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += ticglRGBDiff(img.NRGBAAt(0, y), img.NRGBAAt(w-1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += ticglRGBDiff(img.NRGBAAt(x, 0), img.NRGBAAt(x, h-1))
		count++
	}
	return sum / float64(count)
}

func ticglRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func ticglParseHexRGB(s string) (ticglRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return ticglRGB{}, "", fmt.Errorf("expected 6-digit #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return ticglRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return ticglRGB{r: r, g: g, b: b}, "#" + strings.ToLower(raw), nil
}

func ticglFormatHexRGB(c ticglRGB) string {
	return fmt.Sprintf("#%02x%02x%02x", ticglToByte(c.r), ticglToByte(c.g), ticglToByte(c.b))
}

func ticglWritePNG(path string, img image.Image) error {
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

func ticglWrap01(v float64) float64 {
	return v - math.Floor(v)
}

func ticglLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ticglLerpRGB(a, b ticglRGB, t float64) ticglRGB {
	return ticglRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func ticglSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ticglClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func ticglClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ticglToByte(v float64) uint8 {
	v = ticglClamp01(v)
	return uint8(math.Round(v * 255.0))
}
