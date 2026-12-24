package texa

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
	tazljDefaultStyle  = "lisbon"
	tazljDefaultSize   = 512
	tazljMinSize       = 16
	tazljMaxSize       = 4096
	tazljDefaultRepeat = 4
	tazljMinRepeat     = 1
	tazljMaxRepeat     = 32
	tazljDefaultWear   = 0.18
	tazljDefaultSeed   = int64(42)
)

var tazljStyles = []string{"lisbon", "moorish", "talavera"}

var TexazulejoCommand = &clikit.Command{
	Name:    "texazulejo",
	Summary: "Synthesize seamless procedural Portuguese & Spanish hand-painted azulejo glazed ceramic tile PBR textures (albedo, normal, roughness, ao, height)",
	Define:  tazljDefine,
}

type tazljResult struct {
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
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tazljOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tazljRGB
	Wear    float64
	Seed    int64
}

type tazljMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tazljOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tazljRGB struct {
	r, g, b float64
}

type tazljSample struct {
	albedo tazljRGB
	height float64
	rough  float64
	ao     float64
}

func tazljDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tazljDefaultStyle, "azulejo ceramic `style` ("+strings.Join(tazljStyles, ", ")+")")
	size := clikit.SizeVar(fs, tazljDefaultSize, tazljMinSize, tazljMaxSize)
	fs.IntVar(&repeat, "repeat", tazljDefaultRepeat, fmt.Sprintf("tile `repeats` per axis (%d..%d)", tazljMinRepeat, tazljMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex glaze tint for primary pigment")
	fs.Float64Var(&wear, "wear", tazljDefaultWear, "glaze craquelure, chipping, and grout aging `amount` (0..1)")
	fs.Int64Var(&seed, "seed", tazljDefaultSeed, "deterministic integer `seed` for brushwork and kiln variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex azulejo takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex azulejo requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tazljIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tazljStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tazljMinRepeat || repeat > tazljMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tazljMinRepeat, tazljMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		var tintRGB tazljRGB
		hasTint := false
		tint = strings.TrimSpace(tint)
		if tint != "" {
			parsed, normHex, err := tazljParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			tint = normHex
			hasTint = true
		}

		opts := tazljOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			Tint:    tint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tazljSynthesize(opts)
		paths := tazljResolvePaths(outPrefix)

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
			if err := tazljWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tazljResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texazulejo"},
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
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tazljIsValidStyle(s string) bool {
	for _, v := range tazljStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tazljParseHexColor(raw string) (tazljRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tazljRGB{}, "", fmt.Errorf("invalid hex color %q (expected #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tazljRGB{}, "", fmt.Errorf("invalid hex color %q (expected #RRGGBB)", raw)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tazljRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tazljResolvePaths(outPrefix string) tazljOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tazljOutputPaths{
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
	return tazljOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tazljSynthesize(opts tazljOptions) tazljMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoBuf := make([]tazljRGB, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x
			s := tazljEvalPixel(u, v, opts)
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = tazljClamp01(s.height)
			roughBuf[idx] = tazljClamp01(s.rough)
			aoBuf[idx] = tazljClamp01(s.ao)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 3.2
	switch opts.Style {
	case "moorish":
		normalStrength = 4.2
	case "talavera":
		normalStrength = 3.6
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 1.0)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 1.0)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[y*w+xm]
			hC := heightBuf[idx]
			hR := heightBuf[y*w+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			// Periodic Sobel finite differences for strictly seamless tangent-space normals.
			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Local cavity occlusion from periodic height neighborhood.
			neighMean := (hTL + hT + hTR + hL + hR + hBL + hB + hBR) * 0.125
			cavity := tazljClamp01((neighMean - hC) * 4.5)
			aoVal := tazljClamp01(aoBuf[idx] * (1.0 - cavity*0.35))

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tazljToByte(c.r),
				G: tazljToByte(c.g),
				B: tazljToByte(c.b),
				A: 255,
			})
			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tazljToByte(nx*0.5 + 0.5),
				G: tazljToByte(ny*0.5 + 0.5),
				B: tazljToByte(nz*0.5 + 0.5),
				A: 255,
			})

			rByte := tazljToByte(roughBuf[idx])
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})

			aoByte := tazljToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tazljToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			sumLuma += 0.2126*tazljClamp01(c.r) + 0.7152*tazljClamp01(c.g) + 0.0722*tazljClamp01(c.b)
			sumRough += roughBuf[idx]
		}
	}

	invTotal := 1.0 / float64(total)
	return tazljMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: tazljSeamlessEdgeDiff(albedoImg),
	}
}

