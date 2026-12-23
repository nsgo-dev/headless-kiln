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
	"strings"
)

const (
	tacfmDefaultSize   = 512
	tacfmMinSize       = 16
	tacfmMaxSize       = 4096
	tacfmDefaultRepeat = 4
	tacfmMinRepeat     = 1
	tacfmMaxRepeat     = 32
	tacfmDefaultWear   = 0.2
	tacfmDefaultSeed   = int64(42)
)

var tacfmStyles = []string{"wedge", "pyramid", "eggcrate"}
var tacfmTints = []string{"charcoal", "slate", "cobalt", "crimson", "ochre"}

var TexacousticfoamCommand = &clikit.Command{
	Name:    "texacousticfoam",
	Summary: "Synthesize seamless procedural studio acoustic foam PBR textures (wedge, pyramid, and eggcrate profiles)",
	Define:  tacfmDefine,
}

type tacfmResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tacfmOptions struct {
	Size   int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tacfmMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tacfmRGB struct {
	r, g, b float64
}

type tacfmPalette struct {
	base      tacfmRGB
	ridge     tacfmRGB
	valley    tacfmRGB
	poreDark  tacfmRGB
	dust      tacfmRGB
	oxidized  tacfmRGB
	baseRough float64
}

type tacfmOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tacfmSample struct {
	height    float64 // macro acoustic profile height [0..1]
	crevice   float64 // valley and tile-seam occlusion [0..1]
	ridgeMask float64 // exposed ridge/apex mask for edge wear & light catch [0..1]
	tileSeam  float64 // recessed joint between modular acoustic tiles [0..1]
	tileID    uint64  // periodic tile identifier for subtle batch tint variation
}

func tacfmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		size      int
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&style, "style", "wedge", "acoustic foam profile `style` ("+strings.Join(tacfmStyles, ", ")+")")
	fs.IntVar(&size, "size", tacfmDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tacfmMinSize, tacfmMaxSize))
	fs.IntVar(&repeat, "repeat", tacfmDefaultRepeat, fmt.Sprintf("acoustic module `repeats` per tile (%d..%d)", tacfmMinRepeat, tacfmMaxRepeat))
	fs.StringVar(&tint, "tint", "charcoal", "polyurethane foam color `tint` ("+strings.Join(tacfmTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tacfmDefaultWear, "foam oxidation, valley dust, and ridge scuffing `wear` (0..1)")
	fs.Int64Var(&seed, "seed", tacfmDefaultSeed, "deterministic integer `seed` for open-cell foam pores, speckle, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex acousticfoam takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex acousticfoam requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tacfmIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tacfmStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tacfmIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tacfmTints, ", "), tint)
		}

		if size < tacfmMinSize || size > tacfmMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tacfmMinSize, tacfmMaxSize, size)
		}
		if repeat < tacfmMinRepeat || repeat > tacfmMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tacfmMinRepeat, tacfmMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tacfmOptions{
			Size:   size,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tacfmSynthesize(opts)
		paths := tacfmResolvePaths(outPrefix)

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
			if err := tacfmWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tacfmResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texacousticfoam"},
			OutPrefix:        outPrefix,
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
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tacfmResolvePaths(outPrefix string) tacfmOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tacfmOutputPaths{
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
	return tacfmOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tacfmIsValidStyle(s string) bool {
	for _, v := range tacfmStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tacfmIsValidTint(t string) bool {
	for _, v := range tacfmTints {
		if t == v {
			return true
		}
	}
	return false
}

func tacfmPaletteForTint(tint string) tacfmPalette {
	switch tint {
	case "slate":
		return tacfmPalette{
			base:      tacfmRGB{0.31, 0.34, 0.38},
			ridge:     tacfmRGB{0.39, 0.43, 0.48},
			valley:    tacfmRGB{0.19, 0.21, 0.25},
			poreDark:  tacfmRGB{0.13, 0.15, 0.18},
			dust:      tacfmRGB{0.48, 0.49, 0.50},
			oxidized:  tacfmRGB{0.44, 0.44, 0.41},
			baseRough: 0.84,
		}
	case "cobalt":
		return tacfmPalette{
			base:      tacfmRGB{0.15, 0.24, 0.44},
			ridge:     tacfmRGB{0.21, 0.33, 0.56},
			valley:    tacfmRGB{0.08, 0.13, 0.27},
			poreDark:  tacfmRGB{0.05, 0.08, 0.18},
			dust:      tacfmRGB{0.32, 0.38, 0.48},
			oxidized:  tacfmRGB{0.25, 0.32, 0.44},
			baseRough: 0.83,
		}
	case "crimson":
		return tacfmPalette{
			base:      tacfmRGB{0.42, 0.13, 0.15},
			ridge:     tacfmRGB{0.54, 0.19, 0.21},
			valley:    tacfmRGB{0.24, 0.07, 0.08},
			poreDark:  tacfmRGB{0.16, 0.04, 0.05},
			dust:      tacfmRGB{0.44, 0.34, 0.32},
			oxidized:  tacfmRGB{0.46, 0.26, 0.22},
			baseRough: 0.83,
		}
	case "ochre":
		return tacfmPalette{
			base:      tacfmRGB{0.66, 0.50, 0.21},
			ridge:     tacfmRGB{0.77, 0.61, 0.29},
			valley:    tacfmRGB{0.43, 0.31, 0.11},
			poreDark:  tacfmRGB{0.30, 0.21, 0.07},
			dust:      tacfmRGB{0.58, 0.52, 0.39},
			oxidized:  tacfmRGB{0.58, 0.46, 0.25},
			baseRough: 0.82,
		}
	default: // charcoal
		return tacfmPalette{
			base:      tacfmRGB{0.18, 0.185, 0.195},
			ridge:     tacfmRGB{0.25, 0.26, 0.275},
			valley:    tacfmRGB{0.10, 0.105, 0.115},
			poreDark:  tacfmRGB{0.06, 0.065, 0.075},
			dust:      tacfmRGB{0.34, 0.34, 0.33},
			oxidized:  tacfmRGB{0.29, 0.27, 0.23},
			baseRough: 0.85,
		}
	}
}

func tacfmSynthesize(opts tacfmOptions) tacfmMaps {
	n := opts.Size
	total := n * n
	pal := tacfmPaletteForTint(opts.Tint)
	seedU := uint64(opts.Seed)

	heights := make([]float64, total)
	albedoBuf := make([]tacfmRGB, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	aa := 1.25 / float64(n)
	porePeriod := opts.Repeat * 14
	if porePeriod < 24 {
		porePeriod = 24
	}
	if porePeriod > 128 {
		porePeriod = 128
	}
	microPeriod := porePeriod * 2
	if microPeriod > 192 {
		microPeriod = 192
	}

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) / float64(n)
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) / float64(n)

			var samp tacfmSample
			switch opts.Style {
			case "pyramid":
				samp = tacfmEvalPyramid(u, v, opts.Repeat, aa)
			case "eggcrate":
				samp = tacfmEvalEggcrate(u, v, opts.Repeat)
			default:
				samp = tacfmEvalWedge(u, v, opts.Repeat, aa)
			}

			// Multi-scale open-cell polyurethane foam pore structure.
			cellF1, cellEdge := tacfmPeriodicCellular(u, v, porePeriod, porePeriod, seedU^0x13579bdf)
			porePit := 1.0 - tacfmSmoothstep(0.08, 0.42, cellF1)
			cellWall := tacfmSmoothstep(0.0, 0.16, cellEdge)

			microFBM := tacfmPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat*4, 3, seedU^0x2468ace1)
			fineGrain := tacfmPeriodicNoise(u, v, microPeriod, microPeriod, seedU^0x369cf258)
			sparkle := tacfmSmoothstep(0.84, 0.98, tacfmPeriodicNoise(u, v, microPeriod, microPeriod, seedU^0x7f4a7c15))

			// Subtle per-tile manufacturing batch variation.
			tileTone := (tacfmHash1(samp.tileID, seedU^0x91e10da5) - 0.5) * 0.08

			// Base foam albedo shaded by acoustic relief (valley to ridge) and open-cell pores.
			col := tacfmLerpRGB(pal.valley, pal.base, tacfmSmoothstep(0.05, 0.65, samp.height))
			col = tacfmLerpRGB(col, pal.ridge, samp.ridgeMask*0.58)
			col = tacfmScaleRGB(col, 1.0+tileTone+(microFBM-0.5)*0.10+(fineGrain-0.5)*0.06)

			// Open-cell pore cavities darken interior pits while thin cell walls catch micro-light.
			col = tacfmLerpRGB(col, pal.poreDark, porePit*0.42)
			col = tacfmLerpRGB(col, pal.ridge, sparkle*0.18*(1.0-samp.crevice*0.6))

			// Wear: UV oxidation & scuffing on exposed ridges, fine studio dust in valleys, and micro-pitting.
			wearHeightDelta := 0.0
			wearRoughDelta := 0.0
			if opts.Wear > 0 {
				wearPatch := tacfmPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 3, seedU^0x55aa33cc)
				chipNoise := tacfmPeriodicNoise(u, v, porePeriod, porePeriod, seedU^0x88442211)

				// Exposed ridge scuffing & UV oxidation yellowing/fading.
				ridgeWear := opts.Wear * samp.ridgeMask * (0.35 + 0.65*wearPatch)
				col = tacfmLerpRGB(col, pal.oxidized, tacfmClamp01(ridgeWear*0.65))

				// Dust settling in recessed troughs and tile seams.
				valleyDust := opts.Wear * tacfmClamp01(samp.crevice*0.75+samp.tileSeam*0.5) * (0.4 + 0.6*wearPatch)
				col = tacfmLerpRGB(col, pal.dust, tacfmClamp01(valleyDust*0.42))

				// Subtle crumbling / pore erosion along worn ridges.
				crumble := tacfmSmoothstep(0.72-0.18*opts.Wear, 0.95, chipNoise) * samp.ridgeMask * opts.Wear
				wearHeightDelta = -crumble*0.045 + (wearPatch-0.5)*0.014*opts.Wear
				wearRoughDelta = opts.Wear*(0.06+0.05*wearPatch) + crumble*0.06
			}

			// Recessed modular tile seam darkening.
			if samp.tileSeam > 0 {
				col = tacfmScaleRGB(col, 1.0-samp.tileSeam*0.32)
			}

			// Combine macro acoustic profile with open-cell micro-relief.
			poreHeight := -porePit*0.032 + (1.0-cellWall)*0.012 + (microFBM-0.5)*0.018 + (fineGrain-0.5)*0.010
			finalHeight := tacfmClamp01(samp.height + poreHeight + wearHeightDelta)

			// Acoustic polyurethane foam is very matte, with slightly lower roughness on cell-wall glints
			// and slightly higher roughness inside deep pores and dusty troughs.
			finalRough := pal.baseRough +
				porePit*0.07 +
				samp.crevice*0.04 +
				(fineGrain-0.5)*0.05 -
				sparkle*0.08 -
				samp.ridgeMask*0.02 +
				wearRoughDelta

			idx := y*n + x
			heights[idx] = finalHeight
			albedoBuf[idx] = col
			roughBuf[idx] = tacfmClamp01(finalRough)
			creviceBuf[idx] = tacfmClamp01(samp.crevice*0.85 + porePit*0.20 + samp.tileSeam*0.35)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	aoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	heightImg := image.NewNRGBA(image.Rect(0, 0, n, n))

	normalStrength := 3.4
	switch opts.Style {
	case "pyramid":
		normalStrength = 4.0
	case "eggcrate":
		normalStrength = 3.0
	}
	gradScale := normalStrength * (float64(n) / 512.0)
	if gradScale < 1.0 {
		gradScale = 1.0
	}

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			// Periodic 3x3 Sobel finite differences for strictly seamless tangent-space normals.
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
				R: tacfmToByte(nx*0.5 + 0.5),
				G: tacfmToByte(ny*0.5 + 0.5),
				B: tacfmToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			microDip := tacfmClamp01((localMean - hC) * 3.0)
			ao := tacfmClamp01(1.0 - creviceBuf[idx]*0.64 - microDip*0.22)
			aoByte := tacfmToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tacfmToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := roughBuf[idx]
			rByte := tacfmToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tacfmClamp01(c.r)
			gC := tacfmClamp01(c.g)
			bC := tacfmClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tacfmToByte(rC),
				G: tacfmToByte(gC),
				B: tacfmToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return tacfmMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: tacfmSeamlessEdgeDiff(albedoImg),
	}
}

