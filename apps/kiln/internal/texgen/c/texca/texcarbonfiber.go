package texca

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	txcfDefaultSize  = 512
	txcfMinSize      = 16
	txcfMaxSize      = 4096
	txcfDefaultCells = 8
	txcfMinCells     = 2
	txcfMaxCells     = 64
	txcfDefaultGloss = 0.85
	txcfDefaultSeed  = int64(42)
)

var txcfPresets = []string{"twill", "plain", "forged", "kevlar", "dry", "tinted"}
var txcfTints = []string{"charcoal", "red", "blue", "gold", "green"}

var TexcarbonfiberCommand = &clikit.Command{
	Name:    "texcarbonfiber",
	Summary: "Synthesize seamless procedural carbon-fiber composite PBR textures (twill, plain, forged, kevlar, dry, tinted) and bright silver-tow twill, plain, kevlar, forged and hex tech-mesh maps",
	Define:  txcfDefine,
	Out:     clikit.OutByStyle,
}

type txcfResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	Metallic         string  `json:"metallic"`
	Height           string  `json:"height"`
	AO               string  `json:"ao"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Preset           string  `json:"preset"`
	Cells            int     `json:"cells"`
	Gloss            float64 `json:"gloss"`
	Tint             string  `json:"tint"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type txcfOptions struct {
	Width  int
	Height int
	Preset string
	Cells  int
	Gloss  float64
	Tint   string
	Seed   int64
}

type txcfMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	Metallic         *image.NRGBA
	Height           *image.NRGBA
	AO               *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type txcfRGB struct {
	r, g, b float64
}

type txcfFlake struct {
	cx, cy  float64
	angle   float64
	cosA    float64
	sinA    float64
	rx, ry  float64
	elev    float64
	glint   float64
	tone    float64
	phase   float64
	density float64
}

func txcfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		preset    string
		cells     int
		gloss     float64
		tint      string
		seed      int64
		wear      float64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "with "+strings.Join(mediaexr.ListTexCarbonStyles(), ", ")+", output PNG `file` of the map -mode names; with the other styles, "+strings.ReplaceAll(clikit.MapsUsage("albedo", "normal", "roughness", "metallic", "height", "ao"), "`", "")+" (required)")
	fs.StringVar(&preset, "style", "twill", "carbon-fiber composite `style` ("+strings.Join(txcfPresets, ", ")+"), or scuffed-twill (glossy 2x2 twill), scuffed-kevlar (plain-weave carbon-Kevlar hybrid) or scuffed-forged (marbled chopped tow), which wear their clearcoat with -wear and take no -gloss")
	size := clikit.SizeVar(fs, txcfDefaultSize, txcfMinSize, txcfMaxSize)
	fs.IntVar(&cells, "cells", txcfDefaultCells, fmt.Sprintf("weave or flake `repeats` per tile (%d..%d; %d..%d with the scuffed styles)", txcfMinCells, txcfMaxCells, tcbwvMinRepeat, tcbwvMaxRepeat))
	fs.Float64Var(&gloss, "gloss", txcfDefaultGloss, "clearcoat `glossiness` (0..1; uses style default when omitted)")
	fs.StringVar(&tint, "tint", "charcoal", "clearcoat or resin `tint` ("+strings.Join(txcfTints, ", ")+"); with the scuffed styles none by default, also crimson, cobalt, emerald or #RRGGBB")
	fs.Float64Var(&wear, "wear", tcbwvDefaultWear, fmt.Sprintf("with the scuffed styles, clearcoat micro-scratch, scuffing, and resin-haze `wear` (%g..%g)", tcbwvMinWear, tcbwvMaxWear))
	fs.Int64Var(&seed, "seed", txcfDefaultSeed, "deterministic integer `seed` for fiber and flake variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tcrbVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(outPrefix, true); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex carbonfiber takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex carbonfiber requires -o <folder or albedo.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if key := strings.ToLower(strings.TrimSpace(preset)); txcfWeavePresets[key] != "" {
			return tcbwvRun(a, set, txcfWeaveArgs{preset: key, outPath: outPrefix, tintStr: tint, size: size, repeat: cells, wear: wear, seed: seed, asJSON: asJSON})
		}
		if set["wear"] {
			return clikit.Usagef("-wear applies to -style scuffed-twill, scuffed-kevlar and scuffed-forged only")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !txcfIsValidPreset(preset) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(slices.Concat(txcfPresets, []string{"scuffed-twill", "scuffed-kevlar", "scuffed-forged"}), tcrbVariant), ", "), preset)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !txcfIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(txcfTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if cells < txcfMinCells || cells > txcfMaxCells {
			return clikit.Usagef("-cells must be between %d and %d, got %d", txcfMinCells, txcfMaxCells, cells)
		}
		if math.IsNaN(gloss) || math.IsInf(gloss, 0) || gloss < 0 || gloss > 1 {
			return clikit.Usagef("-gloss must be between 0 and 1, got %v", gloss)
		}

		glossExplicit := false
		tintExplicit := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "gloss":
				glossExplicit = true
			case "tint":
				tintExplicit = true
			}
		})

		if !glossExplicit {
			gloss = txcfPresetDefaultGloss(preset)
		}
		if !tintExplicit && preset == "tinted" {
			tint = "red"
		}

		opts := txcfOptions{
			Width:  size.W,
			Height: size.H,
			Preset: preset,
			Cells:  cells,
			Gloss:  gloss,
			Tint:   tint,
			Seed:   seed,
		}

		maps := txcfSynthesize(opts)
		paths := txcfResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.metallic, maps.Metallic},
			{paths.height, maps.Height},
			{paths.ao, maps.AO},
		}
		for _, item := range toWrite {
			if err := txcfWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := txcfResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcarbonfiber"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			Metallic:         paths.metallic,
			Height:           paths.height,
			AO:               paths.ao,
			Resolution:       [2]int{opts.Width, opts.Height},
			Preset:           opts.Preset,
			Cells:            opts.Cells,
			Gloss:            opts.Gloss,
			Tint:             opts.Tint,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, cells=%d, gloss=%.2f, tint=%s, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Preset, opts.Cells, opts.Gloss, opts.Tint, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type txcfOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	metallic  string
	height    string
	ao        string
}

