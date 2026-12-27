package texr

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/t/text"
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
	trbmtDefaultStyle  = "gym"
	trbmtDefaultSize   = 512
	trbmtMinSize       = 16
	trbmtMaxSize       = 4096
	trbmtDefaultRepeat = 4
	trbmtMinRepeat     = 1
	trbmtMaxRepeat     = 32
	trbmtDefaultTint   = "charcoal"
	trbmtDefaultWear   = 0.25
	trbmtDefaultSeed   = int64(42)
)

var trbmtStyles = []string{"gym", "drainage", "ribbed", "puzzle"}
var trbmtNamedTints = []string{"charcoal", "slate", "navy", "terracotta", "forest"}

var TexrubbermatCommand = &clikit.Command{
	Name:    "texrubbermat",
	Summary: "Synthesize seamless procedural rubber floor PBR textures: speckled gym mats and tiles, holed drainage mats, ribbed anti-slip runners, coin-stud flooring, truck-bed liner and interlocking puzzle tiles",
	Define:  trbmtDefine,
	Out:     clikit.OutMaps,
}

// trbmtVariants are the generators merged into gen tex rubbermat, and the gym floor of gen tex trackrubber.
var trbmtVariants = []clikit.Variant{trbrgVariant, trbrrVariant, text.TextrackrubberGym}

type trbmtResult struct {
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type trbmtOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type trbmtMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	AO               *image.Gray
	Height           *image.Gray
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type trbmtRGB struct {
	r, g, b float64
}

type trbmtOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func trbmtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&style, "style", trbmtDefaultStyle, "rubber floor `style` ("+strings.Join(trbmtStyles, ", ")+")")
	size := clikit.SizeVar(fs, trbmtDefaultSize, trbmtMinSize, trbmtMaxSize)
	fs.IntVar(&repeat, "repeat", trbmtDefaultRepeat, fmt.Sprintf("pattern tile `repeat` count per edge (%d..%d)", trbmtMinRepeat, trbmtMaxRepeat))
	fs.StringVar(&tint, "tint", trbmtDefaultTint, "base rubber `tint` ("+strings.Join(trbmtNamedTints, ", ")+" or #RRGGBB)")
	fs.Float64Var(&wear, "wear", trbmtDefaultWear, "surface scuffing, dust, and traffic `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", trbmtDefaultSeed, "deterministic integer `seed` for rubber grain and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", trbmtVariants...)
	fs.Lookup("style").Usage += "; kiln gen tex foammat makes foam puzzle mats"

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex rubbermat takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex rubbermat requires -o <folder or albedo.png>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !trbmtIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(trbmtStyles, trbmtVariants...), ", "), style)
		}

		tintClean := strings.ToLower(strings.TrimSpace(tint))
		if _, err := trbmtParseTint(tintClean); err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < trbmtMinRepeat || repeat > trbmtMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", trbmtMinRepeat, trbmtMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := trbmtOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tintClean,
			Wear:   wear,
			Seed:   seed,
		}

		maps := trbmtSynthesize(opts)
		paths := trbmtResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := trbmtWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := trbmtResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texrubbermat"},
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
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trbmtIsValidStyle(s string) bool {
	for _, v := range trbmtStyles {
		if s == v {
			return true
		}
	}
	return false
}

func trbmtParseTint(tint string) (trbmtRGB, error) {
	switch tint {
	case "charcoal":
		return trbmtRGB{0.115, 0.118, 0.125}, nil
	case "slate":
		return trbmtRGB{0.21, 0.23, 0.26}, nil
	case "navy":
		return trbmtRGB{0.11, 0.17, 0.28}, nil
	case "terracotta":
		return trbmtRGB{0.34, 0.16, 0.13}, nil
	case "forest":
		return trbmtRGB{0.12, 0.23, 0.16}, nil
	}
	if strings.HasPrefix(tint, "#") && len(tint) == 7 {
		v, err := strconv.ParseUint(tint[1:], 16, 32)
		if err != nil {
			return trbmtRGB{}, fmt.Errorf("invalid hex color %q", tint)
		}
		return trbmtRGB{
			r: float64((v>>16)&0xff) / 255.0,
			g: float64((v>>8)&0xff) / 255.0,
			b: float64(v&0xff) / 255.0,
		}, nil
	}
	return trbmtRGB{}, fmt.Errorf("must be one of %s or #RRGGBB, got %q", strings.Join(trbmtNamedTints, ", "), tint)
}

