package texce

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
	tcrmgDefaultSize   = 512
	tcrmgMinSize       = 16
	tcrmgMaxSize       = 4096
	tcrmgDefaultRepeat = 3
	tcrmgMinRepeat     = 1
	tcrmgMaxRepeat     = 32
	tcrmgDefaultWear   = 0.15
	tcrmgDefaultSeed   = int64(42)
)

var tcrmgStyles = []string{"raku", "subway", "stoneware"}

var TexceramicglazeCommand = &clikit.Command{
	Name:    "texceramicglaze",
	Summary: "Synthesize seamless procedural raku, glazed subway tile, and speckled stoneware ceramic PBR textures (albedo, normal, roughness, AO, height)",
	Define:  tcrmgDefine,
	Out:     clikit.OutMaps,
}

type tcrmgResult struct {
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

type tcrmgOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	HasTint bool
	TintRGB tcrmgRGB
	TintHex string
	Wear    float64
	Seed    int64
}

type tcrmgMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tcrmgRGB struct {
	r, g, b float64
}

func tcrmgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", "raku", "ceramic glaze `style` ("+strings.Join(tcrmgStyles, ", ")+"); kiln gen tex ceramic makes more tiled walls, with rows, grout and colors to set")
	size := clikit.SizeVar(fs, tcrmgDefaultSize, tcrmgMinSize, tcrmgMaxSize)
	fs.IntVar(&repeat, "repeat", tcrmgDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", tcrmgMinRepeat, tcrmgMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional glaze `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tcrmgDefaultWear, "surface `wear`, crazing patina, and glaze abrasion factor (0..1)")
	fs.Int64Var(&seed, "seed", tcrmgDefaultSeed, "deterministic integer `seed` for glaze flow, crazing, and speckle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex ceramicglaze takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex ceramicglaze requires -o <folder or albedo.png>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tcrmgContains(tcrmgStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcrmgStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcrmgMinRepeat || repeat > tcrmgMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrmgMinRepeat, tcrmgMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tcrmgOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Wear:   wear,
			Seed:   seed,
		}

		tint = strings.TrimSpace(tint)
		if tint != "" {
			rgb, normHex, err := tcrmgParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			opts.HasTint = true
			opts.TintRGB = rgb
			opts.TintHex = normHex
		}

		maps := tcrmgSynthesize(opts)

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
			if err := tcrmgWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcrmgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texceramicglaze"},
			OutDir:           clikit.MapDir(outDir),
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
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
			tintInfo := ""
			if opts.HasTint {
				tintInfo = ", tint=" + opts.TintHex
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				albedoPath, opts.Width, opts.Height, opts.Style, opts.Repeat, tintInfo, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrmgContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func tcrmgParseHexColor(raw string) (tcrmgRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return tcrmgRGB{}, "", fmt.Errorf("expected #RRGGBB or #RGB hex color, got %q", raw)
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tcrmgRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return tcrmgRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tcrmgWritePNG(path string, img *image.NRGBA) error {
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

func tcrmgSynthesize(opts tcrmgOptions) tcrmgMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	microNX := make([]float64, total)
	microNY := make([]float64, total)
	albedoBuf := make([]tcrmgRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "subway":
		tcrmgSynthesizeSubway(opts, heights, microNX, microNY, albedoBuf, roughBuf, cavityBuf)
	case "stoneware":
		tcrmgSynthesizeStoneware(opts, heights, microNX, microNY, albedoBuf, roughBuf, cavityBuf)
	default: // raku
		tcrmgSynthesizeRaku(opts, heights, microNX, microNY, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.4
	switch opts.Style {
	case "subway":
		normalStrength = 3.0
	case "stoneware":
		normalStrength = 2.0
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.85)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.85)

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

			nx := -dx + microNX[idx]*0.12
			ny := -dy + microNY[idx]*0.12
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrmgToByte(nx*0.5 + 0.5),
				G: tcrmgToByte(ny*0.5 + 0.5),
				B: tcrmgToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tcrmgClamp01((localMean - hC) * 2.2)
			ao := tcrmgClamp01(1.0 - cavityBuf[idx]*0.74 - crevice*0.26)
			aoByte := tcrmgToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tcrmgToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tcrmgClamp01(roughBuf[idx])
			rByte := tcrmgToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tcrmgClamp01(c.r)
			gC := tcrmgClamp01(c.g)
			bC := tcrmgClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrmgToByte(rC),
				G: tcrmgToByte(gC),
				B: tcrmgToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tcrmgSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tcrmgMaps{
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

// tcrmgSynthesizeRaku generates Japanese kiln-fired raku ceramic glaze:
// iridescent copper-teal and smoky-carbon reduction bands, dark Voronoi thermal-shock
// craze cracks, glossy pooling drip ripples, and stark glossy-vs-matte crack contrast.
func tcrmgSynthesizeRaku(
	opts tcrmgOptions,
	heights, microNX, microNY []float64,
	albedoBuf []tcrmgRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	// Base raku reduction-fired palette.
	deepTeal := tcrmgRGB{0.06, 0.34, 0.37}
	peacockCyan := tcrmgRGB{0.15, 0.60, 0.58}
	burnishedCopper := tcrmgRGB{0.72, 0.35, 0.16}
	goldLuster := tcrmgRGB{0.82, 0.56, 0.24}
	smokyCarbon := tcrmgRGB{0.08, 0.08, 0.09}
	crackCarbon := tcrmgRGB{0.035, 0.033, 0.032}

	if opts.HasTint {
		deepTeal = tcrmgTintShift(deepTeal, opts.TintRGB, 0.72)
		peacockCyan = tcrmgTintShift(peacockCyan, opts.TintRGB, 0.78)
		burnishedCopper = tcrmgTintShift(burnishedCopper, opts.TintRGB, 0.48)
		goldLuster = tcrmgTintShift(goldLuster, opts.TintRGB, 0.40)
	}

	crazePeriod := rep * 2
	fineCrazePeriod := rep * 4
	dripFreqX := rep * 2
	dripFreqY := rep

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Domain warp for organic thermal-shock crazing and glaze pooling flow.
			warpX := (tcrmgPeriodicFBM(u, v, rep*2, rep*2, 3, seed+11) - 0.5) * 0.065
			warpY := (tcrmgPeriodicFBM(u, v, rep*2, rep*2, 3, seed+23) - 0.5) * 0.065
			wu := tcrmgWrap01(u + warpX)
			wv := tcrmgWrap01(v + warpY)

			// Primary and secondary periodic Voronoi craze crack networks.
			_, _, edge1, cell1 := tcrmgPeriodicVoronoi(wu, wv, crazePeriod, crazePeriod, 0.88, seed+37)
			_, _, edge2, _ := tcrmgPeriodicVoronoi(wu, wv, fineCrazePeriod, fineCrazePeriod, 0.85, seed+53)

			crackWidth1 := 0.045 + 0.028*wear
			crackMask1 := 1.0 - tcrmgSmoothstep(crackWidth1*0.20, crackWidth1*1.85, edge1)
			crackHalo1 := 1.0 - tcrmgSmoothstep(crackWidth1, crackWidth1*3.4, edge1)

			// Secondary hairline crazing is modulated by a periodic tension field.
			tension := tcrmgPeriodicFBM(u, v, rep*2, rep*2, 2, seed+71)
			crackWidth2 := 0.032 + 0.022*wear
			crackMask2 := (1.0 - tcrmgSmoothstep(crackWidth2*0.20, crackWidth2*1.65, edge2)) * tcrmgSmoothstep(0.36-0.20*wear, 0.72, tension)

			crackMask := tcrmgClamp01(math.Max(crackMask1, crackMask2*0.85))

			// Glossy pooling drip ripples flowing vertically down the vessel wall.
			dripColumn := tcrmgPeriodicFBM(u, v, dripFreqX, rep, 3, seed+89)
			dripWave := 0.5 + 0.5*math.Sin((v*float64(dripFreqY)*2.0*math.Pi)+dripColumn*5.2)
			dripBead := tcrmgSmoothstep(0.32, 0.92, dripWave)
			microRipple := tcrmgPeriodicFBM(u, v, rep*3, rep*4, 2, seed+103)

			// Iridescent copper-teal thin-film interference bands + reduction smoke pockets.
			iridField := tcrmgPeriodicFBM(wu, wv, rep*2, rep*2, 4, seed+131)
			smokeField := tcrmgPeriodicFBM(u, v, rep, rep, 3, seed+149)
			cellShift := (cell1 - 0.5) * 0.16

			// Map iridescent interference field across deep teal -> peacock cyan -> burnished copper -> gold luster.
			tIrid := tcrmgClamp01(iridField*1.15 + cellShift*0.45 + dripBead*0.14 - 0.08)
			col := tcrmgLerpRGB(deepTeal, peacockCyan, tcrmgSmoothstep(0.12, 0.48, tIrid))
			col = tcrmgLerpRGB(col, burnishedCopper, tcrmgSmoothstep(0.46, 0.74, tIrid))
			col = tcrmgLerpRGB(col, goldLuster, tcrmgSmoothstep(0.74, 0.96, tIrid)*0.72)

			// Smoky carbon reduction pockets where oxygen was starved in the sawdust chamber.
			smokeThreshold := 0.56 - 0.16*wear
			smokeMask := tcrmgSmoothstep(smokeThreshold, smokeThreshold+0.26, smokeField)
			col = tcrmgLerpRGB(col, smokyCarbon, smokeMask*0.86)

			// Pooling glaze deepens color richness in thick drip beads.
			col = tcrmgScaleRGB(col, 0.90+0.18*dripBead+(microRipple-0.5)*0.08)

			// Dark carbon smoke bleed along craze edges, then jet-black carbon inside cracks.
			col = tcrmgLerpRGB(col, smokyCarbon, crackHalo1*(0.42+0.22*wear))
			col = tcrmgLerpRGB(col, crackCarbon, crackMask)

			// Height: gently billowing molten glaze drips cut sharply by recessed craze cracks.
			glazeH := 0.62 + 0.16*dripBead + (microRipple-0.5)*0.07 + (cell1-0.5)*0.03 - smokeMask*0.05
			h := tcrmgClamp01(glazeH - crackMask1*0.28 - crackMask2*0.16)

			// Stark glossy-vs-matte contrast: glass-like pooled glaze vs dry matte carbon cracks & smoke.
			scuff := tcrmgPeriodicFBM(u, v, rep*4, rep*4, 2, seed+173)
			glazeRough := 0.08 + 0.09*(1.0-dripBead) + wear*(0.16+0.22*scuff)
			glazeRough = tcrmgLerp(glazeRough, 0.72+0.14*scuff, smokeMask*0.82)
			rough := tcrmgLerp(glazeRough, 0.88+0.08*scuff, crackMask)
			rough = tcrmgClamp01(rough + crackHalo1*0.14)

			cavity := tcrmgClamp01(crackMask*0.24 + crackHalo1*0.16 + smokeMask*0.10)

			// Subtle wavy kiln-glaze micro-normal perturbation.
			waveAngle := (v * float64(dripFreqY) * 2.0 * math.Pi) + dripColumn*5.2
			heights[idx] = h
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
			microNX[idx] = (microRipple - 0.5) * 0.55 * (1.0 - crackMask)
			microNY[idx] = math.Cos(waveAngle) * 0.35 * (1.0 - crackMask)
		}
	}
}

// tcrmgSynthesizeSubway generates running-bond hand-pressed glossy emerald/ivory glazed
// ceramic subway wall tiles with organic pillowed edges, subtle kiln-wavy glaze reflections,
// and matte recessed sanded grout lines.
func tcrmgSynthesizeSubway(
	opts tcrmgOptions,
	heights, microNX, microNY []float64,
	albedoBuf []tcrmgRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	// Running-bond 2:1 subway tile grid: even number of rows ensures seamless vertical tiling.
	cols := rep
	rows := rep * 2

	// Artisan Moroccan emerald-jade & warm ivory ceramic glaze palette.
	emeraldDeep := tcrmgRGB{0.07, 0.36, 0.29}
	emeraldMid := tcrmgRGB{0.14, 0.52, 0.42}
	ivoryGlaze := tcrmgRGB{0.89, 0.86, 0.78}
	edgeBreak := tcrmgRGB{0.58, 0.52, 0.42}
	groutBase := tcrmgRGB{0.68, 0.66, 0.61}
	groutGrime := tcrmgRGB{0.34, 0.32, 0.28}

	if opts.HasTint {
		emeraldDeep = tcrmgScaleRGB(opts.TintRGB, 0.68)
		emeraldMid = opts.TintRGB
		ivoryGlaze = tcrmgLerpRGB(opts.TintRGB, tcrmgRGB{0.94, 0.92, 0.88}, 0.52)
	}

	// Equal physical grout thickness horizontally and vertically (cols = rep, rows = 2*rep).
	groutHalfX := 0.032
	groutHalfY := 0.064
	bevelW := 0.075

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Subtle hand-pressed edge wobble so grout joints feel artisan rather than machine-cut.
			wobbleX := (tcrmgPeriodicFBM(u, v, cols*3, rows*3, 2, seed+19) - 0.5) * 0.012
			wobbleY := (tcrmgPeriodicFBM(u, v, cols*3, rows*3, 2, seed+31) - 0.5) * 0.022

			gy := tcrmgWrap01(v+0.5/float64(rows)+wobbleY/float64(rows)) * float64(rows)
			rowIdx := tcrmgModInt(int(math.Floor(gy)), rows)
			fy := gy - math.Floor(gy)

			rowOffset := 0.0
			if rowIdx%2 == 1 {
				rowOffset = 0.5
			}
			gx := tcrmgWrap01(u+0.5/float64(cols)+wobbleX/float64(cols))*float64(cols) + rowOffset
			colIdx := tcrmgModInt(int(math.Floor(gx)), cols)
			fx := gx - math.Floor(gx)

			// Distance from nearest horizontal and vertical tile borders in normalized physical units.
			dxBorder := math.Min(fx, 1.0-fx)
			dyBorder := math.Min(fy, 1.0-fy)

			// Convert to isotropic tile-space distance (scale Y by 0.5 because rows = 2*cols).
			isoX := dxBorder - groutHalfX
			isoY := (dyBorder - groutHalfY) * 0.5

			// Smoothly rounded corner SDF for hand-pressed ceramic tiles.
			cornerR := 0.028
			px := math.Max(0, cornerR-isoX)
			py := math.Max(0, cornerR-isoY)
			cornerDist := math.Sqrt(px*px + py*py)
			tileSDF := math.Min(isoX, isoY)
			if isoX < cornerR && isoY < cornerR {
				tileSDF = cornerR - cornerDist
			}

			// Sanded mortar grout texture (computed everywhere for clean transition at grout edge).
			sandFine := tcrmgPeriodicFBM(u, v, rep*16, rep*16, 3, seed+43)
			sandCoarse := tcrmgPeriodicFBM(u, v, rep*6, rep*6, 2, seed+59)
			groutCol := tcrmgLerpRGB(groutBase, groutGrime, wear*0.55+(1.0-sandCoarse)*0.22)
			groutCol = tcrmgScaleRGB(groutCol, 0.88+0.24*sandFine)
			groutH := 0.14 + 0.06*sandFine + 0.03*sandCoarse
			groutRough := tcrmgClamp01(0.86 + 0.10*sandFine + 0.04*wear)

			if tileSDF <= 0 {
				// Recessed matte sanded grout line.
				edgeShadow := tcrmgSmoothstep(-0.035, 0.0, tileSDF)
				heights[idx] = groutH
				albedoBuf[idx] = tcrmgScaleRGB(groutCol, 0.84+0.16*(1.0-edgeShadow))
				roughBuf[idx] = groutRough
				cavityBuf[idx] = tcrmgClamp01(0.68 + 0.24*edgeShadow)
				microNX[idx] = (sandFine - 0.5) * 0.7
				microNY[idx] = (sandCoarse - 0.5) * 0.7
				continue
			}

			// Inside glazed subway tile.
			tileSeed := seed + int64(colIdx*97+rowIdx*193)
			tileTone := tcrmgHashFloat(colIdx, rowIdx, seed+73)
			tileMix := tcrmgHashFloat(colIdx+17, rowIdx+29, seed+83)
			tiltX := (tcrmgHashFloat(colIdx+5, rowIdx+11, seed+97) - 0.5) * 0.45
			tiltY := (tcrmgHashFloat(colIdx+13, rowIdx+3, seed+101) - 0.5) * 0.45

			// Organic pillowed bevel rising smoothly from grout edge to domed tile crown.
			bevelT := tcrmgSmoothstep(0.0, bevelW, tileSDF)
			pillow := math.Pow(bevelT, 0.58)
			crownDome := math.Sin(fx*math.Pi) * math.Sin(fy*math.Pi)

			// Subtle kiln-wavy molten glaze undulations across the tile face.
			kilnWaveX := math.Sin(fx*math.Pi*2.0+tileTone*6.28) * 0.5
			kilnWaveY := math.Sin(fy*math.Pi*2.0+tileMix*6.28) * 0.5
			kilnRipple := tcrmgPeriodicFBM(u, v, rep*4, rep*6, 3, seed+113)
			wavyHeight := (kilnWaveX+kilnWaveY)*0.018 + (kilnRipple-0.5)*0.038

			// Hand-glazed color: blend emerald-jade and warm ivory per tile with edge glaze thinning.
			var baseCol tcrmgRGB
			if tileMix > 0.68 && !opts.HasTint {
				// Occasional luminous warm ivory-celadon tiles in the hand-glazed mosaic.
				baseCol = tcrmgLerpRGB(ivoryGlaze, emeraldMid, 0.18+0.14*tileTone)
			} else {
				baseCol = tcrmgLerpRGB(emeraldDeep, emeraldMid, 0.28+0.68*tileTone)
				// Soft ivory-celadon highlight pooled toward the pillowed center.
				baseCol = tcrmgLerpRGB(baseCol, ivoryGlaze, crownDome*0.16)
			}

			// Glaze breaks slightly warmer/thinner right along the rolled pillowed edge.
			edgeThin := (1.0 - tcrmgSmoothstep(0.0, bevelW*0.85, tileSDF)) * 0.35
			baseCol = tcrmgLerpRGB(baseCol, edgeBreak, edgeThin*(0.45+0.45*wear))

			// Subtle kiln firing mottling inside each tile.
			baseCol = tcrmgScaleRGB(baseCol, 0.92+0.16*kilnRipple)

			// Fine hairline crazing and edge wear chips when wear > 0.
			_, _, crazeEdge, _ := tcrmgPeriodicVoronoi(u, v, rep*6, rep*8, 0.85, seed+137)
			crazeLine := (1.0 - tcrmgSmoothstep(0.012, 0.036, crazeEdge)) * wear * 0.65
			baseCol = tcrmgScaleRGB(baseCol, 1.0-crazeLine*0.32)

			// Blend cleanly across the grout-to-tile lip for anti-aliased transitions.
			lipBlend := tcrmgSmoothstep(0.0, 0.008, tileSDF)
			col := tcrmgLerpRGB(groutCol, baseCol, lipBlend)

			h := tcrmgLerp(groutH, 0.42+0.36*pillow+0.09*crownDome+wavyHeight-crazeLine*0.04, lipBlend)

			// Glossy kiln-fired glaze vs matte grout and worn micro-scratches.
			scuff := tcrmgPeriodicFBM(u, v, rep*10, rep*10, 2, tileSeed+151)
			tileRough := 0.08 + 0.07*(1.0-pillow) + (kilnRipple-0.5)*0.04 + wear*(0.18+0.18*scuff) + crazeLine*0.42
			rough := tcrmgLerp(groutRough, tcrmgClamp01(tileRough), lipBlend)

			cavity := tcrmgLerp(0.75, (1.0-pillow)*0.34+crazeLine*0.25, lipBlend)

			heights[idx] = tcrmgClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = tcrmgClamp01(cavity)
			microNX[idx] = (tiltX + math.Cos(fx*math.Pi*2.0+tileTone*6.28)*0.22 + (kilnRipple-0.5)*0.25) * lipBlend
			microNY[idx] = (tiltY + math.Cos(fy*math.Pi*2.0+tileMix*6.28)*0.22 + (kilnRipple-0.5)*0.25) * lipBlend
		}
	}
}

// tcrmgSynthesizeStoneware generates warm toasted-oatmeal wheel-thrown stoneware ceramic
// speckled with fine dark iron-oxide flecks, horizontal throwing-ring ridges, and
// satin-matte eggshell glaze roughness.
func tcrmgSynthesizeStoneware(
	opts tcrmgOptions,
	heights, microNX, microNY []float64,
	albedoBuf []tcrmgRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	seed := opts.Seed
	wear := opts.Wear

	// Warm toasted-oatmeal artisan stoneware palette.
	oatmealLight := tcrmgRGB{0.83, 0.77, 0.67}
	oatmealMid := tcrmgRGB{0.74, 0.66, 0.55}
	toastedClay := tcrmgRGB{0.58, 0.47, 0.35}
	kilnBlush := tcrmgRGB{0.69, 0.54, 0.41}
	ironCore := tcrmgRGB{0.13, 0.09, 0.07}
	ironHalo := tcrmgRGB{0.46, 0.31, 0.20}

	if opts.HasTint {
		oatmealLight = tcrmgTintShift(oatmealLight, opts.TintRGB, 0.72)
		oatmealMid = tcrmgTintShift(oatmealMid, opts.TintRGB, 0.78)
		toastedClay = tcrmgTintShift(toastedClay, opts.TintRGB, 0.58)
		kilnBlush = tcrmgTintShift(kilnBlush, opts.TintRGB, 0.52)
	}

	ringPrimary := rep * 3
	ringFine := rep * 6
	fleckGridCoarse := rep * 4
	fleckGridFine := rep * 7

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Subtle hand-thrown wobble so horizontal throwing rings feel wheel-thrown.
			ringWobble := (tcrmgPeriodicFBM(u, v, rep*2, rep*2, 2, seed+17) - 0.5) * 0.22
			phasePrimary := v*float64(ringPrimary)*2.0*math.Pi + ringWobble*3.4
			phaseFine := v*float64(ringFine)*2.0*math.Pi + ringWobble*5.0

			// Throwing-ring ridges: smooth broad finger grooves + fine wooden-rib striations.
			ringWave := 0.5 + 0.5*math.Cos(phasePrimary)
			fineRib := 0.5 + 0.5*math.Cos(phaseFine)
			ringAmp := 0.65 + 0.35*tcrmgPeriodicNoise(0.25, v, 2, rep*3, seed+29)
			ridgeProfile := (ringWave*0.72 + fineRib*0.28) * ringAmp

			// Kiln-blush mottling and horizontal mineral banding from firing atmosphere.
			blush := tcrmgPeriodicFBM(u, v, rep*2, rep*2, 3, seed+41)
			glazeFlow := tcrmgPeriodicFBM(u, v, rep*3, rep*4, 2, seed+53)
			eggshellGrain := tcrmgPeriodicFBM(u, v, rep*6, rep*6, 2, seed+67)

			// Glaze pools slightly paler/thicker in throwing troughs, breaks warmer/toasted on crests.
			col := tcrmgLerpRGB(oatmealLight, oatmealMid, tcrmgSmoothstep(0.20, 0.80, ridgeProfile))
			col = tcrmgLerpRGB(col, toastedClay, tcrmgSmoothstep(0.62, 0.96, ridgeProfile)*(0.38+0.34*wear))
			col = tcrmgLerpRGB(col, kilnBlush, tcrmgSmoothstep(0.55, 0.88, blush)*0.34)
			col = tcrmgScaleRGB(col, 0.94+0.12*glazeFlow+(eggshellGrain-0.5)*0.06)

			// Multi-scale dark iron-oxide flecks with tiny warm rust-brown melt halos.
			f1Coarse, _, _, idCoarse := tcrmgPeriodicVoronoi(u, v, fleckGridCoarse, fleckGridCoarse, 0.92, seed+83)
			f1Fine, _, _, idFine := tcrmgPeriodicVoronoi(u, v, fleckGridFine, fleckGridFine, 0.92, seed+101)

			// Only a fraction of Voronoi sites spawn visible iron-oxide mineral flecks.
			hasCoarse := tcrmgSmoothstep(0.52, 0.58, idCoarse)
			coarseRadius := 0.09 + 0.09*tcrmgHashFloat(int(idCoarse*1000), 13, seed+113)
			fleckCoarse := (1.0 - tcrmgSmoothstep(coarseRadius*0.35, coarseRadius, f1Coarse)) * hasCoarse
			haloCoarse := (1.0 - tcrmgSmoothstep(coarseRadius*0.8, coarseRadius*2.4, f1Coarse)) * hasCoarse

			hasFine := tcrmgSmoothstep(0.42, 0.48, idFine)
			fineRadius := 0.11 + 0.08*tcrmgHashFloat(int(idFine*1000), 29, seed+127)
			fleckFine := (1.0 - tcrmgSmoothstep(fineRadius*0.3, fineRadius, f1Fine)) * hasFine

			fleckMask := tcrmgClamp01(math.Max(fleckCoarse, fleckFine*0.88))

			// Apply iron-oxide melt halo, then dark iron mineral core.
			col = tcrmgLerpRGB(col, ironHalo, haloCoarse*0.42)
			col = tcrmgLerpRGB(col, ironCore, fleckMask*0.92)

			// Wear: subtle dark patina settling in throwing troughs + matte abrasion on ring crests.
			troughMask := 1.0 - tcrmgSmoothstep(0.15, 0.55, ridgeProfile)
			patina := wear * troughMask * (0.20 + 0.18*glazeFlow)
			col = tcrmgScaleRGB(col, 1.0-patina)

			// Height: smooth horizontal throwing ridges + fine eggshell micro-grain + tiny iron pinholes.
			h := 0.44 + 0.34*ridgeProfile + (glazeFlow-0.5)*0.07 + (eggshellGrain-0.5)*0.045 - fleckCoarse*0.09 - fleckFine*0.04

			// Satin-matte eggshell roughness: softer in glaze troughs, slightly drier on crests & iron flecks.
			baseRough := 0.36 + 0.12*tcrmgSmoothstep(0.35, 0.90, ridgeProfile) + (eggshellGrain-0.5)*0.10
			rough := baseRough + fleckMask*0.24 + wear*(0.14+0.16*eggshellGrain)
			rough = tcrmgClamp01(rough)

			cavity := tcrmgClamp01(troughMask*0.34 + fleckCoarse*0.42 + fleckFine*0.22 + wear*troughMask*0.18)

			heights[idx] = tcrmgClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
			microNX[idx] = (eggshellGrain - 0.5) * 0.40
			microNY[idx] = -math.Sin(phasePrimary)*0.32*ringAmp - math.Sin(phaseFine)*0.18*ringAmp
		}
	}
}