func tazljEvalPixel(u, v float64, opts tazljOptions) tazljSample {
	rep := opts.Repeat
	// Half-tile phase shift places the tile center on the UV wrap boundary so opposite
	// edges belong to the same tile and avoid straddling a steep grout bevel.
	tx := u*float64(rep) + 0.5
	ty := v*float64(rep) + 0.5
	ix := int(math.Floor(tx)) % rep
	iy := int(math.Floor(ty)) % rep
	if ix < 0 {
		ix += rep
	}
	if iy < 0 {
		iy += rep
	}
	lu := tx - math.Floor(tx)
	lv := ty - math.Floor(ty)
	cx := lu - 0.5
	cy := lv - 0.5

	// Per-tile handmade kiln variation.
	tileTone := (tazljHash2D(ix, iy, opts.Seed+11) - 0.5) * 0.045
	tileHeight := (tazljHash2D(ix, iy, opts.Seed+23) - 0.5) * 0.05
	tileTiltX := (tazljHash2D(ix, iy, opts.Seed+37) - 0.5) * 0.04
	tileTiltY := (tazljHash2D(ix, iy, opts.Seed+53) - 0.5) * 0.04

	// Periodic brushwork and glaze pooling noise across the full tileable domain.
	brushPeriod := rep * 4
	brushNoise := tazljFBMPeriodic(u, v, brushPeriod, 3, opts.Seed+101)
	fineNoise := tazljFBMPeriodic(u, v, rep*8, 2, opts.Seed+211)

	// Periodic craquelure glaze micro-cracks.
	craqPeriod := rep * 6
	craqDist, _ := tazljCraquelurePeriodic(u, v, craqPeriod, opts.Seed+307)
	craqWidth := 0.022 + 0.028*opts.Wear
	craqLine := 1.0 - tazljSmoothstep(0.0, craqWidth, craqDist)

	var s tazljSample
	switch opts.Style {
	case "moorish":
		s = tazljEvalMoorish(lu, lv, cx, cy, brushNoise, fineNoise, tileTone, tileHeight, tileTiltX, tileTiltY, craqLine, opts)
	case "talavera":
		s = tazljEvalTalavera(lu, lv, cx, cy, brushNoise, fineNoise, tileTone, tileHeight, tileTiltX, tileTiltY, craqLine, opts)
	default:
		s = tazljEvalLisbon(lu, lv, cx, cy, brushNoise, fineNoise, tileTone, tileHeight, tileTiltX, tileTiltY, craqLine, opts)
	}
	return s
}