// tacfmEvalWedge evaluates a recording-studio alternating parquet checkerboard of
// horizontal and vertical wedge-ribbed acoustic tiles. Each repeat unit contains a 2x2
// sub-grid of alternating tiles so tiling is strictly seamless for every integer repeat.
func tacfmEvalWedge(u, v float64, repeat int, aa float64) tacfmSample {
	grid := float64(repeat * 2)
	gx := u * grid
	gy := v * grid
	ix := tacfmMod(int(math.Floor(gx)), repeat*2)
	iy := tacfmMod(int(math.Floor(gy)), repeat*2)
	fx := tacfmFrac(gx)
	fy := tacfmFrac(gy)

	// Alternate rib orientation across adjacent tiles like studio wall installations.
	horizontal := (ix+iy)%2 == 0
	across := fy
	along := fx
	if !horizontal {
		across = fx
		along = fy
	}

	// Perimeter tile joint bevel between adjacent modular acoustic panels.
	edgeDist := math.Min(math.Min(fx, 1.0-fx), math.Min(fy, 1.0-fy))
	borderFlat := 0.05
	bevelWidth := math.Max(0.045, aa*grid*0.85)
	tileMask := tacfmSmoothstep(borderFlat, borderFlat+bevelWidth, edgeDist)
	tileSeam := 1.0 - tileMask

	// 4 wedge ribs per modular tile with slightly rounded cut crests and deep V-valleys.
	const ribsPerTile = 4.0
	ribPhase := tacfmFrac(across * ribsPerTile)
	// Triangular profile: 0 in the valley, 1 at the crest.
	tri := 1.0 - math.Abs(ribPhase*2.0-1.0)
	// Slight rounding at the very top of the knife-cut foam crest and bottom of the valley.
	rounded := tri
	if rounded > 0.86 {
		t := (rounded - 0.86) / 0.14
		rounded = 0.86 + 0.14*(1.0-(1.0-t)*(1.0-t)*0.55)
	}
	// Slight taper near the ends of the ribs where the tile meets its neighbor.
	endTaper := tacfmSmoothstep(0.0, 0.06, math.Min(along, 1.0-along))
	ribHeight := 0.14 + 0.78*rounded*(0.88+0.12*endTaper)
	height := tacfmLerp(0.06, ribHeight, tileMask)

	valley := 1.0 - tacfmSmoothstep(0.0, 0.42, tri)
	crevice := tacfmClamp01(valley*0.85 + tileSeam*0.90)
	ridgeMask := tacfmSmoothstep(0.68, 0.98, tri) * tileMask

	return tacfmSample{
		height:    height,
		crevice:   crevice,
		ridgeMask: ridgeMask,
		tileSeam:  tileSeam,
		tileID:    uint64(iy*(repeat*2)+ix) + 11,
	}
}

