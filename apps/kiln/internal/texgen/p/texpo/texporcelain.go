package texpo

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
	tprclDefaultSize   = 512
	tprclMinSize       = 16
	tprclMaxSize       = 4096
	tprclDefaultRepeat = 3
	tprclMinRepeat     = 1
	tprclMaxRepeat     = 32
	tprclDefaultWear   = 0.15
	tprclDefaultSeed   = int64(42)
)

var tprclStyles = []string{"bone", "ming", "celadon"}

var TexporcelainCommand = &clikit.Command{
	Name:    "texporcelain",
	Summary: "Synthesize seamless procedural glazed porcelain, Ming blue-and-white ceramic, and crackle-glazed jade celadon PBR textures",
	Define:  tprclDefine,
}

type tprclResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tprclOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB tprclRGB
	Wear    float64
	Seed    int64
}

type tprclMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tprclRGB struct {
	r, g, b float64
}

type tprclOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tprclVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID uint64
}

func tprclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&style, "style", "bone", "porcelain glaze `style` ("+strings.Join(tprclStyles, ", ")+")")
	size := clikit.SizeVar(fs, tprclDefaultSize, tprclMinSize, tprclMaxSize)
	fs.IntVar(&repeat, "repeat", tprclDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", tprclMinRepeat, tprclMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint override for the glaze body")
	fs.Float64Var(&wear, "wear", tprclDefaultWear, "surface `wear`, micro-scratches, crazing, and glaze aging factor (0..1)")
	fs.Int64Var(&seed, "seed", tprclDefaultSeed, "deterministic integer `seed` for glaze pooling, crackle, and brushwork")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex porcelain takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex porcelain requires -o <directory>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tprclContains(tprclStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tprclStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tprclMinRepeat || repeat > tprclMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tprclMinRepeat, tprclMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tint = strings.TrimSpace(tint)
		var (
			hasTint bool
			tintRGB tprclRGB
			normHex string
		)
		if tint != "" {
			parsed, canonical, err := tprclParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normHex = canonical
		}

		opts := tprclOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			TintHex: normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tprclSynthesize(opts)
		paths := tprclResolvePaths(outDir)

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
			if err := tprclWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tprclResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texporcelain"},
			OutDir:           outDir,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.TintHex,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tprclContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func tprclParseHexColor(raw string) (tprclRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tprclRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tprclRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tprclRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tprclResolvePaths(outDir string) tprclOutputPaths {
	return tprclOutputPaths{
		albedo:    filepath.Join(outDir, "albedo.png"),
		normal:    filepath.Join(outDir, "normal.png"),
		roughness: filepath.Join(outDir, "roughness.png"),
		ao:        filepath.Join(outDir, "ao.png"),
		height:    filepath.Join(outDir, "height.png"),
	}
}

func tprclWritePNG(path string, img *image.NRGBA) error {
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

func tprclSynthesize(opts tprclOptions) tprclMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tprclRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "ming":
		tprclSynthesizeMing(opts, heights, albedoBuf, roughBuf, cavityBuf)
	case "celadon":
		tprclSynthesizeCeladon(opts, heights, albedoBuf, roughBuf, cavityBuf)
	default: // bone
		tprclSynthesizeBone(opts, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 1.4
	switch opts.Style {
	case "ming":
		normalStrength = 1.8
	case "celadon":
		normalStrength = 3.1
	}
	// Each axis spans one tile, so the slope along it scales with that side.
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

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tprclToByte(nx*0.5 + 0.5),
				G: tprclToByte(ny*0.5 + 0.5),
				B: tprclToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tprclClamp01((localMean - hC) * 2.8)
			ao := tprclClamp01(1.0 - cavityBuf[idx]*0.78 - crevice*0.22)
			aoByte := tprclToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tprclToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tprclClamp01(roughBuf[idx])
			rByte := tprclToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			cr := tprclClamp01(c.r)
			cg := tprclClamp01(c.g)
			cb := tprclClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tprclToByte(cr),
				G: tprclToByte(cg),
				B: tprclToByte(cb),
				A: 255,
			})
			sumLuma += 0.2126*cr + 0.7152*cg + 0.0722*cb
		}
	}

	invTotal := 1.0 / float64(total)
	return tprclMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: tprclSeamlessEdgeDiff(albedoImg),
	}
}

