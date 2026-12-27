package texpe

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	tprfmDefaultSize   = 512
	tprfmMinSize       = 16
	tprfmMaxSize       = 4096
	tprfmDefaultRepeat = 4
	tprfmMinRepeat     = 1
	tprfmMaxRepeat     = 32
	tprfmDefaultWear   = 0.15
	tprfmDefaultSeed   = int64(42)
)

var tprfmStyles = []string{"round", "slotted", "speaker"}

var TexperforatedmetalCommand = &clikit.Command{
	Name:    "texperforatedmetal",
	Summary: "Synthesize seamless procedural perforated steel sheet, slotted ventilation panel, micro-perforated speaker grille, metal tool wall and hex grille PBR textures (albedo, normal, roughness, AO, height), opaque behind the holes",
	Define:  tprfmDefine,
	Out:     clikit.OutMaps,
}

type tprfmResult struct {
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
	MeanAO           float64 `json:"meanAO"`
	OpenAreaFraction float64 `json:"openAreaFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tprfmOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tprfmRGB
	Wear    float64
	Seed    int64
}

type tprfmMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	OpenAreaFraction float64
	SeamlessEdgeDiff float64
}

type tprfmRGB struct {
	r, g, b float64
}

func tprfmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&style, "style", "round", "perforated metal `style` ("+strings.Join(tprfmStyles, ", ")+"; kiln gen tex metalgrid cuts the holes out of its alpha), or a finished sheet tinted by -tint: staggered-round (staggered round-hole grate), louver (slotted louver vent) or hex (hex acoustic grille)")
	size := clikit.SizeVar(fs, tprfmDefaultSize, tprfmMinSize, tprfmMaxSize)
	fs.IntVar(&repeat, "repeat", tprfmDefaultRepeat, fmt.Sprintf("perforation grid `repeats` per tile (%d..%d; %d..%d with staggered-round, louver or hex)", tprfmMinRepeat, tprfmMaxRepeat, tprfsMinRepeat, tprfsMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional base metal or paint `#RRGGBB` hex color override; with staggered-round, louver or hex the sheet finish ("+strings.Join(tprfsTints, ", ")+", default "+tprfsDefaultTint+")")
	fs.Float64Var(&wear, "wear", tprfmDefaultWear, fmt.Sprintf("surface `wear`, edge scratching, and oxidation factor (0..1; %g by default with staggered-round, louver or hex)", tprfsDefaultWear))
	fs.Int64Var(&seed, "seed", tprfmDefaultSeed, "deterministic integer `seed` for grain, foam, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tpgbdSheetVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex perforatedmetal takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex perforatedmetal requires -o <folder or albedo.png>")
		}
		if key := strings.ToLower(strings.TrimSpace(style)); tprfmSteelStyles[key] != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tprfsRun(a, set, outDir, key, size, repeat, tint, wear, seed, asJSON)
		}
		if info, err := os.Stat(clikit.MapDir(outDir)); err == nil && !info.IsDir() {
			return clikit.Usagef("-o %q: %s exists and is not a folder", outDir, clikit.MapDir(outDir))
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tprfmContains(tprfmStyles, style) {
			return clikit.Usagef("-style must be one of %s, staggered-round, louver, hex, %s, got %q", strings.Join(tprfmStyles, ", "), strings.Join(tpgbdSheetStyles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tprfmMinRepeat || repeat > tprfmMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tprfmMinRepeat, tprfmMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		var (
			hasTint bool
			tintRGB tprfmRGB
		)
		tint = strings.TrimSpace(tint)
		if tint != "" {
			parsed, normHex, err := tprfmParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			tint = normHex
		}

		opts := tprfmOptions{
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

		maps := tprfmSynthesize(opts)

		if err := os.MkdirAll(clikit.MapDir(outDir), 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", clikit.MapDir(outDir), err)
		}

		albedoPath := clikit.MapPath(outDir, "albedo")
		normalPath := clikit.MapPath(outDir, "normal")
		roughPath := clikit.MapPath(outDir, "roughness")
		aoPath := clikit.MapPath(outDir, "ao")
		heightPath := clikit.MapPath(outDir, "height")

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{albedoPath, maps.Albedo},
			{normalPath, maps.Normal},
			{roughPath, maps.Roughness},
			{aoPath, maps.AO},
			{heightPath, maps.Height},
		}
		for _, item := range toWrite {
			if err := tprfmWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tprfmResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texperforatedmetal"},
			OutDir:           clikit.MapDir(outDir),
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			OpenAreaFraction: maps.OpenAreaFraction,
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
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, open=%.3f, seam=%.4f)\n",
				albedoPath, opts.Width, opts.Height, opts.Style, opts.Repeat, tintLabel, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.OpenAreaFraction, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tprfmContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func tprfmParseHexColor(s string) (tprfmRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tprfmRGB{}, "", fmt.Errorf("expected 6-digit hex color (#RRGGBB), got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tprfmRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tprfmRGB{r: r, g: g, b: b}, "#" + strings.ToLower(raw), nil
}

func tprfmWritePNG(path string, img *image.NRGBA) error {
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

func tprfmSynthesize(opts tprfmOptions) tprfmMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tprfmRGB, total)
	roughBuf := make([]float64, total)
	aoBuf := make([]float64, total)
	microDX := make([]float64, total)
	microDY := make([]float64, total)

	var openCount int
	switch opts.Style {
	case "slotted":
		openCount = tprfmSynthesizeSlotted(opts, heights, albedoBuf, roughBuf, aoBuf, microDX, microDY)
	case "speaker":
		openCount = tprfmSynthesizeSpeaker(opts, heights, albedoBuf, roughBuf, aoBuf, microDX, microDY)
	default: // round
		openCount = tprfmSynthesizeRound(opts, heights, albedoBuf, roughBuf, aoBuf, microDX, microDY)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	switch opts.Style {
	case "slotted":
		normalStrength = 2.8
	case "speaker":
		normalStrength = 2.2
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.9)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.9)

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

			nx := -dx + microDX[idx]
			ny := -dy + microDY[idx]
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tprfmToByte(nx*0.5 + 0.5),
				G: tprfmToByte(ny*0.5 + 0.5),
				B: tprfmToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tprfmClamp01((localMean - hC) * 1.8)
			aoVal := tprfmClamp01(aoBuf[idx] - crevice*0.14)
			aoByte := tprfmToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += aoVal

			hByte := tprfmToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tprfmClamp01(roughBuf[idx])
			rByte := tprfmToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tprfmClamp01(c.r)
			gC := tprfmClamp01(c.g)
			bC := tprfmClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tprfmToByte(rC),
				G: tprfmToByte(gC),
				B: tprfmToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tprfmSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tprfmMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		OpenAreaFraction: float64(openCount) * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tprfmSynthesizeRound generates a brushed stainless-steel industrial panel punched with a
// seamless staggered 60-degree triangular lattice of circular holes, crisp punched rim bevels,
// and deep pitch-black interior cavity AO.
func tprfmSynthesizeRound(
	opts tprfmOptions,
	heights []float64,
	albedoBuf []tprfmRGB,
	roughBuf, aoBuf, microDX, microDY []float64,
) int {
	w, h := opts.Width, opts.Height
	// Pixel-sized edge widths in UV come from the shorter side, so they span at least that many pixels on both axes.
	invN := 1.0 / float64(min(w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	wear := opts.Wear
	seed := opts.Seed

	// Staggered 60-degree triangular grid: integer cols and rowPairs guarantee exact tiling.
	cols := opts.Repeat * 2
	if cols < 2 {
		cols = 2
	}
	rowPairs := int(math.Round(float64(cols) / math.Sqrt(3.0)))
	if rowPairs < 1 {
		rowPairs = 1
	}
	cellW := 1.0 / float64(cols)
	cellH := 1.0 / float64(rowPairs)

	holeR := 0.31 * cellW
	bevelW := math.Max(0.075*cellW, 1.35*invN)
	aaW := math.Max(0.65*invN, 0.008*cellW)

	baseSteel := tprfmRGB{0.73, 0.755, 0.785}
	if opts.HasTint {
		baseSteel = opts.TintRGB
	}
	rimHighlight := tprfmScaleRGB(tprfmLerpRGB(baseSteel, tprfmRGB{0.94, 0.96, 0.98}, 0.35), 1.04)
	oxideColor := tprfmLerpRGB(baseSteel, tprfmRGB{0.34, 0.31, 0.27}, 0.62)
	cavityColor := tprfmRGB{0.015, 0.017, 0.020}

	brushFreqX := tprfmMaxInt(2, opts.Repeat*2)
	brushFreqY := tprfmMaxInt(24, opts.Repeat*28)
	wearFreq := tprfmMaxInt(4, opts.Repeat*2)
	scratchFreqX := tprfmMaxInt(6, opts.Repeat*3)
	scratchFreqY := tprfmMaxInt(18, opts.Repeat*12)

	openCount := 0
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			d := tprfmTriGridDist(u, v, cellW, cellH)
			sd := d - holeR

			// Anisotropic horizontal stainless-steel brushing.
			brush1 := tprfmPeriodicNoise(u, v, brushFreqX, brushFreqY, seed, 11)
			brush2 := tprfmPeriodicNoise(u, v, brushFreqX*2, brushFreqY*2, seed, 23)
			brush := brush1*0.65 + brush2*0.35

			mill := tprfmPeriodicFBM(u, v, wearFreq, wearFreq, 3, seed, 37)
			smudge := tprfmPeriodicFBM(u, v, wearFreq*2, wearFreq*2, 3, seed, 53)
			scratchN := tprfmPeriodicNoise(u+v, v, scratchFreqX, scratchFreqY, seed, 71)
			scratchMask := tprfmSmoothstep(0.84-wear*0.18, 0.96-wear*0.10, scratchN) * wear
			oxideMask := tprfmSmoothstep(0.62-wear*0.30, 0.86-wear*0.15, smudge) * wear

			if sd < -aaW {
				// Deep pitch-black interior cavity behind punched sheet.
				openCount++
				cavN := tprfmPeriodicNoise(u, v, cols*4, rowPairs*8, seed, 97)
				wallGlow := tprfmSmoothstep(-holeR*0.35, 0.0, sd)
				heights[idx] = 0.02 + wallGlow*0.03 + cavN*0.008
				albedoBuf[idx] = tprfmLerpRGB(cavityColor, tprfmScaleRGB(baseSteel, 0.09), wallGlow*0.45)
				roughBuf[idx] = 0.90 - wallGlow*0.12 + cavN*0.04
				aoBuf[idx] = 0.02 + wallGlow*0.05
				continue
			}

			// Anti-aliased rim transition and punched bevel profile.
			sheetMask := tprfmSmoothstep(-aaW, aaW, sd)
			if sheetMask < 0.5 {
				openCount++
			}

			bevelT := tprfmClamp01(sd / bevelW)
			// Punched rim drops steeply into the hole and rises to a subtle die-roll lip.
			lipBump := math.Sin(bevelT*math.Pi) * 0.055 * (1.0 - bevelT*0.4)
			bevelHeight := 0.12 + 0.70*tprfmSmoothstep(0.0, 1.0, bevelT) + lipBump
			flatHeight := 0.82 + (brush-0.5)*0.028 + (mill-0.5)*0.020 - scratchMask*0.035

			hSheet := tprfmLerp(bevelHeight, flatHeight, tprfmSmoothstep(0.75, 1.0, bevelT))
			hCavity := 0.035
			heights[idx] = tprfmLerp(hCavity, hSheet, sheetMask)

			// Rim highlight right on the punched bevel shoulder.
			rimSpec := math.Exp(-math.Pow((bevelT-0.62)/0.28, 2.0)) * sheetMask
			grimeRing := math.Exp(-math.Pow((bevelT-0.95)/0.55, 2.0)) * wear * (0.35 + 0.65*smudge)

			col := tprfmScaleRGB(baseSteel, 0.92+brush*0.14+(mill-0.5)*0.08)
			col = tprfmLerpRGB(col, rimHighlight, rimSpec*0.35)
			col = tprfmLerpRGB(col, oxideColor, oxideMask*0.58)
			col = tprfmLerpRGB(col, tprfmRGB{0.18, 0.17, 0.16}, grimeRing*0.42)
			col = tprfmLerpRGB(col, tprfmRGB{0.88, 0.90, 0.93}, scratchMask*0.38)
			albedoBuf[idx] = tprfmLerpRGB(cavityColor, col, sheetMask)

			rough := 0.24 + (1.0-brush)*0.11 + (mill-0.5)*0.06
			rough = tprfmLerp(rough, 0.16, rimSpec*0.45)
			rough += oxideMask * 0.34
			rough += grimeRing * 0.28
			rough = tprfmLerp(rough, 0.15, scratchMask*0.40)
			roughBuf[idx] = tprfmLerp(0.88, tprfmClamp01(rough), sheetMask)

			// Pitch-black hole cavity transitioning through tight rim occlusion to open web.
			aoSheet := 0.34 + 0.64*tprfmSmoothstep(0.0, 1.35, bevelT) - grimeRing*0.18
			aoBuf[idx] = tprfmLerp(0.03, tprfmClamp01(aoSheet), sheetMask)

			// Subtle horizontal brushed micro-normal anisotropy on the flat metal web.
			microDY[idx] = (brush - 0.5) * 0.11 * sheetMask
			microDX[idx] = (mill - 0.5) * 0.03 * sheetMask
		}
	}
	return openCount
}

// tprfmSynthesizeSlotted generates a painted olive/gunmetal equipment enclosure sheet punched
// with neat rows of rounded stadium-capsule ventilation slots, subtle stamped edge burrs,
// and light edge-scratch wear.
func tprfmSynthesizeSlotted(
	opts tprfmOptions,
	heights []float64,
	albedoBuf []tprfmRGB,
	roughBuf, aoBuf, microDX, microDY []float64,
) int {
	w, h := opts.Width, opts.Height
	// Pixel-sized edge widths in UV come from the shorter side, so they span at least that many pixels on both axes.
	invN := 1.0 / float64(min(w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	wear := opts.Wear
	seed := opts.Seed

	cols := opts.Repeat
	if cols < 1 {
		cols = 1
	}
	rows := opts.Repeat * 3
	if rows < 2 {
		rows = 2
	}
	cellW := 1.0 / float64(cols)
	cellH := 1.0 / float64(rows)

	slotR := math.Min(0.24*cellH, 0.13*cellW)
	halfL := math.Max(0.02*cellW, 0.34*cellW-slotR)
	burrW := math.Max(0.18*cellH, 1.5*invN)
	aaW := math.Max(0.65*invN, 0.012*cellH)

	paintBase := tprfmRGB{0.28, 0.325, 0.275} // painted industrial olive/gunmetal
	if opts.HasTint {
		paintBase = opts.TintRGB
	}
	bareSteel := tprfmRGB{0.68, 0.71, 0.74}
	grimeColor := tprfmRGB{0.11, 0.115, 0.105}
	cavityDark := tprfmRGB{0.024, 0.027, 0.025}

	peelFreq := tprfmMaxInt(16, opts.Repeat*14)
	wearFreq := tprfmMaxInt(4, opts.Repeat*2)
	chipFreq := tprfmMaxInt(12, opts.Repeat*8)

	openCount := 0
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// Periodic local coordinates centered in each slot cell.
			lx := (math.Mod(u, cellW) - 0.5*cellW)
			ly := (math.Mod(v, cellH) - 0.5*cellH)

			// Stadium-capsule signed distance field.
			px := math.Max(0.0, math.Abs(lx)-halfL)
			sd := math.Hypot(px, ly) - slotR

			peel := tprfmPeriodicFBM(u, v, peelFreq, peelFreq, 2, seed, 101)
			mottle := tprfmPeriodicFBM(u, v, wearFreq, wearFreq, 3, seed, 131)
			chipNoise := tprfmPeriodicFBM(u, v, chipFreq, chipFreq, 3, seed, 163)
			diagScratch := tprfmPeriodicNoise(u+v, u-v, wearFreq*3, wearFreq*10, seed, 191)

			if sd < -aaW {
				openCount++
				// Slight vertical directional shadow inside ventilation slot.
				slotDepth := tprfmClamp01((ly + slotR) / (2.0 * slotR))
				lipCatch := tprfmSmoothstep(-slotR*0.35, 0.0, sd) * slotDepth
				heights[idx] = 0.02 + slotDepth*0.04 + lipCatch*0.02
				albedoBuf[idx] = tprfmLerpRGB(cavityDark, tprfmScaleRGB(bareSteel, 0.14), lipCatch*0.55)
				roughBuf[idx] = 0.86 - lipCatch*0.18
				aoBuf[idx] = 0.03 + lipCatch*0.07
				continue
			}

			sheetMask := tprfmSmoothstep(-aaW, aaW, sd)
			if sheetMask < 0.5 {
				openCount++
			}

			burrT := tprfmClamp01(sd / burrW)
			// Stamped edge rises cleanly into a subtle raised burr crest then settles to flat sheet.
			burrCrest := math.Exp(-math.Pow((burrT-0.58)/0.26, 2.0)) * 0.075
			bevelH := 0.14 + 0.66*tprfmSmoothstep(0.0, 0.65, burrT) + burrCrest
			flatH := 0.80 + (peel-0.5)*0.022 + (mottle-0.5)*0.018
			hSheet := tprfmLerp(bevelH, flatH, tprfmSmoothstep(0.85, 1.0, burrT))

			// Edge-scratch wear concentrated along the stamped slot perimeter, plus light panel scratches.
			edgeZone := math.Exp(-math.Pow((burrT-0.38)/0.45, 2.0))
			edgeScratchThresh := 0.72 - wear*0.42
			edgeChip := tprfmSmoothstep(edgeScratchThresh, edgeScratchThresh+0.14, chipNoise) * edgeZone * (0.28 + 0.72*wear)
			faceScratch := tprfmSmoothstep(0.87-wear*0.16, 0.96-wear*0.08, diagScratch) * wear
			metalExpose := tprfmClamp01(edgeChip + faceScratch*0.75)

			// Subtle grime streak below ventilation slots when worn.
			ventGrime := tprfmSmoothstep(0.0, 0.7, burrT) * (1.0 - tprfmSmoothstep(0.7, 2.2, sd/burrW))
			ventGrime *= tprfmClamp01((ly+0.5*cellH)/cellH) * wear * (0.4 + 0.6*mottle)

			heights[idx] = tprfmLerp(0.04, hSheet-metalExpose*0.018, sheetMask)

			col := tprfmScaleRGB(paintBase, 0.91+mottle*0.16+(peel-0.5)*0.05)
			col = tprfmLerpRGB(col, grimeColor, ventGrime*0.52)
			col = tprfmLerpRGB(col, bareSteel, metalExpose*0.82)
			albedoBuf[idx] = tprfmLerpRGB(cavityDark, col, sheetMask)

			rough := 0.44 + (peel-0.5)*0.10 + (mottle-0.5)*0.08
			rough += ventGrime * 0.24
			rough = tprfmLerp(rough, 0.24, metalExpose*0.80)
			roughBuf[idx] = tprfmLerp(0.86, tprfmClamp01(rough), sheetMask)

			aoSheet := 0.30 + 0.68*tprfmSmoothstep(0.0, 1.25, burrT) - ventGrime*0.20
			aoBuf[idx] = tprfmLerp(0.04, tprfmClamp01(aoSheet), sheetMask)

			microDX[idx] = (peel - 0.5) * 0.06 * sheetMask
			microDY[idx] = (mottle - 0.5) * 0.04 * sheetMask
		}
	}
	return openCount
}

// tprfmSynthesizeSpeaker generates a matte-black powder-coated audio/electronics fine
// micro-perforated metal grille with dense dark acoustic-foam backing visible through
// tiny high-frequency perforations.
func tprfmSynthesizeSpeaker(
	opts tprfmOptions,
	heights []float64,
	albedoBuf []tprfmRGB,
	roughBuf, aoBuf, microDX, microDY []float64,
) int {
	w, h := opts.Width, opts.Height
	// Pixel-sized edge widths in UV come from the shorter side, so they span at least that many pixels on both axes.
	invN := 1.0 / float64(min(w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	wear := opts.Wear
	seed := opts.Seed

	// Dense high-frequency staggered 60-degree micro-perforation lattice.
	cols := opts.Repeat * 5
	if cols < 4 {
		cols = 4
	}
	rowPairs := int(math.Round(float64(cols) / math.Sqrt(3.0)))
	if rowPairs < 2 {
		rowPairs = 2
	}
	cellW := 1.0 / float64(cols)
	cellH := 1.0 / float64(rowPairs)

	holeR := 0.345 * cellW
	chamferW := math.Max(0.09*cellW, 1.1*invN)
	aaW := math.Max(0.55*invN, 0.015*cellW)

	coatBase := tprfmRGB{0.125, 0.130, 0.140} // matte-black powder-coated steel
	if opts.HasTint {
		coatBase = opts.TintRGB
	}
	burnished := tprfmLerpRGB(coatBase, tprfmRGB{0.42, 0.44, 0.47}, 0.55)
	foamDark := tprfmRGB{0.028, 0.030, 0.033}
	foamCell := tprfmRGB{0.072, 0.075, 0.082}
	dustColor := tprfmRGB{0.22, 0.215, 0.205}

	coatFreq := tprfmMaxInt(24, opts.Repeat*20)
	foamFreq := tprfmMaxInt(32, opts.Repeat*28)
	wearFreq := tprfmMaxInt(4, opts.Repeat*2)

	openCount := 0
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			d := tprfmTriGridDist(u, v, cellW, cellH)
			sd := d - holeR

			powder := tprfmPeriodicFBM(u, v, coatFreq, coatFreq, 2, seed, 211)
			macroWear := tprfmPeriodicFBM(u, v, wearFreq, wearFreq, 3, seed, 229)

			// Dense open-cell acoustic foam visible through micro-perforations.
			foamA := tprfmPeriodicNoise(u, v, foamFreq, foamFreq, seed, 241)
			foamB := tprfmPeriodicNoise(u, v, foamFreq*2, foamFreq*2, seed, 257)
			foamRidge := 1.0 - math.Abs(foamA*2.0-1.0)
			foamTex := tprfmClamp01(foamRidge*0.65 + foamB*0.35)

			// Hole center depth falloff (foam is slightly more lit at center of each perforation).
			holeCenter := tprfmClamp01(1.0 - d/holeR)
			foamH := 0.10 + foamTex*0.07 + holeCenter*0.03
			foamCol := tprfmLerpRGB(foamDark, foamCell, foamTex*0.65+holeCenter*0.25)
			foamCol = tprfmLerpRGB(foamCol, dustColor, wear*0.22*(0.4+0.6*macroWear))
			foamRough := tprfmClamp01(0.90 + (1.0-foamTex)*0.07)
			foamAO := 0.14 + holeCenter*0.18 + foamTex*0.06

			if sd < -aaW {
				openCount++
				heights[idx] = foamH
				albedoBuf[idx] = foamCol
				roughBuf[idx] = foamRough
				aoBuf[idx] = foamAO
				microDX[idx] = (foamA - 0.5) * 0.08
				microDY[idx] = (foamB - 0.5) * 0.08
				continue
			}

			webMask := tprfmSmoothstep(-aaW, aaW, sd)
			if webMask < 0.5 {
				openCount++
			}

			chamferT := tprfmClamp01(sd / chamferW)
			hWeb := 0.24 + 0.58*tprfmSmoothstep(0.0, 1.0, chamferT) + (powder-0.5)*0.030
			heights[idx] = tprfmLerp(foamH, hWeb, webMask)

			// Rubbed/burnished wear along grille web crests and hole rims.
			rubMask := tprfmSmoothstep(0.55-wear*0.28, 0.85-wear*0.15, macroWear) * wear
			rimRub := math.Exp(-math.Pow((chamferT-0.55)/0.35, 2.0)) * wear * 0.45
			burnish := tprfmClamp01(rubMask*0.75 + rimRub)

			colWeb := tprfmScaleRGB(coatBase, 0.88+powder*0.24+(macroWear-0.5)*0.08)
			colWeb = tprfmLerpRGB(colWeb, burnished, burnish*0.65)
			albedoBuf[idx] = tprfmLerpRGB(foamCol, colWeb, webMask)

			roughWeb := 0.60 + (powder-0.5)*0.12
			roughWeb = tprfmLerp(roughWeb, 0.34, burnish*0.70)
			roughBuf[idx] = tprfmLerp(foamRough, tprfmClamp01(roughWeb), webMask)

			aoWeb := 0.46 + 0.50*tprfmSmoothstep(0.0, 1.2, chamferT)
			aoBuf[idx] = tprfmLerp(foamAO, tprfmClamp01(aoWeb), webMask)

			microDX[idx] = (powder - 0.5) * 0.09 * webMask
			microDY[idx] = (macroWear - 0.5) * 0.05 * webMask
		}
	}
	return openCount
}

// tprfmTriGridDist computes exact Euclidean distance in [0,1) UV space to the nearest center
// of a seamless staggered 60-degree triangular lattice with cell pitch (cellW, cellH).
func tprfmTriGridDist(u, v, cellW, cellH float64) float64 {
	lx := math.Mod(u, cellW)
	if lx < 0 {
		lx += cellW
	}
	ly := math.Mod(v, cellH)
	if ly < 0 {
		ly += cellH
	}

	// Candidate centers in the rectangular repeat cell: 4 corners + center (0.5*cellW, 0.5*cellH).
	d := math.Hypot(lx, ly)
	if d2 := math.Hypot(lx-cellW, ly); d2 < d {
		d = d2
	}
	if d2 := math.Hypot(lx, ly-cellH); d2 < d {
		d = d2
	}
	if d2 := math.Hypot(lx-cellW, ly-cellH); d2 < d {
		d = d2
	}
	if d2 := math.Hypot(lx-0.5*cellW, ly-0.5*cellH); d2 < d {
		d = d2
	}
	return d
}

// tprfmPeriodicFBM evaluates seamless multi-octave periodic value noise on [0,1)^2.
func tprfmPeriodicFBM(u, v float64, basePX, basePY, octaves int, seed, salt int64) float64 {
	var sum, ampSum float64
	amp := 1.0
	px := basePX
	py := basePY
	for o := 0; o < octaves; o++ {
		sum += tprfmPeriodicNoise(u, v, px, py, seed, salt+int64(o)*31) * amp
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

// tprfmPeriodicNoise evaluates seamless bilinear-quintic value noise wrapping modulo (px, py).
func tprfmPeriodicNoise(u, v float64, px, py int, seed, salt int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fu := u * float64(px)
	fv := v * float64(py)

	x0 := int(math.Floor(fu))
	y0 := int(math.Floor(fv))
	tx := fu - float64(x0)
	ty := fv - float64(y0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	ix0 := tprfmPosMod(x0, px)
	ix1 := tprfmPosMod(x0+1, px)
	iy0 := tprfmPosMod(y0, py)
	iy1 := tprfmPosMod(y0+1, py)

	n00 := tprfmHash01(ix0, iy0, seed, salt)
	n10 := tprfmHash01(ix1, iy0, seed, salt)
	n01 := tprfmHash01(ix0, iy1, seed, salt)
	n11 := tprfmHash01(ix1, iy1, seed, salt)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tprfmHash01(x, y int, seed, salt int64) float64 {
	h := uint64(seed) ^ (uint64(salt) * 0x9e3779b97f4a7c15)
	h ^= uint64(x) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h ^= uint64(y) * 0x94d049bb133111eb
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tprfmPosMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tprfmMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tprfmSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		iL := y*img.Stride + 0
		iR := y*img.Stride + (w-1)*4
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iL+c])-float64(img.Pix[iR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := 0*img.Stride + x*4
		iB := (h-1)*img.Stride + x*4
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

func tprfmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tprfmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tprfmLerpRGB(a, b tprfmRGB, t float64) tprfmRGB {
	return tprfmRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tprfmScaleRGB(c tprfmRGB, s float64) tprfmRGB {
	return tprfmRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tprfmSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tprfmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tprfmToByte(v float64) uint8 {
	c := tprfmClamp01(v)
	return uint8(math.Round(c * 255.0))
}
