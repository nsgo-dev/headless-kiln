package texch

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
	tchkpxDefaultSize   = 512
	tchkpxMinSize       = 16
	tchkpxMaxSize       = 4096
	tchkpxDefaultRepeat = 4
	tchkpxMinRepeat     = 1
	tchkpxMaxRepeat     = 32
	tchkpxDefaultWear   = 0.30
	tchkpxDefaultSeed   = int64(42)
)

var tchkpxStyles = []string{"steel", "aluminum", "rusted"}

var TexcheckerplateCommand = &clikit.Command{
	Name:    "texcheckerplate",
	Summary: "Synthesize seamless procedural industrial diamond-tread steel, 5-bar brushed aluminum, and rusted catwalk checker plate PBR textures",
	Define:  tchkpxDefine,
}

type tchkpxResult struct {
	clikit.Result
	Out              string  `json:"out"`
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tchkpxOptions struct {
	Size    int
	Style   string
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tchkpxRGB
	Wear    float64
	Seed    int64
}

type tchkpxMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tchkpxRGB struct {
	r, g, b float64
}

type tchkpxOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tchkpxLugSample struct {
	height    float64
	lugMask   float64
	crestMask float64
	bevelMask float64
	fillet    float64
	cavity    float64
	anisoX    float64
	anisoY    float64
}

func tchkpxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&outDir, "o", "", "output `directory` (or .png base path) for PBR PNG maps (required)")
	fs.StringVar(&style, "style", "steel", "checker plate `style` ("+strings.Join(tchkpxStyles, ", ")+")")
	fs.IntVar(&size, "size", tchkpxDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tchkpxMinSize, tchkpxMaxSize))
	fs.IntVar(&repeat, "repeat", tchkpxDefaultRepeat, fmt.Sprintf("checker pattern `repeats` per tile (%d..%d)", tchkpxMinRepeat, tchkpxMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex base metal tint override")
	fs.Float64Var(&wear, "wear", tchkpxDefaultWear, "surface `wear`, boot scuffs, grime, and rust factor (0..1)")
	fs.Int64Var(&seed, "seed", tchkpxDefaultSeed, "deterministic integer `seed` for mill-scale, scuffs, and rust")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex checkerplate takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex checkerplate requires -o <dir>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tchkpxContains(tchkpxStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tchkpxStyles, ", "), style)
		}

		if size < tchkpxMinSize || size > tchkpxMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tchkpxMinSize, tchkpxMaxSize, size)
		}
		if repeat < tchkpxMinRepeat || repeat > tchkpxMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tchkpxMinRepeat, tchkpxMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tint = strings.TrimSpace(tint)
		var (
			hasTint bool
			tintRGB tchkpxRGB
		)
		if tint != "" {
			parsed, normHex, err := tchkpxParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			tint = normHex
		}

		opts := tchkpxOptions{
			Size:    size,
			Style:   style,
			Repeat:  repeat,
			Tint:    tint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tchkpxSynthesize(opts)
		paths, err := tchkpxResolvePaths(outDir)
		if err != nil {
			return err
		}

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
			if err := tchkpxWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tchkpxResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcheckerplate"},
			Out:              outDir,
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
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tchkpxContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func tchkpxParseHexColor(raw string) (tchkpxRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return tchkpxRGB{}, "", fmt.Errorf("expected #RRGGBB or #RGB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tchkpxRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tchkpxRGB{r: r, g: g, b: b}, "#" + strings.ToLower(s), nil
}

func tchkpxResolvePaths(out string) (tchkpxOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tchkpxOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := out[:len(out)-4]
		return tchkpxOutputPaths{
			albedo:    out,
			normal:    stem + "_normal.png",
			roughness: stem + "_roughness.png",
			ao:        stem + "_ao.png",
			height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tchkpxOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tchkpxOutputPaths{
		albedo:    filepath.Join(out, "albedo.png"),
		normal:    filepath.Join(out, "normal.png"),
		roughness: filepath.Join(out, "roughness.png"),
		ao:        filepath.Join(out, "ao.png"),
		height:    filepath.Join(out, "height.png"),
	}, nil
}

func tchkpxWritePNG(path string, img *image.NRGBA) error {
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

func tchkpxSynthesize(opts tchkpxOptions) tchkpxMaps {
	n := opts.Size
	total := n * n

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]tchkpxRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "aluminum":
		tchkpxSynthesizeAluminum(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	case "rusted":
		tchkpxSynthesizeRusted(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	default: // steel
		tchkpxSynthesizeSteel(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	aoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	heightImg := image.NewNRGBA(image.Rect(0, 0, n, n))

	normalStrength := 3.4
	switch opts.Style {
	case "aluminum":
		normalStrength = 3.8
	case "rusted":
		normalStrength = 3.6
	}
	gradScale := normalStrength * (float64(n) / 512.0)
	if gradScale < 0.95 {
		gradScale = 0.95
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

			nx := -dx + anisoX[idx]*0.06
			ny := -dy + anisoY[idx]*0.06
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tchkpxToByte(nx*0.5 + 0.5),
				G: tchkpxToByte(ny*0.5 + 0.5),
				B: tchkpxToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tchkpxClamp01((localMean - hC) * 3.0)
			ao := tchkpxClamp01(1.0 - cavityBuf[idx]*0.68 - crevice*0.32)
			aoByte := tchkpxToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tchkpxToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tchkpxClamp01(roughBuf[idx])
			rByte := tchkpxToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tchkpxClamp01(c.r)
			gC := tchkpxClamp01(c.g)
			bC := tchkpxClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tchkpxToByte(rC),
				G: tchkpxToByte(gC),
				B: tchkpxToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tchkpxSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tchkpxMaps{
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

// tchkpxEvalDiamondLug evaluates one alternating orthogonal raised almond-diamond lozenge
// in a 2*repeat x 2*repeat seamless checkerboard grid.
func tchkpxEvalDiamondLug(u, v float64, repeat int, seed int64) tchkpxLugSample {
	cells := repeat * 2
	gx := u * float64(cells)
	gy := v * float64(cells)
	cx := int(math.Floor(gx))
	cy := int(math.Floor(gy))
	fx := gx - float64(cx) - 0.5
	fy := gy - float64(cy) - 0.5

	// Alternate 0 and 90 degrees per checkerboard cell (even grid guarantees seamless tiling).
	rot := (cx + cy) & 1
	lx, ly := fx, fy
	if rot == 1 {
		lx, ly = fy, -fx
	}

	// Subtle per-lug stamping height variance (wrapped seamlessly by cell period).
	cwx := tchkpxModInt(cx, cells)
	cwy := tchkpxModInt(cy, cells)
	stampVar := (tchkpxHashFloat(cwx, cwy, seed+19) - 0.5) * 0.04

	// Almond-diamond lozenge contour: pointed along major axis (a), full convex belly (b).
	const (
		halfLen = 0.375
		halfWid = 0.132
	)
	ax := math.Abs(lx) / halfLen
	ay := math.Abs(ly) / halfWid
	// Lenticular/almond implicit shape: p = ax^1.38 + ay^1.48 <= 1 inside the lozenge.
	p := math.Pow(ax, 1.38) + math.Pow(ay, 1.48)

	// Stamped base height with a crisp beveled rise and crowned ridge along centerline.
	const baseH = 0.16
	lugMask := 1.0 - tchkpxSmoothstep(0.86, 1.04, p)
	bevel := tchkpxSmoothstep(1.04, 0.72, p)
	crown := math.Pow(tchkpxClamp01(1.0-p), 0.52)
	ridge := math.Exp(-ay*ay*2.2) * tchkpxClamp01(1.0-ax*ax)

	// Recessed stamping fillet halo right around the lug foot where oil and rust collect.
	fillet := math.Exp(-math.Pow((p-1.08)/0.20, 2.0)) * (1.0 - lugMask*0.75)

	h := baseH - 0.025*fillet + (0.58*bevel + 0.17*crown + 0.05*ridge + stampVar*lugMask)
	crestMask := tchkpxSmoothstep(0.45, 0.85, crown) * lugMask
	bevelMask := bevel * (1.0 - crestMask)

	// Crevice cavity is deepest right at the lug foot fillet.
	cavity := tchkpxClamp01(fillet*0.85 + (1.0-lugMask)*0.16)

	return tchkpxLugSample{
		height:    tchkpxClamp01(h),
		lugMask:   lugMask,
		crestMask: crestMask,
		bevelMask: bevelMask,
		fillet:    fillet,
		cavity:    cavity,
	}
}

// tchkpxEvalFiveBarLug evaluates bright 5-bar aluminum treadplate: five parallel raised
// capsule ribs per cell, alternating 90 degrees across every neighbor in a 2*repeat grid.
func tchkpxEvalFiveBarLug(u, v float64, repeat int, seed int64) tchkpxLugSample {
	cells := repeat * 2
	gx := u * float64(cells)
	gy := v * float64(cells)
	cx := int(math.Floor(gx))
	cy := int(math.Floor(gy))
	fx := gx - float64(cx) - 0.5
	fy := gy - float64(cy) - 0.5

	rot := (cx + cy) & 1
	lx, ly := fx, fy
	if rot == 1 {
		lx, ly = fy, -fx
	}

	cwx := tchkpxModInt(cx, cells)
	cwy := tchkpxModInt(cy, cells)
	stampVar := (tchkpxHashFloat(cwx, cwy, seed+37) - 0.5) * 0.025

	const (
		barSpacing = 0.148
		halfLen    = 0.345
		capRadius  = 0.044
		segHalf    = halfLen - capRadius
	)

	minDist := 1e9
	bestBarLocalY := 0.0
	for k := -2; k <= 2; k++ {
		by := float64(k) * barSpacing
		dy := ly - by
		dx := math.Max(0.0, math.Abs(lx)-segHalf)
		d := math.Sqrt(dx*dx+dy*dy) - capRadius
		if d < minDist {
			minDist = d
			bestBarLocalY = dy
		}
	}

	const baseH = 0.14
	// Crisp trapezoidal bevel from d = +0.016 down to d = -0.020, then subtle faceted ridge.
	lugMask := 1.0 - tchkpxSmoothstep(-0.008, 0.014, minDist)
	bevel := 1.0 - tchkpxSmoothstep(-0.022, 0.016, minDist)
	facetCrown := tchkpxClamp01(1.0 - math.Abs(bestBarLocalY)/(capRadius*0.95))
	topMask := 1.0 - tchkpxSmoothstep(-0.028, -0.010, minDist)

	// Narrow valley between parallel ribs produces crisp specular/AO separation.
	fillet := math.Exp(-math.Pow((minDist-0.016)/0.020, 2.0)) * (1.0 - lugMask*0.7)
	inBarZone := tchkpxSmoothstep(0.42, 0.34, math.Abs(lx)) * tchkpxSmoothstep(0.40, 0.31, math.Abs(ly))
	valleyAO := inBarZone * (1.0 - lugMask) * 0.65

	h := baseH - 0.018*fillet + (0.64*bevel + 0.11*topMask*facetCrown + stampVar*lugMask)
	crestMask := topMask * (0.55 + 0.45*facetCrown)
	bevelMask := bevel * (1.0 - topMask)
	cavity := tchkpxClamp01(fillet*0.75 + valleyAO*0.55 + (1.0-lugMask)*0.10)

	// Subtle anisotropic brush tangent aligned with each cell's bar orientation.
	ax, ay := 1.0, 0.0
	if rot == 1 {
		ax, ay = 0.0, 1.0
	}

	return tchkpxLugSample{
		height:    tchkpxClamp01(h),
		lugMask:   lugMask,
		crestMask: crestMask,
		bevelMask: bevelMask,
		fillet:    fillet,
		cavity:    cavity,
		anisoX:    ax,
		anisoY:    ay,
	}
}

// tchkpxSynthesizeSteel builds heavy gunmetal rolled-steel floor deck with alternating
// orthogonal diamond-tread lozenges, foot-worn lug crests, and dark oil-grime valleys.
func tchkpxSynthesizeSteel(
	opts tchkpxOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []tchkpxRGB,
	roughBuf, cavityBuf []float64,
) {
	n := opts.Size
	invN := 1.0 / float64(n)
	rep := opts.Repeat

	deckBase := tchkpxRGB{0.23, 0.26, 0.30}
	millDark := tchkpxRGB{0.15, 0.17, 0.20}
	wornCrest := tchkpxRGB{0.62, 0.66, 0.71}
	oilGrime := tchkpxRGB{0.07, 0.08, 0.09}

	if opts.HasTint {
		deckBase = tchkpxApplyTint(deckBase, opts.TintRGB, 0.68)
		millDark = tchkpxApplyTint(millDark, opts.TintRGB, 0.55)
		wornCrest = tchkpxApplyTint(wornCrest, opts.TintRGB, 0.42)
	}

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			lug := tchkpxEvalDiamondLug(u, v, rep, opts.Seed)

			// Rolled steel mill-scale mottling and directional rolling marks.
			macroScale := tchkpxPeriodicFBM(u, v, rep*2, rep*2, 4, opts.Seed+101)
			fineGrain := tchkpxPeriodicFBM(u, v, rep*12, rep*12, 3, opts.Seed+137)
			rollStreaks := tchkpxPeriodicFBM(u, v, rep*2, rep*28, 2, opts.Seed+173)

			// Boot traffic scuff scratches across exposed crests and deck.
			scuffA := tchkpxPeriodicScuff(u, v, rep*6, opts.Seed+211)
			scuffB := tchkpxPeriodicScuff(v, u, rep*8, opts.Seed+251)
			scuffs := math.Max(scuffA, scuffB)

			// Dark oil-grime pooling in valleys and around lug fillets.
			grimeNoise := tchkpxPeriodicFBM(u, v, rep*3, rep*3, 3, opts.Seed+293)
			grimeMask := tchkpxClamp01((lug.fillet*0.82 + (1.0-lug.lugMask)*0.34) * (0.45 + 0.95*grimeNoise) * (0.45 + 0.85*opts.Wear))

			// Foot-worn polish concentrates on lug crests and increases with wear.
			polishMask := tchkpxClamp01(lug.crestMask*(0.42+0.58*opts.Wear)*(0.72+0.38*macroScale) + scuffs*lug.lugMask*(0.20+0.35*opts.Wear))

			col := tchkpxLerpRGB(millDark, deckBase, 0.35+0.65*macroScale)
			col = tchkpxScaleRGB(col, 0.90+0.14*rollStreaks+0.08*(fineGrain-0.5))
			col = tchkpxLerpRGB(col, wornCrest, polishMask)
			col = tchkpxLerpRGB(col, oilGrime, grimeMask*0.78)
			// Bright micro-scuff glints on bare steel.
			scuffGlint := scuffs * (0.12 + 0.25*opts.Wear) * (1.0 - grimeMask*0.6)
			col = tchkpxLerpRGB(col, wornCrest, tchkpxClamp01(scuffGlint))

			// Roughness: smooth burnished crests, mid-rough rolled deck, gritty/oily valleys.
			baseRough := 0.44 + 0.14*(1.0-macroScale) + 0.08*(fineGrain-0.5)
			crestRough := 0.20 + 0.08*(1.0-opts.Wear) + 0.06*fineGrain
			rough := tchkpxLerp(baseRough, crestRough, polishMask)
			rough = tchkpxLerp(rough, 0.68+0.16*opts.Wear, grimeMask*0.65)
			rough = tchkpxClamp01(rough - scuffs*0.09*lug.lugMask)

			microH := (fineGrain-0.5)*0.022 + (rollStreaks-0.5)*0.010 - scuffs*0.012*opts.Wear
			heights[idx] = tchkpxClamp01(lug.height + microH)
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = tchkpxClamp01(lug.cavity + grimeMask*0.24)
			anisoX[idx] = (rollStreaks - 0.5) * 0.45
			anisoY[idx] = (fineGrain - 0.5) * 0.20
		}
	}
}

// tchkpxSynthesizeAluminum builds bright mirror-brushed silver 5-bar diamond treadplate
// with crisp beveled metallic facets and fine directional rolled sheen.
func tchkpxSynthesizeAluminum(
	opts tchkpxOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []tchkpxRGB,
	roughBuf, cavityBuf []float64,
) {
	n := opts.Size
	invN := 1.0 / float64(n)
	rep := opts.Repeat

	sheetBase := tchkpxRGB{0.73, 0.76, 0.80}
	facetBright := tchkpxRGB{0.89, 0.91, 0.94}
	valleyDim := tchkpxRGB{0.46, 0.49, 0.54}
	oxideDust := tchkpxRGB{0.58, 0.60, 0.62}

	if opts.HasTint {
		sheetBase = tchkpxApplyTint(sheetBase, opts.TintRGB, 0.65)
		facetBright = tchkpxApplyTint(facetBright, opts.TintRGB, 0.45)
		valleyDim = tchkpxApplyTint(valleyDim, opts.TintRGB, 0.60)
	}

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			lug := tchkpxEvalFiveBarLug(u, v, rep, opts.Seed)

			// Fine directional brushed/rolled sheen along sheet rolling axis.
			brushFine := tchkpxPeriodicFBM(u, v, rep*2, rep*48, 3, opts.Seed+311)
			brushMicro := tchkpxPeriodicNoise(u, v, rep*4, rep*96, opts.Seed+347)
			anisoSheen := 0.65*brushFine + 0.35*brushMicro
			macroTone := tchkpxPeriodicFBM(u, v, rep*2, rep*2, 3, opts.Seed+389)

			// Fine aluminum scratches and mild oxide dulling from wear.
			scuff := math.Max(
				tchkpxPeriodicScuff(u, v, rep*8, opts.Seed+419),
				tchkpxPeriodicScuff(v, u, rep*10, opts.Seed+443),
			)
			oxideMask := tchkpxClamp01(opts.Wear * (0.30 + 0.70*tchkpxPeriodicFBM(u, v, rep*3, rep*3, 3, opts.Seed+467)) * (1.0 - lug.crestMask*0.55))

			col := tchkpxLerpRGB(sheetBase, facetBright, tchkpxClamp01(lug.crestMask*0.72+lug.bevelMask*0.48))
			col = tchkpxLerpRGB(col, valleyDim, lug.fillet*0.55)
			col = tchkpxScaleRGB(col, 0.92+0.13*anisoSheen+0.05*(macroTone-0.5))
			col = tchkpxLerpRGB(col, oxideDust, oxideMask*0.45)
			col = tchkpxLerpRGB(col, facetBright, tchkpxClamp01(scuff*(0.15+0.25*opts.Wear)))

			// Mirror-brushed low roughness, slightly higher in valleys and oxidized patches.
			baseRough := 0.21 + 0.08*(1.0-anisoSheen) + 0.05*(1.0-macroTone)
			crestRough := 0.14 + 0.06*(1.0-anisoSheen)
			rough := tchkpxLerp(baseRough, crestRough, lug.crestMask)
			rough = tchkpxLerp(rough, 0.44+0.18*opts.Wear, oxideMask*0.65)
			rough = tchkpxClamp01(rough + lug.fillet*0.14 + scuff*0.09*opts.Wear)

			microH := (anisoSheen-0.5)*0.012 - scuff*0.010*opts.Wear
			heights[idx] = tchkpxClamp01(lug.height + microH)
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = tchkpxClamp01(lug.cavity + oxideMask*0.12)
			anisoX[idx] = (anisoSheen - 0.5) * (0.55 + 0.25*lug.anisoX)
			anisoY[idx] = (brushMicro - 0.5) * (0.25 + 0.25*lug.anisoY)
		}
	}
}

// tchkpxSynthesizeRusted builds weathered industrial catwalk steel checker plate with
// flaky orange-brown rust pooling around lug bases while raised diamond tips remain
// polished bare metal from heavy boot traffic.
func tchkpxSynthesizeRusted(
	opts tchkpxOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []tchkpxRGB,
	roughBuf, cavityBuf []float64,
) {
	n := opts.Size
	invN := 1.0 / float64(n)
	rep := opts.Repeat

	bareSteel := tchkpxRGB{0.58, 0.61, 0.65}
	darkSteel := tchkpxRGB{0.24, 0.25, 0.27}
	rustDeep := tchkpxRGB{0.22, 0.09, 0.05}
	rustMid := tchkpxRGB{0.47, 0.20, 0.08}
	rustBright := tchkpxRGB{0.67, 0.34, 0.11}

	if opts.HasTint {
		bareSteel = tchkpxApplyTint(bareSteel, opts.TintRGB, 0.50)
		darkSteel = tchkpxApplyTint(darkSteel, opts.TintRGB, 0.62)
		rustMid = tchkpxApplyTint(rustMid, opts.TintRGB, 0.35)
	}

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			lug := tchkpxEvalDiamondLug(u, v, rep, opts.Seed)

			// Multi-scale flaky rust noise: FBM patches + cellular flakes for blistered oxide.
			rustPatch := tchkpxPeriodicFBM(u, v, rep*2, rep*2, 4, opts.Seed+509)
			rustFlake := tchkpxPeriodicWorley(u, v, rep*6, rep*6, opts.Seed+541)
			rustGrain := tchkpxPeriodicFBM(u, v, rep*14, rep*14, 3, opts.Seed+577)

			// Rust pools heavily around lug fillets and low deck valleys; scales with wear.
			poolBias := lug.fillet*0.78 + (1.0-lug.lugMask)*0.56 + lug.bevelMask*0.24
			rustPotential := poolBias*(0.52+0.68*opts.Wear) + (rustPatch-0.38)*0.65 + (rustFlake-0.42)*0.32
			// Raised diamond tips resist rust due to heavy boot traffic.
			bootPolish := tchkpxClamp01(lug.crestMask * (0.78 + 0.22*(1.0-opts.Wear)))
			rustMask := tchkpxSmoothstep(0.32, 0.66, rustPotential-bootPolish*0.62)

			// Boot scuffs across bare raised tips.
			scuff := math.Max(
				tchkpxPeriodicScuff(u, v, rep*6, opts.Seed+613),
				tchkpxPeriodicScuff(v, u, rep*7, opts.Seed+641),
			)

			// Steel color underneath.
			steelCol := tchkpxLerpRGB(darkSteel, bareSteel, tchkpxClamp01(bootPolish*0.88+lug.bevelMask*0.30+scuff*0.20))
			steelCol = tchkpxScaleRGB(steelCol, 0.90+0.18*rustGrain)

			// Flaky layered rust color: deep oxide pits -> mid sienna -> bright ochre flake edges.
			flakeEdge := tchkpxSmoothstep(0.35, 0.78, rustFlake)
			rustCol := tchkpxLerpRGB(rustDeep, rustMid, tchkpxClamp01(0.25+0.75*rustGrain))
			rustCol = tchkpxLerpRGB(rustCol, rustBright, flakeEdge*0.68*(0.5+0.5*rustPatch))

			col := tchkpxLerpRGB(steelCol, rustCol, rustMask)

			// Roughness: polished bare tips (low) vs chalky flaky rust (very high).
			steelRough := tchkpxLerp(0.46, 0.22, bootPolish)
			rustRough := 0.76 + 0.17*rustGrain + 0.06*(1.0-flakeEdge)
			rough := tchkpxClamp01(tchkpxLerp(steelRough, rustRough, rustMask) - scuff*0.07*(1.0-rustMask))

			// Blistered rust flakes add bumpy micro-relief in corroded valleys.
			flakeRelief := rustMask * ((rustFlake-0.45)*0.075 + (rustGrain-0.5)*0.045)
			heights[idx] = tchkpxClamp01(lug.height + flakeRelief - scuff*0.010*(1.0-rustMask))
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = tchkpxClamp01(lug.cavity + rustMask*0.22*(1.0-flakeEdge))
			anisoX[idx] = (rustGrain - 0.5) * 0.35
			anisoY[idx] = (rustFlake - 0.5) * 0.35
		}
	}
}

func tchkpxApplyTint(base, tint tchkpxRGB, strength float64) tchkpxRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	// Preserve relative brightness of highlights/valleys while shifting hue & tone toward tint.
	scale := 1.0
	if tintLuma > 0.02 {
		scale = tchkpxClamp(baseLuma/tintLuma, 0.45, 1.85)
	}
	shifted := tchkpxRGB{
		r: tchkpxClamp01(tint.r * (0.55 + 0.45*scale)),
		g: tchkpxClamp01(tint.g * (0.55 + 0.45*scale)),
		b: tchkpxClamp01(tint.b * (0.55 + 0.45*scale)),
	}
	return tchkpxLerpRGB(base, shifted, strength)
}

func tchkpxPeriodicScuff(u, v float64, freq int, seed int64) float64 {
	// Elongated periodic streaks representing boot and tool scuffs.
	n1 := tchkpxPeriodicNoise(u, v, freq, freq*9, seed)
	n2 := tchkpxPeriodicNoise(u, v, freq*2, freq*16, seed+73)
	s := n1*0.6 + n2*0.4
	return tchkpxSmoothstep(0.76, 0.94, s)
}

func tchkpxPeriodicWorley(u, v float64, px, py int, seed int64) float64 {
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

	minD := 1e9
	secondD := 1e9
	for dy := -1; dy <= 1; dy++ {
		cy := tchkpxModInt(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tchkpxModInt(ix+dx, px)
			jx := tchkpxHashFloat(cx, cy, seed+17)
			jy := tchkpxHashFloat(cx, cy, seed+53)
			pxOff := float64(dx) + jx - fx
			pyOff := float64(dy) + jy - fy
			d := math.Sqrt(pxOff*pxOff + pyOff*pyOff)
			if d < minD {
				secondD = minD
				minD = d
			} else if d < secondD {
				secondD = d
			}
		}
	}
	// Edge-accented cellular flake response in [0, 1].
	return tchkpxClamp01(1.0 - (secondD-minD)*1.35)
}

func tchkpxSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func tchkpxPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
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
		total += amp * tchkpxPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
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

func tchkpxPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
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

	ix0 := tchkpxModInt(x0, px)
	iy0 := tchkpxModInt(y0, py)
	ix1 := tchkpxModInt(x0+1, px)
	iy1 := tchkpxModInt(y0+1, py)

	n00 := tchkpxHashFloat(ix0, iy0, seed)
	n10 := tchkpxHashFloat(ix1, iy0, seed)
	n01 := tchkpxHashFloat(ix0, iy1, seed)
	n11 := tchkpxHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tchkpxHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tchkpxModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tchkpxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tchkpxLerpRGB(a, b tchkpxRGB, t float64) tchkpxRGB {
	return tchkpxRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tchkpxScaleRGB(c tchkpxRGB, s float64) tchkpxRGB {
	return tchkpxRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tchkpxSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tchkpxClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tchkpxClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tchkpxClamp01(v float64) float64 {
	return tchkpxClamp(v, 0, 1)
}

func tchkpxToByte(v float64) uint8 {
	c := tchkpxClamp01(v)
	return uint8(math.Round(c * 255.0))
}
