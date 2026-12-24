package texw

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
	"strings"
)

const (
	twaspDefaultSize   = 512
	twaspMinSize       = 16
	twaspMaxSize       = 4096
	twaspDefaultRepeat = 4
	twaspMinRepeat     = 1
	twaspMaxRepeat     = 32
	twaspDefaultWear   = 0.35
	twaspDefaultSeed   = int64(42)
)

var twaspStyles = []string{"puddled", "cracked", "oilslick"}
var twaspTints = []string{"charcoal", "slate", "warm", "midnight"}

var TexwetasphaltCommand = &clikit.Command{
	Name:    "texwetasphalt",
	Summary: "Synthesize seamless procedural wet asphalt, puddled city street, tar-cracked highway, and oil-slick parking lot PBR textures",
	Define:  twaspDefine,
}

type twaspResult struct {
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
	PuddleFraction   float64 `json:"puddleFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type twaspOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type twaspMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	PuddleFraction   float64
	SeamlessEdgeDiff float64
}

type twaspRGB struct {
	r, g, b float64
}

type twaspOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type twaspPalette struct {
	binder    twaspRGB
	stoneDark twaspRGB
	stoneLite twaspRGB
	tar       twaspRGB
	silt      twaspRGB
}

func twaspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", "puddled", "wet asphalt surface `style` ("+strings.Join(twaspStyles, ", ")+")")
	size := clikit.SizeVar(fs, twaspDefaultSize, twaspMinSize, twaspMaxSize)
	fs.IntVar(&repeat, "repeat", twaspDefaultRepeat, fmt.Sprintf("macro surface feature `repeats` per tile (%d..%d)", twaspMinRepeat, twaspMaxRepeat))
	fs.StringVar(&tint, "tint", "charcoal", "wet tarmac color `tint` ("+strings.Join(twaspTints, ", ")+")")
	fs.Float64Var(&wear, "wear", twaspDefaultWear, "traffic abrasion, aggregate exposure, and weathering `intensity` (0..1)")
	fs.Int64Var(&seed, "seed", twaspDefaultSeed, "deterministic integer `seed` for aggregate, puddles, and cracks")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex wetasphalt takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex wetasphalt requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !twaspIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(twaspStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !twaspIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(twaspTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < twaspMinRepeat || repeat > twaspMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", twaspMinRepeat, twaspMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := twaspOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := twaspSynthesize(opts)
		paths := twaspResolvePaths(outPrefix)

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
			if err := twaspWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := twaspResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texwetasphalt"},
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
			PuddleFraction:   maps.PuddleFraction,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, puddles=%.3f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.PuddleFraction, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twaspIsValidStyle(s string) bool {
	for _, v := range twaspStyles {
		if s == v {
			return true
		}
	}
	return false
}

func twaspIsValidTint(t string) bool {
	for _, v := range twaspTints {
		if t == v {
			return true
		}
	}
	return false
}

func twaspResolvePaths(outPrefix string) twaspOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return twaspOutputPaths{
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
	return twaspOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func twaspTintPalette(tint string) twaspPalette {
	switch tint {
	case "slate":
		return twaspPalette{
			binder:    twaspRGB{0.105, 0.118, 0.136},
			stoneDark: twaspRGB{0.165, 0.185, 0.210},
			stoneLite: twaspRGB{0.340, 0.370, 0.405},
			tar:       twaspRGB{0.028, 0.032, 0.038},
			silt:      twaspRGB{0.145, 0.150, 0.148},
		}
	case "warm":
		return twaspPalette{
			binder:    twaspRGB{0.125, 0.116, 0.106},
			stoneDark: twaspRGB{0.195, 0.180, 0.162},
			stoneLite: twaspRGB{0.390, 0.362, 0.326},
			tar:       twaspRGB{0.036, 0.032, 0.029},
			silt:      twaspRGB{0.185, 0.162, 0.135},
		}
	case "midnight":
		return twaspPalette{
			binder:    twaspRGB{0.068, 0.078, 0.102},
			stoneDark: twaspRGB{0.115, 0.132, 0.168},
			stoneLite: twaspRGB{0.255, 0.285, 0.345},
			tar:       twaspRGB{0.020, 0.024, 0.032},
			silt:      twaspRGB{0.102, 0.112, 0.132},
		}
	default: // charcoal
		return twaspPalette{
			binder:    twaspRGB{0.105, 0.108, 0.112},
			stoneDark: twaspRGB{0.175, 0.180, 0.186},
			stoneLite: twaspRGB{0.355, 0.362, 0.370},
			tar:       twaspRGB{0.030, 0.031, 0.033},
			silt:      twaspRGB{0.155, 0.148, 0.138},
		}
	}
}

func twaspSynthesize(opts twaspOptions) twaspMaps {
	nw, nh := opts.Width, opts.Height
	total := nw * nh

	heights := make([]float64, total)
	puddleMaskBuf := make([]float64, total)
	albedoBuf := make([]twaspRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	pal := twaspTintPalette(opts.Tint)
	seedU := uint64(opts.Seed)
	rep := opts.Repeat
	wear := opts.Wear

	// Integer-multiple periodic frequencies guarantee exact seamless wrapping in U and V.
	coarseAggPeriod := rep * 6
	if coarseAggPeriod < 8 {
		coarseAggPeriod = 8
	}
	if coarseAggPeriod > 64 {
		coarseAggPeriod = 64
	}
	fineAggPeriod := coarseAggPeriod * 2
	if fineAggPeriod > 128 {
		fineAggPeriod = 128
	}

	crackPeriod := rep * 2
	if crackPeriod < 2 {
		crackPeriod = 2
	}
	microCrackPeriod := crackPeriod * 2

	var puddleCount float64

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) / float64(nh)
		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) / float64(nw)
			idx := y*nw + x

			// Macro terrain undulation of the paved roadbed.
			macroWarpX := (twaspPeriodicFBM(u, v, rep, 3, 2, 0.5, seedU^0x11a3) - 0.5) * 0.08
			macroWarpY := (twaspPeriodicFBM(u, v, rep, 3, 2, 0.5, seedU^0x29c7) - 0.5) * 0.08
			wu := twaspWrap01(u + macroWarpX)
			wv := twaspWrap01(v + macroWarpY)

			roadBed := twaspPeriodicFBM(wu, wv, rep, 4, 2, 0.52, seedU^0x44f1)
			porosity := twaspPeriodicFBM(u, v, rep*4, 3, 2, 0.55, seedU^0x61b9)

			// Coarse crushed-stone aggregate pebbles embedded in bitumen binder.
			f1c, f2c, cellC := twaspPeriodicWorley(u, v, coarseAggPeriod, seedU^0x83d5)
			edgeC := f2c - f1c
			pebbleShape := twaspSmoothstep(0.03, 0.24, edgeC) * (1.0 - twaspSmoothstep(0.45, 0.92, f1c))
			pebbleTone := twaspHash1(cellC, seedU^0x9f12)
			pebbleHeight := (0.45 + 0.55*twaspHash1(cellC, seedU^0xa234)) * pebbleShape

			// Fine mineral grit and quartz flecks.
			f1f, f2f, cellF := twaspPeriodicWorley(u, v, fineAggPeriod, seedU^0xb719)
			gritShape := twaspSmoothstep(0.04, 0.22, f2f-f1f)
			gritTone := twaspHash1(cellF, seedU^0xc401)
			microRidged := twaspPeriodicRidged(u, v, rep*6, 3, seedU^0xd553)

			// Aggregate exposure increases with traffic wear.
			aggExposure := twaspClamp01(0.32 + 0.42*wear + 0.22*(porosity-0.5))
			stoneMix := twaspClamp01(pebbleShape*(0.55+0.45*aggExposure) + gritShape*0.28)
			stoneCol := twaspLerpRGB(pal.stoneDark, pal.stoneLite, twaspClamp01(0.18+0.68*pebbleTone+0.18*wear))
			// Occasional bright quartz mineral flecks in coarse aggregate.
			if gritTone > 0.88 && gritShape > 0.55 {
				stoneCol = twaspLerpRGB(stoneCol, twaspRGB{0.58, 0.59, 0.61}, 0.35*(0.4+0.6*wear))
			}

			baseAlbedo := twaspLerpRGB(pal.binder, stoneCol, stoneMix)
			// Subtle bitumen porosity mottling.
			baseAlbedo = twaspScaleRGB(baseAlbedo, 0.84+0.32*porosity)

			// Base micro-relief height before style-specific puddles/cracks.
			baseHeight := 0.34 + 0.34*roadBed + 0.14*pebbleHeight + 0.06*gritShape + 0.04*(microRidged-0.5)
			// Inter-pebble micro-crevices contribute to ambient occlusion.
			baseCavity := twaspClamp01((1.0-pebbleShape)*0.36 + (1.0-gritShape)*0.18 + (1.0-porosity)*0.16)
			// Damp porous asphalt roughness before water/tar/oil modulation.
			baseRough := twaspClamp01(0.56 - 0.12*wear + 0.14*(1.0-pebbleShape) + 0.08*(porosity-0.5))

			var (
				pixelAlbedo twaspRGB
				pixelHeight float64
				pixelRough  float64
				pixelCavity float64
				puddleMask  float64
			)

			switch opts.Style {
			case "puddled":
				pixelAlbedo, pixelHeight, pixelRough, pixelCavity, puddleMask = twaspEvalPuddled(
					u, v, rep, wear, seedU, pal,
					roadBed, porosity, baseAlbedo, baseHeight, baseRough, baseCavity,
				)
			case "cracked":
				pixelAlbedo, pixelHeight, pixelRough, pixelCavity, puddleMask = twaspEvalCracked(
					u, v, rep, crackPeriod, microCrackPeriod, wear, seedU, pal,
					roadBed, porosity, baseAlbedo, baseHeight, baseRough, baseCavity,
				)
			case "oilslick":
				pixelAlbedo, pixelHeight, pixelRough, pixelCavity, puddleMask = twaspEvalOilSlick(
					u, v, rep, wear, seedU, pal,
					roadBed, porosity, baseAlbedo, baseHeight, baseRough, baseCavity,
				)
			default:
				pixelAlbedo, pixelHeight, pixelRough, pixelCavity, puddleMask = twaspEvalPuddled(
					u, v, rep, wear, seedU, pal,
					roadBed, porosity, baseAlbedo, baseHeight, baseRough, baseCavity,
				)
			}

			heights[idx] = twaspClamp01(pixelHeight)
			puddleMaskBuf[idx] = twaspClamp01(puddleMask)
			albedoBuf[idx] = pixelAlbedo
			roughBuf[idx] = twaspClamp01(pixelRough)
			cavityBuf[idx] = twaspClamp01(pixelCavity)
			if puddleMask > 0.5 {
				puddleCount++
			}
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	normalImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	roughImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	aoImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	heightImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))

	normalStrength := 3.0
	if opts.Style == "cracked" {
		normalStrength = 3.4
	} else if opts.Style == "oilslick" {
		normalStrength = 2.6
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(nw)/512.0), 0.85)
	gradScaleY := max(normalStrength*(float64(nh)/512.0), 0.85)

	var sumLuma, sumRough float64

	for y := 0; y < nh; y++ {
		ym := (y - 1 + nh) % nh
		yp := (y + 1) % nh
		for x := 0; x < nw; x++ {
			xm := (x - 1 + nw) % nw
			xp := (x + 1) % nw
			idx := y*nw + x

			hTL := heights[ym*nw+xm]
			hT := heights[ym*nw+x]
			hTR := heights[ym*nw+xp]
			hL := heights[y*nw+xm]
			hC := heights[idx]
			hR := heights[y*nw+xp]
			hBL := heights[yp*nw+xm]
			hB := heights[yp*nw+x]
			hBR := heights[yp*nw+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			// Standing rainwater flattens micro-surface normals inside puddles.
			flatFactor := 1.0 - 0.96*puddleMaskBuf[idx]
			nx := -dx * flatFactor
			ny := -dy * flatFactor
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: twaspToByte(nx*0.5 + 0.5),
				G: twaspToByte(ny*0.5 + 0.5),
				B: twaspToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := twaspClamp01((localMean - hC) * 2.6)
			ao := twaspClamp01(1.0 - cavityBuf[idx]*0.54 - crevice*0.30*(1.0-0.85*puddleMaskBuf[idx]))
			aoByte := twaspToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := twaspToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := twaspClamp01(roughBuf[idx])
			rByte := twaspToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := twaspClamp01(c.r)
			gC := twaspClamp01(c.g)
			bC := twaspClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: twaspToByte(rC),
				G: twaspToByte(gC),
				B: twaspToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return twaspMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		PuddleFraction:   puddleCount * invTotal,
		SeamlessEdgeDiff: twaspSeamlessEdgeDiff(albedoImg),
	}
}

func twaspEvalPuddled(
	u, v float64,
	rep int,
	wear float64,
	seedU uint64,
	pal twaspPalette,
	roadBed, porosity float64,
	baseAlbedo twaspRGB,
	baseHeight, baseRough, baseCavity float64,
) (twaspRGB, float64, float64, float64, float64) {
	// Periodic basin field drives rainwater pooling in shallow street depressions.
	basinNoise := twaspPeriodicFBM(u, v, rep, 3, 2, 0.5, seedU^0x5011)
	basinElevation := 0.62*roadBed + 0.38*basinNoise

	// Water table rises subtly with wear (more worn depressions hold wider puddles).
	waterLevel := 0.45 + 0.08*wear
	depth := waterLevel - basinElevation

	puddleMask := twaspSmoothstep(-0.015, 0.045, depth)
	dampHalo := twaspSmoothstep(-0.14, 0.01, depth) * (1.0 - puddleMask)
	rimLine := twaspSmoothstep(-0.025, 0.01, depth) * (1.0 - twaspSmoothstep(0.01, 0.06, depth))

	// Damp porosity darkens wet stone via internal refraction; standing water darkens further.
	wetDarken := 1.0 - 0.30*dampHalo - 0.48*puddleMask
	col := twaspScaleRGB(baseAlbedo, wetDarken)
	// Faint road silt ring along puddle shoreline.
	col = twaspLerpRGB(col, pal.silt, rimLine*0.24*(0.5+0.5*wear))
	// Subtle cool sky-tint reflection tint in deeper standing water.
	deepWater := twaspClamp01(depth * 5.0)
	col = twaspLerpRGB(col, twaspRGB{col.r * 0.82, col.g * 0.88, col.b * 0.98}, puddleMask*deepWater*0.35)

	// Water surface flattens height to the water table inside puddles.
	waterHeight := 0.48
	hVal := twaspLerp(baseHeight, waterHeight, puddleMask)
	// Smooth capillary transition on the soaked rim.
	hVal = twaspLerp(hVal, math.Min(hVal, waterHeight+0.02), dampHalo*0.25)

	// Roughness: damp asphalt -> slick soaked rim -> mirror-smooth rainwater puddle.
	rough := twaspLerp(baseRough, 0.24+0.08*porosity, dampHalo)
	rough = twaspLerp(rough, 0.03+0.03*(1.0-deepWater), puddleMask)

	// Standing water fills micro-cavities, raising AO inside pools.
	cavity := twaspLerp(baseCavity, 0.04, puddleMask)

	return col, hVal, rough, cavity, puddleMask
}

func twaspEvalCracked(
	u, v float64,
	rep, crackPeriod, microCrackPeriod int,
	wear float64,
	seedU uint64,
	pal twaspPalette,
	roadBed, porosity float64,
	baseAlbedo twaspRGB,
	baseHeight, baseRough, baseCavity float64,
) (twaspRGB, float64, float64, float64, float64) {
	// Domain-warped periodic Worley edges form organic tar-sealed highway crack snakes.
	warpU := (twaspPeriodicFBM(u, v, rep*2, 3, 2, 0.52, seedU^0x7101) - 0.5) * 0.14
	warpV := (twaspPeriodicFBM(u, v, rep*2, 3, 2, 0.52, seedU^0x7209) - 0.5) * 0.14
	wu := twaspWrap01(u + warpU)
	wv := twaspWrap01(v + warpV)

	f1, f2, _ := twaspPeriodicWorley(wu, wv, crackPeriod, seedU^0x7317)
	edgeDist := f2 - f1

	// Modulate crack width along its length so tar snakes vary naturally in thickness.
	widthMod := 0.65 + 0.70*twaspPeriodicFBM(u, v, rep*3, 2, 2, 0.5, seedU^0x7423)
	tarWidth := (0.042 + 0.026*wear) * widthMod
	tarMask := 1.0 - twaspSmoothstep(tarWidth*0.42, tarWidth, edgeDist)
	// Narrow depressed groove right beside the crowned tar bead.
	tarEdgeGroove := twaspSmoothstep(tarWidth*0.65, tarWidth*1.05, edgeDist) *
		(1.0 - twaspSmoothstep(tarWidth*1.05, tarWidth*1.65, edgeDist))

	// Secondary unsealed hairline cracks intensify with wear.
	mf1, mf2, _ := twaspPeriodicWorley(wu, wv, microCrackPeriod, seedU^0x7531)
	microEdge := mf2 - mf1
	microMask := (1.0 - twaspSmoothstep(0.008, 0.028+0.022*wear, microEdge)) * (0.25 + 0.75*wear) * (1.0 - tarMask)

	// Longitudinal highway tire-rut tracks along V (strictly integer-periodic in U).
	rutFreq := rep / 2
	if rutFreq < 1 {
		rutFreq = 1
	}
	rutWave := 0.5 + 0.5*math.Cos(2.0*math.Pi*float64(rutFreq)*u+0.4*warpU*math.Pi)
	tireRut := math.Pow(rutWave, 3.0) * (0.35 + 0.65*wear)

	// Damp highway shoulder sheen and shallow water accumulation inside ruts.
	dampSheen := twaspClamp01(0.35 + 0.45*(1.0-roadBed) + 0.35*tireRut)
	shallowPool := twaspSmoothstep(0.68, 0.88, dampSheen) * (1.0 - tarMask)

	// Albedo: damp tarmac darkened in ruts, jet-black glossy tar bead, dark hairline fissures.
	col := twaspScaleRGB(baseAlbedo, 1.0-0.22*dampSheen-0.16*tireRut)
	col = twaspLerpRGB(col, pal.tar, tarMask*0.92)
	col = twaspScaleRGB(col, 1.0-0.55*microMask)

	// Height: slightly depressed tire ruts, crowned tar bead with narrow side grooves, deep hairlines.
	hVal := baseHeight - 0.06*tireRut - 0.05*tarEdgeGroove - 0.20*microMask
	// Heated poured tar crowns smoothly over the sealed fissure.
	tarCrown := twaspClamp01(1.0 - edgeDist/(tarWidth+1e-6))
	hVal = twaspLerp(hVal, 0.62+0.09*tarCrown, tarMask)
	hVal = twaspLerp(hVal, 0.44, shallowPool*0.7)

	// Roughness: damp asphalt, smoother polished tire tracks, glossy black tar sealant.
	rough := twaspLerp(baseRough, 0.26+0.08*porosity, dampSheen*0.75)
	rough = twaspLerp(rough, 0.14+0.06*(1.0-tarCrown), tarMask)
	rough = twaspLerp(rough, 0.06, shallowPool)
	rough = twaspLerp(rough, 0.78, microMask*0.6)

	// Cavity: deep AO in unsealed hairline fissures and tar-edge seams, low cavity on crowned tar.
	cavity := twaspClamp01(baseCavity + 0.52*microMask + 0.24*tarEdgeGroove)
	cavity = twaspLerp(cavity, 0.08, tarMask)
	cavity = twaspLerp(cavity, 0.06, shallowPool)

	return col, hVal, rough, cavity, shallowPool
}

func twaspEvalOilSlick(
	u, v float64,
	rep int,
	wear float64,
	seedU uint64,
	pal twaspPalette,
	roadBed, porosity float64,
	baseAlbedo twaspRGB,
	baseHeight, baseRough, baseCavity float64,
) (twaspRGB, float64, float64, float64, float64) {
	// Broad reflective parking-lot rainwater pools.
	basinNoise := twaspPeriodicFBM(u, v, rep, 3, 2, 0.52, seedU^0x8105)
	basinElevation := 0.56*roadBed + 0.44*basinNoise
	waterLevel := 0.49 + 0.07*wear
	depth := waterLevel - basinElevation

	puddleMask := twaspSmoothstep(-0.02, 0.045, depth)
	dampHalo := twaspSmoothstep(-0.16, 0.015, depth) * (1.0 - puddleMask)

	// Domain-warped thin-film thickness field for swirling motor-oil blooms.
	swirlU := (twaspPeriodicFBM(u, v, rep*2, 3, 2, 0.55, seedU^0x8213) - 0.5) * 0.22
	swirlV := (twaspPeriodicFBM(u, v, rep*2, 3, 2, 0.55, seedU^0x8329) - 0.5) * 0.22
	su := twaspWrap01(u + swirlU)
	sv := twaspWrap01(v + swirlV)

	filmField := twaspPeriodicFBM(su, sv, rep*2, 4, 2, 0.56, seedU^0x8437)
	oilPatch := twaspPeriodicFBM(u, v, rep, 2, 2, 0.5, seedU^0x8541)

	// Oil blooms float mostly on rainwater pools and soaked parking-lot oil stains.
	oilCoverage := twaspSmoothstep(0.36-0.08*wear, 0.64, oilPatch) *
		twaspClamp01(0.28*dampHalo+0.92*puddleMask)
	oilMask := twaspClamp01(oilCoverage * twaspSmoothstep(0.26, 0.62, filmField))

	// Thin-film interference spectral iridescence (cyan / magenta / violet / gold / emerald).
	phase := filmField*11.5 + depth*14.0 + 1.4*swirlU
	iridR := 0.5 + 0.5*math.Cos(phase)
	iridG := 0.5 + 0.5*math.Cos(phase+2.09439510239) // +2pi/3
	iridB := 0.5 + 0.5*math.Cos(phase+4.18879020479) // +4pi/3
	// Keep oil sheen moody and physically plausible on dark wet tarmac.
	iridCol := twaspRGB{
		r: 0.04 + 0.34*iridR,
		g: 0.05 + 0.31*iridG,
		b: 0.07 + 0.38*iridB,
	}

	// Darkened wet parking lot with motor-oil stain darkening underneath the rainbow sheen.
	wetDarken := 1.0 - 0.28*dampHalo - 0.50*puddleMask - 0.16*oilCoverage*(1.0-puddleMask)
	col := twaspScaleRGB(baseAlbedo, math.Max(0.22, wetDarken))
	col = twaspLerpRGB(col, pal.tar, oilCoverage*0.28*(1.0-oilMask))
	col = twaspLerpRGB(col, iridCol, oilMask*(0.46+0.24*wear))

	// Rainwater pools flatten the height field; soaked rim transitions smoothly.
	waterHeight := 0.49
	hVal := twaspLerp(baseHeight, waterHeight, puddleMask)
	hVal = twaspLerp(hVal, math.Min(hVal, waterHeight+0.025), dampHalo*0.25)

	// Ultra-low roughness across oil-slicked puddles and damp film.
	rough := twaspLerp(baseRough, 0.22+0.07*porosity, dampHalo)
	rough = twaspLerp(rough, 0.04, puddleMask)
	rough = twaspLerp(rough, 0.03+0.03*(1.0-filmField), oilMask)

	cavity := twaspLerp(baseCavity, 0.04, twaspClamp01(puddleMask+oilMask*0.4))
	return col, hVal, rough, cavity, puddleMask
}

// twaspPeriodicValueNoise computes strictly periodic value noise on [0, 1)^2.
func twaspPeriodicValueNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := twaspWrap01(u) * pf
	y := twaspWrap01(v) * pf
	x0 := int(math.Floor(x)) % period
	y0 := int(math.Floor(y)) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	// Quintic fade curve for C2-continuous derivatives across tile boundaries.
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := twaspHash2(uint64(x0), uint64(y0), seed)
	n10 := twaspHash2(uint64(x1), uint64(y0), seed)
	n01 := twaspHash2(uint64(x0), uint64(y1), seed)
	n11 := twaspHash2(uint64(x1), uint64(y1), seed)

	nx0 := twaspLerp(n00, n10, sx)
	nx1 := twaspLerp(n01, n11, sx)
	return twaspLerp(nx0, nx1, sy)
}

// twaspPeriodicFBM computes multi-octave periodic fractal Brownian motion.
func twaspPeriodicFBM(u, v float64, basePeriod, octaves, lacunarity int, gain float64, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	if lacunarity < 2 {
		lacunarity = 2
	}
	var sum, norm float64
	amp := 1.0
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * twaspPeriodicValueNoise(u, v, period, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= gain
		period *= lacunarity
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// twaspPeriodicRidged computes periodic ridged multifractal noise for mineral grain.
func twaspPeriodicRidged(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	var sum, norm float64
	amp := 1.0
	period := basePeriod
	for i := 0; i < octaves; i++ {
		n := twaspPeriodicValueNoise(u, v, period, seed+uint64(i)*0x517cc1b7)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// twaspPeriodicWorley evaluates periodic 2D Voronoi/Worley distance fields (F1, F2, nearest cell ID).
func twaspPeriodicWorley(u, v float64, period int, seed uint64) (f1, f2 float64, cellID uint64) {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	px := twaspWrap01(u) * pf
	py := twaspWrap01(v) * pf
	ix := int(math.Floor(px)) % period
	iy := int(math.Floor(py)) % period

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		ny := (iy + dy + period) % period
		for dx := -1; dx <= 1; dx++ {
			nx := (ix + dx + period) % period
			cid := uint64(ny*period + nx)
			jx := twaspHash1(cid, seed^0x13579bdf)
			jy := twaspHash1(cid, seed^0x2468ace0)

			fx := float64(ix+dx) + jx
			fy := float64(iy+dy) + jy
			dist := math.Hypot(px-fx, py-fy)

			if dist < f1 {
				f2 = f1
				f1 = dist
				cellID = cid
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2, cellID
}

func twaspHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func twaspHash2(x, y, seed uint64) float64 {
	return twaspHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func twaspSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += twaspRGBDiff(img.NRGBAAt(0, y), img.NRGBAAt(w-1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += twaspRGBDiff(img.NRGBAAt(x, 0), img.NRGBAAt(x, h-1))
		count++
	}
	return sum / float64(count)
}

func twaspRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func twaspWritePNG(path string, img image.Image) error {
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

func twaspWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func twaspLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twaspLerpRGB(a, b twaspRGB, t float64) twaspRGB {
	return twaspRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func twaspScaleRGB(c twaspRGB, s float64) twaspRGB {
	return twaspRGB{
		r: c.r * s,
		g: c.g * s,
		b: c.b * s,
	}
}

func twaspSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twaspClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func twaspClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twaspToByte(v float64) uint8 {
	v = twaspClamp01(v)
	return uint8(math.Round(v * 255.0))
}