func txcfResolvePaths(outPrefix string) txcfOutputPaths {
	return txcfOutputPaths{
		albedo:    clikit.MapPath(outPrefix, "albedo"),
		normal:    clikit.MapPath(outPrefix, "normal"),
		roughness: clikit.MapPath(outPrefix, "roughness"),
		metallic:  clikit.MapPath(outPrefix, "metallic"),
		height:    clikit.MapPath(outPrefix, "height"),
		ao:        clikit.MapPath(outPrefix, "ao"),
	}
}

func txcfIsValidPreset(p string) bool {
	for _, v := range txcfPresets {
		if p == v {
			return true
		}
	}
	return false
}

func txcfIsValidTint(t string) bool {
	for _, v := range txcfTints {
		if t == v {
			return true
		}
	}
	return false
}

func txcfPresetDefaultGloss(preset string) float64 {
	switch preset {
	case "twill":
		return 0.85
	case "plain":
		return 0.80
	case "forged":
		return 0.90
	case "kevlar":
		return 0.65
	case "dry":
		return 0.15
	case "tinted":
		return 0.92
	default:
		return txcfDefaultGloss
	}
}

func txcfTintPalette(tint string) (base, sheen, valley txcfRGB) {
	switch tint {
	case "red":
		return txcfRGB{0.18, 0.04, 0.05}, txcfRGB{0.52, 0.11, 0.14}, txcfRGB{0.05, 0.015, 0.02}
	case "blue":
		return txcfRGB{0.04, 0.09, 0.20}, txcfRGB{0.13, 0.28, 0.54}, txcfRGB{0.015, 0.03, 0.07}
	case "gold":
		return txcfRGB{0.18, 0.14, 0.05}, txcfRGB{0.52, 0.40, 0.14}, txcfRGB{0.05, 0.04, 0.015}
	case "green":
		return txcfRGB{0.04, 0.15, 0.09}, txcfRGB{0.13, 0.40, 0.23}, txcfRGB{0.015, 0.05, 0.03}
	default: // charcoal
		return txcfRGB{0.075, 0.082, 0.095}, txcfRGB{0.23, 0.25, 0.28}, txcfRGB{0.025, 0.028, 0.032}
	}
}