// tacfmEvalPyramid evaluates anechoic-chamber four-sided pyramid-tip acoustic tiles
// separated by recessed orthogonal valley channels.
func tacfmEvalPyramid(u, v float64, repeat int, aa float64) tacfmSample {
	grid := float64(repeat)
	gx := u * grid
	gy := v * grid
	ix := tacfmMod(int(math.Floor(gx)), repeat)
	iy := tacfmMod(int(math.Floor(gy)), repeat)
	fx := tacfmFrac(gx)
	fy := tacfmFrac(gy)

	dx := math.Abs(fx-0.5) * 2.0
	dy := math.Abs(fy-0.5) * 2.0
	cheb := math.Max(dx, dy)

	// Orthogonal backing channel around each square pyramid base.
	channelStart := 0.90
	baseFrac := tacfmClamp01(1.0 - cheb/channelStart)

	// Slight bevel at the apex tip so normals remain smooth and physically plausible.
	apexRound := 1.0 - tacfmSmoothstep(0.88, 1.0, baseFrac)*0.04
	pyrHeight := 0.10 + 0.84*baseFrac*apexRound

	// Subtle recessed seam line at the exact channel bottom.
	edgeDist := 1.0 - cheb
	seamHalf := math.Max(0.04, aa*grid*0.6)
	tileSeam := 1.0 - tacfmSmoothstep(0.0, seamHalf, edgeDist)

	// Diagonal hip ridges where |dx - dy| is small catch extra grazing light and wear.
	diagProximity := 1.0 - tacfmSmoothstep(0.0, 0.12, math.Abs(dx-dy))
	apexMask := tacfmSmoothstep(0.70, 0.98, baseFrac)
	ridgeMask := tacfmClamp01(math.Max(apexMask, diagProximity*baseFrac*0.72))

	valley := 1.0 - tacfmSmoothstep(0.0, 0.36, baseFrac)
	crevice := tacfmClamp01(valley*0.92 + tileSeam*0.65)

	return tacfmSample{
		height:    tacfmClamp01(pyrHeight),
		crevice:   crevice,
		ridgeMask: ridgeMask,
		tileSeam:  tileSeam,
		tileID:    uint64(iy*repeat+ix) + 97,
	}
}

