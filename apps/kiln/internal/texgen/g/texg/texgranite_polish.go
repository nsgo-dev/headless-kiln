package texg

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	tgrnpDefaultSize   = 512
	tgrnpMinSize       = 16
	tgrnpMaxSize       = 4096
	tgrnpDefaultStyle  = "polished-grey"
	tgrnpDefaultRepeat = 3
	tgrnpMinRepeat     = 1
	tgrnpMaxRepeat     = 32
	tgrnpDefaultWear   = 0.15
	tgrnpMinWear       = 0.0
	tgrnpMaxWear       = 1.0
	tgrnpDefaultSeed   = int64(42)
)

var tgrnpValidStyles = []string{"polished-grey", "polished-rose", "labradorite"}

// tgrnpVariant is the generator kiln gen tex granitepolish ran before it was merged into granite: these values draw what it drew, with the defaults and ranges it had.
var tgrnpVariant = clikit.Variant{Command: &clikit.Command{Define: tgrnpDefine, Out: clikit.OutMaps}, Values: tgrnpValidStyles}

type tgrnpOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tgrnpReport struct {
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
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tgrnpResult struct {
	clikit.Result
	tgrnpReport
}

type tgrnpRGB struct {
	r, g, b float64
}

type tgrnpMaps struct {
	width     int
	height    int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	heightImg *image.NRGBA
	report    tgrnpReport
}

type tgrnpVoronoiSample struct {
	f1       float64
	f2       float64
	edge     float64
	dx       float64
	dy       float64
	cellHash uint64
}

func tgrnpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tgrnpDefaultStyle, "polished granite `style` ("+strings.Join(tgrnpValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tgrnpDefaultSize, tgrnpMinSize, tgrnpMaxSize)
	fs.IntVar(&repeat, "repeat", tgrnpDefaultRepeat, fmt.Sprintf("crystal pattern tile `repeat` frequency (%d..%d)", tgrnpMinRepeat, tgrnpMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional base stone `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tgrnpDefaultWear, fmt.Sprintf("surface polish wear, micro-scratches, and pitting `intensity` (%g..%g)", tgrnpMinWear, tgrnpMaxWear))
	fs.Int64Var(&seed, "seed", tgrnpDefaultSeed, "deterministic integer `seed` for crystal grain and mineralization")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex granite takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex granite requires -o <folder or albedo.png>")
		}

		parsedStyle, err := tgrnpParseStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tgrnpMinRepeat || repeat > tgrnpMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tgrnpMinRepeat, tgrnpMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tgrnpMinWear || wear > tgrnpMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tgrnpMinWear, tgrnpMaxWear, wear)
		}
		tint = strings.TrimSpace(tint)
		if tint != "" {
			if _, err := tgrnpParseHexColor(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tgrnpOptions{
			OutDir: outDir,
			Style:  parsedStyle,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tgrnpGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tgrnpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texgranite"},
			tgrnpReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrnpParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range tgrnpValidStyles {
		if v == valid {
			return v, nil
		}
	}
	return "", fmt.Errorf("expected polished-grey, polished-rose, or labradorite, got %q", s)
}

func tgrnpParseHexColor(s string) (tgrnpRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tgrnpRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tgrnpRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tgrnpRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tgrnpGenerateFiles(opts tgrnpOptions) (tgrnpReport, error) {
	maps, err := tgrnpSynthesize(opts)
	if err != nil {
		return tgrnpReport{}, err
	}
	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tgrnpReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	paths := struct {
		albedo    string
		normal    string
		roughness string
		ao        string
		height    string
	}{
		albedo:    clikit.MapPath(opts.OutDir, "albedo"),
		normal:    clikit.MapPath(opts.OutDir, "normal"),
		roughness: clikit.MapPath(opts.OutDir, "roughness"),
		ao:        clikit.MapPath(opts.OutDir, "ao"),
		height:    clikit.MapPath(opts.OutDir, "height"),
	}

	toWrite := []struct {
		path string
		img  *image.NRGBA
	}{
		{paths.albedo, maps.albedo},
		{paths.normal, maps.normal},
		{paths.roughness, maps.roughness},
		{paths.ao, maps.ao},
		{paths.height, maps.heightImg},
	}
	for _, item := range toWrite {
		if err := tgrnpWritePNG(item.path, item.img); err != nil {
			return tgrnpReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = paths.albedo
	rep.Normal = paths.normal
	rep.Roughness = paths.roughness
	rep.AO = paths.ao
	rep.Height = paths.height
	return rep, nil
}

func tgrnpWritePNG(path string, img *image.NRGBA) error {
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

func tgrnpSynthesize(opts tgrnpOptions) (*tgrnpMaps, error) {
	var tintColor tgrnpRGB
	hasTint := false
	if opts.Tint != "" {
		c, err := tgrnpParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	w, h := opts.Width, opts.Height
	total := w * h
	seed := tgrnpMix64(uint64(opts.Seed) ^ 0x9E3779B97F4A7C15)

	albedoBuf := make([]tgrnpRGB, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBuf := make([]float64, total)
	facetTiltX := make([]float64, total)
	facetTiltY := make([]float64, total)

	rep := opts.Repeat
	coarseP := rep * 5
	medP := rep * 11
	fineP := rep * 23
	warpP := rep * 4
	macroP := rep * 2

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	wear := tgrnpClamp01(opts.Wear)

	var sumLuma, sumLumaSq, sumRough, sumAO, sumHeight float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		rowOff := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := rowOff + x

			// Subtle periodic domain warp for natural interlocking igneous crystal boundaries.
			warpAmp := 0.018 / float64(rep)
			wx := (tgrnpFBM(u, v, warpP, 3, seed^0x11A1) - 0.5) * 2.0 * warpAmp
			wy := (tgrnpFBM(u+0.37, v+0.61, warpP, 3, seed^0x22B2) - 0.5) * 2.0 * warpAmp
			wu := tgrnpWrap01(u + wx)
			wv := tgrnpWrap01(v + wy)

			// Three interlocking crystal Voronoi scales (coarse phenocrysts, medium grains, fine flecks).
			vCoarse := tgrnpVoronoi(wu, wv, coarseP, 0.88, seed^0x33C3)
			vMed := tgrnpVoronoi(wu, wv, medP, 0.90, seed^0x44D4)
			vFine := tgrnpVoronoi(u, v, fineP, 0.92, seed^0x55E5)

			// Macro mineral zoning and internal crystal fBM.
			macroZone := tgrnpFBM(u, v, macroP, 3, seed^0x66F6)
			microGrain := tgrnpFBM(u, v, rep*16, 3, seed^0x7707)

			// Combine crystal grain boundaries.
			coarseSeam := 1.0 - tgrnpSmoothstep(0.0, 0.085, vCoarse.edge)
			medSeam := 1.0 - tgrnpSmoothstep(0.0, 0.095, vMed.edge)
			fineSeam := 1.0 - tgrnpSmoothstep(0.0, 0.10, vFine.edge)

			var col tgrnpRGB
			var baseRough, baseHeight, baseAO float64
			var tx, ty float64

			switch opts.Style {
			case "polished-grey":
				col, baseRough, baseHeight, baseAO, tx, ty = tgrnpShadeGrey(
					vCoarse, vMed, vFine, coarseSeam, medSeam, fineSeam, macroZone, microGrain,
				)
			case "polished-rose":
				col, baseRough, baseHeight, baseAO, tx, ty = tgrnpShadeRose(
					vCoarse, vMed, vFine, coarseSeam, medSeam, fineSeam, macroZone, microGrain,
				)
			case "labradorite":
				col, baseRough, baseHeight, baseAO, tx, ty = tgrnpShadeLabradorite(
					vCoarse, vMed, vFine, coarseSeam, medSeam, fineSeam, macroZone, microGrain,
				)
			}

			// Optional hex tint override: modulates stone hue while preserving mineral contrast and flashes.
			if hasTint {
				luma := tgrnpLuminance(col)
				tinted := tgrnpRGB{
					r: col.r*0.35 + tintColor.r*(0.42+0.78*luma)*0.65,
					g: col.g*0.35 + tintColor.g*(0.42+0.78*luma)*0.65,
					b: col.b*0.35 + tintColor.b*(0.42+0.78*luma)*0.65,
				}
				col = tgrnpClampRGB(tinted)
			}

			// Surface wear: traffic dulling haze, periodic micro-scratches, and grain-boundary micro-pitting.
			if wear > 0 {
				hazeNoise := tgrnpFBM(u, v, rep*3, 4, seed^0x8818)
				hazeMask := tgrnpSmoothstep(0.25, 0.80, hazeNoise) * wear

				// Two crossing periodic scratch directions.
				s1 := tgrnpScratchField(u, v, rep, 1, 2, seed^0x9929)
				s2 := tgrnpScratchField(u, v, rep, 2, -1, seed^0xAA3A)
				scratch := math.Max(s1, s2*0.85) * wear

				// Micro-pitting concentrated along mineral seams and weak cleavage spots.
				pitNoise := tgrnpFBM(u, v, rep*14, 3, seed^0xBB4B)
				pitMask := tgrnpClamp01((coarseSeam*0.65+medSeam*0.45)*tgrnpSmoothstep(0.42, 0.78, pitNoise)*1.4) * wear

				// Raise roughness from mirror polish toward honed/scuffed stone.
				baseRough += hazeMask*0.42 + scratch*0.34 + pitMask*0.28 + wear*0.08
				// Carve shallow micro-scratches and pits into height and AO.
				baseHeight -= scratch*0.075 + pitMask*0.11
				baseAO -= pitMask*0.24 + scratch*0.08 + hazeMask*0.04

				// Subtle pale dust in pits and slight dulling desaturation on worn areas.
				luma := tgrnpLuminance(col)
				desat := tgrnpRGB{r: luma, g: luma, b: luma}
				col = tgrnpLerpRGB(col, desat, hazeMask*0.25)
				dustCol := tgrnpRGB{r: 0.62, g: 0.60, b: 0.57}
				col = tgrnpLerpRGB(col, dustCol, pitMask*0.28+scratch*0.10)
			}

			col = tgrnpClampRGB(col)
			baseRough = tgrnpClamp(baseRough, 0.04, 0.96)
			baseHeight = tgrnpClamp01(baseHeight)
			baseAO = tgrnpClamp(baseAO, 0.25, 1.0)

			albedoBuf[idx] = col
			heightBuf[idx] = baseHeight
			roughBuf[idx] = baseRough
			aoBuf[idx] = baseAO
			facetTiltX[idx] = tx
			facetTiltY[idx] = ty

			luma := tgrnpLuminance(col)
			sumLuma += luma
			sumLumaSq += luma * luma
			sumRough += baseRough
			sumAO += baseAO
			sumHeight += baseHeight
		}
	}

	// Build final images, deriving seamless periodic normal and cavity AO from heightBuf.
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.6 + 1.2*wear
	aoTotal := 0.0

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		rowOff := y * w

		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w
			idx := rowOff + x

			// Periodic Scharr gradient for crisp, artifact-free tangent-space normals.
			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[rowOff+xm]
			hC := heightBuf[idx]
			hR := heightBuf[rowOff+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			gx := ((3*hTR + 10*hR + 3*hBR) - (3*hTL + 10*hL + 3*hBL)) / 32.0
			gy := ((3*hBL + 10*hB + 3*hBR) - (3*hTL + 10*hT + 3*hTR)) / 32.0

			// Blend height gradient with subtle per-crystal micro-facet orientation tilt.
			nx := -gx*normalStrength + facetTiltX[idx]*(1.0-0.35*wear)
			ny := -gy*normalStrength + facetTiltY[idx]*(1.0-0.35*wear)
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Subtle periodic cavity AO from local neighborhood height average.
			localMean := (hT + hB + hL + hR + heightBuf[ym2*w+x] + heightBuf[yp2*w+x] + heightBuf[rowOff+xm2] + heightBuf[rowOff+xp2]) * 0.125
			cavity := math.Max(0.0, localMean-hC)
			aoVal := tgrnpClamp(aoBuf[idx]-cavity*2.2, 0.25, 1.0)
			aoTotal += aoVal

			pixOff := idx * 4
			c := albedoBuf[idx]
			albedoImg.Pix[pixOff+0] = tgrnpToByte(c.r)
			albedoImg.Pix[pixOff+1] = tgrnpToByte(c.g)
			albedoImg.Pix[pixOff+2] = tgrnpToByte(c.b)
			albedoImg.Pix[pixOff+3] = 255

			normalImg.Pix[pixOff+0] = tgrnpToByte(nx*0.5 + 0.5)
			normalImg.Pix[pixOff+1] = tgrnpToByte(ny*0.5 + 0.5)
			normalImg.Pix[pixOff+2] = tgrnpToByte(nz*0.5 + 0.5)
			normalImg.Pix[pixOff+3] = 255

			rv := tgrnpToByte(roughBuf[idx])
			roughImg.Pix[pixOff+0] = rv
			roughImg.Pix[pixOff+1] = rv
			roughImg.Pix[pixOff+2] = rv
			roughImg.Pix[pixOff+3] = 255

			av := tgrnpToByte(aoVal)
			aoImg.Pix[pixOff+0] = av
			aoImg.Pix[pixOff+1] = av
			aoImg.Pix[pixOff+2] = av
			aoImg.Pix[pixOff+3] = 255

			hv := tgrnpToByte(hC)
			heightImg.Pix[pixOff+0] = hv
			heightImg.Pix[pixOff+1] = hv
			heightImg.Pix[pixOff+2] = hv
			heightImg.Pix[pixOff+3] = 255
		}
	}

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	variance := math.Max(0.0, sumLumaSq*invTotal-meanLuma*meanLuma)
	seamDiff := tgrnpSeamlessEdgeDiff(albedoImg)

	report := tgrnpReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tgrnpRound4(meanLuma),
		ContrastStdDev:   tgrnpRound4(math.Sqrt(variance)),
		MeanRoughness:    tgrnpRound4(sumRough * invTotal),
		MeanAO:           tgrnpRound4(aoTotal * invTotal),
		MeanHeight:       tgrnpRound4(sumHeight * invTotal),
		SeamlessEdgeDiff: tgrnpRound4(seamDiff),
	}
	if w == h {
		report.Size = w
	}

	return &tgrnpMaps{
		width:     w,
		height:    h,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		heightImg: heightImg,
		report:    report,
	}, nil
}

// tgrnpShadeGrey synthesizes classic interlocking coarse-grained salt-and-pepper
// feldspar, smoky quartz, and glossy black biotite mica crystals.
func tgrnpShadeGrey(
	vCoarse, vMed, vFine tgrnpVoronoiSample,
	coarseSeam, medSeam, fineSeam, macroZone, microGrain float64,
) (col tgrnpRGB, rough, height, ao, tx, ty float64) {
	cClass := tgrnpHashFloat(vCoarse.cellHash ^ 0x101)
	mClass := tgrnpHashFloat(vMed.cellHash ^ 0x202)
	fClass := tgrnpHashFloat(vFine.cellHash ^ 0x303)

	cTone := tgrnpHashFloat(vCoarse.cellHash ^ 0x404)
	mTone := tgrnpHashFloat(vMed.cellHash ^ 0x505)
	cAngle := tgrnpHashFloat(vCoarse.cellHash^0x606) * math.Pi * 2.0
	mAngle := tgrnpHashFloat(vMed.cellHash^0x707) * math.Pi * 2.0

	// Determine primary crystal layer: medium grains interlock over coarse boundaries.
	useMed := tgrnpSmoothstep(0.10, 0.36, vCoarse.f1) * (0.45 + 0.55*tgrnpHashFloat(vMed.cellHash^0x808))

	// Coarse crystal color & polish properties.
	var coarseCol tgrnpRGB
	var coarseRough, coarseH float64
	switch {
	case cClass < 0.46:
		// Pale plagioclase / orthoclase feldspar (ivory to cool light grey).
		base := 0.66 + 0.18*cTone + (macroZone-0.5)*0.08
		striation := 0.5 + 0.5*math.Sin((vCoarse.dx*math.Cos(cAngle)+vCoarse.dy*math.Sin(cAngle))*38.0)
		base += (striation - 0.5) * 0.045
		coarseCol = tgrnpRGB{r: base * 1.01, g: base * 1.00, b: base * 0.98}
		coarseRough = 0.09 + 0.05*cTone
		coarseH = 0.89 + 0.03*cTone
	case cClass < 0.76:
		// Smoky translucent quartz (medium cool grey with glassy depth).
		base := 0.36 + 0.16*cTone + (microGrain-0.5)*0.09
		coarseCol = tgrnpRGB{r: base * 0.95, g: base * 0.98, b: base * 1.03}
		coarseRough = 0.07 + 0.04*cTone
		coarseH = 0.91 + 0.02*cTone
	default:
		// Glossy black biotite mica crystal plate.
		base := 0.055 + 0.065*cTone
		glint := math.Pow(0.5+0.5*math.Sin((vCoarse.dx*math.Cos(cAngle)+vCoarse.dy*math.Sin(cAngle))*26.0), 4.0)
		base += glint * 0.05
		coarseCol = tgrnpRGB{r: base * 0.96, g: base * 0.98, b: base * 1.04}
		coarseRough = 0.055 + 0.04*cTone
		coarseH = 0.84 + 0.03*cTone
	}

	// Medium interlocking crystal layer.
	var medCol tgrnpRGB
	var medRough, medH float64
	switch {
	case mClass < 0.42:
		// Bright feldspar grain.
		base := 0.62 + 0.20*mTone
		medCol = tgrnpRGB{r: base * 1.01, g: base, b: base * 0.98}
		medRough = 0.10 + 0.05*mTone
		medH = 0.88 + 0.03*mTone
	case mClass < 0.70:
		// Smoky quartz grain.
		base := 0.34 + 0.17*mTone + (microGrain-0.5)*0.07
		medCol = tgrnpRGB{r: base * 0.96, g: base * 0.99, b: base * 1.04}
		medRough = 0.08 + 0.04*mTone
		medH = 0.90 + 0.02*mTone
	default:
		// Dark biotite / hornblende crystal.
		base := 0.05 + 0.07*mTone
		medCol = tgrnpRGB{r: base, g: base * 1.01, b: base * 1.05}
		medRough = 0.065 + 0.045*mTone
		medH = 0.83 + 0.025*mTone
	}

	col = tgrnpLerpRGB(coarseCol, medCol, useMed)
	rough = tgrnpLerp(coarseRough, medRough, useMed)
	height = tgrnpLerp(coarseH, medH, useMed)

	// Fine salt-and-pepper biotite & quartz micro-speckles.
	if fClass > 0.76 {
		// Fine black biotite fleck.
		fleckMask := (1.0 - tgrnpSmoothstep(0.18, 0.44, vFine.f1)) * 0.88
		col = tgrnpLerpRGB(col, tgrnpRGB{r: 0.055, g: 0.058, b: 0.065}, fleckMask)
		rough = tgrnpLerp(rough, 0.06, fleckMask)
		height -= fleckMask * 0.035
	} else if fClass < 0.18 {
		// Bright quartz micro-sparkle.
		fleckMask := (1.0 - tgrnpSmoothstep(0.15, 0.38, vFine.f1)) * 0.55
		col = tgrnpLerpRGB(col, tgrnpRGB{r: 0.82, g: 0.83, b: 0.85}, fleckMask)
		rough = tgrnpLerp(rough, 0.065, fleckMask)
		height += fleckMask * 0.015
	}

	// Inter-crystal grain seam darkening and micro-groove relief.
	seam := tgrnpClamp01(coarseSeam*0.65 + medSeam*0.45 + fineSeam*0.20)
	col = tgrnpScaleRGB(col, 1.0-seam*0.16)
	height -= seam * 0.055
	rough += seam * 0.14
	ao = 0.98 - seam*0.16

	// Subtle micro-facet normal tilt per crystal cleavage plane.
	cTilt := 0.042
	mTilt := 0.032
	tx = tgrnpLerp(math.Cos(cAngle)*cTilt, math.Cos(mAngle)*mTilt, useMed)
	ty = tgrnpLerp(math.Sin(cAngle)*cTilt, math.Sin(mAngle)*mTilt, useMed)
	return col, rough, height, ao, tx, ty
}

// tgrnpShadeRose synthesizes warm salmon-pink and russet potassium-feldspar
// Balmoral granite studded with pale quartz grains and dark hornblende flecks.
func tgrnpShadeRose(
	vCoarse, vMed, vFine tgrnpVoronoiSample,
	coarseSeam, medSeam, fineSeam, macroZone, microGrain float64,
) (col tgrnpRGB, rough, height, ao, tx, ty float64) {
	cClass := tgrnpHashFloat(vCoarse.cellHash ^ 0x111)
	mClass := tgrnpHashFloat(vMed.cellHash ^ 0x222)
	fClass := tgrnpHashFloat(vFine.cellHash ^ 0x333)

	cTone := tgrnpHashFloat(vCoarse.cellHash ^ 0x444)
	mTone := tgrnpHashFloat(vMed.cellHash ^ 0x555)
	cAngle := tgrnpHashFloat(vCoarse.cellHash^0x666) * math.Pi * 2.0
	mAngle := tgrnpHashFloat(vMed.cellHash^0x777) * math.Pi * 2.0

	useMed := tgrnpSmoothstep(0.12, 0.40, vCoarse.f1) * (0.42 + 0.58*tgrnpHashFloat(vMed.cellHash^0x888))

	// Coarse crystal layer: dominant warm potassium-feldspar phenocrysts.
	var coarseCol tgrnpRGB
	var coarseRough, coarseH float64
	switch {
	case cClass < 0.56:
		// Salmon-pink to russet potassium-feldspar (Balmoral red/rose).
		warmShift := (macroZone - 0.5) * 0.10
		striation := 0.5 + 0.5*math.Sin((vCoarse.dx*math.Cos(cAngle)+vCoarse.dy*math.Sin(cAngle))*34.0)
		r := 0.62 + 0.20*cTone + warmShift + (striation-0.5)*0.04
		g := 0.32 + 0.15*cTone + warmShift*0.6 + (striation-0.5)*0.03
		b := 0.25 + 0.12*cTone + warmShift*0.4 + (striation-0.5)*0.02
		coarseCol = tgrnpRGB{r: r, g: g, b: b}
		coarseRough = 0.095 + 0.05*cTone
		coarseH = 0.89 + 0.03*cTone
	case cClass < 0.80:
		// Pale milky / smoky quartz grain.
		base := 0.54 + 0.18*cTone + (microGrain-0.5)*0.08
		coarseCol = tgrnpRGB{r: base * 1.03, g: base * 0.99, b: base * 0.95}
		coarseRough = 0.075 + 0.04*cTone
		coarseH = 0.91 + 0.02*cTone
	default:
		// Dark hornblende / biotite crystal.
		base := 0.065 + 0.065*cTone
		coarseCol = tgrnpRGB{r: base * 1.08, g: base * 0.96, b: base * 0.92}
		coarseRough = 0.06 + 0.04*cTone
		coarseH = 0.84 + 0.03*cTone
	}

	// Medium interlocking crystal layer.
	var medCol tgrnpRGB
	var medRough, medH float64
	switch {
	case mClass < 0.48:
		// Russet-coral K-feldspar grain.
		r := 0.56 + 0.22*mTone
		g := 0.28 + 0.14*mTone
		b := 0.22 + 0.11*mTone
		medCol = tgrnpRGB{r: r, g: g, b: b}
		medRough = 0.10 + 0.05*mTone
		medH = 0.88 + 0.03*mTone
	case mClass < 0.76:
		// Pale warm quartz grain.
		base := 0.52 + 0.20*mTone + (microGrain-0.5)*0.06
		medCol = tgrnpRGB{r: base * 1.02, g: base * 0.98, b: base * 0.94}
		medRough = 0.08 + 0.04*mTone
		medH = 0.90 + 0.02*mTone
	default:
		// Dark hornblende fleck.
		base := 0.06 + 0.06*mTone
		medCol = tgrnpRGB{r: base * 1.06, g: base * 0.95, b: base * 0.92}
		medRough = 0.07 + 0.045*mTone
		medH = 0.83 + 0.025*mTone
	}

	col = tgrnpLerpRGB(coarseCol, medCol, useMed)
	rough = tgrnpLerp(coarseRough, medRough, useMed)
	height = tgrnpLerp(coarseH, medH, useMed)

	// Fine dark hornblende & pale quartz micro-flecks.
	if fClass > 0.78 {
		fleckMask := (1.0 - tgrnpSmoothstep(0.16, 0.42, vFine.f1)) * 0.85
		col = tgrnpLerpRGB(col, tgrnpRGB{r: 0.07, g: 0.06, b: 0.06}, fleckMask)
		rough = tgrnpLerp(rough, 0.065, fleckMask)
		height -= fleckMask * 0.035
	} else if fClass < 0.16 {
		fleckMask := (1.0 - tgrnpSmoothstep(0.14, 0.36, vFine.f1)) * 0.50
		col = tgrnpLerpRGB(col, tgrnpRGB{r: 0.80, g: 0.74, b: 0.70}, fleckMask)
		rough = tgrnpLerp(rough, 0.07, fleckMask)
		height += fleckMask * 0.015
	}

	seam := tgrnpClamp01(coarseSeam*0.65 + medSeam*0.45 + fineSeam*0.20)
	col = tgrnpScaleRGB(col, 1.0-seam*0.17)
	height -= seam * 0.055
	rough += seam * 0.14
	ao = 0.98 - seam*0.16

	cTilt := 0.040
	mTilt := 0.030
	tx = tgrnpLerp(math.Cos(cAngle)*cTilt, math.Cos(mAngle)*mTilt, useMed)
	ty = tgrnpLerp(math.Sin(cAngle)*cTilt, math.Sin(mAngle)*mTilt, useMed)
	return col, rough, height, ao, tx, ty
}

// tgrnpShadeLabradorite synthesizes a deep charcoal-black anorthosite slab
// punctuated by angular faceted crystal plates showing iridescent peacock-blue
// and teal labradorescence specular flashes.
func tgrnpShadeLabradorite(
	vCoarse, vMed, vFine tgrnpVoronoiSample,
	coarseSeam, medSeam, fineSeam, macroZone, microGrain float64,
) (col tgrnpRGB, rough, height, ao, tx, ty float64) {
	cClass := tgrnpHashFloat(vCoarse.cellHash ^ 0x135)
	mClass := tgrnpHashFloat(vMed.cellHash ^ 0x246)
	fClass := tgrnpHashFloat(vFine.cellHash ^ 0x357)

	cTone := tgrnpHashFloat(vCoarse.cellHash ^ 0x468)
	mTone := tgrnpHashFloat(vMed.cellHash ^ 0x579)
	cAngle := tgrnpHashFloat(vCoarse.cellHash^0x68A) * math.Pi * 2.0
	mAngle := tgrnpHashFloat(vMed.cellHash^0x79B) * math.Pi * 2.0

	// Sharp angular crystal boundaries for faceted anorthosite plates.
	useMed := tgrnpSmoothstep(0.16, 0.34, vCoarse.f1) * (0.35 + 0.65*tgrnpHashFloat(vMed.cellHash^0x8AC))

	// Base charcoal-black anorthosite crystal plate.
	cBase := 0.055 + 0.085*cTone + (macroZone-0.5)*0.03
	coarseCol := tgrnpRGB{r: cBase * 0.92, g: cBase * 0.98, b: cBase * 1.12}
	coarseRough := 0.085 + 0.045*cTone
	coarseH := 0.88 + 0.03*cTone

	// Labradorescence iridescent peacock-blue / cyan-teal flash on ~34% of coarse crystal plates.
	if cClass > 0.66 {
		proj := vCoarse.dx*math.Cos(cAngle) + vCoarse.dy*math.Sin(cAngle)
		perp := -vCoarse.dx*math.Sin(cAngle) + vCoarse.dy*math.Cos(cAngle)
		// Lamellar interference bands across the faceted crystal cleavage.
		lamella := 0.5 + 0.5*math.Sin(proj*44.0+cTone*6.2831853)
		sheenEnvelope := math.Exp(-perp*perp*9.0) * (0.55 + 0.45*lamella)
		// Sharp termination at crystal boundary.
		plateMask := tgrnpSmoothstep(0.015, 0.075, vCoarse.edge)
		flash := tgrnpClamp01(sheenEnvelope * plateMask * (0.72 + 0.48*cTone))

		// Spectrum shift from deep royal peacock-blue to electric cyan-teal.
		hueShift := tgrnpClamp01(0.5 + 0.5*math.Sin(proj*14.0+cTone*5.0) + (microGrain-0.5)*0.25)
		peacockBlue := tgrnpRGB{r: 0.04, g: 0.34, b: 0.84}
		electricTeal := tgrnpRGB{r: 0.05, g: 0.68, b: 0.78}
		flashCol := tgrnpLerpRGB(peacockBlue, electricTeal, hueShift)

		coarseCol = tgrnpLerpRGB(coarseCol, flashCol, flash*0.92)
		coarseRough = tgrnpLerp(coarseRough, 0.05, flash)
		coarseH += flash * 0.025
	}

	// Medium crystal plate layer.
	mBase := 0.05 + 0.075*mTone + (microGrain-0.5)*0.025
	medCol := tgrnpRGB{r: mBase * 0.92, g: mBase * 0.98, b: mBase * 1.10}
	medRough := 0.09 + 0.05*mTone
	medH := 0.87 + 0.025*mTone

	if mClass > 0.74 {
		proj := vMed.dx*math.Cos(mAngle) + vMed.dy*math.Sin(mAngle)
		lamella := 0.5 + 0.5*math.Sin(proj*52.0+mTone*6.2831853)
		plateMask := tgrnpSmoothstep(0.015, 0.07, vMed.edge)
		flash := tgrnpClamp01((0.45 + 0.55*lamella) * plateMask * (0.65 + 0.45*mTone))

		peacock := tgrnpRGB{r: 0.03, g: 0.42, b: 0.82}
		teal := tgrnpRGB{r: 0.06, g: 0.72, b: 0.74}
		flashCol := tgrnpLerpRGB(peacock, teal, mTone)

		medCol = tgrnpLerpRGB(medCol, flashCol, flash*0.88)
		medRough = tgrnpLerp(medRough, 0.055, flash)
		medH += flash * 0.02
	}

	col = tgrnpLerpRGB(coarseCol, medCol, useMed)
	rough = tgrnpLerp(coarseRough, medRough, useMed)
	height = tgrnpLerp(coarseH, medH, useMed)

	// Occasional tiny silver-blue specular micro-glints in fine layer.
	if fClass > 0.88 {
		glintMask := (1.0 - tgrnpSmoothstep(0.12, 0.34, vFine.f1)) * 0.70
		col = tgrnpLerpRGB(col, tgrnpRGB{r: 0.16, g: 0.52, b: 0.82}, glintMask)
		rough = tgrnpLerp(rough, 0.05, glintMask)
	}

	// Crisp angular crystal seams.
	seam := tgrnpClamp01(coarseSeam*0.72 + medSeam*0.48 + fineSeam*0.18)
	col = tgrnpScaleRGB(col, 1.0-seam*0.26)
	height -= seam * 0.06
	rough += seam * 0.16
	ao = 0.97 - seam*0.18

	// Slightly stronger crystal facet normal tilts for crisp angular reflections.
	cTilt := 0.058
	mTilt := 0.044
	tx = tgrnpLerp(math.Cos(cAngle)*cTilt, math.Cos(mAngle)*mTilt, useMed)
	ty = tgrnpLerp(math.Sin(cAngle)*cTilt, math.Sin(mAngle)*mTilt, useMed)
	return col, rough, height, ao, tx, ty
}

// tgrnpScratchField produces strictly periodic directional micro-scratches on [0, 1)^2.
func tgrnpScratchField(u, v float64, rep, kx, ky int, seed uint64) float64 {
	// Integer linear combination (kx*u + ky*v) is strictly periodic modulo 1.
	along := tgrnpWrap01(float64(kx)*u + float64(ky)*v)
	across := tgrnpWrap01(float64(-ky)*u + float64(kx)*v)

	lineBand := tgrnpValueNoise(across, 0.25, rep*28, seed^0x5151)
	breakMask := tgrnpValueNoise(along, across, rep*6, seed^0x6262)

	sharp := tgrnpSmoothstep(0.86, 0.97, lineBand)
	return sharp * tgrnpSmoothstep(0.45, 0.75, breakMask)
}

// tgrnpVoronoi computes strictly periodic 2D Worley/Voronoi on [0, 1)^2.
func tgrnpVoronoi(u, v float64, period int, jitter float64, seed uint64) tgrnpVoronoiSample {
	if period < 1 {
		period = 1
	}
	su := u * float64(period)
	sv := v * float64(period)
	iu := int(math.Floor(su))
	iv := int(math.Floor(sv))
	fu := su - float64(iu)
	fv := sv - float64(iv)

	f1Sq := 1e9
	f2Sq := 1e9
	bestDX := 0.0
	bestDY := 0.0
	var bestHash uint64

	for dy := -1; dy <= 1; dy++ {
		ny := tgrnpWrapInt(iv+dy, period)
		for dx := -1; dx <= 1; dx++ {
			nx := tgrnpWrapInt(iu+dx, period)
			h := tgrnpHash2D(nx, ny, seed)
			ox := 0.5 + (tgrnpHashFloat(h^0xA5A5)-0.5)*jitter
			oy := 0.5 + (tgrnpHashFloat(h^0x5A5A)-0.5)*jitter

			rx := float64(dx) + ox - fu
			ry := float64(dy) + oy - fv
			dSq := rx*rx + ry*ry
			if dSq < f1Sq {
				f2Sq = f1Sq
				f1Sq = dSq
				bestDX = -rx
				bestDY = -ry
				bestHash = h
			} else if dSq < f2Sq {
				f2Sq = dSq
			}
		}
	}

	f1 := math.Sqrt(f1Sq)
	f2 := math.Sqrt(f2Sq)
	return tgrnpVoronoiSample{
		f1:       f1,
		f2:       f2,
		edge:     f2 - f1,
		dx:       bestDX,
		dy:       bestDY,
		cellHash: bestHash,
	}
}

func tgrnpFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	p := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tgrnpValueNoise(u, v, p, seed+uint64(i)*0x9E3779B97F4A7C15)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tgrnpValueNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	su := u * float64(period)
	sv := v * float64(period)
	ix := int(math.Floor(su))
	iy := int(math.Floor(sv))
	fx := su - float64(ix)
	fy := sv - float64(iy)

	x0 := tgrnpWrapInt(ix, period)
	y0 := tgrnpWrapInt(iy, period)
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	v00 := tgrnpHashFloat(tgrnpHash2D(x0, y0, seed))
	v10 := tgrnpHashFloat(tgrnpHash2D(x1, y0, seed))
	v01 := tgrnpHashFloat(tgrnpHash2D(x0, y1, seed))
	v11 := tgrnpHashFloat(tgrnpHash2D(x1, y1, seed))

	ux := tgrnpFade(fx)
	uy := tgrnpFade(fy)
	nx0 := tgrnpLerp(v00, v10, ux)
	nx1 := tgrnpLerp(v01, v11, ux)
	return tgrnpLerp(nx0, nx1, uy)
}

func tgrnpSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func tgrnpHash2D(x, y int, seed uint64) uint64 {
	h := seed
	h ^= uint64(uint32(x)) * 0xBF58476D1CE4E5B9
	h = tgrnpMix64(h)
	h ^= uint64(uint32(y)) * 0x94D049BB133111EB
	return tgrnpMix64(h)
}

func tgrnpMix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func tgrnpHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tgrnpWrapInt(v, period int) int {
	m := v % period
	if m < 0 {
		m += period
	}
	return m
}

func tgrnpWrap01(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tgrnpFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tgrnpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgrnpSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgrnpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tgrnpClamp01(v float64) float64 {
	return tgrnpClamp(v, 0.0, 1.0)
}

func tgrnpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tgrnpLerpRGB(a, b tgrnpRGB, t float64) tgrnpRGB {
	return tgrnpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tgrnpScaleRGB(c tgrnpRGB, s float64) tgrnpRGB {
	return tgrnpRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tgrnpClampRGB(c tgrnpRGB) tgrnpRGB {
	return tgrnpRGB{
		r: tgrnpClamp01(c.r),
		g: tgrnpClamp01(c.g),
		b: tgrnpClamp01(c.b),
	}
}

func tgrnpLuminance(c tgrnpRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tgrnpToByte(v float64) uint8 {
	v = tgrnpClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tgrnpRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