// tazljEvalLisbon synthesizes classic Portuguese tin-glazed white square ceramic tiles
// with symmetrical cobalt-blue floral rosette medallions, corner quarter-stars joining
// across tile seams, glossy craquelure glaze, and recessed white grout.
func tazljEvalLisbon(lu, lv, cx, cy, brushNoise, fineNoise, tileTone, tileHeight, tiltX, tiltY, craqLine float64, opts tazljOptions) tazljSample {
	// Edge distance inside square tile [0..0.5].
	edgeDist := math.Min(math.Min(lu, 1.0-lu), math.Min(lv, 1.0-lv))
	groutW := 0.026
	bevelW := 0.045

	tileMask := tazljSmoothstep(groutW, groutW+0.012, edgeDist)
	pillow := tazljSmoothstep(groutW, groutW+bevelW, edgeDist)

	// Base porcelain ivory & cobalt palette.
	ivory := tazljRGB{0.945 + tileTone, 0.935 + tileTone*0.9, 0.905 + tileTone*0.7}
	cobalt := tazljRGB{0.095, 0.245, 0.565}
	cobaltLight := tazljRGB{0.22, 0.42, 0.75}
	gold := tazljRGB{0.78, 0.60, 0.22}
	if opts.HasTint {
		cobalt = tazljLerpRGB(cobalt, opts.TintRGB, 0.72)
		cobaltLight = tazljLerpRGB(cobaltLight, tazljScaleRGB(opts.TintRGB, 1.25), 0.55)
	}

	// Polar coords for center 8-petal floral rosette.
	r := math.Hypot(cx, cy)
	theta := math.Atan2(cy, cx)
	petalWave := 0.5 + 0.5*math.Cos(8.0*theta)
	petalTip := 0.5 + 0.5*math.Cos(8.0*theta+math.Pi)

	// Outer petal silhouette.
	outerR := 0.21 + 0.105*math.Pow(petalWave, 1.35)
	rosetteFill := 1.0 - tazljSmoothstep(outerR-0.014, outerR+0.014, r)
	// Delicate white veins carved inside petals.
	vein := tazljSmoothstep(0.018, 0.004, math.Abs(math.Sin(4.0*theta))) * tazljSmoothstep(0.06, 0.14, r) * (1.0 - tazljSmoothstep(0.24, 0.30, r))
	// Inner scalloped ring.
	innerRing := 1.0 - tazljSmoothstep(0.008, 0.022, math.Abs(r-(0.12+0.022*petalTip)))
	// Center gold medallion dot.
	centerGold := 1.0 - tazljSmoothstep(0.042, 0.056, r)
	centerOutline := (1.0 - tazljSmoothstep(0.054, 0.068, r)) * tazljSmoothstep(0.040, 0.052, r)

	// Corner quarter-stars centered at (+/-0.5, +/-0.5) so 4 tiles form a full star across seams.
	dcx := 0.5 - math.Abs(cx)
	dcy := 0.5 - math.Abs(cy)
	cr := math.Hypot(dcx, dcy)
	ctheta := math.Atan2(dcy, dcx)
	cornerPetal := 0.5 + 0.5*math.Cos(4.0*ctheta)
	cornerOuter := 0.125 + 0.058*math.Pow(cornerPetal, 1.4)
	cornerFill := 1.0 - tazljSmoothstep(cornerOuter-0.012, cornerOuter+0.012, cr)
	cornerDot := 1.0 - tazljSmoothstep(0.032, 0.044, cr)
	cornerRing := 1.0 - tazljSmoothstep(0.006, 0.016, math.Abs(cr-0.088))

	// Delicate cobalt inner frame line with midpoint diamonds.
	frameBand := 1.0 - tazljSmoothstep(0.005, 0.014, math.Abs(edgeDist-0.062))
	midDiamond := 1.0 - tazljSmoothstep(0.024, 0.034, math.Abs(cx)+math.Abs(math.Abs(cy)-0.438))
	midDiamond2 := 1.0 - tazljSmoothstep(0.024, 0.034, math.Abs(cy)+math.Abs(math.Abs(cx)-0.438))
	diamondMask := math.Max(midDiamond, midDiamond2)

	// Combine cobalt paint layers with hand-painted pigment variation.
	cobaltMask := math.Max(rosetteFill*(1.0-vein*0.72), innerRing*0.85)
	cobaltMask = math.Max(cobaltMask, centerOutline)
	cobaltMask = math.Max(cobaltMask, cornerFill*0.92)
	cobaltMask = math.Max(cobaltMask, cornerRing*0.85)
	cobaltMask = math.Max(cobaltMask, frameBand*0.78)
	cobaltMask = math.Max(cobaltMask, diamondMask*0.9)
	cobaltMask *= (1.0 - centerGold)
	cobaltMask = tazljClamp01(cobaltMask)

	// Brushwork tonal modulation (pooling at pigment edges).
	paintTone := tazljLerpRGB(cobaltLight, cobalt, tazljClamp01(0.45+0.55*brushNoise))
	tileColor := tazljLerpRGB(ivory, paintTone, cobaltMask)
	tileColor = tazljLerpRGB(tileColor, gold, math.Max(centerGold, cornerDot*0.85))

	// Subtle glaze craquelure staining.
	craqStain := craqLine * (0.08 + 0.26*opts.Wear)
	tileColor = tazljLerpRGB(tileColor, tazljRGB{0.42, 0.39, 0.34}, craqStain)

	// Edge chipping revealing warm matte biscuit clay.
	chipZone := (1.0 - tazljSmoothstep(groutW+0.005, groutW+0.075, edgeDist)) * tileMask
	chipMask := tazljSmoothstep(1.0-opts.Wear*0.52, 1.0-opts.Wear*0.20, fineNoise) * chipZone
	clayColor := tazljRGB{0.73, 0.56, 0.44}
	tileColor = tazljLerpRGB(tileColor, clayColor, chipMask)

	// Recessed white lime grout (aged slightly with wear).
	groutBase := tazljLerpRGB(tazljRGB{0.89, 0.88, 0.85}, tazljRGB{0.62, 0.59, 0.53}, opts.Wear*0.55)
	groutColor := tazljScaleRGB(groutBase, 0.94+0.10*fineNoise)

	albedo := tazljLerpRGB(groutColor, tileColor, tileMask)

	// Heightfield: grout lowest, handmade pillowed ceramic body, slight glaze relief on pigment, craquelure grooves.
	glazeDome := 0.72 + 0.16*pillow + 0.025*math.Sin(lu*math.Pi)*math.Sin(lv*math.Pi)
	glazeDome += tileHeight + cx*tiltX + cy*tiltY + (brushNoise-0.5)*0.018
	glazeDome += cobaltMask*0.015 - craqLine*(0.025+0.04*opts.Wear) - chipMask*0.14
	groutH := 0.18 + fineNoise*0.06
	height := tazljLerp(groutH, glazeDome, tileMask)

	// Roughness: glossy tin glaze vs matte grout, craquelure, and chipped clay.
	glazeRough := 0.14 + 0.05*brushNoise + 0.06*opts.Wear + cobaltMask*0.025
	glazeRough = tazljLerp(glazeRough, 0.58, craqLine*(0.35+0.45*opts.Wear))
	glazeRough = tazljLerp(glazeRough, 0.84, chipMask)
	groutRough := 0.82 + 0.08*fineNoise
	rough := tazljLerp(groutRough, glazeRough, tileMask)

	// Ambient occlusion: darkened grout seam and craquelure/chip crevices.
	ao := tazljLerp(0.58, 0.98-craqLine*0.10*opts.Wear-chipMask*0.16, pillow)

	return tazljSample{
		albedo: albedo,
		height: height,
		rough:  rough,
		ao:     ao,
	}
}