// tacfmEvalEggcrate evaluates convoluted industrial egg-crate acoustic foam with
// smoothly sculpted alternating dome peaks and concave cup dimples.
func tacfmEvalEggcrate(u, v float64, repeat int) tacfmSample {
	grid := float64(repeat)
	angU := u * grid * 2.0 * math.Pi
	angV := v * grid * 2.0 * math.Pi

	// Checkerboard sinusoidal dome-and-cup surface: strictly periodic for any integer repeat.
	wave := 0.5 + 0.5*math.Cos(angU)*math.Cos(angV)
	// Subtle harmonic sculpting: broader, plumper domes and deep rounded dimples.
	shaped := math.Pow(tacfmClamp01(wave), 0.88)
	saddle := 0.04 * (0.5 + 0.5*math.Cos(2.0*angU)) * (0.5 + 0.5*math.Cos(2.0*angV))
	height := tacfmClamp01(0.14 + 0.78*shaped + saddle)

	crevice := tacfmClamp01(math.Pow(1.0-wave, 1.6) * 0.88)
	ridgeMask := tacfmSmoothstep(0.62, 0.96, wave)

	ix := tacfmMod(int(math.Floor(u*grid)), repeat)
	iy := tacfmMod(int(math.Floor(v*grid)), repeat)

	return tacfmSample{
		height:    height,
		crevice:   crevice,
		ridgeMask: ridgeMask,
		tileSeam:  0,
		tileID:    uint64(iy*repeat+ix) + 211,
	}
}