func trbmtResolvePaths(outPrefix string) trbmtOutputPaths {
	return trbmtOutputPaths{
		albedo:    clikit.MapPath(outPrefix, "albedo"),
		normal:    clikit.MapPath(outPrefix, "normal"),
		roughness: clikit.MapPath(outPrefix, "roughness"),
		ao:        clikit.MapPath(outPrefix, "ao"),
		height:    clikit.MapPath(outPrefix, "height"),
	}
}

func trbmtWritePNG(path string, img image.Image) error {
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
		return fmt.Errorf("encode PNG %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func trbmtSynthesize(opts trbmtOptions) trbmtMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	baseTint, err := trbmtParseTint(opts.Tint)
	if err != nil {
		baseTint = trbmtRGB{0.115, 0.118, 0.125}
	}

	heights := make([]float64, total)
	albedoBuf := make([]trbmtRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "drainage":
		trbmtSynthesizeDrainage(opts, baseTint, heights, albedoBuf, roughBuf, cavityBuf)
	case "ribbed":
		trbmtSynthesizeRibbed(opts, baseTint, heights, albedoBuf, roughBuf, cavityBuf)
	case "puzzle":
		trbmtSynthesizePuzzle(opts, baseTint, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		trbmtSynthesizeGym(opts, baseTint, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	switch opts.Style {
	case "drainage":
		normalStrength = 3.4
	case "ribbed":
		normalStrength = 3.1
	case "puzzle":
		normalStrength = 2.4
	}
	// Each axis spans one tile, so the slope scales with that axis's side.
	gradScaleX := min(max(normalStrength*(float64(w)/512.0), 0.85), normalStrength*2.5)
	gradScaleY := min(max(normalStrength*(float64(h)/512.0), 0.85), normalStrength*2.5)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic 3x3 Sobel finite differences for strictly seamless normal map.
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
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: trbmtToByte(nx*0.5 + 0.5),
				G: trbmtToByte(ny*0.5 + 0.5),
				B: trbmtToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine geometric cavity with local wrapped depression for realistic crevice AO.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := trbmtClamp01((localMean - hC) * 2.4)
			ao := trbmtClamp01(1.0 - cavityBuf[idx]*0.72 - crevice*0.24)
			aoImg.SetGray(x, y, color.Gray{Y: trbmtToByte(ao)})

			heightImg.SetGray(x, y, color.Gray{Y: trbmtToByte(hC)})

			rVal := trbmtClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: trbmtToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := trbmtClamp01(c.r)
			gC := trbmtClamp01(c.g)
			bC := trbmtClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: trbmtToByte(rC),
				G: trbmtToByte(gC),
				B: trbmtToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := trbmtSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return trbmtMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// trbmtSynthesizeGym builds heavy recycled vulcanized black rubber weight-room flooring
// speckled with bright EPDM rubber flecks, granular crumb micro-bump, and subtle interlocking tile seams.
func trbmtSynthesizeGym(
	opts trbmtOptions,
	baseTint trbmtRGB,
	heights []float64,
	albedoBuf []trbmtRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	repF := float64(rep)
	seedU := uint64(opts.Seed) ^ 0x517cc1b727220a95

	crumbPeriod := max(rep*8, 16)
	fleckPeriodA := max(rep*6, 12)
	fleckPeriodB := max(rep*10, 20)
	noisePeriod := max(rep*2, 4)

	// Authentic gym EPDM fleck palette: cobalt blue, crimson red, cool light gray, bright white-gray.
	epdmBlue := trbmtRGB{0.14, 0.42, 0.84}
	epdmRed := trbmtRGB{0.78, 0.16, 0.18}
	epdmGray := trbmtRGB{0.62, 0.65, 0.69}
	epdmLight := trbmtRGB{0.80, 0.83, 0.86}
	chalkDust := trbmtRGB{0.74, 0.74, 0.72}
	seamCol := trbmtScaleRGB(baseTint, 0.35)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v * repF
		iy := int(math.Floor(gy)) % rep
		fy := gy - math.Floor(gy)

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u * repF
			ix := int(math.Floor(gx)) % rep
			fx := gx - math.Floor(gx)

			// Subtle square interlocking tile seam with beveled edge.
			edgeDist := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
			seamWidth := 0.016
			bevelWidth := 0.042
			seamMask := 1.0 - trbmtSmoothstep(seamWidth*0.5, seamWidth*1.4, edgeDist)
			bevelRamp := trbmtSmoothstep(seamWidth, bevelWidth, edgeDist)

			// Per-tile slight vulcanization shade offset.
			tileTone := (trbmtHash2(uint64(ix), uint64(iy), seedU^0x1357) - 0.5) * 0.10

			// Crumb rubber granular structure via periodic Worley cells + micro-fBM.
			crumbF1, crumbF2, crumbID := trbmtPeriodicWorley(u, v, crumbPeriod, seedU^0x2468)
			crumbDome := trbmtClamp01(1.0 - crumbF1*1.35)
			crumbBorder := 1.0 - trbmtSmoothstep(0.02, 0.16, crumbF2-crumbF1)
			microNoise := trbmtPeriodicFBM(u, v, noisePeriod*4, 3, seedU^0x9e37)
			macroNoise := trbmtPeriodicFBM(u, v, noisePeriod, 4, seedU^0x7f4a)

			// Two scales of EPDM colored rubber chips embedded in the crumb matrix.
			f1A, _, idA := trbmtPeriodicWorley(u, v, fleckPeriodA, seedU^0xabcd)
			f1B, _, idB := trbmtPeriodicWorley(u+0.31, v+0.17, fleckPeriodB, seedU^0xef01)

			fleckSelA := trbmtHash1(idA, seedU^0x1111)
			fleckSelB := trbmtHash1(idB, seedU^0x2222)
			fleckMaskA := 0.0
			if fleckSelA < 0.24 {
				radA := 0.22 + 0.16*trbmtHash1(idA, seedU^0x3333)
				fleckMaskA = 1.0 - trbmtSmoothstep(radA*0.65, radA, f1A)
			}
			fleckMaskB := 0.0
			if fleckSelB < 0.18 {
				radB := 0.20 + 0.14*trbmtHash1(idB, seedU^0x4444)
				fleckMaskB = 1.0 - trbmtSmoothstep(radB*0.60, radB, f1B)
			}

			// Base dark vulcanized crumb rubber color.
			crumbVar := (trbmtHash1(crumbID, seedU^0x5555) - 0.5) * 0.06
			col := trbmtScaleRGB(baseTint, 1.0+tileTone+crumbVar+(macroNoise-0.5)*0.14)
			col = trbmtLerpRGB(col, trbmtScaleRGB(baseTint, 0.55), crumbBorder*0.35)

			// Mix colored EPDM flecks.
			epdmMix := 0.0
			if fleckMaskA > 0.001 {
				epdmCol := trbmtPickEPDMColor(fleckSelA/0.24, epdmBlue, epdmRed, epdmGray, epdmLight)
				col = trbmtLerpRGB(col, epdmCol, fleckMaskA*0.92)
				epdmMix = math.Max(epdmMix, fleckMaskA)
			}
			if fleckMaskB > 0.001 {
				epdmCol := trbmtPickEPDMColor(fleckSelB/0.18, epdmBlue, epdmRed, epdmGray, epdmLight)
				col = trbmtLerpRGB(col, epdmCol, fleckMaskB*0.85)
				epdmMix = math.Max(epdmMix, fleckMaskB)
			}

			// Height: crumb granules + subtle fleck proudness + tile seam recess.
			hgt := 0.54 + 0.24*crumbDome - 0.10*crumbBorder + 0.08*(microNoise-0.5) + 0.05*epdmMix
			hgt = trbmtLerp(0.14, hgt, bevelRamp)
			hgt = trbmtLerp(hgt, 0.06, seamMask)

			// Roughness: matte vulcanized crumb (0.76..0.90), slightly smoother EPDM chips (0.58..0.68).
			rough := 0.82 + 0.07*crumbBorder + (microNoise-0.5)*0.08 - epdmMix*0.18

			// Wear: weight-room chalk dust & shoe scuffing.
			if opts.Wear > 0.001 {
				chalkMask := trbmtSmoothstep(0.58-opts.Wear*0.26, 0.88, macroNoise*0.7+microNoise*0.3) * opts.Wear
				scuffNoise := trbmtPeriodicFBM(u*2.0, v*0.5, max(noisePeriod, 4), 3, seedU^0x6666)
				scuffMask := trbmtSmoothstep(0.64-opts.Wear*0.20, 0.86, scuffNoise) * opts.Wear
				col = trbmtLerpRGB(col, chalkDust, chalkMask*0.34)
				rough = trbmtClamp01(rough + chalkMask*0.14 - scuffMask*0.22)
				col = trbmtLerpRGB(col, trbmtScaleRGB(baseTint, 1.35), scuffMask*0.18)
			}

			// Seam darkening and cavity.
			col = trbmtLerpRGB(col, seamCol, seamMask*0.85)
			rough = trbmtLerp(rough, 0.92, seamMask*0.7)
			cavity := trbmtClamp01(crumbBorder*0.28 + (1.0-bevelRamp)*0.45 + seamMask*0.65)

			idx := y*w + x
			heights[idx] = trbmtClamp01(hgt)
			albedoBuf[idx] = col
			roughBuf[idx] = trbmtClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

func trbmtPickEPDMColor(t float64, blue, red, gray, light trbmtRGB) trbmtRGB {
	switch {
	case t < 0.34:
		return blue
	case t < 0.62:
		return red
	case t < 0.86:
		return gray
	default:
		return light
	}
}

// trbmtSynthesizeDrainage builds commercial kitchen / workshop perforated anti-fatigue rubber mat
// with octagonal/circular drainage holes, raised anti-slip grip rings, beveled rim channels, and deep hole AO.
func trbmtSynthesizeDrainage(
	opts trbmtOptions,
	baseTint trbmtRGB,
	heights []float64,
	albedoBuf []trbmtRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	repF := float64(rep)
	seedU := uint64(opts.Seed) ^ 0x6a09e667f3bcc908
	noisePeriod := max(rep*2, 4)

	holeInteriorCol := trbmtScaleRGB(baseTint, 0.14)
	gripRingHighlight := trbmtScaleRGB(baseTint, 1.24)
	greaseDustCol := trbmtRGB{0.26, 0.25, 0.23}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v * repF
		fy := gy - math.Floor(gy)

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u * repF
			fx := gx - math.Floor(gx)

			// Center coordinates in [-0.5, 0.5] for main octagonal drainage hole.
			cx := fx - 0.5
			cy := fy - 0.5
			octDist := trbmtOctagonDist(cx, cy)
			circDist := math.Hypot(cx, cy)
			// Blend octagonal outer rim with circular drainage bore.
			mainDist := trbmtLerp(octDist, circDist, 0.45)

			// Corner secondary circular drainage holes (periodic across cell corners).
			cornerX := math.Min(fx, 1.0-fx)
			cornerY := math.Min(fy, 1.0-fy)
			cornerDist := math.Hypot(cornerX, cornerY)

			// Main hole profile: bore (r < 0.21), beveled rim (0.21..0.28), raised anti-slip grip ring (0.28..0.37).
			mainHoleMask := 1.0 - trbmtSmoothstep(0.19, 0.23, mainDist)
			mainBevel := trbmtSmoothstep(0.20, 0.29, mainDist)
			ringProfile := math.Exp(-math.Pow((mainDist-0.325)/0.042, 2.0))

			// Corner hole profile: smaller drainage port (r < 0.115) with subtle lip (0.115..0.16).
			cornerHoleMask := 1.0 - trbmtSmoothstep(0.10, 0.13, cornerDist)
			cornerBevel := trbmtSmoothstep(0.105, 0.16, cornerDist)
			cornerLip := math.Exp(-math.Pow((cornerDist-0.165)/0.025, 2.0))

			holeMask := math.Max(mainHoleMask, cornerHoleMask)
			bevelMask := math.Min(mainBevel, cornerBevel)

			// Recessed drainage channels running along horizontal and vertical web midlines.
			chanDist := math.Min(math.Abs(fx-0.5), math.Abs(fy-0.5))
			channelGroove := (1.0 - trbmtSmoothstep(0.012, 0.042, chanDist)) * (1.0 - holeMask) * trbmtSmoothstep(0.32, 0.38, mainDist)

			// Micro anti-slip knurl studs on the web bridges.
			studWave := (0.5 + 0.5*math.Sin(fx*12.0*math.Pi)) * (0.5 + 0.5*math.Sin(fy*12.0*math.Pi))
			studMask := studWave * bevelMask * (1.0 - ringProfile*0.7) * (1.0 - channelGroove)

			macroNoise := trbmtPeriodicFBM(u, v, noisePeriod, 4, seedU^0x1111)
			microNoise := trbmtPeriodicFBM(u, v, noisePeriod*4, 3, seedU^0x2222)

			// Height assembly.
			hgt := 0.58*bevelMask + 0.26*ringProfile + 0.12*cornerLip + 0.07*studMask - 0.14*channelGroove + 0.04*(microNoise-0.5)
			hgt = trbmtLerp(hgt, 0.03+0.02*microNoise, holeMask)

			// Color and roughness.
			col := trbmtScaleRGB(baseTint, 0.94+0.14*macroNoise)
			col = trbmtLerpRGB(col, gripRingHighlight, (ringProfile*0.65+cornerLip*0.4)*(1.0-holeMask))
			col = trbmtLerpRGB(col, trbmtScaleRGB(baseTint, 0.65), channelGroove*0.5)
			rough := 0.68 + 0.12*(1.0-ringProfile) + 0.08*(microNoise-0.5) - 0.10*ringProfile

			// Wear: burnished smooth grip rings + grime/dust settled in rim channels.
			if opts.Wear > 0.001 {
				polish := (ringProfile*0.8 + studMask*0.4) * opts.Wear * (0.6 + 0.4*macroNoise)
				grime := (channelGroove*0.7 + (1.0-bevelMask)*0.5) * opts.Wear * (0.5 + 0.5*macroNoise)
				rough = trbmtClamp01(rough - polish*0.26 + grime*0.20)
				col = trbmtLerpRGB(col, trbmtScaleRGB(gripRingHighlight, 1.15), polish*0.24)
				col = trbmtLerpRGB(col, greaseDustCol, grime*0.42)
			}

			// Deep recessed drainage hole interior: dark, rough, strong AO cavity.
			col = trbmtLerpRGB(col, holeInteriorCol, holeMask)
			rough = trbmtLerp(rough, 0.94, holeMask)
			cavity := trbmtClamp01(holeMask*0.95 + (1.0-bevelMask)*0.45 + channelGroove*0.35)

			idx := y*w + x
			heights[idx] = trbmtClamp01(hgt)
			albedoBuf[idx] = col
			roughBuf[idx] = trbmtClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// trbmtSynthesizeRibbed builds corrugated fine-ribbed industrial hallway / truck-bed rubber runner mat
// with crisp parallel traction ridges, glossy wear tracks, and dusty valley crevices.
func trbmtSynthesizeRibbed(
	opts trbmtOptions,
	baseTint trbmtRGB,
	heights []float64,
	albedoBuf []trbmtRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	ribCount := rep * 6
	ribCountF := float64(ribCount)
	seedU := uint64(opts.Seed) ^ 0xbb67ae8584caa73b
	noisePeriod := max(rep*2, 4)

	crownCol := trbmtScaleRGB(baseTint, 1.18)
	valleyCol := trbmtScaleRGB(baseTint, 0.52)
	dustCol := trbmtRGB{0.44, 0.42, 0.39}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)

			// Periodic trapezoidal/rounded-crown traction rib profile along U.
			phase := u * ribCountF
			f := phase - math.Floor(phase)
			// Distance from rib center (0.5).
			dCenter := math.Abs(f - 0.5)
			// Flat-topped crown for dCenter < 0.18, steep sloped wall 0.18..0.34, recessed valley > 0.34.
			ribProfile := 1.0 - trbmtSmoothstep(0.17, 0.35, dCenter)
			valleyMask := trbmtSmoothstep(0.28, 0.43, dCenter)

			// Subtle molded micro-grain + longitudinal extrusion striations.
			macroNoise := trbmtPeriodicFBM(u, v, noisePeriod, 4, seedU^0x3333)
			microNoise := trbmtPeriodicFBM(u, v, noisePeriod*4, 3, seedU^0x4444)
			extrudeNoise := trbmtPeriodicValueNoise(u*float64(ribCount*2), v*float64(noisePeriod), ribCount*2, noisePeriod, seedU^0x5555)

			// Longitudinal traffic wear track (periodic along U and V).
			trackWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*u*float64(max(rep/2, 1))+macroNoise*1.8)
			wearTrack := trbmtSmoothstep(0.45, 0.88, trackWave) * opts.Wear

			// Rib crown height gently flattens in heavy traffic wear tracks.
			crownFlatten := 1.0 - 0.14*wearTrack*ribProfile
			hgt := (0.14 + 0.72*ribProfile*crownFlatten) + 0.035*(microNoise-0.5) + 0.02*(extrudeNoise-0.5)

			// Base albedo: darker matte valley, slightly brighter rubber crown.
			col := trbmtLerpRGB(valleyCol, crownCol, ribProfile)
			col = trbmtScaleRGB(col, 0.93+0.14*macroNoise)

			// Roughness: rubber crowns are semi-matte (0.56), valleys rougher (0.84).
			rough := trbmtLerp(0.84, 0.56, ribProfile) + 0.06*(microNoise-0.5)

			// Glossy wear tracks on crowns + dusty crevices in valleys.
			if opts.Wear > 0.001 {
				glossBurnish := wearTrack * ribProfile
				rough = trbmtClamp01(rough - glossBurnish*0.34)
				col = trbmtLerpRGB(col, trbmtScaleRGB(crownCol, 1.22), glossBurnish*0.24)

				dustMask := valleyMask * opts.Wear * (0.45 + 0.55*macroNoise)
				col = trbmtLerpRGB(col, dustCol, dustMask*0.58)
				rough = trbmtClamp01(rough + dustMask*0.16)
			}

			cavity := trbmtClamp01(valleyMask*0.72 + (1.0-ribProfile)*0.18)

			idx := y*w + x
			heights[idx] = trbmtClamp01(hgt)
			albedoBuf[idx] = col
			roughBuf[idx] = trbmtClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// trbmtSynthesizePuzzle builds interlocking EVA foam puzzle mat tiles with dovetail tabs,
// alternating tatami diamond-weave embossing, and beveled interlocking seams.
func trbmtSynthesizePuzzle(
	opts trbmtOptions,
	baseTint trbmtRGB,
	heights []float64,
	albedoBuf []trbmtRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	repF := float64(rep)
	seedU := uint64(opts.Seed) ^ 0x3c6ef372fe94f82b
	noisePeriod := max(rep*2, 4)

	seamCol := trbmtScaleRGB(baseTint, 0.28)
	scuffCol := trbmtScaleRGB(baseTint, 1.32)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v * repF
		iy := int(math.Floor(gy)) % rep
		fy := gy - math.Floor(gy)

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u * repF
			ix := int(math.Floor(gx)) % rep
			fx := gx - math.Floor(gx)

			// Compute signed distance to the nearest vertical and horizontal interlocking seam.
			// Each seam is perturbed by a periodic dovetail tab profile whose sign depends only
			// on the wrapped edge index, guaranteeing exact seamless tiling for any repeat >= 1.
			leftEdgeID := ix % rep
			rightEdgeID := (ix + 1) % rep
			botEdgeID := iy % rep
			topEdgeID := (iy + 1) % rep

			leftShift := trbmtPuzzleTabShift(fy, uint64(leftEdgeID), uint64(iy), seedU^0x1010)
			rightShift := trbmtPuzzleTabShift(fy, uint64(rightEdgeID), uint64(iy), seedU^0x1010)
			botShift := trbmtPuzzleTabShift(fx, uint64(ix), uint64(botEdgeID), seedU^0x2020)
			topShift := trbmtPuzzleTabShift(fx, uint64(ix), uint64(topEdgeID), seedU^0x2020)

			dLeft := fx - leftShift
			dRight := (1.0 - fx) + rightShift
			dBot := fy - botShift
			dTop := (1.0 - fy) + topShift

			// Determine which logical tile owns this pixel (shifts across tab boundary).
			tileX := ix
			tileY := iy
			if dLeft < 0 {
				tileX = (ix - 1 + rep) % rep
				dLeft = -dLeft
			} else if dRight < 0 {
				tileX = (ix + 1) % rep
				dRight = -dRight
			}
			if dBot < 0 {
				tileY = (iy - 1 + rep) % rep
				dBot = -dBot
			} else if dTop < 0 {
				tileY = (iy + 1) % rep
				dTop = -dTop
			}

			edgeDist := math.Min(math.Min(dLeft, dRight), math.Min(dBot, dTop))
			seamMask := 1.0 - trbmtSmoothstep(0.008, 0.022, edgeDist)
			bevelRamp := trbmtSmoothstep(0.015, 0.052, edgeDist)

			// Alternating tatami diamond-weave foam embossing per tile.
			tileHash := trbmtHash2(uint64(tileX), uint64(tileY), seedU^0x7777)
			weaveFreq := float64(rep * 4)
			var weaveA, weaveB float64
			if (tileX+tileY)%2 == 0 {
				weaveA = math.Sin((u+v)*weaveFreq*math.Pi) * math.Sin((u-v)*weaveFreq*math.Pi)
				weaveB = math.Sin(u * weaveFreq * 2.0 * math.Pi)
			} else {
				weaveA = math.Sin((u+v)*weaveFreq*math.Pi) * math.Cos((u-v)*weaveFreq*math.Pi)
				weaveB = math.Sin(v * weaveFreq * 2.0 * math.Pi)
			}
			emboss := 0.5 + 0.30*weaveA + 0.12*weaveB

			macroNoise := trbmtPeriodicFBM(u, v, noisePeriod, 4, seedU^0x8888)
			microNoise := trbmtPeriodicFBM(u, v, noisePeriod*4, 3, seedU^0x9999)

			// EVA closed-cell foam has a subtle per-tile shade variation and satin-matte finish.
			tileShade := 0.90 + 0.20*tileHash
			col := trbmtScaleRGB(baseTint, tileShade*(0.92+0.16*emboss))
			hgt := (0.48 + 0.28*emboss + 0.04*(microNoise-0.5)) * bevelRamp
			hgt = trbmtLerp(hgt, 0.06, seamMask)
			rough := 0.62 + 0.10*(1.0-emboss) + 0.06*(microNoise-0.5)

			if opts.Wear > 0.001 {
				scuffMask := trbmtSmoothstep(0.56-opts.Wear*0.24, 0.86, macroNoise*0.65+microNoise*0.35) * opts.Wear
				col = trbmtLerpRGB(col, scuffCol, scuffMask*0.26)
				rough = trbmtClamp01(rough - scuffMask*0.18)
				hgt = trbmtClamp01(hgt - scuffMask*0.04*emboss)
			}

			col = trbmtLerpRGB(col, seamCol, seamMask*0.88)
			rough = trbmtLerp(rough, 0.90, seamMask*0.8)
			cavity := trbmtClamp01((1.0-bevelRamp)*0.55 + seamMask*0.75 + (1.0-emboss)*0.12)

			idx := y*w + x
			heights[idx] = trbmtClamp01(hgt)
			albedoBuf[idx] = col
			roughBuf[idx] = trbmtClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// trbmtPuzzleTabShift returns a smooth interlocking tab displacement along a tile edge coordinate t in [0,1].
func trbmtPuzzleTabShift(t float64, edgeA, edgeB, seed uint64) float64 {
	// Two interlocking dovetail tabs per edge at t=0.28 and t=0.72.
	dirA := 1.0
	if trbmtHash2(edgeA, edgeB, seed) < 0.5 {
		dirA = -1.0
	}
	dirB := -dirA
	tab1 := math.Exp(-math.Pow((t-0.28)/0.095, 2.0)) * 0.095 * dirA
	tab2 := math.Exp(-math.Pow((t-0.72)/0.095, 2.0)) * 0.095 * dirB
	return tab1 + tab2
}

// trbmtOctagonDist returns the exact regular-octagon distance metric from the origin.
func trbmtOctagonDist(x, y float64) float64 {
	ax := math.Abs(x)
	ay := math.Abs(y)
	return math.Max(math.Max(ax, ay), (ax+ay)*0.7071067811865475)
}

// trbmtPeriodicWorley evaluates seamless 2D Worley/Voronoi distance F1, F2, and nearest cell ID
// on a periodic [0,1)^2 torus with integer grid period.
func trbmtPeriodicWorley(u, v float64, period int, seed uint64) (f1, f2 float64, bestID uint64) {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	px := u * pf
	py := v * pf
	ix := int(math.Floor(px)) % period
	iy := int(math.Floor(py)) % period
	if ix < 0 {
		ix += period
	}
	if iy < 0 {
		iy += period
	}

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		ny := (iy + dy + period) % period
		for dx := -1; dx <= 1; dx++ {
			nx := (ix + dx + period) % period
			cellID := uint64(ny*period + nx)
			ox := trbmtHash1(cellID, seed^0x1b873593)
			oy := trbmtHash1(cellID, seed^0x85ebca6b)
			cx := float64(nx) + ox
			cy := float64(ny) + oy

			ddx := px - cx
			if ddx > pf*0.5 {
				ddx -= pf
			} else if ddx < -pf*0.5 {
				ddx += pf
			}
			ddy := py - cy
			if ddy > pf*0.5 {
				ddy -= pf
			} else if ddy < -pf*0.5 {
				ddy += pf
			}

			d := math.Hypot(ddx, ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = cellID
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestID
}

func trbmtPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	var sum, norm float64
	amp := 0.5
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * trbmtPeriodicValueNoise(u*float64(period), v*float64(period), period, period, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func trbmtPeriodicValueNoise(x, y float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x0 := int(math.Floor(x)) % periodX
	y0 := int(math.Floor(y)) % periodY
	if x0 < 0 {
		x0 += periodX
	}
	if y0 < 0 {
		y0 += periodY
	}
	x1 := (x0 + 1) % periodX
	y1 := (y0 + 1) % periodY

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := trbmtHash2(uint64(x0), uint64(y0), seed)
	n10 := trbmtHash2(uint64(x1), uint64(y0), seed)
	n01 := trbmtHash2(uint64(x0), uint64(y1), seed)
	n11 := trbmtHash2(uint64(x1), uint64(y1), seed)

	nx0 := trbmtLerp(n00, n10, sx)
	nx1 := trbmtLerp(n01, n11, sx)
	return trbmtLerp(nx0, nx1, sy)
}

func trbmtHash1(a, seed uint64) float64 {
	x := a ^ seed
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func trbmtHash2(a, b, seed uint64) float64 {
	h := a*0x9e3779b97f4a7c15 ^ b*0xbf58476d1ce4e5b9 ^ seed
	return trbmtHash1(h, seed^0x94d049bb133111eb)
}

func trbmtSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func trbmtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trbmtLerpRGB(a, b trbmtRGB, t float64) trbmtRGB {
	return trbmtRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func trbmtScaleRGB(c trbmtRGB, s float64) trbmtRGB {
	return trbmtRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func trbmtSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trbmtClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trbmtClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func trbmtToByte(v float64) uint8 {
	v = trbmtClamp01(v)
	return uint8(math.Round(v * 255.0))
}