// tazljEvalMoorish synthesizes Andalusian Alcazar 8-point interlocking star-and-cross
// geometric zellige mosaic tiles in cobalt, ochre gold, turquoise, and ivory with raised
// relief glaze ridges.
func tazljEvalMoorish(lu, lv, cx, cy, brushNoise, fineNoise, tileTone, tileHeight, tiltX, tiltY, craqLine float64, opts tazljOptions) tazljSample {
	// 8-point Khatam star: union of axis-aligned square and 45-degree rotated square.
	ax := math.Abs(cx)
	ay := math.Abs(cy)
	sqA := math.Max(ax, ay)
	sqB := (ax + ay) * math.Sqrt2 * 0.5
	starDist := math.Min(sqA, sqB)

	// Corner interlocking cross centered at (+/-0.5, +/-0.5).
	dcx := 0.5 - ax
	dcy := 0.5 - ay
	crossArm1 := math.Max(dcx-0.085, dcy-0.215)
	crossArm2 := math.Max(dcy-0.085, dcx-0.215)
	crossSDF := math.Min(crossArm1, crossArm2)

	// Outer tile mortar joint + internal geometric mosaic joints.
	edgeDist := math.Min(math.Min(lu, 1.0-lu), math.Min(lv, 1.0-lv))
	starBorder := math.Abs(starDist - 0.255)
	innerStarBorder := math.Abs(starDist - 0.135)
	crossBorder := math.Abs(crossSDF)
	diagStrap := math.Abs(math.Abs(ax-ay) - 0.175)

	// Palette: cobalt, ochre gold, turquoise, warm ivory, dark mortar.
	cobalt := tazljRGB{0.085, 0.235, 0.52}
	ochre := tazljRGB{0.83, 0.59, 0.17}
	turquoise := tazljRGB{0.10, 0.53, 0.56}
	ivory := tazljRGB{0.93, 0.89, 0.81}
	ridgeColor := tazljRGB{0.20, 0.18, 0.16}
	if opts.HasTint {
		cobalt = tazljLerpRGB(cobalt, opts.TintRGB, 0.72)
		turquoise = tazljLerpRGB(turquoise, opts.TintRGB, 0.28)
	}

	// Determine mosaic tessera region.
	var baseColor tazljRGB
	var tesseraID float64
	if starDist < 0.135 {
		baseColor = ochre
		tesseraID = 1.0
	} else if starDist < 0.255 {
		baseColor = cobalt
		tesseraID = 2.0
	} else if crossSDF < 0.0 {
		baseColor = turquoise
		tesseraID = 3.0
	} else {
		baseColor = ivory
		tesseraID = 4.0
	}

	// Subtle zellige hand-cut glaze variation per tessera.
	glazeVar := (brushNoise-0.5)*0.09 + tileTone
	baseColor = tazljRGB{
		r: tazljClamp01(baseColor.r + glazeVar),
		g: tazljClamp01(baseColor.g + glazeVar*0.9),
		b: tazljClamp01(baseColor.b + glazeVar*0.85),
	}

	// Raised cuerda-seca / arista relief ridges outlining the geometric mosaic.
	ridgeDist := math.Min(math.Min(starBorder, innerStarBorder), math.Min(crossBorder, diagStrap))
	ridgeMask := 1.0 - tazljSmoothstep(0.011, 0.022, ridgeDist)

	// Grout seam between repeating tiles.
	groutW := 0.020
	tileMask := tazljSmoothstep(groutW, groutW+0.012, edgeDist)
	bevel := tazljSmoothstep(groutW, groutW+0.042, edgeDist)

	tileColor := tazljLerpRGB(baseColor, ridgeColor, ridgeMask*0.72)
	tileColor = tazljLerpRGB(tileColor, tazljRGB{0.35, 0.31, 0.26}, craqLine*(0.10+0.25*opts.Wear))

	// Chipped glaze along tile and ridge edges with wear.
	chipZone := math.Max(1.0-bevel, ridgeMask*0.6) * tileMask
	chipMask := tazljSmoothstep(1.0-opts.Wear*0.50, 1.0-opts.Wear*0.18, fineNoise) * chipZone
	tileColor = tazljLerpRGB(tileColor, tazljRGB{0.68, 0.50, 0.38}, chipMask)

	mortarColor := tazljLerpRGB(tazljRGB{0.34, 0.31, 0.27}, tazljRGB{0.22, 0.20, 0.17}, opts.Wear*0.5)
	mortarColor = tazljScaleRGB(mortarColor, 0.90+0.16*fineNoise)

	albedo := tazljLerpRGB(mortarColor, tileColor, tileMask)

	// Height: mortar lowest, tessera body with slight per-piece elevation, raised relief ridges.
	tesseraElev := 0.68 + 0.03*math.Sin(tesseraID*2.1) + 0.12*bevel + tileHeight + cx*tiltX + cy*tiltY
	tesseraElev += ridgeMask*0.11 + (brushNoise-0.5)*0.025 - craqLine*(0.02+0.035*opts.Wear) - chipMask*0.14
	mortarH := 0.16 + fineNoise*0.06
	height := tazljLerp(mortarH, tesseraElev, tileMask)

	// Roughness: glossy zellige glaze, slightly more satin on dark relief ridges, matte mortar.
	glazeRough := 0.16 + 0.06*brushNoise + 0.07*opts.Wear
	glazeRough = tazljLerp(glazeRough, 0.42, ridgeMask)
	glazeRough = tazljLerp(glazeRough, 0.62, craqLine*(0.35+0.4*opts.Wear))
	glazeRough = tazljLerp(glazeRough, 0.85, chipMask)
	rough := tazljLerp(0.86+0.06*fineNoise, glazeRough, tileMask)

	ao := tazljLerp(0.50, 0.96-ridgeMask*0.08-craqLine*0.10*opts.Wear-chipMask*0.15, bevel)

	return tazljSample{
		albedo: albedo,
		height: height,
		rough:  rough,
		ao:     ao,
	}
}

