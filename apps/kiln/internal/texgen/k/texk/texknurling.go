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
	tknrlDefaultSize   = 512
	tknrlMinSize       = 16
	tknrlMaxSize       = 4096
	tknrlDefaultRepeat = 16
	tknrlMinRepeat     = 2
	tknrlMaxRepeat     = 128
	tknrlDefaultWear   = 0.30
	tknrlMinWear       = 0.0
	tknrlMaxWear       = 1.0
	tknrlDefaultSeed   = int64(42)
)

var tknrlStyles = []string{"diamond", "straight", "annular"}
var tknrlTints = []string{"steel", "gunmetal", "brass", "titanium", "anodized", "copper"}

var TexknurlingCommand = &clikit.Command{
	Name:    "texknurling",
	Summary: "Synthesize seamless procedural machined metal grip knurling PBR textures (diamond, straight, annular)",
	Define:  tknrlDefine,
}

type tknrlResult struct {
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

type tknrlOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tknrlMaps struct {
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

type tknrlRGB struct {
	r, g, b float64
}

type tknrlPalette struct {
	base    tknrlRGB
	peak    tknrlRGB
	crevice tknrlRGB
	grime   tknrlRGB
	rawEdge tknrlRGB
	roughHi float64
	roughLo float64
}

type tknrlOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func tknrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG output (required)")
	fs.StringVar(&style, "style", "diamond", "machined knurling pattern `style` ("+strings.Join(tknrlStyles, ", ")+")")
	size := clikit.SizeVar(fs, tknrlDefaultSize, tknrlMinSize, tknrlMaxSize)
	fs.IntVar(&repeat, "repeat", tknrlDefaultRepeat, fmt.Sprintf("periodic knurling pitch `repeats` per tile (%d..%d)", tknrlMinRepeat, tknrlMaxRepeat))
	fs.StringVar(&tint, "tint", "steel", "metal alloy finish `tint` ("+strings.Join(tknrlTints, ", ")+", or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tknrlDefaultWear, fmt.Sprintf("peak burnishing, edge wear, and oiled crevice grime `intensity` (%g..%g)", tknrlMinWear, tknrlMaxWear))
	fs.Int64Var(&seed, "seed", tknrlDefaultSeed, "deterministic integer `seed` for lathe striations, tool chatter, and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex knurling takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex knurling requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tknrlIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tknrlStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tknrlMinRepeat || repeat > tknrlMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tknrlMinRepeat, tknrlMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tknrlMinWear || wear > tknrlMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tknrlMinWear, tknrlMaxWear, wear)
		}

		tintExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "tint" {
				tintExplicit = true
			}
		})
		if !tintExplicit && style == "annular" {
			tint = "anodized"
		}

		normTint, _, err := tknrlResolveTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tknrlOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   normTint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tknrlSynthesize(opts)
		paths := tknrlResolvePaths(outPrefix)

		if err := tknrlWritePNG(paths.albedo, maps.Albedo); err != nil {
			return err
		}
		if err := tknrlWritePNG(paths.normal, maps.Normal); err != nil {
			return err
		}
		if err := tknrlWritePNG(paths.roughness, maps.Roughness); err != nil {
			return err
		}
		if err := tknrlWritePNG(paths.ao, maps.AO); err != nil {
			return err
		}
		if err := tknrlWritePNG(paths.height, maps.Height); err != nil {
			return err
		}

		doc := tknrlResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texknurling"},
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
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tknrlIsValidStyle(s string) bool {
	for _, v := range tknrlStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tknrlResolveTint(raw string) (string, tknrlPalette, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "steel":
		return s, tknrlPalette{
			base:    tknrlRGB{0.56, 0.58, 0.61},
			peak:    tknrlRGB{0.82, 0.84, 0.87},
			crevice: tknrlRGB{0.14, 0.15, 0.17},
			grime:   tknrlRGB{0.08, 0.08, 0.075},
			rawEdge: tknrlRGB{0.86, 0.88, 0.90},
			roughLo: 0.18,
			roughHi: 0.72,
		}, nil
	case "gunmetal":
		return s, tknrlPalette{
			base:    tknrlRGB{0.24, 0.26, 0.29},
			peak:    tknrlRGB{0.52, 0.55, 0.59},
			crevice: tknrlRGB{0.07, 0.075, 0.085},
			grime:   tknrlRGB{0.045, 0.045, 0.04},
			rawEdge: tknrlRGB{0.72, 0.74, 0.77},
			roughLo: 0.22,
			roughHi: 0.78,
		}, nil
	case "brass":
		return s, tknrlPalette{
			base:    tknrlRGB{0.68, 0.54, 0.24},
			peak:    tknrlRGB{0.90, 0.76, 0.40},
			crevice: tknrlRGB{0.20, 0.15, 0.07},
			grime:   tknrlRGB{0.10, 0.085, 0.05},
			rawEdge: tknrlRGB{0.93, 0.81, 0.46},
			roughLo: 0.17,
			roughHi: 0.74,
		}, nil
	case "titanium":
		return s, tknrlPalette{
			base:    tknrlRGB{0.50, 0.49, 0.47},
			peak:    tknrlRGB{0.74, 0.73, 0.70},
			crevice: tknrlRGB{0.15, 0.145, 0.14},
			grime:   tknrlRGB{0.09, 0.085, 0.08},
			rawEdge: tknrlRGB{0.80, 0.79, 0.76},
			roughLo: 0.24,
			roughHi: 0.75,
		}, nil
	case "anodized":
		return s, tknrlPalette{
			base:    tknrlRGB{0.12, 0.13, 0.145},
			peak:    tknrlRGB{0.22, 0.23, 0.25},
			crevice: tknrlRGB{0.045, 0.048, 0.055},
			grime:   tknrlRGB{0.035, 0.035, 0.032},
			rawEdge: tknrlRGB{0.76, 0.78, 0.81},
			roughLo: 0.20,
			roughHi: 0.80,
		}, nil
	case "copper":
		return s, tknrlPalette{
			base:    tknrlRGB{0.72, 0.41, 0.28},
			peak:    tknrlRGB{0.92, 0.62, 0.46},
			crevice: tknrlRGB{0.22, 0.12, 0.08},
			grime:   tknrlRGB{0.10, 0.075, 0.06},
			rawEdge: tknrlRGB{0.95, 0.68, 0.52},
			roughLo: 0.18,
			roughHi: 0.76,
		}, nil
	}

	rgb, ok := tknrlParseHex(s)
	if !ok {
		return "", tknrlPalette{}, fmt.Errorf("must be one of %s or #RRGGBB, got %q", strings.Join(tknrlTints, ", "), raw)
	}
	normHex := fmt.Sprintf("#%02x%02x%02x", tknrlToByte(rgb.r), tknrlToByte(rgb.g), tknrlToByte(rgb.b))
	peak := tknrlLerpRGB(rgb, tknrlRGB{0.95, 0.96, 0.98}, 0.42)
	crevice := tknrlScaleRGB(rgb, 0.24)
	grime := tknrlLerpRGB(tknrlScaleRGB(rgb, 0.14), tknrlRGB{0.06, 0.06, 0.055}, 0.5)
	rawEdge := tknrlLerpRGB(rgb, tknrlRGB{0.90, 0.91, 0.93}, 0.58)
	return normHex, tknrlPalette{
		base:    rgb,
		peak:    peak,
		crevice: crevice,
		grime:   grime,
		rawEdge: rawEdge,
		roughLo: 0.19,
		roughHi: 0.76,
	}, nil
}

func tknrlParseHex(s string) (tknrlRGB, bool) {
	hex := strings.TrimPrefix(s, "#")
	if len(hex) != 6 {
		return tknrlRGB{}, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return tknrlRGB{}, false
	}
	return tknrlRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, true
}

func tknrlResolvePaths(outPrefix string) tknrlOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tknrlOutputPaths{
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
	return tknrlOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tknrlSynthesize(opts tknrlOptions) tknrlMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	_, pal, err := tknrlResolveTint(opts.Tint)
	if err != nil {
		_, pal, _ = tknrlResolveTint("steel")
	}

	heights := make([]float64, total)
	albedoBuf := make([]tknrlRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "straight":
		tknrlSynthesizeStraight(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	case "annular":
		tknrlSynthesizeAnnular(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		tknrlSynthesizeDiamond(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 3.6
	switch opts.Style {
	case "straight":
		normalStrength = 3.2
	case "annular":
		normalStrength = 4.0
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
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tknrlToByte(nx*0.5 + 0.5),
				G: tknrlToByte(ny*0.5 + 0.5),
				B: tknrlToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tknrlClamp01((localMean - hC) * 2.8)
			aoVal := tknrlClamp01(1.0 - cavityBuf[idx]*0.66 - crevice*0.24)
			aoImg.SetGray(x, y, color.Gray{Y: tknrlToByte(aoVal)})
			sumAO += aoVal

			hVal := tknrlClamp01(hC)
			heightImg.SetGray(x, y, color.Gray{Y: tknrlToByte(hVal)})
			sumHeight += hVal

			rVal := tknrlClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tknrlToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tknrlClamp01(c.r)
			gC := tknrlClamp01(c.g)
			bC := tknrlClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tknrlToByte(rC),
				G: tknrlToByte(gC),
				B: tknrlToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tknrlSeamlessEdgeDiff(albedoImg)

	return tknrlMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

func tknrlSynthesizeDiamond(
	opts tknrlOptions,
	pal tknrlPalette,
	heights []float64,
	albedoBuf []tknrlRGB,
	roughBuf, cavityBuf []float64,
) {
	w, hgt := opts.Width, opts.Height
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(hgt)
	rep := float64(opts.Repeat)
	wear := opts.Wear
	seed := opts.Seed

	// Truncation plateau lowers slightly as wear flattens the diamond tips.
	plateauCut := 0.84 - wear*0.14
	latheFreq := opts.Repeat * 6
	if latheFreq < 24 {
		latheFreq = 24
	}
	chatterFreq := opts.Repeat * 2

	for y := 0; y < hgt; y++ {
		v := (float64(y) + 0.5) * invH
		latheStrip := tknrlPeriodicNoise1D(v, latheFreq, seed^0x1357)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// 45-degree diagonal periodic coordinates.
			d1 := (u + v) * rep
			d2 := (u - v) * rep
			t1 := tknrlTriWave(d1)
			t2 := tknrlTriWave(d2)

			// Pyramidal diamond ridge with softly beveled flat-topped worn crown.
			rawPyr := math.Min(t1, t2)
			beveled := tknrlSmoothMin(rawPyr, plateauCut, 0.055) / plateauCut
			// Subtle radius at V-groove root to mimic lathe knurl wheel tip.
			h := tknrlSmoothMax(beveled, 0.03, 0.025)

			// Fine diagonal tool chatter on flanks and lathe turning marks on crowns.
			chatter := (tknrlPeriodicFBM(u, v, chatterFreq, chatterFreq, 3, seed^0x2468) - 0.5) * 0.045
			crownMask := tknrlSmoothstep(0.76, 0.96, h)
			latheMark := (latheStrip - 0.5) * 0.032 * (0.35 + 0.65*crownMask)

			// Micro-scratches on worn crowns.
			scratchNoise := tknrlPeriodicFBM(u, v, opts.Repeat*3, opts.Repeat, 2, seed^0x55aa)
			scratch := tknrlSmoothstep(0.74, 0.92, scratchNoise) * wear * crownMask * 0.035

			hFinal := tknrlClamp01(h + chatter*(1.0-crownMask*0.5) + latheMark - scratch)
			heights[idx] = hFinal

			// Crevice and oil grime accumulation in V-grooves and groove intersections.
			valley1 := 1.0 - t1
			valley2 := 1.0 - t2
			grooveDepth := 1.0 - hFinal
			intersectionPit := valley1 * valley2
			grimeNoise := tknrlPeriodicFBM(u, v, opts.Repeat, opts.Repeat, 3, seed^0x7711)
			oilMask := tknrlClamp01((grooveDepth*0.85 + intersectionPit*0.65) * (0.55 + 0.55*wear) * (0.65 + 0.70*grimeNoise))
			cavityBuf[idx] = tknrlClamp01(grooveDepth*0.78 + intersectionPit*0.45 + oilMask*0.18)

			// Albedo: dark oiled crevices -> brushed machined flanks -> burnished peaks.
			flankTone := tknrlPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 2, seed^0x91e3)
			col := tknrlLerpRGB(pal.crevice, pal.base, tknrlSmoothstep(0.08, 0.62, hFinal))
			col = tknrlScaleRGB(col, 0.92+0.16*flankTone)

			// Peak burnishing increases with wear.
			burnish := crownMask * (0.35 + 0.65*wear) * (0.80 + 0.40*latheStrip)
			col = tknrlLerpRGB(col, pal.peak, tknrlClamp01(burnish))
			// Exposed bright edge highlight at the crown shoulder.
			shoulder := tknrlSmoothstep(0.55, 0.82, hFinal) * (1.0 - tknrlSmoothstep(0.84, 0.98, hFinal))
			col = tknrlLerpRGB(col, pal.rawEdge, shoulder*wear*0.42)
			// Dark oiled grime in deep V-grooves.
			col = tknrlLerpRGB(col, pal.grime, oilMask*0.68)
			albedoBuf[idx] = col

			// Roughness: burnished low-roughness peaks, brushed flanks, oily matte crevices.
			baseRough := tknrlLerp(pal.roughHi, pal.roughLo+0.14, tknrlSmoothstep(0.05, 0.72, hFinal))
			baseRough -= crownMask * (0.06 + 0.12*wear)
			baseRough += (latheStrip - 0.5) * 0.05
			baseRough += oilMask * 0.16
			roughBuf[idx] = tknrlClamp(baseRough, 0.08, 0.95)
		}
	}
}

func tknrlSynthesizeStraight(
	opts tknrlOptions,
	pal tknrlPalette,
	heights []float64,
	albedoBuf []tknrlRGB,
	roughBuf, cavityBuf []float64,
) {
	w, hgt := opts.Width, opts.Height
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(hgt)
	rep := float64(opts.Repeat)
	wear := opts.Wear
	seed := opts.Seed

	crownCut := 0.90 - wear*0.11
	turnFreq := opts.Repeat * 5
	if turnFreq < 32 {
		turnFreq = 32
	}

	for y := 0; y < hgt; y++ {
		v := (float64(y) + 0.5) * invH
		// Fine circumferential lathe turning striations perpendicular to the straight flutes.
		turnLine := tknrlPeriodicNoise1D(v, turnFreq, seed^0x3141)
		macroTurn := tknrlPeriodicNoise1D(v, opts.Repeat, seed^0x2718)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// Parallel vertical fluted V-ridges along u.
			tri := tknrlTriWave(u * rep)
			// Slight concave optical flute curvature like camera lens focus rings.
			fluted := math.Pow(tknrlClamp01(tri), 0.92)
			ridge := tknrlSmoothMin(fluted, crownCut, 0.038) / crownCut
			h := tknrlSmoothMax(ridge, 0.025, 0.02)

			crestMask := tknrlSmoothstep(0.74, 0.96, h)
			// Subtle edge nicks and micro-wear along ridge crests.
			nickNoise := tknrlPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*4, 3, seed^0x6180)
			nick := tknrlSmoothstep(0.76, 0.94, nickNoise) * wear * crestMask * 0.065

			// Longitudinal micro-tool marks along the flute plus turning striations across.
			fluteChatter := (tknrlPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat, 2, seed^0x8833) - 0.5) * 0.03
			turnMark := (turnLine - 0.5) * 0.026 * (0.4 + 0.6*crestMask)

			hFinal := tknrlClamp01(h + fluteChatter + turnMark - nick)
			heights[idx] = hFinal

			valley := 1.0 - hFinal
			grimeNoise := tknrlPeriodicFBM(u, v, opts.Repeat, opts.Repeat*2, 3, seed^0x4499)
			oilMask := tknrlClamp01(math.Pow(valley, 1.35) * (0.45 + 0.65*wear) * (0.6 + 0.8*grimeNoise))
			cavityBuf[idx] = tknrlClamp01(valley*0.82 + oilMask*0.18)

			// Albedo with subtle circumferential turning-band variation and polished ridge spines.
			col := tknrlLerpRGB(pal.crevice, pal.base, tknrlSmoothstep(0.06, 0.64, hFinal))
			col = tknrlScaleRGB(col, 0.93+0.12*macroTurn+0.04*(turnLine-0.5))

			crestWear := crestMask * (0.30 + 0.70*wear) * (0.75 + 0.50*nickNoise)
			col = tknrlLerpRGB(col, pal.peak, tknrlClamp01(crestWear*0.85))
			col = tknrlLerpRGB(col, pal.rawEdge, tknrlClamp01(crestMask*wear*0.55))
			col = tknrlLerpRGB(col, pal.grime, oilMask*0.65)
			albedoBuf[idx] = col

			// Roughness: crisp polished ridge spines, satin machined flutes, dusty matte V-troughs.
			rVal := tknrlLerp(pal.roughHi, pal.roughLo+0.10, tknrlSmoothstep(0.05, 0.76, hFinal))
			rVal -= crestMask * (0.07 + 0.10*wear)
			rVal += (turnLine - 0.5) * 0.045
			rVal += oilMask * 0.14
			roughBuf[idx] = tknrlClamp(rVal, 0.08, 0.95)
		}
	}
}

func tknrlSynthesizeAnnular(
	opts tknrlOptions,
	pal tknrlPalette,
	heights []float64,
	albedoBuf []tknrlRGB,
	roughBuf, cavityBuf []float64,
) {
	w, hgt := opts.Width, opts.Height
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(hgt)
	rep := float64(opts.Repeat)
	wear := opts.Wear
	seed := opts.Seed

	// Periodic circumferential tactical relief channels every 4 knurl pitches.
	annularBands := opts.Repeat / 4
	if annularBands < 1 {
		annularBands = 1
	}
	annularRep := float64(annularBands)
	beadFreq := opts.Repeat * 5
	if beadFreq < 32 {
		beadFreq = 32
	}

	for y := 0; y < hgt; y++ {
		v := (float64(y) + 0.5) * invH
		// Annular groove profile in v: wide checkered band with crisp chamfered ring channel.
		annTri := tknrlTriWave(v * annularRep)
		annGroove := tknrlSmoothstep(0.04, 0.14, annTri)
		annRim := tknrlSmoothstep(0.06, 0.14, annTri) * (1.0 - tknrlSmoothstep(0.14, 0.22, annTri))

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// Cross-hatched checkering: flat diamond islands separated by recessed channels.
			d1 := (u + v) * rep
			d2 := (u - v) * rep
			t1 := tknrlTriWave(d1)
			t2 := tknrlTriWave(d2)

			c1 := tknrlSmoothstep(0.08, 0.26, t1)
			c2 := tknrlSmoothstep(0.08, 0.26, t2)
			island := math.Min(c1, c2)

			// Combine diamond checkering islands with deeper annular relief grooves.
			baseH := math.Min(island*0.92+0.08, annGroove*0.96+0.04)

			// Bead-blasted matte micro-texture on flat island tops.
			islandTop := tknrlSmoothstep(0.82, 0.97, baseH)
			bead := (tknrlPeriodicFBM(u, v, beadFreq, beadFreq, 3, seed^0x9e37) - 0.5) * 0.042
			hFinal := tknrlClamp01(baseH + bead*islandTop)
			heights[idx] = hFinal

			// Edge-wear mask along chamfered island rims and annular groove lips.
			islandRim := tknrlSmoothstep(0.22, 0.62, island) * (1.0 - tknrlSmoothstep(0.68, 0.95, island))
			wearNoise := tknrlPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 3, seed^0xb7e1)
			edgeWear := tknrlClamp01((islandRim*0.95 + annRim*0.85) * wear * (0.55 + 0.90*wearNoise))

			// Recessed channel AO & trapped grime.
			channelMask := 1.0 - hFinal
			grimeNoise := tknrlPeriodicFBM(u, v, opts.Repeat, opts.Repeat, 2, seed^0xc2b2)
			grime := tknrlClamp01(math.Pow(channelMask, 1.2) * (0.50 + 0.55*wear) * (0.65 + 0.70*grimeNoise))
			cavityBuf[idx] = tknrlClamp01(channelMask*0.84 + grime*0.16)

			// Albedo: dark recessed channels, bead-blasted anodized flat islands, bright metallic edge wear.
			col := tknrlLerpRGB(pal.crevice, pal.base, tknrlSmoothstep(0.10, 0.78, hFinal))
			col = tknrlScaleRGB(col, 0.94+0.12*(bead/0.042+0.5))
			// Subtle sheen on flat island tops from handling.
			col = tknrlLerpRGB(col, pal.peak, islandTop*wear*0.28)
			// Bright anodized edge-wear highlights revealing raw machined metal.
			col = tknrlLerpRGB(col, pal.rawEdge, tknrlClamp01(edgeWear*1.15))
			col = tknrlLerpRGB(col, pal.grime, grime*0.62)
			albedoBuf[idx] = col

			// Roughness: matte bead-blasted anodized islands, smooth raw-metal worn rims, rough recessed channels.
			rVal := tknrlLerp(pal.roughHi, pal.roughLo+0.26, tknrlSmoothstep(0.08, 0.80, hFinal))
			rVal += islandTop * (0.06 + bead*0.8)
			rVal = tknrlLerp(rVal, pal.roughLo, tknrlClamp01(edgeWear*1.1))
			rVal += grime * 0.14
			roughBuf[idx] = tknrlClamp(rVal, 0.08, 0.96)
		}
	}
}

