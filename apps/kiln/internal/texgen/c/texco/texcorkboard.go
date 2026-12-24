package texco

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
	tcrkbDefaultSize   = 512
	tcrkbMinSize       = 16
	tcrkbMaxSize       = 4096
	tcrkbDefaultRepeat = 4
	tcrkbMinRepeat     = 1
	tcrkbMaxRepeat     = 32
	tcrkbDefaultWear   = 0.25
	tcrkbDefaultSeed   = int64(42)
)

var tcrkbStyles = []string{"bulletin", "tiles", "bark"}
var tcrkbTints = []string{"natural", "honey", "smoked", "bleach", "espresso"}

var TexcorkboardCommand = &clikit.Command{
	Name:    "texcorkboard",
	Summary: "Synthesize seamless procedural corkboard, cork flooring tiles, and raw cork bark PBR textures (albedo, normal, roughness, ao, height)",
	Define:  tcrkbDefine,
}

type tcrkbResult struct {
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrkbOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrkbMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tcrkbRGB struct {
	r, g, b float64
}

type tcrkbPalette struct {
	light   tcrkbRGB
	mid     tcrkbRGB
	dark    tcrkbRGB
	pore    tcrkbRGB
	scuff   tcrkbRGB
	seam    tcrkbRGB
	fissure tcrkbRGB
}

type tcrkbVoronoiSample struct {
	f1       float64
	f2       float64
	edgeDist float64
	cellTone float64
	cellHash float64
	dx       float64
	dy       float64
}

type tcrkbOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func tcrkbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&style, "style", "bulletin", "cork surface `style` ("+strings.Join(tcrkbStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcrkbDefaultSize, tcrkbMinSize, tcrkbMaxSize)
	fs.IntVar(&repeat, "repeat", tcrkbDefaultRepeat, fmt.Sprintf("tile or granule pattern `repeats` per tile (%d..%d)", tcrkbMinRepeat, tcrkbMaxRepeat))
	fs.StringVar(&tint, "tint", "natural", "cork color `tint` ("+strings.Join(tcrkbTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tcrkbDefaultWear, "surface aging, pinholes, and patina `wear` (0..1)")
	fs.Int64Var(&seed, "seed", tcrkbDefaultSeed, "deterministic integer `seed` for cork granules, pores, and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex corkboard takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex corkboard requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tcrkbIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcrkbStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tcrkbIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tcrkbTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcrkbMinRepeat || repeat > tcrkbMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrkbMinRepeat, tcrkbMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tcrkbOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tcrkbSynthesize(opts)
		paths := tcrkbResolvePaths(outPrefix)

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
			if err := tcrkbWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcrkbResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcorkboard"},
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

func tcrkbResolvePaths(outPrefix string) tcrkbOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcrkbOutputPaths{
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
	return tcrkbOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcrkbIsValidStyle(s string) bool {
	for _, v := range tcrkbStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tcrkbIsValidTint(t string) bool {
	for _, v := range tcrkbTints {
		if t == v {
			return true
		}
	}
	return false
}

func tcrkbPaletteForTint(tint string) tcrkbPalette {
	switch tint {
	case "honey":
		return tcrkbPalette{
			light:   tcrkbRGB{0.84, 0.64, 0.37},
			mid:     tcrkbRGB{0.71, 0.49, 0.25},
			dark:    tcrkbRGB{0.50, 0.31, 0.14},
			pore:    tcrkbRGB{0.23, 0.13, 0.06},
			scuff:   tcrkbRGB{0.89, 0.74, 0.50},
			seam:    tcrkbRGB{0.22, 0.13, 0.06},
			fissure: tcrkbRGB{0.16, 0.09, 0.04},
		}
	case "smoked":
		return tcrkbPalette{
			light:   tcrkbRGB{0.52, 0.38, 0.25},
			mid:     tcrkbRGB{0.39, 0.27, 0.17},
			dark:    tcrkbRGB{0.26, 0.17, 0.10},
			pore:    tcrkbRGB{0.12, 0.075, 0.045},
			scuff:   tcrkbRGB{0.62, 0.49, 0.36},
			seam:    tcrkbRGB{0.11, 0.07, 0.04},
			fissure: tcrkbRGB{0.08, 0.05, 0.03},
		}
	case "bleach":
		return tcrkbPalette{
			light:   tcrkbRGB{0.87, 0.81, 0.71},
			mid:     tcrkbRGB{0.77, 0.69, 0.57},
			dark:    tcrkbRGB{0.60, 0.51, 0.39},
			pore:    tcrkbRGB{0.35, 0.28, 0.20},
			scuff:   tcrkbRGB{0.93, 0.89, 0.82},
			seam:    tcrkbRGB{0.34, 0.28, 0.21},
			fissure: tcrkbRGB{0.24, 0.19, 0.14},
		}
	case "espresso":
		return tcrkbPalette{
			light:   tcrkbRGB{0.34, 0.23, 0.15},
			mid:     tcrkbRGB{0.24, 0.15, 0.095},
			dark:    tcrkbRGB{0.15, 0.09, 0.055},
			pore:    tcrkbRGB{0.07, 0.04, 0.025},
			scuff:   tcrkbRGB{0.46, 0.34, 0.24},
			seam:    tcrkbRGB{0.06, 0.035, 0.02},
			fissure: tcrkbRGB{0.045, 0.025, 0.015},
		}
	default: // natural
		return tcrkbPalette{
			light:   tcrkbRGB{0.78, 0.61, 0.41},
			mid:     tcrkbRGB{0.65, 0.47, 0.29},
			dark:    tcrkbRGB{0.46, 0.31, 0.18},
			pore:    tcrkbRGB{0.21, 0.13, 0.07},
			scuff:   tcrkbRGB{0.84, 0.71, 0.54},
			seam:    tcrkbRGB{0.19, 0.12, 0.065},
			fissure: tcrkbRGB{0.14, 0.08, 0.04},
		}
	}
}

func tcrkbSynthesize(opts tcrkbOptions) tcrkbMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tcrkbRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	pal := tcrkbPaletteForTint(opts.Tint)

	switch opts.Style {
	case "tiles":
		tcrkbSynthesizeTiles(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	case "bark":
		tcrkbSynthesizeBark(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		tcrkbSynthesizeBulletin(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.8
	switch opts.Style {
	case "tiles":
		normalStrength = 2.4
	case "bark":
		normalStrength = 4.2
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

			// Periodic Sobel finite differences for strictly seamless normal map.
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
				R: tcrkbToByte(nx*0.5 + 0.5),
				G: tcrkbToByte(ny*0.5 + 0.5),
				B: tcrkbToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tcrkbClamp01((localMean - hC) * 2.6)
			ao := tcrkbClamp01(1.0 - cavityBuf[idx]*0.66 - crevice*0.26)
			aoByte := tcrkbToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += ao

			hByte := tcrkbToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tcrkbClamp01(roughBuf[idx])
			rByte := tcrkbToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tcrkbClamp01(c.r)
			gC := tcrkbClamp01(c.g)
			bC := tcrkbClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrkbToByte(rC),
				G: tcrkbToByte(gC),
				B: tcrkbToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tcrkbSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tcrkbMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tcrkbSynthesizeBulletin generates classic pressed-granule cork pinboard with
// multi-scale Voronoi cork chips, resinous pore crevices, lenticel pockets, and pushpin holes.
func tcrkbSynthesizeBulletin(
	opts tcrkbOptions,
	pal tcrkbPalette,
	heights []float64,
	albedoBuf []tcrkbRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	seedU := uint64(opts.Seed)

	coarseCells := opts.Repeat * 3
	medCells := opts.Repeat * 7
	fineCells := opts.Repeat * 12
	pinCells := opts.Repeat * 3
	if pinCells < 4 {
		pinCells = 4
	}
	warpPeriod := opts.Repeat * 3

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			// Periodic domain warp makes Voronoi cork chips irregular and organic.
			wx := (tcrkbPeriodicFBM(u, v, warpPeriod, 2, seedU^0x11a3) - 0.5) * (0.045 / float64(opts.Repeat))
			wy := (tcrkbPeriodicFBM(u, v, warpPeriod, 2, seedU^0x22b5) - 0.5) * (0.045 / float64(opts.Repeat))
			uw := tcrkbWrap01(u + wx)
			vw := tcrkbWrap01(v + wy)

			vCoarse := tcrkbVoronoi(uw, vw, coarseCells, 0.86, seedU^0x33c7)
			vMed := tcrkbVoronoi(uw, vw, medCells, 0.88, seedU^0x44d9)
			vFine := tcrkbVoronoi(u, v, fineCells, 0.90, seedU^0x55eb)

			// Inter-granule plateaus and resinous pore crevices.
			coarsePlateau := tcrkbSmoothstep(0.02, 0.19, vCoarse.edgeDist)
			medPlateau := tcrkbSmoothstep(0.02, 0.17, vMed.edgeDist)
			finePlateau := tcrkbSmoothstep(0.02, 0.16, vFine.edgeDist)

			// Spongy cellular micro-grain and dark lenticel pockets.
			microGrain := tcrkbPeriodicFBM(u, v, opts.Repeat*12, 3, seedU^0x66fd)
			lenticelField := tcrkbPeriodicFBM(u, v, opts.Repeat*8, 2, seedU^0x7713)
			lenticel := 1.0 - tcrkbSmoothstep(0.24, 0.36, lenticelField)

			// Scattered pushpin craters driven by wear.
			pinDepth, pinRim := tcrkbPinholes(u, v, pinCells, opts.Wear, seedU^0x8829)

			// Subtle large-scale sun fade / tacking wear blotches.
			fadeField := tcrkbPeriodicFBM(u, v, opts.Repeat*2, 3, seedU^0x993b)
			scuffMask := tcrkbSmoothstep(0.58, 0.84, fadeField) * opts.Wear * 0.45

			// Combine multi-scale granule elevation.
			granuleHeight := 0.52*coarsePlateau*(0.82+0.18*vCoarse.cellHash) +
				0.28*medPlateau*(0.85+0.15*vMed.cellHash) +
				0.12*finePlateau +
				0.08*microGrain
			height := 0.20 + 0.72*granuleHeight - 0.24*lenticel - 0.42*pinDepth + 0.06*pinRim
			height = tcrkbClamp01(height)

			// Per-granule warm tone variation blended across scales.
			toneMix := tcrkbClamp01(0.56*vCoarse.cellTone + 0.30*vMed.cellTone + 0.14*vFine.cellTone)
			var chipCol tcrkbRGB
			if toneMix < 0.5 {
				chipCol = tcrkbLerpRGB(pal.dark, pal.mid, toneMix*2.0)
			} else {
				chipCol = tcrkbLerpRGB(pal.mid, pal.light, (toneMix-0.5)*2.0)
			}
			// Subtle micro-speckle within each cork granule.
			chipCol = tcrkbScaleRGB(chipCol, 0.90+0.20*microGrain)

			// Darken inter-granule resinous pores and lenticel pockets.
			creviceMask := tcrkbClamp01((1.0-coarsePlateau)*0.68 + (1.0-medPlateau)*0.34 + lenticel*0.72)
			col := tcrkbLerpRGB(chipCol, pal.pore, creviceMask*0.76)

			// Wear: pushpin hole dark interior + slightly paler torn rim + surface scuffing.
			if scuffMask > 0 {
				col = tcrkbLerpRGB(col, pal.scuff, scuffMask*0.35)
			}
			if pinRim > 0 {
				col = tcrkbLerpRGB(col, pal.light, pinRim*0.30)
			}
			if pinDepth > 0 {
				col = tcrkbLerpRGB(col, pal.fissure, tcrkbClamp01(pinDepth*1.25))
			}

			// Warm matte roughness: 0.76..0.95.
			rough := 0.80 + 0.08*(1.0-coarsePlateau) + 0.06*lenticel + 0.05*(microGrain-0.5) + 0.05*opts.Wear*scuffMask + 0.10*pinDepth
			rough = tcrkbClamp01(rough)

			cavity := tcrkbClamp01(creviceMask*0.65 + pinDepth*0.95)

			heights[idx] = height
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tcrkbSynthesizeTiles generates modern architectural beveled square cork floor/wall
// tiles with tile-to-tile tonal variation, recessed bevel seams, and satin waxed finish.
func tcrkbSynthesizeTiles(
	opts tcrkbOptions,
	pal tcrkbPalette,
	heights []float64,
	albedoBuf []tcrkbRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	seedU := uint64(opts.Seed)
	tiles := opts.Repeat
	tilesF := float64(tiles)

	bevelWidth := 0.048
	seamWidth := 0.011

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v*tilesF + 0.5
		iy := ((int(math.Floor(gy)) % tiles) + tiles) % tiles
		fy := gy - math.Floor(gy)

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			gx := u*tilesF + 0.5
			ix := ((int(math.Floor(gx)) % tiles) + tiles) % tiles
			fx := gx - math.Floor(gx)
			idx := y*w + x

			// Distance from nearest tile border in [0, 0.5].
			edgeX := math.Min(fx, 1.0-fx)
			edgeY := math.Min(fy, 1.0-fy)
			edgeDist := math.Min(edgeX, edgeY)

			// Recessed V-bevel profile: flat face -> chamfered bevel -> deep narrow joint.
			seamMask := 1.0 - tcrkbSmoothstep(seamWidth*0.6, seamWidth*1.4, edgeDist)
			bevelRamp := tcrkbSmoothstep(seamWidth, bevelWidth, edgeDist)
			chamferZone := (1.0 - bevelRamp) * (1.0 - seamMask)

			// Per-tile deterministic properties (wrapped mod tiles so tile grid is strictly periodic).
			tileHash := tcrkbHash2(uint64(ix), uint64(iy), seedU^0xa117)
			tileTone := tcrkbHash2(uint64(ix), uint64(iy), seedU^0xb229)
			tileElev := (tcrkbHash2(uint64(ix), uint64(iy), seedU^0xc33b) - 0.5) * 0.045
			tileOffU := tcrkbHash2(uint64(ix), uint64(iy), seedU^0xd44d)
			tileOffV := tcrkbHash2(uint64(ix), uint64(iy), seedU^0xe55f)
			rotate90 := tileHash > 0.5

			// Local tile-space periodic coordinates for fine pressed cork speckles inside each tile.
			lu, lv := fx, fy
			if rotate90 {
				lu, lv = fy, 1.0-fx
			}
			su := tcrkbWrap01(lu + tileOffU)
			sv := tcrkbWrap01(lv + tileOffV)

			vGran := tcrkbVoronoi(su, sv, 7, 0.85, seedU^0x1f2e)
			vFine := tcrkbVoronoi(su, sv, 15, 0.88, seedU^0x2e3d)
			microGrain := tcrkbPeriodicFBM(su, sv, 12, 3, seedU^0x3d4c)

			granPlateau := tcrkbSmoothstep(0.02, 0.16, vGran.edgeDist)
			finePlateau := tcrkbSmoothstep(0.02, 0.15, vFine.edgeDist)
			poreMask := tcrkbClamp01((1.0-granPlateau)*0.48 + (1.0-finePlateau)*0.24)

			// Global periodic foot-traffic wear across tile surface and bevels.
			wearNoise := tcrkbPeriodicFBM(u, v, opts.Repeat*3, 3, seedU^0x4c5b)
			edgeAbrasion := chamferZone * tcrkbSmoothstep(0.35, 0.78, wearNoise) * opts.Wear
			faceScuff := bevelRamp * tcrkbSmoothstep(0.56, 0.86, wearNoise) * opts.Wear * 0.55

			// Height: smooth planar tile with fine cork micro-relief and recessed bevel seam.
			faceHeight := 0.82 + tileElev + 0.07*granPlateau + 0.04*microGrain - 0.05*poreMask
			bevelHeight := 0.14 + (faceHeight-0.14)*bevelRamp
			height := bevelHeight - 0.10*seamMask - 0.03*edgeAbrasion
			height = tcrkbClamp01(height)

			// Tile-to-tile tonal variation + subtle granule mottling.
			batchTone := tcrkbClamp01(0.22 + 0.56*tileTone + 0.24*(vGran.cellTone-0.5) + 0.10*(vFine.cellTone-0.5))
			var tileCol tcrkbRGB
			if batchTone < 0.5 {
				tileCol = tcrkbLerpRGB(pal.dark, pal.mid, batchTone*2.0)
			} else {
				tileCol = tcrkbLerpRGB(pal.mid, pal.light, (batchTone-0.5)*2.0)
			}
			tileCol = tcrkbScaleRGB(tileCol, 0.94+0.12*microGrain)
			col := tcrkbLerpRGB(tileCol, pal.pore, poreMask*0.50)

			// Bevel edge darkening + worn chamfer raw cork reveal + dark grout joint.
			col = tcrkbLerpRGB(col, pal.dark, chamferZone*0.26)
			if edgeAbrasion > 0 {
				col = tcrkbLerpRGB(col, pal.scuff, edgeAbrasion*0.58)
			}
			if faceScuff > 0 {
				col = tcrkbLerpRGB(col, pal.scuff, faceScuff*0.24)
			}
			col = tcrkbLerpRGB(col, pal.seam, seamMask*0.88)

			// Satin waxed cork finish on faces (0.35..0.52), rougher in seams & worn scuffs.
			waxRough := 0.36 + 0.06*(1.0-tileHash) + 0.09*poreMask + 0.04*(microGrain-0.5)
			rough := tcrkbLerp(0.84, waxRough, bevelRamp)
			rough += 0.22*edgeAbrasion + 0.18*faceScuff + 0.06*seamMask
			rough = tcrkbClamp01(rough)

			cavity := tcrkbClamp01(seamMask*0.92 + chamferZone*0.38 + poreMask*0.28)

			heights[idx] = height
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tcrkbSynthesizeBark generates raw organic Mediterranean cork-oak acoustic slab with
// coarse dark fissures, layered golden-brown spongy flakes, lenticel bands, and deep crevice AO.
func tcrkbSynthesizeBark(
	opts tcrkbOptions,
	pal tcrkbPalette,
	heights []float64,
	albedoBuf []tcrkbRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	seedU := uint64(opts.Seed)

	uFreq := opts.Repeat * 2
	vFreq := opts.Repeat
	if vFreq < 1 {
		vFreq = 1
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			// Domain-warped coordinates for organic undulating bark grain.
			warpU := (tcrkbPeriodicFBMAniso(u, v, uFreq, vFreq, 3, seedU^0x51a1) - 0.5) * (0.14 / float64(opts.Repeat))
			warpV := (tcrkbPeriodicFBMAniso(u, v, uFreq, vFreq, 3, seedU^0x62b3) - 0.5) * (0.09 / float64(opts.Repeat))
			uw := tcrkbWrap01(u + warpU)
			vw := tcrkbWrap01(v + warpV)

			// Primary longitudinal bark ridges and deep irregular fissures.
			ridgePrimary := tcrkbPeriodicRidgedFBMAniso(uw, vw, uFreq*2, vFreq, 4, seedU^0x73c5)
			ridgeSecondary := tcrkbPeriodicRidgedFBMAniso(uw, vw, uFreq*4, vFreq*2, 3, seedU^0x84d7)

			// Layered spongy bark flakes (anisotropic Voronoi: narrower across U, taller along V).
			flake := tcrkbVoronoiAniso(uw, vw, uFreq*3, vFreq*2, 0.85, seedU^0x95e9)
			flakePlateau := tcrkbSmoothstep(0.03, 0.24, flake.edgeDist)

			// Horizontal lenticel pore bands characteristic of raw Quercus suber bark.
			lenticelBand := tcrkbPeriodicFBMAniso(uw, vw, uFreq*2, vFreq*12, 2, seedU^0xa6fb)
			lenticel := 1.0 - tcrkbSmoothstep(0.24, 0.38, lenticelBand)

			// Fine fibrous spongy cellular texture.
			fiber := tcrkbPeriodicFBM(u, v, opts.Repeat*14, 3, seedU^0xb70d)

			// Combine into deep-relief bark heightfield.
			fissureThreshold := 0.34 + 0.14*opts.Wear
			fissureMask := 1.0 - tcrkbSmoothstep(fissureThreshold*0.55, fissureThreshold*1.25, ridgePrimary)
			subFissure := (1.0 - tcrkbSmoothstep(0.18, 0.42, ridgeSecondary)) * 0.55

			ridgeHeight := 0.58*ridgePrimary + 0.22*ridgeSecondary + 0.14*flakePlateau + 0.06*fiber
			height := 0.14 + 0.80*ridgeHeight - 0.34*fissureMask - 0.16*subFissure - 0.10*lenticel
			height = tcrkbClamp01(height)

			// Organic bark albedo: golden-brown spongy flakes on ridges, dark umber in fissures.
			flakeTone := tcrkbClamp01(0.55*flake.cellTone + 0.30*ridgePrimary + 0.15*fiber)
			var barkCol tcrkbRGB
			if flakeTone < 0.5 {
				barkCol = tcrkbLerpRGB(pal.dark, pal.mid, flakeTone*2.0)
			} else {
				barkCol = tcrkbLerpRGB(pal.mid, pal.light, (flakeTone-0.5)*2.0)
			}
			barkCol = tcrkbScaleRGB(barkCol, 0.88+0.24*fiber)

			// Weathered sun-dried pale crest highlights driven by wear.
			crestMask := tcrkbSmoothstep(0.68, 0.92, height) * (0.25 + 0.55*opts.Wear)
			col := tcrkbLerpRGB(barkCol, pal.scuff, crestMask*0.42)

			// Darken lenticels and deep coarse bark fissures.
			col = tcrkbLerpRGB(col, pal.pore, lenticel*0.58)
			deepCrevice := tcrkbClamp01(fissureMask*0.92 + subFissure*0.45 + (1.0-flakePlateau)*0.25)
			col = tcrkbLerpRGB(col, pal.fissure, deepCrevice*0.86)

			// Raw fibrous matte roughness (0.74..0.97).
			rough := 0.78 + 0.12*deepCrevice + 0.06*lenticel + 0.06*(fiber-0.5) + 0.04*opts.Wear
			rough = tcrkbClamp01(rough)

			cavity := tcrkbClamp01(fissureMask*0.95 + subFissure*0.45 + lenticel*0.35)

			heights[idx] = height
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tcrkbPinholes computes periodic scattered pushpin holes (depth and raised rim) in [0, 1).
func tcrkbPinholes(u, v float64, cells int, wear float64, seed uint64) (depth, rim float64) {
	if wear <= 0.001 || cells < 1 {
		return 0, 0
	}
	cellsF := float64(cells)
	gx := u * cellsF
	gy := v * cellsF
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	// Fraction of cells with a pinhole scales with wear.
	prob := 0.08 + 0.42*wear

	for dy := -1; dy <= 1; dy++ {
		ny := ((iy+dy)%cells + cells) % cells
		for dx := -1; dx <= 1; dx++ {
			nx := ((ix+dx)%cells + cells) % cells
			hActive := tcrkbHash2(uint64(nx), uint64(ny), seed^0x1357)
			if hActive > prob {
				continue
			}
			px := float64(dx) + 0.18 + 0.64*tcrkbHash2(uint64(nx), uint64(ny), seed^0x2468)
			py := float64(dy) + 0.18 + 0.64*tcrkbHash2(uint64(nx), uint64(ny), seed^0x3579)
			ddx := px - fx
			ddy := py - fy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)

			radius := 0.055 + 0.045*tcrkbHash2(uint64(nx), uint64(ny), seed^0x468a)
			if dist < radius*2.1 {
				d := 1.0 - tcrkbSmoothstep(radius*0.35, radius, dist)
				r := tcrkbSmoothstep(radius*0.8, radius*1.25, dist) * (1.0 - tcrkbSmoothstep(radius*1.25, radius*2.0, dist))
				if d > depth {
					depth = d
				}
				if r > rim {
					rim = r
				}
			}
		}
	}
	return depth, rim
}

// tcrkbVoronoi evaluates a periodic isotropic Voronoi cellular field on [0, 1)^2.
func tcrkbVoronoi(u, v float64, cells int, jitter float64, seed uint64) tcrkbVoronoiSample {
	return tcrkbVoronoiAniso(u, v, cells, cells, jitter, seed)
}

// tcrkbVoronoiAniso evaluates a periodic anisotropic Voronoi cellular field on [0, 1)^2.
func tcrkbVoronoiAniso(u, v float64, cellsX, cellsY int, jitter float64, seed uint64) tcrkbVoronoiSample {
	if cellsX < 1 {
		cellsX = 1
	}
	if cellsY < 1 {
		cellsY = 1
	}
	gx := u * float64(cellsX)
	gy := v * float64(cellsY)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestNX, bestNY int
	var bestDX, bestDY float64

	for dy := -1; dy <= 1; dy++ {
		ny := ((iy+dy)%cellsY + cellsY) % cellsY
		for dx := -1; dx <= 1; dx++ {
			nx := ((ix+dx)%cellsX + cellsX) % cellsX
			rx := 0.5 + (tcrkbHash2(uint64(nx), uint64(ny), seed^0x9e37)-0.5)*jitter
			ry := 0.5 + (tcrkbHash2(uint64(nx), uint64(ny), seed^0x85eb)-0.5)*jitter
			px := float64(dx) + rx - fx
			py := float64(dy) + ry - fy
			dist := math.Sqrt(px*px + py*py)
			if dist < f1 {
				f2 = f1
				f1 = dist
				bestNX = nx
				bestNY = ny
				bestDX = px
				bestDY = py
			} else if dist < f2 {
				f2 = dist
			}
		}
	}

	return tcrkbVoronoiSample{
		f1:       f1,
		f2:       f2,
		edgeDist: f2 - f1,
		cellTone: tcrkbHash2(uint64(bestNX), uint64(bestNY), seed^0xc2b2),
		cellHash: tcrkbHash2(uint64(bestNX), uint64(bestNY), seed^0x27d4),
		dx:       bestDX,
		dy:       bestDY,
	}
}

func tcrkbPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	return tcrkbPeriodicFBMAniso(u, v, basePeriod, basePeriod, octaves, seed)
}

func tcrkbPeriodicFBMAniso(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	amp := 0.5
	var sum, norm float64
	px, py := periodX, periodY
	for o := 0; o < octaves; o++ {
		sum += amp * tcrkbPeriodicNoiseAniso(u, v, px, py, seed+uint64(o)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcrkbPeriodicRidgedFBMAniso(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	amp := 0.5
	var sum, norm float64
	px, py := periodX, periodY
	for o := 0; o < octaves; o++ {
		n := tcrkbPeriodicNoiseAniso(u, v, px, py, seed+uint64(o)*0x7f4a7c15)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += amp * ridge
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcrkbPeriodicNoiseAniso(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	x0 := ((ix % periodX) + periodX) % periodX
	x1 := (x0 + 1) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	y1 := (y0 + 1) % periodY

	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := tcrkbHash2(uint64(x0), uint64(y0), seed)
	n10 := tcrkbHash2(uint64(x1), uint64(y0), seed)
	n01 := tcrkbHash2(uint64(x0), uint64(y1), seed)
	n11 := tcrkbHash2(uint64(x1), uint64(y1), seed)

	nx0 := tcrkbLerp(n00, n10, sx)
	nx1 := tcrkbLerp(n01, n11, sx)
	return tcrkbLerp(nx0, nx1, sy)
}

func tcrkbHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tcrkbHash2(x, y, seed uint64) float64 {
	return tcrkbHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tcrkbSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += tcrkbRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tcrkbRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tcrkbRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tcrkbWritePNG(path string, img image.Image) error {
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

func tcrkbWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	if v >= 1.0 {
		v = 0
	}
	return v
}

func tcrkbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrkbLerpRGB(a, b tcrkbRGB, t float64) tcrkbRGB {
	return tcrkbRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrkbScaleRGB(c tcrkbRGB, s float64) tcrkbRGB {
	return tcrkbRGB{
		r: c.r * s,
		g: c.g * s,
		b: c.b * s,
	}
}

func tcrkbSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrkbClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcrkbClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrkbToByte(v float64) uint8 {
	v = tcrkbClamp01(v)
	return uint8(math.Round(v * 255.0))
}