// tprclSynthesizeBone generates luminous warm-white vitrified bone-china porcelain
// with whisper-subtle kiln orange-peel undulation, ultra-glossy vitreous glaze,
// delicate gold-rim pinstripe bands, and subtle kiln pinholes / utensil wear.
func tprclSynthesizeBone(opts tprclOptions, heights []float64, albedo []tprclRGB, rough []float64, cavity []float64) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	baseLight := tprclRGB{0.972, 0.955, 0.918}
	baseWarm := tprclRGB{0.925, 0.896, 0.842}
	if opts.HasTint {
		baseLight = tprclLerpRGB(baseLight, tprclLiftTint(opts.TintRGB, 0.14), 0.72)
		baseWarm = tprclLerpRGB(baseWarm, tprclScaleRGB(opts.TintRGB, 0.90), 0.72)
	}
	goldBright := tprclRGB{0.87, 0.73, 0.34}
	goldShadow := tprclRGB{0.66, 0.51, 0.19}
	scuffTone := tprclLerpRGB(baseWarm, tprclRGB{0.78, 0.75, 0.69}, 0.55)

	pOrange := rep * 6
	if pOrange < 12 {
		pOrange = 12
	}
	pMicro := rep * 14
	if pMicro < 24 {
		pMicro = 24
	}
	pPinhole := rep * 4
	if pPinhole < 6 {
		pPinhole = 6
	}

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		// Periodic band coordinate for delicate bone-china gold-rim pinstripes.
		rv := math.Mod(v*float64(rep), 1.0)

		// Primary gold rim band + companion hairline inner pinstripe.
		dMainRim := math.Abs(rv - 0.10)
		dThinRim := math.Abs(rv - 0.155)
		mainStripe := 1.0 - tprclSmoothstep(0.011, 0.022, dMainRim)
		thinStripe := 1.0 - tprclSmoothstep(0.004, 0.010, dThinRim)
		rimCrevice := (1.0 - tprclSmoothstep(0.018, 0.036, dMainRim)) * (1.0 - mainStripe)

		// Subtle potter's wheel turning harmonic along v.
		wheelWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*float64(rep*4))

		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)
			idx := y*width + x

			// Kiln orange-peel micro-undulation and broad glaze thickness pooling.
			pool := tprclPeriodicFBM(u, v, rep*2, rep*2, 3, seed+11)
			orangePeel := tprclPeriodicFBM(u, v, pOrange, pOrange, 3, seed+37)
			microRipple := tprclPeriodicNoise(u, v, pMicro, pMicro, seed+71)

			// Tiny vitreous kiln pinhole dimples via Voronoi centers.
			vorPin := tprclPeriodicVoronoi(u, v, pPinhole, pPinhole, seed+103)
			pinHash := tprclHashUint64(vorPin.cellID, seed+107)
			pinhole := 0.0
			if pinHash > 0.78 {
				pinhole = 1.0 - tprclSmoothstep(0.03, 0.09, vorPin.f1)
			}

			// Delicate beaded embossing right beside the main gold rim.
			ru := math.Mod(u*float64(rep*8), 1.0)
			beadDist := math.Hypot((ru-0.5)*0.85, (rv-0.13)*14.0)
			beadMask := 1.0 - tprclSmoothstep(0.24, 0.42, beadDist)

			// Gold leaf mask with wear rub-through.
			goldWearNoise := tprclPeriodicFBM(u, v, rep*6, rep*6, 3, seed+149)
			goldMask := math.Max(mainStripe, math.Max(thinStripe*0.92, beadMask*0.75))
			if wear > 0 {
				rubOff := tprclSmoothstep(0.75-wear*0.55, 0.92-wear*0.45, goldWearNoise)
				goldMask *= 1.0 - rubOff*wear*0.75
			}

			// Utensil micro-scratches and matte wear haze.
			scratchA := tprclPeriodicScratch(u, v, rep*3, 1.0, 2.0, seed+191)
			scratchB := tprclPeriodicScratch(u, v, rep*4, 2.0, -1.0, seed+211)
			scratch := math.Max(scratchA, scratchB) * wear
			wearPatch := tprclSmoothstep(0.42, 0.78, tprclPeriodicFBM(u, v, rep*3, rep*3, 4, seed+233)) * wear

			// Assemble height: smooth glossy vitreous baseline + orange peel + raised gold rim - pinholes/scratches.
			h := 0.52 +
				(pool-0.5)*0.18 +
				(orangePeel-0.5)*0.16 +
				(microRipple-0.5)*0.06 +
				(wheelWave-0.5)*0.04 +
				goldMask*0.16 +
				beadMask*0.09 -
				pinhole*0.26 -
				scratch*0.10
			heights[idx] = tprclClamp01(h)

			// Albedo: translucent warm bone china + subtle glaze pooling + burnished gold rim.
			col := tprclLerpRGB(baseWarm, baseLight, tprclClamp01(0.35+pool*0.50+orangePeel*0.15))
			if pinhole > 0 {
				col = tprclScaleRGB(col, 1.0-pinhole*0.16)
			}
			if wearPatch > 0 {
				col = tprclLerpRGB(col, scuffTone, wearPatch*0.28)
			}
			if scratch > 0 {
				col = tprclLerpRGB(col, tprclRGB{0.82, 0.80, 0.77}, scratch*0.35)
			}
			if goldMask > 0.001 {
				goldTone := tprclLerpRGB(goldShadow, goldBright, tprclClamp01(0.45+0.4*microRipple+0.15*pool))
				col = tprclLerpRGB(col, goldTone, goldMask)
			}
			albedo[idx] = col

			// Roughness: ultra-low glossy vitreous glaze (~0.06..0.12), slightly satin gold (~0.24), wear scuffs & scratches.
			r := 0.065 +
				(orangePeel-0.5)*0.025 +
				(1.0-pool)*0.025 +
				goldMask*0.17 +
				pinhole*0.28 +
				wearPatch*0.32 +
				scratch*0.38
			rough[idx] = tprclClamp01(r)

			// Cavity/AO: subtle dimples, rim edge groove, and scratches.
			cav := pinhole*0.72 + rimCrevice*0.22 + scratch*0.25 + wearPatch*0.10
			cavity[idx] = tprclClamp01(cav)
		}
	}
}