// tcrmgTintShift recolors base toward tint while preserving relative luminance contrast.
func tcrmgTintShift(base, tint tcrmgRGB, strength float64) tcrmgRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 0.04 {
		scale = tcrmgClamp(baseLuma/tintLuma, 0.45, 1.65)
	}
	matched := tcrmgRGB{
		r: tcrmgClamp01(tint.r * scale),
		g: tcrmgClamp01(tint.g * scale),
		b: tcrmgClamp01(tint.b * scale),
	}
	return tcrmgLerpRGB(base, matched, tcrmgClamp01(strength))
}

func tcrmgSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

// tcrmgPeriodicVoronoi computes strictly periodic 2D Voronoi cellular distances and exact
// perpendicular distance to the nearest Voronoi cell boundary (edgeDist).
func tcrmgPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed int64) (f1, f2, edgeDist, cellID float64) {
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
	fx := x - float64(ix)
	fy := y - float64(iy)

	var (
		bestDistSq = 1e9
		secDistSq  = 1e9
		bestRX     float64
		bestRY     float64
		bestWX     int
		bestWY     int
		bestDX     int
		bestDY     int
	)

	// First pass: find nearest feature point and second-nearest distance.
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			wx := tcrmgModInt(ix+dx, px)
			wy := tcrmgModInt(iy+dy, py)
			ox := 0.5 + (tcrmgHashFloat(wx, wy, seed)-0.5)*jitter
			oy := 0.5 + (tcrmgHashFloat(wx, wy, seed+1009)-0.5)*jitter
			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy
			d2 := rx*rx + ry*ry
			if d2 < bestDistSq {
				secDistSq = bestDistSq
				bestDistSq = d2
				bestRX = rx
				bestRY = ry
				bestWX = wx
				bestWY = wy
				bestDX = dx
				bestDY = dy
			} else if d2 < secDistSq {
				secDistSq = d2
			}
		}
	}

	// Second pass: compute exact perpendicular distance to the closest Voronoi bisector.
	minEdge := 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == bestDX && dy == bestDY {
				continue
			}
			wx := tcrmgModInt(ix+dx, px)
			wy := tcrmgModInt(iy+dy, py)
			ox := 0.5 + (tcrmgHashFloat(wx, wy, seed)-0.5)*jitter
			oy := 0.5 + (tcrmgHashFloat(wx, wy, seed+1009)-0.5)*jitter
			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy

			diffX := rx - bestRX
			diffY := ry - bestRY
			diffLen := math.Sqrt(diffX*diffX + diffY*diffY)
			if diffLen > 1e-9 {
				midX := 0.5 * (bestRX + rx)
				midY := 0.5 * (bestRY + ry)
				d := (midX*diffX + midY*diffY) / diffLen
				if d < minEdge {
					minEdge = d
				}
			}
		}
	}

	return math.Sqrt(bestDistSq), math.Sqrt(secDistSq), minEdge, tcrmgHashFloat(bestWX, bestWY, seed+2027)
}

func tcrmgPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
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
		total += amp * tcrmgPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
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

func tcrmgPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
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

	ix0 := tcrmgModInt(x0, px)
	iy0 := tcrmgModInt(y0, py)
	ix1 := tcrmgModInt(x0+1, px)
	iy1 := tcrmgModInt(y0+1, py)

	n00 := tcrmgHashFloat(ix0, iy0, seed)
	n10 := tcrmgHashFloat(ix1, iy0, seed)
	n01 := tcrmgHashFloat(ix0, iy1, seed)
	n11 := tcrmgHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tcrmgHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrmgModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcrmgWrap01(v float64) float64 {
	r := v - math.Floor(v)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tcrmgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrmgLerpRGB(a, b tcrmgRGB, t float64) tcrmgRGB {
	return tcrmgRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrmgScaleRGB(c tcrmgRGB, s float64) tcrmgRGB {
	return tcrmgRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tcrmgSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrmgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcrmgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrmgClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrmgToByte(v float64) uint8 {
	c := tcrmgClamp01(v)
	return uint8(math.Round(c * 255.0))
}