func txcfSynthesize(opts txcfOptions) txcfMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]txcfRGB, total)
	roughBuf := make([]float64, total)
	metalBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	if opts.Preset == "forged" {
		txcfSynthesizeForged(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, metalBuf, cavityBuf)
	} else {
		txcfSynthesizeWeave(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, metalBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	metalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.4
	switch opts.Preset {
	case "dry":
		normalStrength = 3.2
	case "forged":
		normalStrength = 1.9
	case "tinted":
		normalStrength = 2.0
	}
	// Scale normal gradient strength inversely with pixel spacing relative to 512 baseline.
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.75)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.75)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic Sobel finite differences for strictly seamless normal map.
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

			// Blend subtle anisotropic fiber-axis tilt so warp/weft catch light distinctly.
			nx := -dx + anisoX[idx]*0.12
			ny := -dy + anisoY[idx]*0.12
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: txcfToByte(nx*0.5 + 0.5),
				G: txcfToByte(ny*0.5 + 0.5),
				B: txcfToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Ambient occlusion from weave cavity + local wrapped height depression.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := txcfClamp01((localMean - hC) * 2.2)
			ao := txcfClamp01(1.0 - cavityBuf[idx]*0.58 - crevice*0.28)
			aoByte := txcfToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := txcfToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := txcfClamp01(roughBuf[idx])
			rByte := txcfToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			mVal := txcfClamp01(metalBuf[idx])
			mByte := txcfToByte(mVal)
			metalImg.SetNRGBA(x, y, color.NRGBA{R: mByte, G: mByte, B: mByte, A: 255})

			c := albedoBuf[idx]
			rC := txcfClamp01(c.r)
			gC := txcfClamp01(c.g)
			bC := txcfClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: txcfToByte(rC),
				G: txcfToByte(gC),
				B: txcfToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := txcfSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return txcfMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		Metallic:         metalImg,
		Height:           heightImg,
		AO:               aoImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