// tazljEvalTalavera synthesizes vibrant Spanish/Mexican hand-painted polychrome
// cobalt, terracotta, and sunflower-yellow foliate medallion tiles with handmade
// kiln-edge pillowing and glaze wear.
func tazljEvalTalavera(lu, lv, cx, cy, brushNoise, fineNoise, tileTone, tileHeight, tiltX, tiltY, craqLine float64, opts tazljOptions) tazljSample {
	edgeDist := math.Min(math.Min(lu, 1.0-lu), math.Min(lv, 1.0-lv))
	groutW := 0.028
	pillowW := 0.072

	tileMask := tazljSmoothstep(groutW, groutW+0.014, edgeDist)
	pillow := tazljSmoothstep(groutW, groutW+pillowW, edgeDist)

	// Polychrome Talavera palette.
	cream := tazljRGB{0.96 + tileTone, 0.935 + tileTone*0.85, 0.875 + tileTone*0.65}
	cobalt := tazljRGB{0.105, 0.255, 0.58}
	terracotta := tazljRGB{0.78, 0.32, 0.16}
	sunflower := tazljRGB{0.90, 0.67, 0.14}
	emerald := tazljRGB{0.16, 0.44, 0.30}
	if opts.HasTint {
		cobalt = tazljLerpRGB(cobalt, opts.TintRGB, 0.72)
	}

	r := math.Hypot(cx, cy)
	theta := math.Atan2(cy, cx)

	// Central scalloped 8-lobe cobalt medallion + 4 diagonal emerald leaves + sunflower center.
	lobe8 := 0.5 + 0.5*math.Cos(8.0*theta)
	lobe4 := 0.5 + 0.5*math.Cos(4.0*theta+math.Pi)
	medallionOuter := 0.225 + 0.085*math.Pow(lobe8, 1.2)
	cobaltMedallion := 1.0 - tazljSmoothstep(medallionOuter-0.015, medallionOuter+0.015, r)

	sunflowerOuter := 0.125 + 0.045*math.Pow(0.5+0.5*math.Cos(8.0*theta+math.Pi), 1.3)
	sunflowerFill := 1.0 - tazljSmoothstep(sunflowerOuter-0.012, sunflowerOuter+0.012, r)
	centerTerra := 1.0 - tazljSmoothstep(0.048, 0.062, r)

	// Diagonal emerald leaves radiating from the medallion.
	leafOuter := 0.27 + 0.11*math.Pow(lobe4, 2.5)
	emeraldLeaf := (1.0 - tazljSmoothstep(leafOuter-0.014, leafOuter+0.014, r)) * tazljSmoothstep(0.20, 0.25, r)

	// Corner terracotta quatrefoil blooms that join across tile seams.
	dcx := 0.5 - math.Abs(cx)
	dcy := 0.5 - math.Abs(cy)
	cr := math.Hypot(dcx, dcy)
	ctheta := math.Atan2(dcy, dcx)
	cornerLobe := 0.5 + 0.5*math.Cos(4.0*ctheta)
	cornerTerra := 1.0 - tazljSmoothstep(0.11+0.055*cornerLobe-0.012, 0.11+0.055*cornerLobe+0.012, cr)
	cornerSun := 1.0 - tazljSmoothstep(0.042, 0.056, cr)

	// Terracotta & cobalt double-dot border scroll.
	borderLine := 1.0 - tazljSmoothstep(0.006, 0.016, math.Abs(edgeDist-0.068))
	scrollWave := 0.5 + 0.5*math.Sin((lu+lv)*math.Pi*6.0)

	// Layer hand-painted pigments onto warm cream glaze.
	brushMod := 0.86 + 0.24*brushNoise
	tileColor := cream
	tileColor = tazljLerpRGB(tileColor, tazljScaleRGB(emerald, brushMod), emeraldLeaf*0.92)
	tileColor = tazljLerpRGB(tileColor, tazljScaleRGB(cobalt, brushMod), cobaltMedallion*0.94)
	tileColor = tazljLerpRGB(tileColor, tazljScaleRGB(sunflower, brushMod), sunflowerFill*0.96)
	tileColor = tazljLerpRGB(tileColor, tazljScaleRGB(terracotta, brushMod), math.Max(centerTerra, cornerTerra*0.92))
	tileColor = tazljLerpRGB(tileColor, tazljScaleRGB(sunflower, brushMod), cornerSun*0.95)
	borderColor := tazljLerpRGB(cobalt, terracotta, scrollWave)
	tileColor = tazljLerpRGB(tileColor, tazljScaleRGB(borderColor, brushMod), borderLine*0.85)

	// Craquelure staining and edge clay wear.
	tileColor = tazljLerpRGB(tileColor, tazljRGB{0.44, 0.36, 0.28}, craqLine*(0.10+0.28*opts.Wear))
	chipZone := (1.0 - tazljSmoothstep(groutW+0.006, groutW+0.088, edgeDist)) * tileMask
	chipMask := tazljSmoothstep(1.0-opts.Wear*0.58, 1.0-opts.Wear*0.22, fineNoise) * chipZone
	tileColor = tazljLerpRGB(tileColor, tazljRGB{0.71, 0.48, 0.34}, chipMask)

	// Warm sandy mortar grout.
	groutBase := tazljLerpRGB(tazljRGB{0.79, 0.74, 0.65}, tazljRGB{0.55, 0.50, 0.43}, opts.Wear*0.55)
	groutColor := tazljScaleRGB(groutBase, 0.92+0.14*fineNoise)

	albedo := tazljLerpRGB(groutColor, tileColor, tileMask)

	// Pronounced handmade kiln-edge pillowing and thick painted slip relief.
	paintRelief := (cobaltMedallion*0.018 + sunflowerFill*0.015 + cornerTerra*0.020) * (0.7 + 0.3*brushNoise)
	dome := 0.66 + 0.22*pillow + 0.04*math.Sin(lu*math.Pi)*math.Sin(lv*math.Pi)
	dome += tileHeight + cx*tiltX + cy*tiltY + paintRelief + (brushNoise-0.5)*0.022
	dome -= craqLine*(0.025+0.042*opts.Wear) + chipMask*0.16
	groutH := 0.16 + fineNoise*0.06
	height := tazljLerp(groutH, dome, tileMask)

	glazeRough := 0.16 + 0.06*brushNoise + 0.08*opts.Wear
	glazeRough = tazljLerp(glazeRough, 0.60, craqLine*(0.35+0.45*opts.Wear))
	glazeRough = tazljLerp(glazeRough, 0.86, chipMask)
	rough := tazljLerp(0.84+0.07*fineNoise, glazeRough, tileMask)

	ao := tazljLerp(0.54, 0.98-craqLine*0.10*opts.Wear-chipMask*0.16, pillow)

	return tazljSample{
		albedo: albedo,
		height: height,
		rough:  rough,
		ao:     ao,
	}
}