// tacfmPeriodicCellular computes periodic 2D Worley/cellular distance (F1, F2-F1) on a
// [0,1)^2 torus with integer periods (px, py) to synthesize open-cell polyurethane pores.
func tacfmPeriodicCellular(u, v float64, px, py int, seed uint64) (float64, float64) {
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

	f1 := 10.0
	f2 := 10.0
	for dy := -1; dy <= 1; dy++ {
		cy := tacfmMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tacfmMod(ix+dx, px)
			jx := tacfmHash2(uint64(cx), uint64(cy), seed^0x517cc1b7)
			jy := tacfmHash2(uint64(cx), uint64(cy), seed^0x9e3779b9)
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2 - f1
}

func tacfmPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tacfmPeriodicNoise(u, v, px<<i, py<<i, seed^uint64(i*0x51a7+17))
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tacfmPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := tacfmMod(int(math.Floor(x)), px)
	y0 := tacfmMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tacfmHash2(uint64(x0), uint64(y0), seed)
	n10 := tacfmHash2(uint64(x1), uint64(y0), seed)
	n01 := tacfmHash2(uint64(x0), uint64(y1), seed)
	n11 := tacfmHash2(uint64(x1), uint64(y1), seed)

	nx0 := tacfmLerp(n00, n10, sx)
	nx1 := tacfmLerp(n01, n11, sx)
	return tacfmLerp(nx0, nx1, sy)
}

func tacfmHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tacfmHash2(x, y, seed uint64) float64 {
	return tacfmHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tacfmSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += tacfmRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tacfmRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tacfmRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tacfmWritePNG(path string, img image.Image) error {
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

func tacfmMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tacfmFrac(x float64) float64 {
	return x - math.Floor(x)
}

func tacfmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tacfmLerpRGB(a, b tacfmRGB, t float64) tacfmRGB {
	return tacfmRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tacfmScaleRGB(c tacfmRGB, s float64) tacfmRGB {
	return tacfmRGB{
		r: c.r * s,
		g: c.g * s,
		b: c.b * s,
	}
}

func tacfmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tacfmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tacfmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tacfmToByte(v float64) uint8 {
	v = tacfmClamp01(v)
	return uint8(math.Round(v * 255.0))
}