func txcfSynthesizeWeave(
	opts txcfOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []txcfRGB,
	roughBuf, metalBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	isPlain := opts.Preset == "plain"
	isKevlar := opts.Preset == "kevlar"
	isDry := opts.Preset == "dry"
	isTinted := opts.Preset == "tinted"

	// 2x2 twill repeats every 4 tows; 1x1 plain repeats every 2 tows.
	// Multiplying cells by the unit repeat guarantees exact tileability.
	tows := opts.Cells * 4
	if isPlain {
		tows = opts.Cells * 2
	}
	towsF := float64(tows)

	baseCol, sheenCol, valleyCol := txcfTintPalette(opts.Tint)
	if isTinted && opts.Tint == "charcoal" {
		// Explicit charcoal tint on tinted preset keeps deep smoked clearcoat contrast.
		sheenCol = txcfRGB{0.27, 0.29, 0.33}
	}
	kevlarBase := txcfRGB{0.62, 0.47, 0.09}
	kevlarSheen := txcfRGB{0.88, 0.71, 0.19}

	// Filament count per tow adapts smoothly while staying integer-periodic.
	filaments := 10.0
	if isDry {
		filaments = 14.0
	}
	filamentAmp := 0.065
	if isDry {
		filamentAmp = 0.115
	} else if isTinted {
		filamentAmp = 0.045
	}

	// Base roughness range driven by gloss (0=matte, 1=mirror clearcoat).
	clearcoatRough := txcfLerp(0.72, 0.08, opts.Gloss)
	if isDry {
		clearcoatRough = txcfLerp(0.86, 0.34, opts.Gloss)
	}

	seedU := uint64(opts.Seed)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v * towsF
		iy := int(math.Floor(gy)) % tows
		fy := gy - math.Floor(gy)

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u * towsF
			ix := int(math.Floor(gx)) % tows
			fx := gx - math.Floor(gx)

			var isWarp bool
			var archLong, archCross, fCross, fLong float64

			if isPlain {
				isWarp = (ix+iy)%2 == 0
				if isWarp {
					fCross = fx
					fLong = fy
					archCross = math.Pow(math.Sin(math.Pi*fx), 0.55)
					archLong = math.Sin(math.Pi * fy)
				} else {
					fCross = fy
					fLong = fx
					archCross = math.Pow(math.Sin(math.Pi*fy), 0.55)
					archLong = math.Sin(math.Pi * fx)
				}
			} else {
				// 2x2 diagonal twill: phase 0,1 = warp over; phase 2,3 = weft over.
				phase := (ix + iy) % 4
				isWarp = phase < 2
				if isWarp {
					fCross = fx
					sLong := (float64(phase) + fy) * 0.5
					fLong = sLong
					archCross = math.Pow(math.Sin(math.Pi*fx), 0.52)
					archLong = math.Sin(math.Pi * sLong)
				} else {
					fCross = fy
					sLong := (float64(phase-2) + fx) * 0.5
					fLong = sLong
					archCross = math.Pow(math.Sin(math.Pi*fy), 0.52)
					archLong = math.Sin(math.Pi * sLong)
				}
			}

			// Subtle gap between adjacent tows where resin pools.
			edgeGap := txcfSmoothstep(0.03, 0.14, fCross) * txcfSmoothstep(0.03, 0.14, 1.0-fCross)

			// Periodic micro-filament striations along the tow direction.
			towID := ix
			if !isWarp {
				towID = iy + tows
			}
			towPhase := txcfHash1(uint64(towID), seedU^0x51a7) * 2 * math.Pi
			strandWave := 0.5 + 0.5*math.Sin(2*math.Pi*filaments*fCross+towPhase)
			microNoise := txcfPeriodicNoise(u, v, tows*2, seedU^0x9e37)

			// Primary tow dome height + under-weave floor + filament ridges.
			dome := archCross * math.Pow(archLong, 0.65) * edgeGap
			heightVal := 0.12 + 0.76*dome + filamentAmp*(strandWave-0.5)*dome + 0.03*(microNoise-0.5)
			heightVal = txcfClamp01(heightVal)

			// Anisotropic specular response: warp and weft reflect light at 90 degrees apart.
			// Longitudinal slope determines where the bright specular band sits along each tow.
			slopeLong := math.Cos(math.Pi * fLong)
			glint := txcfClamp01(0.5 + 0.5*slopeLong)
			if isWarp {
				glint = 0.25 + 0.75*glint
			} else {
				glint = 0.15 + 0.55*(1.0-glint)
			}
			// Add filament sparkle modulation.
			glint = txcfClamp01(glint*(0.84+0.32*strandWave) + 0.08*(microNoise-0.5))

			var cBase, cSheen txcfRGB
			isAramidTow := isKevlar && !isWarp
			if isAramidTow {
				cBase = kevlarBase
				cSheen = kevlarSheen
			} else {
				cBase = baseCol
				cSheen = sheenCol
			}

			// Mix tow base and anisotropic sheen, then blend toward dark resin valley.
			towColor := txcfLerpRGB(cBase, cSheen, glint*0.82)
			if isTinted {
				// Tinted clearcoat deepens chroma on highlights while keeping valleys dark.
				towColor = txcfLerpRGB(towColor, cSheen, 0.22*opts.Gloss*dome)
			}
			pixelCol := txcfLerpRGB(valleyCol, towColor, txcfClamp01(0.22+0.78*dome))

			// Roughness: resin valleys are smoother under clearcoat, rougher in dry carbon.
			rough := clearcoatRough + (1.0-strandWave)*0.07*(1.0-0.55*opts.Gloss) + (microNoise-0.5)*0.04
			if isAramidTow {
				rough += 0.16 * (1.0 - 0.35*opts.Gloss)
			}
			if !isDry {
				// Glossy resin pools slightly lower roughness in interstitial valleys.
				rough = txcfLerp(clearcoatRough*0.78, rough, dome)
			} else {
				// Dry carbon valleys trap dust and stay matte.
				rough = txcfLerp(math.Min(0.95, clearcoatRough+0.12), rough, dome)
			}
			rough = txcfClamp01(rough)

			// Metallic: dielectric resin clearcoat with slight graphite conductivity on crests.
			metal := 0.0
			if !isAramidTow {
				baseMetal := 0.12 * (1.0 - 0.55*opts.Gloss)
				if isDry {
					baseMetal = 0.22
				}
				metal = baseMetal * dome * (0.7 + 0.3*strandWave)
			}

			idx := y*w + x
			heights[idx] = heightVal
			if isWarp {
				anisoX[idx] = (fCross - 0.5) * 0.6
				anisoY[idx] = slopeLong * 0.8
			} else {
				anisoX[idx] = slopeLong * 0.8
				anisoY[idx] = (fCross - 0.5) * 0.6
			}
			albedoBuf[idx] = pixelCol
			roughBuf[idx] = rough
			metalBuf[idx] = txcfClamp01(metal)
			cavityBuf[idx] = 1.0 - dome
		}
	}
}

