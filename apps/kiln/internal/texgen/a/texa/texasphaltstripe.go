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
	taspsDefaultSize   = 512
	taspsMinSize       = 16
	taspsMaxSize       = 4096
	taspsDefaultRepeat = 2
	taspsMinRepeat     = 1
	taspsMaxRepeat     = 32
	taspsDefaultWear   = 0.30
	taspsDefaultSeed   = int64(42)
)

var taspsStyles = []string{"highway", "crosswalk", "parking"}

var TexasphaltstripeCommand = &clikit.Command{
	Name:    "texasphaltstripe",
	Summary: "Synthesize seamless procedural striped road asphalt PBR textures (highway centerline, zebra crosswalk, parking stall)",
	Define:  taspsDefine,
}

type taspsResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	PaintCoverage    float64 `json:"paintCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type taspsOptions struct {
	Size      int
	Style     string
	Repeat    int
	Tint      string
	HasTint   bool
	TintColor taspsRGB
	Wear      float64
	Seed      int64
}

type taspsMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	PaintCoverage    float64
	SeamlessEdgeDiff float64
}

type taspsRGB struct {
	r, g, b float64
}

type taspsOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func taspsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		size   int
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&style, "style", "highway", "road asphalt stripe `style` ("+strings.Join(taspsStyles, ", ")+")")
	fs.IntVar(&size, "size", taspsDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", taspsMinSize, taspsMaxSize))
	fs.IntVar(&repeat, "repeat", taspsDefaultRepeat, fmt.Sprintf("lane or stripe pattern `repeats` per tile (%d..%d)", taspsMinRepeat, taspsMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color override for road marking paint")
	fs.Float64Var(&wear, "wear", taspsDefaultWear, "surface `wear`, paint chipping, tire scuffing, and crack weathering factor (0..1)")
	fs.Int64Var(&seed, "seed", taspsDefaultSeed, "deterministic integer `seed` for aggregate, cracks, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex asphaltstripe takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex asphaltstripe requires -o <directory>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !taspsContains(taspsStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(taspsStyles, ", "), style)
		}

		if size < taspsMinSize || size > taspsMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", taspsMinSize, taspsMaxSize, size)
		}
		if repeat < taspsMinRepeat || repeat > taspsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", taspsMinRepeat, taspsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tint = strings.TrimSpace(tint)
		var (
			hasTint   bool
			tintColor taspsRGB
			normTint  string
		)
		if tint != "" {
			parsed, normalized, err := taspsParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintColor = parsed
			normTint = normalized
		}

		opts := taspsOptions{
			Size:      size,
			Style:     style,
			Repeat:    repeat,
			Tint:      normTint,
			HasTint:   hasTint,
			TintColor: tintColor,
			Wear:      wear,
			Seed:      seed,
		}

		maps := taspsSynthesize(opts)
		paths := taspsResolvePaths(outDir)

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
			if err := taspsWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := taspsResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texasphaltstripe"},
			OutDir:           outDir,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Size:             opts.Size,
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			PaintCoverage:    maps.PaintCoverage,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, paint=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.PaintCoverage, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func taspsContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func taspsParseHexColor(raw string) (taspsRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return taspsRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return taspsRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return taspsRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func taspsResolvePaths(outDir string) taspsOutputPaths {
	return taspsOutputPaths{
		albedo:    filepath.Join(outDir, "albedo.png"),
		normal:    filepath.Join(outDir, "normal.png"),
		roughness: filepath.Join(outDir, "roughness.png"),
		ao:        filepath.Join(outDir, "ao.png"),
		height:    filepath.Join(outDir, "height.png"),
	}
}

func taspsWritePNG(path string, img *image.NRGBA) error {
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

func taspsSynthesize(opts taspsOptions) taspsMaps {
	n := opts.Size
	total := n * n

	heights := make([]float64, total)
	albedoBuf := make([]taspsRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)
	paintSum := 0.0

	switch opts.Style {
	case "crosswalk":
		paintSum = taspsSynthesizeCrosswalk(opts, heights, albedoBuf, roughBuf, cavityBuf)
	case "parking":
		paintSum = taspsSynthesizeParking(opts, heights, albedoBuf, roughBuf, cavityBuf)
	default: // highway
		paintSum = taspsSynthesizeHighway(opts, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	aoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	heightImg := image.NewNRGBA(image.Rect(0, 0, n, n))

	normalStrength := 2.6
	switch opts.Style {
	case "crosswalk":
		normalStrength = 2.8
	case "parking":
		normalStrength = 2.5
	}
	gradScale := normalStrength * (float64(n) / 512.0)
	if gradScale < 0.90 {
		gradScale = 0.90
	}

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			hTL := heights[ym*n+xm]
			hT := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hL := heights[y*n+xm]
			hC := heights[idx]
			hR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hB := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScale
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScale

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: taspsToByte(nx*0.5 + 0.5),
				G: taspsToByte(ny*0.5 + 0.5),
				B: taspsToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := taspsClamp01((localMean - hC) * 1.8)
			ao := taspsClamp01(1.0 - cavityBuf[idx]*0.55 - crevice*0.20)
			aoByte := taspsToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := taspsToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := taspsClamp01(roughBuf[idx])
			rByte := taspsToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := taspsClamp01(c.r)
			gC := taspsClamp01(c.g)
			bC := taspsClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: taspsToByte(rC),
				G: taspsToByte(gC),
				B: taspsToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := taspsSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return taspsMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		PaintCoverage:    paintSum * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

type taspsAggregateSample struct {
	height   float64
	cavity   float64
	pebble   float64
	fleck    float64
	grit     float64
	macro    float64
	cellTone float64
}

// taspsSampleAggregate evaluates seamless crushed-aggregate tarmac micro-relief:
// coarse basalt/granite pebbles, recessed bitumen matrix, mineral flecks, and macro mottling.
func taspsSampleAggregate(u, v float64, repeat, size int, seed int64) taspsAggregateSample {
	maxCoarse := max(8, size/8)
	coarseFreq := min(14*repeat, min(64, maxCoarse))
	maxFine := max(12, size/4)
	fineFreq := min(coarseFreq*2, min(96, maxFine))

	f1, _, edge, cellVal := taspsPeriodicVoronoi(u, v, coarseFreq, coarseFreq, 0.85, seed+101)
	f1Fine, _, edgeFine, cellFine := taspsPeriodicVoronoi(u, v, fineFreq, fineFreq, 0.85, seed+211)

	// Dome profile for crushed stone pebbles separated by recessed bitumen crevices.
	pebble := taspsClamp01(1.0 - f1*1.35)
	pebble = pebble * pebble * (3.0 - 2.0*pebble)
	crevice := 1.0 - taspsSmoothstep(0.0, 0.30, edge)

	finePebble := taspsClamp01(1.0 - f1Fine*1.30)
	fineCrevice := 1.0 - taspsSmoothstep(0.0, 0.28, edgeFine)

	grit := taspsPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed+307)
	macro := taspsPeriodicFBM(u, v, max(2, repeat*2), max(2, repeat*2), 4, seed+409)

	// Occasional light mineral quartz/feldspar flecks on high-cellVal stones.
	fleck := taspsSmoothstep(0.76, 0.96, cellVal) * taspsSmoothstep(0.25, 0.75, pebble)
	fleck += 0.45 * taspsSmoothstep(0.80, 0.97, cellFine) * taspsSmoothstep(0.30, 0.80, finePebble)
	fleck = taspsClamp01(fleck)

	h := 0.46 + pebble*0.18 + finePebble*0.07 + (grit-0.5)*0.07 - crevice*0.11 - fineCrevice*0.04
	h = taspsClamp01(h)

	cav := taspsClamp01(crevice*0.50 + fineCrevice*0.18 + (1.0-pebble)*0.16)

	return taspsAggregateSample{
		height:   h,
		cavity:   cav,
		pebble:   pebble,
		fleck:    fleck,
		grit:     grit,
		macro:    macro,
		cellTone: cellVal,
	}
}

// taspsSampleWarpedCrack evaluates a seamless domain-warped Voronoi fissure network.
func taspsSampleWarpedCrack(u, v float64, freqX, freqY int, warpAmp, width float64, seed int64) (crack, lip float64) {
	wx := (taspsPeriodicFBM(u, v, max(2, freqX), max(2, freqY), 3, seed+701) - 0.5) * warpAmp
	wy := (taspsPeriodicFBM(u, v, max(2, freqX), max(2, freqY), 3, seed+809) - 0.5) * warpAmp
	wu := u + wx
	wv := v + wy
	_, _, edge, _ := taspsPeriodicVoronoi(wu, wv, freqX, freqY, 0.90, seed+919)
	crack = 1.0 - taspsSmoothstep(0.0, width, edge)
	lip = taspsSmoothstep(width*0.6, width*1.8, edge) * (1.0 - taspsSmoothstep(width*1.8, width*3.2, edge))
	return crack, lip
}

// taspsSynthesizeHighway builds a dark crushed-aggregate tarmac road surface split by
// double solid traffic-yellow thermoplastic centerlines with stone-chip paint wear,
// dark oil-slick tire tracks, and glossy tar-filled crack seams.
func taspsSynthesizeHighway(
	opts taspsOptions,
	heights []float64,
	albedoBuf []taspsRGB,
	roughBuf, cavityBuf []float64,
) float64 {
	n := opts.Size
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed

	// Default traffic-yellow thermoplastic paint unless overridden by -tint.
	paintBase := taspsRGB{0.91, 0.67, 0.11}
	if opts.HasTint {
		paintBase = opts.TintColor
	}
	paintDark := taspsScaleRGB(paintBase, 0.78)
	paintBead := taspsLerpRGB(paintBase, taspsRGB{0.98, 0.94, 0.78}, 0.25)

	asphaltDark := taspsRGB{0.085, 0.088, 0.094}
	asphaltMid := taspsRGB{0.145, 0.148, 0.155}
	mineralFleck := taspsRGB{0.34, 0.34, 0.35}
	tarSeamColor := taspsRGB{0.032, 0.033, 0.036}
	tireOilColor := taspsRGB{0.055, 0.057, 0.062}

	if opts.HasTint {
		asphaltMid = taspsLerpRGB(asphaltMid, taspsScaleRGB(opts.TintColor, 0.22), 0.10)
	}

	paintSum := 0.0
	crackFreq := max(2, rep*2)

	for y := 0; y < n; y++ {
		v := float64(y) / float64(n)
		for x := 0; x < n; x++ {
			u := float64(x) / float64(n)
			idx := y*n + x

			agg := taspsSampleAggregate(u, v, rep, n, seed)

			// Base crushed-aggregate tarmac color & roughness.
			tone := 0.35 + agg.pebble*0.40 + (agg.cellTone-0.5)*0.22 + (agg.macro-0.5)*0.24
			col := taspsLerpRGB(asphaltDark, asphaltMid, taspsClamp01(tone))
			col = taspsLerpRGB(col, mineralFleck, agg.fleck*(0.28+wear*0.26))
			rough := 0.72 + (1.0-agg.pebble)*0.12 + agg.grit*0.10 + wear*0.05
			h := agg.height
			cav := agg.cavity

			// Lane-local horizontal coordinate for double solid centerlines & flanking tire tracks.
			lu := u*float64(rep) - math.Floor(u*float64(rep))
			distCenter := math.Abs(lu - 0.5)

			// Longitudinal oil-slick tire tracks flanking the double centerline.
			tireLeft := math.Exp(-math.Pow((lu-0.19)/0.095, 2.0))
			tireRight := math.Exp(-math.Pow((lu-0.81)/0.095, 2.0))
			tireStreak := taspsPeriodicFBM(u, v, rep*4, max(2, rep), 3, seed+1201)
			tireMask := taspsClamp01((tireLeft + tireRight) * (0.45 + 0.75*tireStreak) * (0.45 + 0.55*wear))

			col = taspsLerpRGB(col, tireOilColor, tireMask*0.58)
			rough = rough - tireMask*(0.26+0.12*tireStreak)
			h -= tireMask * 0.035

			// Glossy tar-filled crack seams meandering across the highway tarmac.
			crackRaw, crackLip := taspsSampleWarpedCrack(u, v, crackFreq, crackFreq, 0.085, 0.045+wear*0.022, seed+1501)
			crackGate := taspsSmoothstep(0.32-wear*0.18, 0.78-wear*0.15, taspsPeriodicFBM(u, v, max(2, rep), max(2, rep), 2, seed+1607))
			tarMask := taspsClamp01(crackRaw * (0.35 + 0.65*crackGate))

			col = taspsLerpRGB(col, tarSeamColor, tarMask*0.88)
			rough = rough*(1.0-tarMask) + (0.16+agg.grit*0.08)*tarMask
			// Tar bead slightly fills and rises along seam lip while center has a narrow groove.
			h = h - tarMask*0.05 + crackLip*crackGate*0.025
			cav = taspsClamp01(cav + tarMask*0.35)

			// Double solid traffic-yellow thermoplastic centerlines at lu in [0.425..0.475] and [0.525..0.575].
			edgeJitter := (taspsPeriodicFBM(u, v, rep*8, rep*8, 2, seed+1801) - 0.5) * (0.005 + wear*0.009)
			d := distCenter + edgeJitter
			innerGap := taspsSmoothstep(0.020, 0.028, d)
			outerBound := 1.0 - taspsSmoothstep(0.072, 0.080, d)
			stripeGeom := taspsClamp01(innerGap * outerBound)

			// Stone-chip paint wear: higher aggregate stones and FBM chips erode paint at higher wear.
			chipNoise := taspsPeriodicFBM(u, v, rep*10, rep*10, 4, seed+1907)
			chipMask := taspsSmoothstep(0.78-wear*0.56, 0.92-wear*0.42, chipNoise*0.72+(1.0-agg.pebble)*0.35+agg.fleck*0.18)
			paintAlpha := taspsClamp01(stripeGeom * (1.0 - chipMask*(0.30+0.68*wear)) * (1.0 - tarMask*0.78))

			if paintAlpha > 0.001 {
				// Subtle glass-bead sparkle and aggregate texture showing through thermoplastic film.
				paintVar := taspsPeriodicFBM(u, v, rep*6, rep*6, 3, seed+2003)
				pCol := taspsLerpRGB(paintDark, paintBase, 0.55+0.45*paintVar)
				pCol = taspsLerpRGB(pCol, paintBead, agg.pebble*0.25*(1.0-wear*0.5))
				// Subtle grime darkening on worn paint edges.
				pCol = taspsScaleRGB(pCol, 1.0-wear*0.14*(1.0-paintVar))

				col = taspsLerpRGB(col, pCol, paintAlpha)
				paintRough := 0.44 + agg.grit*0.14 + wear*0.18
				rough = rough*(1.0-paintAlpha) + paintRough*paintAlpha
				// Thermoplastic layer adds measurable height while retaining stone micro-relief.
				h = h + paintAlpha*(0.085-agg.cavity*0.025)
				cav = cav * (1.0 - paintAlpha*0.35)
				paintSum += paintAlpha
			}

			heights[idx] = taspsClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = taspsClamp01(rough)
			cavityBuf[idx] = taspsClamp01(cav)
		}
	}

	return paintSum
}

// taspsSynthesizeCrosswalk builds weathered urban charcoal asphalt painted with bold
// parallel white zebra pedestrian crossing bars showing tire-scuff abrasion and gritty
// aggregate micro-relief showing through the paint.
func taspsSynthesizeCrosswalk(
	opts taspsOptions,
	heights []float64,
	albedoBuf []taspsRGB,
	roughBuf, cavityBuf []float64,
) float64 {
	n := opts.Size
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed

	// Default crisp urban crosswalk traffic white unless overridden by -tint.
	paintBase := taspsRGB{0.89, 0.88, 0.85}
	if opts.HasTint {
		paintBase = opts.TintColor
	}
	paintScuffed := taspsLerpRGB(paintBase, taspsRGB{0.34, 0.34, 0.35}, 0.48)

	asphaltDark := taspsRGB{0.11, 0.115, 0.122}
	asphaltMid := taspsRGB{0.185, 0.19, 0.198}
	mineralFleck := taspsRGB{0.38, 0.38, 0.39}
	scuffDark := taspsRGB{0.075, 0.078, 0.083}
	crackColor := taspsRGB{0.045, 0.047, 0.050}

	if opts.HasTint {
		asphaltMid = taspsLerpRGB(asphaltMid, taspsScaleRGB(opts.TintColor, 0.24), 0.08)
	}

	paintSum := 0.0
	barCount := rep * 2
	crackFreq := max(3, rep*3)

	for y := 0; y < n; y++ {
		v := float64(y) / float64(n)
		lv := v*float64(rep) - math.Floor(v*float64(rep))
		for x := 0; x < n; x++ {
			u := float64(x) / float64(n)
			idx := y*n + x

			agg := taspsSampleAggregate(u, v, rep, n, seed+300)

			tone := 0.35 + agg.pebble*0.40 + (agg.cellTone-0.5)*0.24 + (agg.macro-0.5)*0.26
			col := taspsLerpRGB(asphaltDark, asphaltMid, taspsClamp01(tone))
			col = taspsLerpRGB(col, mineralFleck, agg.fleck*(0.32+wear*0.28))
			rough := 0.76 + (1.0-agg.pebble)*0.11 + agg.grit*0.10 + wear*0.04
			h := agg.height
			cav := agg.cavity

			// Urban weathered fissures.
			crackRaw, _ := taspsSampleWarpedCrack(u, v, crackFreq, crackFreq, 0.07, 0.032+wear*0.020, seed+2501)
			crackGate := taspsSmoothstep(0.40-wear*0.18, 0.82-wear*0.15, taspsPeriodicFBM(u, v, max(2, rep*2), max(2, rep*2), 2, seed+2609))
			crackMask := taspsClamp01(crackRaw * crackGate)

			col = taspsLerpRGB(col, crackColor, crackMask*0.80)
			h -= crackMask * 0.095
			cav = taspsClamp01(cav + crackMask*0.55)
			rough = taspsClamp01(rough + crackMask*0.10)

			// Parallel zebra crossing bars across U within each crosswalk band along V.
			bu := u*float64(barCount) - math.Floor(u*float64(barCount))
			barDistX := math.Abs(bu - 0.5)
			bandDistY := math.Abs(lv - 0.5)

			edgeNoise := (taspsPeriodicFBM(u, v, barCount*6, rep*6, 3, seed+2801) - 0.5) * (0.012 + wear*0.018)
			barMaskX := 1.0 - taspsSmoothstep(0.24, 0.27, barDistX+edgeNoise)
			barMaskY := 1.0 - taspsSmoothstep(0.35, 0.38, bandDistY+edgeNoise*0.8)
			zebraGeom := taspsClamp01(barMaskX * barMaskY)

			// Tire-scuff wheel tracks running along V across the crosswalk bars.
			lu := u*float64(rep) - math.Floor(u*float64(rep))
			scuffTrackA := math.Exp(-math.Pow((lu-0.25)/0.11, 2.0))
			scuffTrackB := math.Exp(-math.Pow((lu-0.75)/0.11, 2.0))
			scuffStreak := taspsPeriodicFBM(u, v, rep*6, max(2, rep*2), 3, seed+2903)
			scuffMask := taspsClamp01((scuffTrackA + scuffTrackB) * (0.40 + 0.80*scuffStreak) * (0.35 + 0.65*wear))

			// Gritty aggregate peaks poke through paint; tire-scuff bands abrade the white bars.
			gritWear := taspsPeriodicFBM(u, v, barCount*8, rep*8, 4, seed+3001)
			abrasion := taspsSmoothstep(0.76-wear*0.48-scuffMask*0.26, 0.95-wear*0.32-scuffMask*0.18, gritWear*0.65+(1.0-agg.pebble)*0.30+agg.cavity*0.22)
			paintAlpha := taspsClamp01(zebraGeom * (1.0 - abrasion*(0.35+0.60*wear+0.25*scuffMask)) * (1.0 - crackMask*0.85))

			// Darken bare asphalt along tire tracks.
			col = taspsLerpRGB(col, scuffDark, scuffMask*0.35*(1.0-paintAlpha))
			rough -= scuffMask * 0.14 * (1.0 - paintAlpha)

			if paintAlpha > 0.001 {
				// Aggregate micro-relief modulates paint brightness and roughness.
				reliefShade := 0.86 + agg.pebble*0.18 - agg.cavity*0.16
				pCol := taspsLerpRGB(paintBase, paintScuffed, scuffMask*(0.35+0.45*wear))
				pCol = taspsScaleRGB(pCol, reliefShade)

				col = taspsLerpRGB(col, pCol, paintAlpha)
				paintRough := 0.50 + agg.grit*0.16 + scuffMask*0.14 + wear*0.15
				rough = rough*(1.0-paintAlpha) + paintRough*paintAlpha
				// Paint sits over aggregate with gritty relief still visible.
				h = h + paintAlpha*(0.065-agg.cavity*0.030)
				cav = cav * (1.0 - paintAlpha*0.25)
				paintSum += paintAlpha
			}

			heights[idx] = taspsClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = taspsClamp01(rough)
			cavityBuf[idx] = taspsClamp01(cav)
		}
	}

	return paintSum
}

// taspsSynthesizeParking builds faded weathered grey-black parking-lot asphalt with crisp
// white stall divider stripes, concrete-dust mottling, hairline alligator cracks, and
// dark glossy oil-drip stains in the stall bays.
func taspsSynthesizeParking(
	opts taspsOptions,
	heights []float64,
	albedoBuf []taspsRGB,
	roughBuf, cavityBuf []float64,
) float64 {
	n := opts.Size
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed

	// Default parking-lot white stall paint unless overridden by -tint.
	paintBase := taspsRGB{0.85, 0.84, 0.81}
	if opts.HasTint {
		paintBase = opts.TintColor
	}
	paintFaded := taspsLerpRGB(paintBase, taspsRGB{0.46, 0.46, 0.45}, 0.42)

	asphaltDark := taspsRGB{0.15, 0.155, 0.162}
	asphaltMid := taspsRGB{0.24, 0.245, 0.252}
	dustColor := taspsRGB{0.42, 0.415, 0.40}
	mineralFleck := taspsRGB{0.44, 0.44, 0.445}
	crackColor := taspsRGB{0.055, 0.057, 0.060}
	oilStainColor := taspsRGB{0.045, 0.046, 0.050}

	if opts.HasTint {
		asphaltMid = taspsLerpRGB(asphaltMid, taspsScaleRGB(opts.TintColor, 0.26), 0.08)
	}

	paintSum := 0.0
	alligatorFreq := max(5, rep*4)

	for y := 0; y < n; y++ {
		v := float64(y) / float64(n)
		lv := v*float64(rep) - math.Floor(v*float64(rep))
		for x := 0; x < n; x++ {
			u := float64(x) / float64(n)
			idx := y*n + x

			agg := taspsSampleAggregate(u, v, rep, n, seed+600)

			// Weathered grey-black parking-lot asphalt.
			tone := 0.38 + agg.pebble*0.36 + (agg.cellTone-0.5)*0.22 + (agg.macro-0.5)*0.28
			col := taspsLerpRGB(asphaltDark, asphaltMid, taspsClamp01(tone))
			col = taspsLerpRGB(col, mineralFleck, agg.fleck*(0.30+wear*0.25))
			rough := 0.78 + (1.0-agg.pebble)*0.10 + agg.grit*0.09 + wear*0.05
			h := agg.height
			cav := agg.cavity

			// Subtle concrete-dust mottling patches.
			dustFBM := taspsPeriodicFBM(u, v, max(3, rep*3), max(3, rep*3), 4, seed+3301)
			dustMask := taspsSmoothstep(0.46-wear*0.16, 0.80-wear*0.10, dustFBM) * (0.28 + 0.44*wear)
			col = taspsLerpRGB(col, dustColor, dustMask)
			rough = taspsClamp01(rough + dustMask*0.12)

			// Hairline alligator cracks (finer interconnected Voronoi cells).
			crackRaw, _ := taspsSampleWarpedCrack(u, v, alligatorFreq, alligatorFreq, 0.055, 0.028+wear*0.020, seed+3503)
			crackGate := taspsSmoothstep(0.34-wear*0.20, 0.74-wear*0.16, taspsPeriodicFBM(u, v, max(2, rep*2), max(2, rep*2), 3, seed+3607))
			crackMask := taspsClamp01(crackRaw * (0.25 + 0.75*crackGate))

			col = taspsLerpRGB(col, crackColor, crackMask*0.84)
			h -= crackMask * 0.105
			cav = taspsClamp01(cav + crackMask*0.62)
			rough = taspsClamp01(rough + crackMask*0.08)

			// Oil-drip stains clustered in the center of each parking stall bay (around lu=0/1, lv=0.55).
			lu := u*float64(rep) - math.Floor(u*float64(rep))
			bayDistX := math.Min(lu, 1.0-lu)
			bayDistY := math.Abs(lv - 0.55)
			oilWarp := (taspsPeriodicFBM(u, v, rep*6, rep*6, 3, seed+3709) - 0.5) * 0.14
			oilRadius := math.Sqrt(math.Pow(bayDistX*1.35, 2.0)+math.Pow(bayDistY*1.15, 2.0)) + oilWarp
			oilSpot := 1.0 - taspsSmoothstep(0.06, 0.21+wear*0.06, oilRadius)
			oilNoise := taspsPeriodicFBM(u, v, rep*8, rep*8, 3, seed+3803)
			oilMask := taspsClamp01(oilSpot * taspsSmoothstep(0.28, 0.75, oilNoise) * (0.45 + 0.55*wear))

			col = taspsLerpRGB(col, oilStainColor, oilMask*0.72)
			rough = rough*(1.0-oilMask) + (0.20+agg.grit*0.10)*oilMask

			// Crisp white stall divider stripe centered at lu=0.5, plus end-cap header bar at lv in [0.04..0.10].
			edgeJitter := (taspsPeriodicFBM(u, v, rep*8, rep*8, 2, seed+3907) - 0.5) * (0.004 + wear*0.008)
			divDist := math.Abs(lu-0.5) + edgeJitter
			dividerLine := 1.0 - taspsSmoothstep(0.026, 0.034, divDist)
			// Stall header line along lv near 0.08.
			headerDist := math.Abs(lv-0.08) + edgeJitter
			headerLine := 1.0 - taspsSmoothstep(0.024, 0.032, headerDist)
			stallGeom := math.Max(dividerLine, headerLine)

			// Fading and chipping of parking-lot paint driven by wear.
			fadeNoise := taspsPeriodicFBM(u, v, rep*10, rep*10, 4, seed+4001)
			chipOut := taspsSmoothstep(0.80-wear*0.54, 0.94-wear*0.38, fadeNoise*0.70+(1.0-agg.pebble)*0.32)
			paintAlpha := taspsClamp01(stallGeom * (1.0 - chipOut*(0.28+0.64*wear)) * (1.0 - crackMask*0.85))

			if paintAlpha > 0.001 {
				pCol := taspsLerpRGB(paintBase, paintFaded, wear*0.55+dustMask*0.35)
				pCol = taspsScaleRGB(pCol, 0.90+agg.pebble*0.14-agg.cavity*0.12)

				col = taspsLerpRGB(col, pCol, paintAlpha)
				paintRough := 0.52 + agg.grit*0.15 + wear*0.18 + dustMask*0.10
				rough = rough*(1.0-paintAlpha) + paintRough*paintAlpha
				h = h + paintAlpha*(0.060-agg.cavity*0.025)
				cav = cav * (1.0 - paintAlpha*0.30)
				paintSum += paintAlpha
			}

			heights[idx] = taspsClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = taspsClamp01(rough)
			cavityBuf[idx] = taspsClamp01(cav)
		}
	}

	return paintSum
}

func taspsSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func taspsPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed int64) (f1, f2, edge, cellVal float64) {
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

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		cy := taspsModInt(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := taspsModInt(ix+dx, px)
			rx := 0.5 + (taspsHashFloat(cx, cy, seed+17)-0.5)*jitter
			ry := 0.5 + (taspsHashFloat(cx, cy, seed+53)-0.5)*jitter
			pxOff := float64(dx) + rx - fx
			pyOff := float64(dy) + ry - fy
			d := math.Sqrt(pxOff*pxOff + pyOff*pyOff)
			if d < f1 {
				f2 = f1
				f1 = d
				cellVal = taspsHashFloat(cx, cy, seed+97)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	edge = f2 - f1
	return f1, f2, edge, cellVal
}

func taspsPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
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
		total += amp * taspsPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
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

func taspsPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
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

	ix0 := taspsModInt(x0, px)
	iy0 := taspsModInt(y0, py)
	ix1 := taspsModInt(x0+1, px)
	iy1 := taspsModInt(y0+1, py)

	n00 := taspsHashFloat(ix0, iy0, seed)
	n10 := taspsHashFloat(ix1, iy0, seed)
	n01 := taspsHashFloat(ix0, iy1, seed)
	n11 := taspsHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func taspsHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func taspsModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func taspsLerpRGB(a, b taspsRGB, t float64) taspsRGB {
	return taspsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func taspsScaleRGB(c taspsRGB, s float64) taspsRGB {
	return taspsRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func taspsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := taspsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func taspsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func taspsToByte(v float64) uint8 {
	c := taspsClamp01(v)
	return uint8(math.Round(c * 255.0))
}