func tazljHash2D(ix, iy int, seed int64) float64 {
	h := uint64(int64(ix)*374761393 + int64(iy)*668265263 + seed*1442695041)
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return float64(h&0xFFFFFF) / float64(0x1000000)
}

func tazljValueNoisePeriodic(u, v float64, period int, seed int64) float64 {
	if period < 1 {
		period = 1
	}
	fx := u * float64(period)
	fy := v * float64(period)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := ((x0 % period) + period) % period
	iy0 := ((y0 % period) + period) % period
	ix1 := (ix0 + 1) % period
	iy1 := (iy0 + 1) % period

	v00 := tazljHash2D(ix0, iy0, seed)
	v10 := tazljHash2D(ix1, iy0, seed)
	v01 := tazljHash2D(ix0, iy1, seed)
	v11 := tazljHash2D(ix1, iy1, seed)

	a := v00 + (v10-v00)*sx
	b := v01 + (v11-v01)*sx
	return a + (b-a)*sy
}

func tazljFBMPeriodic(u, v float64, basePeriod, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tazljValueNoisePeriodic(u, v, period, seed+int64(i)*997)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tazljCraquelurePeriodic(u, v float64, period int, seed int64) (edgeDist, cellVal float64) {
	if period < 2 {
		period = 2
	}
	fx := u * float64(period)
	fy := v * float64(period)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	bestVal := 0.0

	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			nx := cx + ox
			ny := cy + oy
			wx := ((nx % period) + period) % period
			wy := ((ny % period) + period) % period
			px := float64(nx) + 0.15 + 0.70*tazljHash2D(wx, wy, seed)
			py := float64(ny) + 0.15 + 0.70*tazljHash2D(wx, wy, seed+7919)
			dx := px - fx
			dy := py - fy
			d := math.Hypot(dx, dy)
			if d < d1 {
				d2 = d1
				d1 = d
				bestVal = tazljHash2D(wx, wy, seed+15485863)
			} else if d < d2 {
				d2 = d
			}
		}
	}
	return d2 - d1, bestVal
}

func tazljSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tazljClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tazljLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tazljLerpRGB(a, b tazljRGB, t float64) tazljRGB {
	return tazljRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tazljScaleRGB(c tazljRGB, s float64) tazljRGB {
	return tazljRGB{
		r: tazljClamp01(c.r * s),
		g: tazljClamp01(c.g * s),
		b: tazljClamp01(c.b * s),
	}
}

func tazljClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tazljToByte(v float64) uint8 {
	v = tazljClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tazljSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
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
	return (sum / float64(count)) / 255.0
}

func tazljWritePNG(path string, img *image.NRGBA) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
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
		return fmt.Errorf("encode %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}