func txcfSynthesizeForged(
	opts txcfOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []txcfRGB,
	roughBuf, metalBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	grid := opts.Cells
	gridF := float64(grid)
	seedU := uint64(opts.Seed)

	// Build a periodic grid of chopped carbon fiber flakes (2 flakes per cell for rich overlap).
	const flakesPerCell = 2
	flakes := make([]txcfFlake, grid*grid*flakesPerCell)
	for cy := 0; cy < grid; cy++ {
		for cx := 0; cx < grid; cx++ {
			for k := 0; k < flakesPerCell; k++ {
				id := uint64((cy*grid+cx)*flakesPerCell + k)
				h1 := txcfHash1(id, seedU^0x12345)
				h2 := txcfHash1(id, seedU^0x6789a)
				h3 := txcfHash1(id, seedU^0xbcdef)
				h4 := txcfHash1(id, seedU^0x31415)
				h5 := txcfHash1(id, seedU^0x27182)
				h6 := txcfHash1(id, seedU^0x99abc)

				angle := h3 * math.Pi
				// Anisotropic glint depends on fiber orientation angle relative to grazing light.
				glint := 0.5 + 0.5*math.Cos(2.0*angle-0.6)
				flakes[id] = txcfFlake{
					cx:      float64(cx) + h1,
					cy:      float64(cy) + h2,
					angle:   angle,
					cosA:    math.Cos(angle),
					sinA:    math.Sin(angle),
					rx:      0.55 + 0.55*h4,
					ry:      0.24 + 0.26*h5,
					elev:    0.25 + 0.65*h6,
					glint:   glint,
					tone:    h4,
					phase:   h5 * 2 * math.Pi,
					density: 10.0 + 8.0*h6,
				}
			}
		}
	}

	baseCol, sheenCol, valleyCol := txcfTintPalette(opts.Tint)
	clearcoatRough := txcfLerp(0.62, 0.07, opts.Gloss)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		py := v * gridF
		cy0 := int(math.Floor(py)) % grid

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			px := u * gridF
			cx0 := int(math.Floor(px)) % grid

			bestScore := -1.0
			secondScore := -1.0
			var bestFlake txcfFlake
			var bestLocalU, bestLocalV, bestMask float64

			// Check periodic 3x3 neighborhood so every flake wraps seamlessly across tile edges.
			for dy := -1; dy <= 1; dy++ {
				ny := (cy0 + dy + grid) % grid
				for dx := -1; dx <= 1; dx++ {
					nx := (cx0 + dx + grid) % grid
					baseIdx := (ny*grid + nx) * flakesPerCell
					for k := 0; k < flakesPerCell; k++ {
						fl := flakes[baseIdx+k]
						// Minimum-image periodic displacement in [ -gridF/2, gridF/2 ].
						ddx := px - fl.cx
						if ddx > gridF*0.5 {
							ddx -= gridF
						} else if ddx < -gridF*0.5 {
							ddx += gridF
						}
						ddy := py - fl.cy
						if ddy > gridF*0.5 {
							ddy -= gridF
						} else if ddy < -gridF*0.5 {
							ddy += gridF
						}

						// Rotate into flake's local fiber coordinate frame.
						lu := ddx*fl.cosA + ddy*fl.sinA
						lv := -ddx*fl.sinA + ddy*fl.cosA

						// Rounded rectangular chopped-flake distance.
						qx := math.Abs(lu)/fl.rx - 0.65
						qy := math.Abs(lv)/fl.ry - 0.65
						dist := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0)
						mask := 1.0 - txcfSmoothstep(-0.08, 0.22, dist)
						if mask <= 0 {
							continue
						}

						score := fl.elev*0.65 + mask*0.55
						if score > bestScore {
							secondScore = bestScore
							bestScore = score
							bestFlake = fl
							bestLocalU = lu
							bestLocalV = lv
							bestMask = mask
						} else if score > secondScore {
							secondScore = score
						}
					}
				}
			}

			microNoise := txcfPeriodicNoise(u, v, grid*4, seedU^0xf00d)
			idx := y*w + x

			if bestScore < 0 {
				// Pure dark resin pocket between flakes.
				heights[idx] = 0.18 + 0.04*microNoise
				albedoBuf[idx] = valleyCol
				roughBuf[idx] = txcfClamp01(clearcoatRough * 0.85)
				metalBuf[idx] = 0.02
				cavityBuf[idx] = 0.85
				continue
			}

			// Parallel carbon micro-filaments running along the flake's local U axis.
			strand := 0.5 + 0.5*math.Sin(bestLocalV*bestFlake.density*math.Pi+bestFlake.phase)
			// Seam emphasis where two overlapping flakes meet.
			overlapGap := 0.0
			if secondScore > 0 {
				overlapGap = txcfClamp01(1.0 - (bestScore-secondScore)*6.0)
			}

			hVal := 0.25 + 0.52*bestFlake.elev*bestMask + 0.08*(strand-0.5)*bestMask - 0.08*overlapGap + 0.03*(microNoise-0.5)
			hVal = txcfClamp01(hVal)

			// Anisotropic marble-flake reflectance: some flakes flash bright graphite, others stay deep charcoal.
			sheenAmt := txcfClamp01(bestFlake.glint*(0.65+0.35*strand) + 0.14*(bestFlake.tone-0.5) + 0.06*(microNoise-0.5))
			flakeCol := txcfLerpRGB(baseCol, sheenCol, sheenAmt)
			pixelCol := txcfLerpRGB(valleyCol, flakeCol, txcfClamp01(0.30+0.70*bestMask))

			rough := clearcoatRough + (1.0-strand)*0.06*(1.0-0.5*opts.Gloss) + overlapGap*0.05 + (microNoise-0.5)*0.03
			metal := 0.14 * (1.0 - 0.5*opts.Gloss) * bestMask * (0.65 + 0.35*bestFlake.glint)

			heights[idx] = hVal
			anisoX[idx] = bestFlake.cosA * (0.4 + 0.4*math.Sin(bestLocalU*2.0))
			anisoY[idx] = bestFlake.sinA * (0.4 + 0.4*math.Sin(bestLocalU*2.0))
			albedoBuf[idx] = pixelCol
			roughBuf[idx] = txcfClamp01(rough)
			metalBuf[idx] = txcfClamp01(metal)
			cavityBuf[idx] = txcfClamp01((1.0-bestMask)*0.75 + overlapGap*0.35)
		}
	}
}

func txcfPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := u * pf
	y := v * pf
	x0 := int(math.Floor(x)) % period
	y0 := int(math.Floor(y)) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := txcfHash2(uint64(x0), uint64(y0), seed)
	n10 := txcfHash2(uint64(x1), uint64(y0), seed)
	n01 := txcfHash2(uint64(x0), uint64(y1), seed)
	n11 := txcfHash2(uint64(x1), uint64(y1), seed)

	nx0 := txcfLerp(n00, n10, sx)
	nx1 := txcfLerp(n01, n11, sx)
	return txcfLerp(nx0, nx1, sy)
}

func txcfHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func txcfHash2(x, y, seed uint64) float64 {
	return txcfHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func txcfSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += txcfRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += txcfRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func txcfRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func txcfWritePNG(path string, img image.Image) error {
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

func txcfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txcfLerpRGB(a, b txcfRGB, t float64) txcfRGB {
	return txcfRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func txcfSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := txcfClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func txcfClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func txcfToByte(v float64) uint8 {
	v = txcfClamp01(v)
	return uint8(math.Round(v * 255.0))
}