// tprclSynthesizeMing generates classic Ming-dynasty Jingdezhen underglaze
// cobalt-blue lotus-scroll & geometric cloud-fretwork painted onto glossy ivory
// porcelain with a crisp specular glass-glaze coat.
func tprclSynthesizeMing(opts tprclOptions, heights []float64, albedo []tprclRGB, rough []float64, cavity []float64) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	ivoryLight := tprclRGB{0.945, 0.938, 0.896}
	ivoryCool := tprclRGB{0.875, 0.878, 0.848}
	if opts.HasTint {
		ivoryLight = tprclLerpRGB(ivoryLight, tprclLiftTint(opts.TintRGB, 0.12), 0.65)
		ivoryCool = tprclLerpRGB(ivoryCool, tprclScaleRGB(opts.TintRGB, 0.88), 0.65)
	}
	cobaltWash := tprclRGB{0.22, 0.39, 0.72}
	cobaltDeep := tprclRGB{0.09, 0.20, 0.52}
	ironSpot := tprclRGB{0.045, 0.085, 0.22}

	pGlaze := rep * 5
	if pGlaze < 10 {
		pGlaze = 10
	}

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)
			idx := y*width + x

			// Subtle hand-painted brush bleed warp so motifs feel organic, not sterile vector art.
			warpU := (tprclPeriodicFBM(u, v, rep*4, rep*4, 3, seed+17) - 0.5) * 0.012
			warpV := (tprclPeriodicFBM(u, v, rep*4, rep*4, 3, seed+31) - 0.5) * 0.012

			pu := tprclWrap01(u*float64(rep) + warpU*float64(rep))
			pv := tprclWrap01(v*float64(rep) + warpV*float64(rep))

			// Layout per tile repeat:
			// [0.00..0.14] & [0.86..1.00]: geometric cloud-fretwork (huiwen key-fret) border + double ruling lines
			// [0.14..0.86]: scrolling lotus vine & symmetrical lotus blossom medallion
			// Anti-aliasing width in motif cells, from the shorter side so it spans at least a pixel on both axes.
			aa := float64(rep) / float64(min(width, height))
			cobaltIntensity, brushEdge := tprclMingMotif(pu, pv, aa)

			// Underglaze brushwork variation and "heaped and piled" su-ma-li iron-cobalt flecks.
			brushVar := tprclPeriodicFBM(u, v, rep*8, rep*8, 3, seed+53)
			ironNoise := tprclPeriodicFBM(u, v, rep*14, rep*14, 3, seed+89)
			ironMask := tprclSmoothstep(0.66, 0.84, ironNoise) * cobaltIntensity

			// Vitreous glass-glaze pooling & orange-peel micro-undulation over the underglaze.
			pool := tprclPeriodicFBM(u, v, rep*2, rep*2, 3, seed+113)
			orangePeel := tprclPeriodicFBM(u, v, pGlaze, pGlaze, 3, seed+137)

			// Wear: faint crazing lines + glaze scuff haze + micro-scratches.
			wearCrazing := 0.0
			if wear > 0.01 {
				vorC := tprclPeriodicVoronoi(u, v, rep*3, rep*3, seed+167)
				wearCrazing = (1.0 - tprclSmoothstep(0.008, 0.022+wear*0.018, vorC.edge)) * wear * 0.75
			}
			wearHaze := tprclSmoothstep(0.45, 0.80, tprclPeriodicFBM(u, v, rep*3, rep*3, 4, seed+199)) * wear
			scratch := tprclPeriodicScratch(u, v, rep*3, 1.0, 2.0, seed+223) * wear

			// Height: smooth glossy glaze dome, subtle thickness shift over cobalt pigment & fretwork, recessed wear crazing.
			h := 0.54 +
				(pool-0.5)*0.16 +
				(orangePeel-0.5)*0.14 +
				cobaltIntensity*0.09 +
				brushEdge*0.05 -
				ironMask*0.06 -
				wearCrazing*0.24 -
				scratch*0.09
			heights[idx] = tprclClamp01(h)

			// Albedo: glossy ivory porcelain base painted with layered cobalt wash + deep cobalt outline + iron spots.
			baseCol := tprclLerpRGB(ivoryCool, ivoryLight, tprclClamp01(0.35+pool*0.50+orangePeel*0.15))
			pigmentTone := tprclLerpRGB(cobaltWash, cobaltDeep, tprclClamp01(0.25+brushEdge*0.45+brushVar*0.40))
			pigmentTone = tprclLerpRGB(pigmentTone, ironSpot, ironMask*0.75)

			col := tprclLerpRGB(baseCol, pigmentTone, cobaltIntensity)
			if wearCrazing > 0 {
				col = tprclLerpRGB(col, tprclRGB{0.42, 0.39, 0.34}, wearCrazing*0.52)
			}
			if wearHaze > 0 {
				col = tprclLerpRGB(col, tprclRGB{0.82, 0.80, 0.74}, wearHaze*0.22)
			}
			albedo[idx] = col

			// Roughness: crisp mirror-gloss glass glaze (~0.07..0.14), slightly rougher on iron flecks and worn crazing/scuffs.
			r := 0.075 +
				(orangePeel-0.5)*0.028 +
				(1.0-pool)*0.024 +
				ironMask*0.14 +
				wearCrazing*0.46 +
				wearHaze*0.30 +
				scratch*0.32
			rough[idx] = tprclClamp01(r)

			// Cavity/AO: subtle pigment-edge depression, iron-spot dimple, and wear crazing.
			cav := ironMask*0.24 + wearCrazing*0.78 + scratch*0.26 + brushEdge*0.08
			cavity[idx] = tprclClamp01(cav)
		}
	}
}