func tknrlTriWave(x float64) float64 {
	f := x - math.Floor(x)
	return 1.0 - 2.0*math.Abs(f-0.5)
}

func tknrlSmoothMin(a, b, k float64) float64 {
	if k <= 0 {
		return math.Min(a, b)
	}
	h := tknrlClamp01(0.5 + 0.5*(b-a)/k)
	return b*(1.0-h) + a*h - k*h*(1.0-h)
}

func tknrlSmoothMax(a, b, k float64) float64 {
	return -tknrlSmoothMin(-a, -b, k)
}

func tknrlSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tknrlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tknrlQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tknrlHashU64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tknrlHash2D(ix, iy int, seed int64) float64 {
	h := tknrlHashU64(uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(seed))
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tknrlPeriodicNoise1D(u float64, period int, seed int64) float64 {
	if period < 1 {
		period = 1
	}
	fx := u * float64(period)
	ix := int(math.Floor(fx))
	tx := tknrlQuintic(fx - math.Floor(fx))
	i0 := ((ix % period) + period) % period
	i1 := (i0 + 1) % period
	v0 := tknrlHash2D(i0, 0, seed)
	v1 := tknrlHash2D(i1, 0, seed)
	return tknrlLerp(v0, v1, tx)
}

func tknrlPeriodicNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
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
	tx := tknrlQuintic(fx - math.Floor(fx))
	ty := tknrlQuintic(fy - math.Floor(fy))

	x0 := ((ix % periodX) + periodX) % periodX
	x1 := (x0 + 1) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	y1 := (y0 + 1) % periodY

	n00 := tknrlHash2D(x0, y0, seed)
	n10 := tknrlHash2D(x1, y0, seed)
	n01 := tknrlHash2D(x0, y1, seed)
	n11 := tknrlHash2D(x1, y1, seed)

	nx0 := tknrlLerp(n00, n10, tx)
	nx1 := tknrlLerp(n01, n11, tx)
	return tknrlLerp(nx0, nx1, ty)
}

func tknrlPeriodicFBM(u, v float64, baseX, baseY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px := baseX
	py := baseY
	for i := 0; i < octaves; i++ {
		sum += amp * tknrlPeriodicNoise2D(u, v, px, py, seed+int64(i)*1013)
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

func tknrlLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tknrlLerpRGB(a, b tknrlRGB, t float64) tknrlRGB {
	return tknrlRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tknrlScaleRGB(c tknrlRGB, s float64) tknrlRGB {
	return tknrlRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tknrlClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tknrlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tknrlToByte(v float64) uint8 {
	v = tknrlClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tknrlSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func tknrlGraySeamlessEdgeDiff(img *image.Gray) float64 {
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

func tknrlWritePNG(path string, img image.Image) error {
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