// tprclMingMotif evaluates a seamless [0,1)^2 Ming blue-and-white tile containing
// geometric key-fret border bands, double cobalt ruling lines, a scrolling lotus vine,
// and a multi-petal lotus blossom medallion. Returns (cobaltIntensity, outlineWeight).
func tprclMingMotif(u, v, aa float64) (float64, float64) {
	intensity := 0.0
	outline := 0.0
	feather := math.Max(0.010, aa*1.2)

	// 1. Double cobalt ruling lines framing the top and bottom border bands.
	for _, yLine := range []float64{0.145, 0.180, 0.820, 0.855} {
		d := math.Abs(v - yLine)
		line := 1.0 - tprclSmoothstep(0.004, 0.004+feather, d)
		if line > intensity {
			intensity = line
		}
		if line > outline {
			outline = line
		}
	}

	// 2. Geometric cloud-fretwork (huiwen key-fret) along top [0.032..0.135] and bottom [0.865..0.968].
	// Keeping a clean ivory seam margin near v=0 and v=1 ensures smooth tiling at any resolution.
	if v < 0.138 || v > 0.862 {
		fv := (v - 0.032) / 0.105
		if v > 0.862 {
			fv = (0.968 - v) / 0.105
		}
		if fv > 0.0 && fv < 1.0 {
			// 2 key-fret cells per repeat along u.
			fu := math.Mod(u*2.0, 1.0)
			fret := tprclMingKeyFret(fu, fv, math.Max(0.04, aa*3.0))
			if fret > intensity {
				intensity = fret
			}
			if fret > outline {
				outline = fret * 0.85
			}
		}
	}

	// 3. Central lotus-scroll field [0.165..0.835].
	if v >= 0.15 && v <= 0.85 {
		// Cosine-phased curling lotus stem so slope vanishes cleanly at u=0 and u=1.
		stemY := 0.50 + 0.15*math.Cos(2.0*math.Pi*u)
		dStem := math.Abs(v - stemY)
		stem := 1.0 - tprclSmoothstep(0.011, 0.014+feather, dStem)
		if stem*0.92 > intensity {
			intensity = stem * 0.92
		}
		if stem > outline {
			outline = stem * 0.75
		}

		// Secondary counter-scrolling tendril.
		tendrilY := 0.50 - 0.16*math.Cos(2.0*math.Pi*u)
		dTendril := math.Abs(v - tendrilY)
		tendril := (1.0 - tprclSmoothstep(0.006, 0.009+feather, dTendril)) * 0.78
		if tendril > intensity {
			intensity = tendril
		}

		// Two alternating lotus medallions per tile (at (0.25, 0.52) and (0.75, 0.48)).
		blossoms := [2][3]float64{
			{0.25, 0.52, 0.205},
			{0.75, 0.48, 0.185},
		}
		for _, b := range blossoms {
			du := tprclWrappedDelta(u, b[0])
			dv := v - b[1]
			r := math.Hypot(du, dv)
			theta := math.Atan2(dv, du)
			rad := b[2]

			// Outer 8-petal lotus silhouette.
			petalR := rad * (0.76 + 0.24*math.Pow(0.5+0.5*math.Cos(8.0*theta), 0.7))
			petalFill := 1.0 - tprclSmoothstep(petalR-feather, petalR+feather, r)
			petalRim := tprclSmoothstep(petalR-0.028-feather, petalR-0.008, r) * petalFill

			// Inner 8-petal ring rotated by pi/8 for layered lotus depth.
			innerR := rad * 0.48 * (0.78 + 0.22*math.Cos(8.0*(theta+math.Pi/8.0)))
			innerRim := (1.0 - tprclSmoothstep(0.008, 0.012+feather, math.Abs(r-innerR))) * petalFill

			// Stamen seedpod ring and dot.
			coreDot := 1.0 - tprclSmoothstep(rad*0.14, rad*0.18+feather, r)

			// Petal wash gradient: lighter inside, richer cobalt along petal tips & veins.
			petalWash := petalFill * (0.36 + 0.56*petalRim + 0.35*innerRim)
			vein := (1.0 - tprclSmoothstep(0.06, 0.18, math.Abs(math.Sin(4.0*theta)))) * petalFill * tprclSmoothstep(rad*0.18, rad*0.75, r) * 0.45
			blossomVal := tprclClamp01(math.Max(math.Max(petalWash, coreDot*0.95), vein))
			blossomEdge := tprclClamp01(math.Max(petalRim, math.Max(innerRim, coreDot)))

			if blossomVal > intensity {
				intensity = blossomVal
			}
			if blossomEdge > outline {
				outline = blossomEdge
			}
		}

		// Four curling lotus leaves tucked into the wave troughs.
		leaves := [4][4]float64{
			{0.08, 0.34, 0.55, 0.095},
			{0.46, 0.68, -0.60, 0.095},
			{0.54, 0.31, 0.50, 0.090},
			{0.92, 0.67, -0.55, 0.090},
		}
		for _, lf := range leaves {
			du := tprclWrappedDelta(u, lf[0])
			dv := v - lf[1]
			ca, sa := math.Cos(lf[2]), math.Sin(lf[2])
			lx := (du*ca - dv*sa) / (lf[3] * 1.45)
			ly := (du*sa + dv*ca) / (lf[3] * 0.62)
			// Gently curved almond leaf silhouette.
			ly -= 0.28 * lx * lx
			dLeaf := math.Hypot(lx, ly)
			leafFill := 1.0 - tprclSmoothstep(0.76, 1.0, dLeaf)
			leafEdge := tprclSmoothstep(0.55, 0.82, dLeaf) * leafFill
			leafVal := leafFill * (0.48 + 0.44*leafEdge)
			if leafVal > intensity {
				intensity = leafVal
			}
			if leafEdge > outline {
				outline = leafEdge
			}
		}
	}

	return tprclClamp01(intensity), tprclClamp01(outline)
}

// tprclMingKeyFret evaluates a spiral Chinese huiwen key-fret cell in [0,1)^2.
func tprclMingKeyFret(u, v, feather float64) float64 {
	// Crisp rectangular spiral bars inside a [0,1]x[0,1] fret cell.
	w := 0.095
	stroke := 0.0
	addBar := func(x0, x1, y0, y1 float64) {
		dx := math.Max(0, math.Max(x0-u, u-x1))
		dy := math.Max(0, math.Max(y0-v, v-y1))
		d := math.Hypot(dx, dy)
		val := 1.0 - tprclSmoothstep(0.0, feather, d)
		if val > stroke {
			stroke = val
		}
	}
	// Outer top & left & bottom-right spiral arms.
	addBar(0.10, 0.90, 0.14, 0.14+w)
	addBar(0.10, 0.10+w, 0.14, 0.86)
	addBar(0.10, 0.72, 0.86-w, 0.86)
	addBar(0.72-w, 0.72, 0.38, 0.86)
	addBar(0.30, 0.72, 0.38, 0.38+w)
	addBar(0.30, 0.30+w, 0.38, 0.64)
	addBar(0.30, 0.54, 0.64-w, 0.64)
	return stroke
}

// tprclSynthesizeCeladon generates translucent pale jade-green Song-dynasty
// ge-ware ceramic glaze traversed by a delicate toroidal Voronoi network of
// dark iron-stained primary crackle lines ("iron wire") and secondary golden-ochre
// hairline cracks ("gold thread") with smooth glossy pillowed facets between cracks.
func tprclSynthesizeCeladon(opts tprclOptions, heights []float64, albedo []tprclRGB, rough []float64, cavity []float64) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	jadePale := tprclRGB{0.665, 0.768, 0.686}
	jadeMid := tprclRGB{0.535, 0.662, 0.574}
	jadeDeep := tprclRGB{0.405, 0.535, 0.458}
	if opts.HasTint {
		jadePale = tprclLerpRGB(jadePale, tprclLiftTint(opts.TintRGB, 0.14), 0.74)
		jadeMid = tprclLerpRGB(jadeMid, opts.TintRGB, 0.74)
		jadeDeep = tprclLerpRGB(jadeDeep, tprclScaleRGB(opts.TintRGB, 0.72), 0.74)
	}
	ironCrack := tprclRGB{0.155, 0.135, 0.118}
	goldCrack := tprclRGB{0.52, 0.40, 0.23}

	primaryCells := rep
	if primaryCells < 2 {
		primaryCells = 2
	}
	secondaryCells := primaryCells * 2
	// Anti-aliasing widths in crackle cells, from the shorter side so they span the same pixels on both axes.
	aa1 := float64(primaryCells) / float64(min(width, height)) * 2.8
	aa2 := float64(secondaryCells) / float64(min(width, height)) * 3.0

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)
			idx := y*width + x

			// Subtle domain warp so Voronoi crackle lines curve naturally like cooled ceramic tension fractures.
			warpU := (tprclPeriodicFBM(u, v, primaryCells, primaryCells, 3, seed+19) - 0.5) * (0.14 / float64(primaryCells))
			warpV := (tprclPeriodicFBM(u, v, primaryCells, primaryCells, 3, seed+41) - 0.5) * (0.14 / float64(primaryCells))
			wu := tprclWrap01(u + warpU)
			wv := tprclWrap01(v + warpV)

			// Primary "iron wire" craquelure network.
			vor1 := tprclPeriodicVoronoi(wu, wv, primaryCells, primaryCells, seed+67)
			// Secondary finer "gold thread" sub-crackle network.
			vor2 := tprclPeriodicVoronoi(wu, wv, secondaryCells, secondaryCells, seed+101)

			// Crack widths scale slightly with wear and anti-alias cleanly across resolutions.
			w1Inner := 0.014 + wear*0.012
			w1Outer := math.Max(0.042+wear*0.028, w1Inner+aa1)
			crack1 := 1.0 - tprclSmoothstep(w1Inner, w1Outer, vor1.edge)

			// Faint mineral stain halo bleeding into the translucent glaze beside primary cracks.
			stainHalo := (1.0 - tprclSmoothstep(w1Outer*0.7, w1Outer*3.0, vor1.edge)) * (0.35 + 0.45*wear)

			// Secondary golden-ochre crackle network (finer and slightly shallower).
			w2Inner := 0.008 + wear*0.008
			w2Outer := math.Max(0.028+wear*0.020, w2Inner+aa2)
			crack2 := (1.0 - tprclSmoothstep(w2Inner, w2Outer, vor2.edge)) * (1.0 - crack1*0.65)

			// Per-facet translucent thickness & gentle pillowed dome between cracks.
			facetTone := tprclHashUint64(vor1.cellID, seed+131)
			facetDome := tprclSmoothstep(0.0, 0.28, vor1.edge)

			// Subsurface celadon jade cloudiness & kiln glaze pooling.
			cloud := tprclPeriodicFBM(u, v, rep*2, rep*2, 4, seed+157)
			microBubbles := tprclPeriodicFBM(u, v, rep*10, rep*10, 3, seed+181)
			wearScuff := tprclSmoothstep(0.44, 0.80, tprclPeriodicFBM(u, v, rep*3, rep*3, 4, seed+227)) * wear

			// Height: gently domed glossy facets dropping sharply into primary & secondary crackle troughs.
			h := 0.56 +
				facetDome*0.16 +
				(cloud-0.5)*0.12 +
				(microBubbles-0.5)*0.04 +
				(facetTone-0.5)*0.04 -
				crack1*0.36 -
				crack2*0.18
			heights[idx] = tprclClamp01(h)

			// Albedo: layered translucent pale jade -> deeper pooled jade, stained halos, golden thread, dark iron wire.
			jadeCol := tprclLerpRGB(jadeDeep, jadeMid, tprclClamp01(0.30+cloud*0.60))
			jadeCol = tprclLerpRGB(jadeCol, jadePale, tprclClamp01(facetDome*0.55+microBubbles*0.25+(facetTone-0.5)*0.18))
			jadeCol = tprclLerpRGB(jadeCol, tprclScaleRGB(jadeDeep, 0.82), stainHalo*0.42)
			if wearScuff > 0 {
				jadeCol = tprclLerpRGB(jadeCol, tprclLerpRGB(jadePale, tprclRGB{0.76, 0.78, 0.72}, 0.5), wearScuff*0.25)
			}
			col := tprclLerpRGB(jadeCol, goldCrack, crack2*0.72)
			col = tprclLerpRGB(col, ironCrack, crack1*0.92)
			albedo[idx] = col

			// Roughness: smooth glossy facets (~0.08..0.14) vs matte stained crackle troughs (~0.72..0.88).
			r := 0.085 +
				(1.0-facetDome)*0.04 +
				(microBubbles-0.5)*0.025 +
				stainHalo*0.08 +
				crack2*0.44 +
				crack1*0.72 +
				wearScuff*0.30
			rough[idx] = tprclClamp01(r)

			// Cavity/AO: crisp deep hairline shadows in iron & gold craquelure grooves.
			cav := crack1*0.90 + crack2*0.52 + stainHalo*0.12 + wearScuff*0.08
			cavity[idx] = tprclClamp01(cav)
		}
	}
}

// tprclPeriodicVoronoi evaluates seamless toroidal Voronoi distances F1, F2,
// edge distance (F2 - F1), and winning cell ID across a (px, py) cell lattice.
func tprclPeriodicVoronoi(u, v float64, px, py int, seed int64) tprclVoronoiSample {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1 := 1e9
	f2 := 1e9
	var bestID uint64

	for dy := -1; dy <= 1; dy++ {
		cy := iy + dy
		wy := tprclModInt(cy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			wx := tprclModInt(cx, px)

			jx := 0.15 + 0.70*tprclHashFloat(wx, wy, seed)
			jy := 0.15 + 0.70*tprclHashFloat(wx, wy, seed+7919)

			pxPos := float64(cx) + jx
			pyPos := float64(cy) + jy
			dist := math.Hypot(x-pxPos, y-pyPos)
			if dist < f1 {
				f2 = f1
				f1 = dist
				bestID = uint64(wy)*uint64(px) + uint64(wx)
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return tprclVoronoiSample{
		f1:     f1,
		f2:     f2,
		edge:   f2 - f1,
		cellID: bestID,
	}
}

// tprclPeriodicScratch generates fine seamless directional glaze utensil scratches.
func tprclPeriodicScratch(u, v float64, period int, kx, ky float64, seed int64) float64 {
	if period < 1 {
		period = 1
	}
	// Integer-ratio projection preserves strict periodicity on [0,1)^2.
	s := tprclWrap01(u*kx + v*ky)
	t := tprclWrap01(u*(-ky) + v*kx)
	lineVal := tprclPeriodicNoise(s, t, period*12, period*2, seed)
	mask := tprclSmoothstep(0.62, 0.88, tprclPeriodicNoise(u, v, period*2, period*2, seed+59))
	return tprclSmoothstep(0.86, 0.96, lineVal) * mask
}

func tprclSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		iL := img.PixOffset(0, y)
		iR := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iL+c])-float64(img.Pix[iR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(x, 0)
		iB := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iT+c])-float64(img.Pix[iB+c])) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tprclPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	amp := 0.5
	total := 0.0
	norm := 0.0
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		total += amp * tprclPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func tprclPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tprclModInt(x0, px)
	iy0 := tprclModInt(y0, py)
	ix1 := tprclModInt(x0+1, px)
	iy1 := tprclModInt(y0+1, py)

	n00 := tprclHashFloat(ix0, iy0, seed)
	n10 := tprclHashFloat(ix1, iy0, seed)
	n01 := tprclHashFloat(ix0, iy1, seed)
	n11 := tprclHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tprclHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tprclHashUint64(id uint64, seed int64) float64 {
	h := id*0x9e3779b97f4a7c15 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tprclModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tprclWrap01(v float64) float64 {
	r := math.Mod(v, 1.0)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tprclWrappedDelta(a, b float64) float64 {
	d := a - b
	if d > 0.5 {
		d -= 1.0
	} else if d < -0.5 {
		d += 1.0
	}
	return d
}

func tprclLiftTint(c tprclRGB, amount float64) tprclRGB {
	return tprclRGB{
		r: tprclClamp01(c.r + (1.0-c.r)*amount),
		g: tprclClamp01(c.g + (1.0-c.g)*amount),
		b: tprclClamp01(c.b + (1.0-c.b)*amount),
	}
}

func tprclLerpRGB(a, b tprclRGB, t float64) tprclRGB {
	return tprclRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tprclScaleRGB(c tprclRGB, s float64) tprclRGB {
	return tprclRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tprclSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tprclClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tprclClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tprclToByte(v float64) uint8 {
	c := tprclClamp01(v)
	return uint8(math.Round(c * 255.0))
}
