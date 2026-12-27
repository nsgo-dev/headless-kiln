package texh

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
	"slices"
	"strings"
)

const (
	txhcDefaultPreset = "armor"
	txhcDefaultSize   = 512
	txhcMinSize       = 16
	txhcMaxSize       = 4096
	txhcDefaultCells  = 8
	txhcMinCells      = 2
	txhcMaxCells      = 64
	txhcDefaultBevel  = 0.14
	txhcMinBevel      = 0.01
	txhcMaxBevel      = 0.45
	txhcDefaultDepth  = 0.75
	txhcMinDepth      = 0.0
	txhcMaxDepth      = 1.0
	txhcDefaultSeed   = int64(42)

	txhcSqrt3     = 1.7320508075688772
	txhcHalfSqrt3 = 0.8660254037844386
)

var txhcPresets = []string{
	"armor",
	"beeswax",
	"vent",
	"cyber",
	"aerospace",
	"tile",
}

var TexhoneycombCommand = &clikit.Command{
	Name:    "texhoneycomb",
	Summary: "Synthesize seamless procedural hexagonal honeycomb PBR textures: sci-fi armor, beeswax, vent grille, cyber conduits, aerospace foil, ceramic hex tile, carbon-fiber panel, aluminum honeycomb, plated armor, expanded-metal grating, grille and hex mesh armor; kiln gen tex hexgrid draws hexagon outlines",
	Define:  txhcDefine,
	Out:     clikit.OutMaps,
}

type txhcOptions struct {
	Preset string
	Width  int
	Height int
	Cells  int
	Bevel  float64
	Depth  float64
	Seed   int64
}

type txhcOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	Metallic  string
	Height    string
	AO        string
}

type txhcMaps struct {
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.Gray
	Metallic  *image.Gray
	Height    *image.Gray
	AO        *image.Gray
}

type txhcReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	Metallic         string  `json:"metallic"`
	Height           string  `json:"height"`
	AO               string  `json:"ao"`
	Preset           string  `json:"preset"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Cells            int     `json:"cells"`
	Rows             int     `json:"rows"`
	Bevel            float64 `json:"bevel"`
	Depth            float64 `json:"depth"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanMetallic     float64 `json:"meanMetallic"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type txhcResult struct {
	clikit.Result
	txhcReport
}

type txhcRGB struct {
	r, g, b float64
}

type txhcHexSample struct {
	cellX      int
	cellY      int
	localX     float64
	localY     float64
	hexDist    float64 // 0 at center, 1 at hex boundary
	edgeDist   float64 // 0 at hex boundary, 1 at center
	radialDist float64 // Euclidean distance * 2 from cell center
}

// txhcVariants are the generators merged into gen tex honeycomb.
var txhcVariants = []clikit.Variant{tcrbhVariant, thxmsVariant}

func txhcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		cells   int
		bevel   float64
		depth   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", clikit.MapsUsage("albedo", "normal", "roughness", "metallic", "height", "ao")+"; no metallic.png with "+strings.Join(slices.Concat(tcrbhStyles, thxmsStyles), ", ")+" (required)")
	fs.StringVar(&preset, "style", txhcDefaultPreset, "honeycomb material `style` ("+strings.Join(txhcPresets, ", ")+")")
	size := clikit.SizeVar(fs, txhcDefaultSize, txhcMinSize, txhcMaxSize)
	fs.IntVar(&cells, "cells", txhcDefaultCells, fmt.Sprintf("hexagonal cell `columns` per tile (%d..%d)", txhcMinCells, txhcMaxCells))
	fs.Float64Var(&bevel, "bevel", txhcDefaultBevel, fmt.Sprintf("cell wall `bevel` thickness (%g..%g)", txhcMinBevel, txhcMaxBevel))
	fs.Float64Var(&depth, "depth", txhcDefaultDepth, fmt.Sprintf("cell cavity relief `depth` (%g..%g)", txhcMinDepth, txhcMaxDepth))
	fs.Int64Var(&seed, "seed", txhcDefaultSeed, "deterministic integer `seed` for cell and micro-surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", txhcVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex honeycomb takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen tex honeycomb requires -o <folder or albedo.png>")
		}
		normPreset, err := txhcParsePreset(preset)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(txhcPresets, txhcVariants...), ", "), preset)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := txhcCheckIntRange("cells", cells, txhcMinCells, txhcMaxCells); err != nil {
			return err
		}
		if err := txhcCheckFloatRange("bevel", bevel, txhcMinBevel, txhcMaxBevel); err != nil {
			return err
		}
		if err := txhcCheckFloatRange("depth", depth, txhcMinDepth, txhcMaxDepth); err != nil {
			return err
		}

		opts := txhcOptions{
			Preset: normPreset,
			Width:  size.W,
			Height: size.H,
			Cells:  cells,
			Bevel:  bevel,
			Depth:  depth,
			Seed:   seed,
		}
		paths := txhcResolveOutputPaths(outPath)
		report, err := txhcGenerateFiles(paths, opts)
		if err != nil {
			return err
		}

		doc := txhcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texhoneycomb"},
			txhcReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, cells=%dx%d, bevel=%.2f, depth=%.2f, seed=%d, luma=%.4f, rough=%.4f, metal=%.4f, seam=%.4f)\n",
				report.Output, report.Resolution[0], report.Resolution[1], report.Preset,
				report.Cells, report.Rows, report.Bevel, report.Depth, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanMetallic, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txhcParsePreset(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	for _, p := range txhcPresets {
		if v == p {
			return p, nil
		}
	}
	return "", fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(txhcPresets, ", "))
}

func txhcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txhcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txhcResolveOutputPaths(outPath string) txhcOutputPaths {
	return txhcOutputPaths{
		Albedo:    clikit.MapPath(outPath, "albedo"),
		Normal:    clikit.MapPath(outPath, "normal"),
		Roughness: clikit.MapPath(outPath, "roughness"),
		Metallic:  clikit.MapPath(outPath, "metallic"),
		Height:    clikit.MapPath(outPath, "height"),
		AO:        clikit.MapPath(outPath, "ao"),
	}
}

// txhcPeriodicRows returns the nearest even row count >= 2 so pointy-top
// hexagons remain near-regular and wrap seamlessly across the tile's Y seam.
func txhcPeriodicRows(cells int) int {
	pairs := int(math.Round(float64(cells) / txhcSqrt3))
	if pairs < 1 {
		pairs = 1
	}
	return pairs * 2
}

func txhcGenerateFiles(paths txhcOutputPaths, opts txhcOptions) (txhcReport, error) {
	maps, report := txhcSynthesize(opts)
	report.Output = paths.Albedo
	report.Albedo = paths.Albedo
	report.Normal = paths.Normal
	report.Roughness = paths.Roughness
	report.Metallic = paths.Metallic
	report.Height = paths.Height
	report.AO = paths.AO

	if err := txhcWritePNG(paths.Albedo, maps.Albedo); err != nil {
		return txhcReport{}, err
	}
	if err := txhcWritePNG(paths.Normal, maps.Normal); err != nil {
		return txhcReport{}, err
	}
	if err := txhcWritePNG(paths.Roughness, maps.Roughness); err != nil {
		return txhcReport{}, err
	}
	if err := txhcWritePNG(paths.Metallic, maps.Metallic); err != nil {
		return txhcReport{}, err
	}
	if err := txhcWritePNG(paths.Height, maps.Height); err != nil {
		return txhcReport{}, err
	}
	if err := txhcWritePNG(paths.AO, maps.AO); err != nil {
		return txhcReport{}, err
	}
	return report, nil
}

func txhcWritePNG(path string, img image.Image) error {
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

func txhcSynthesize(opts txhcOptions) (txhcMaps, txhcReport) {
	w, h := opts.Width, opts.Height
	nx := opts.Cells
	ny := txhcPeriodicRows(nx)
	wg := float64(nx)
	hg := float64(ny) * txhcHalfSqrt3

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	metalImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))

	heights := make([]float64, w*h)
	aoBias := make([]float64, w*h)

	var sumLuma, sumRough, sumMetal float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		py := v * hg
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			px := u * wg

			// Optional organic periodic warp for beeswax so walls look hand-built yet remain tileable.
			samplePX, samplePY := px, py
			if opts.Preset == "beeswax" {
				warpFreqX := nx * 2
				warpFreqY := ny * 2
				wx := (txhcPeriodicFBM(u, v, warpFreqX, warpFreqY, 2, opts.Seed+101) - 0.5) * 0.065
				wy := (txhcPeriodicFBM(u, v, warpFreqX, warpFreqY, 2, opts.Seed+211) - 0.5) * 0.065
				samplePX = txhcWrapFloat(px+wx, wg)
				samplePY = txhcWrapFloat(py+wy, hg)
			}

			hs := txhcEvalHex(samplePX, samplePY, nx, ny)
			col, hVal, roughVal, metalVal, cavityAO := txhcShadePixel(opts, u, v, hs, nx, ny)

			idx := y*w + x
			heights[idx] = hVal
			aoBias[idx] = cavityAO

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: txhcToByte(col.r),
				G: txhcToByte(col.g),
				B: txhcToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: txhcToByte(roughVal)})
			metalImg.SetGray(x, y, color.Gray{Y: txhcToByte(metalVal)})
			heightImg.SetGray(x, y, color.Gray{Y: txhcToByte(hVal)})

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += roughVal
			sumMetal += metalVal
		}
	}

	// Derive seamless tangent-space normal map and cavity AO from the periodic heightfield.
	// Each axis spans one tile, so the slope along it scales with that side.
	normalStrengthX := txhcNormalStrength(opts.Preset, w, opts.Cells)
	normalStrengthY := txhcNormalStrength(opts.Preset, h, opts.Cells)
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// 3x3 Sobel filter with periodic wrapping.
			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[y*w+x]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := (hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)
			dy := (hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)

			nxv := -dx * normalStrengthX
			nyv := dy * normalStrengthY // OpenGL +Y up
			nzv := 1.0
			invLen := 1.0 / math.Sqrt(nxv*nxv+nyv*nyv+nzv*nzv)
			nxv *= invLen
			nyv *= invLen
			nzv *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: txhcToByte(nxv*0.5 + 0.5),
				G: txhcToByte(nyv*0.5 + 0.5),
				B: txhcToByte(nzv*0.5 + 0.5),
				A: 255,
			})

			// Local height-difference AO combined with analytical cell-crevice occlusion.
			avgNbr := (hTL + hT + hTR + hL + hR + hBL + hB + hBR) / 8.0
			localOcc := txhcClamp((avgNbr-hC)*2.8, 0, 0.45)
			aoVal := txhcClamp(aoBias[y*w+x]*(1.0-localOcc), 0.05, 1.0)
			aoImg.SetGray(x, y, color.Gray{Y: txhcToByte(aoVal)})
		}
	}

	totalPx := float64(w * h)
	report := txhcReport{
		Preset:           opts.Preset,
		Resolution:       [2]int{w, h},
		Cells:            nx,
		Rows:             ny,
		Bevel:            opts.Bevel,
		Depth:            opts.Depth,
		Seed:             opts.Seed,
		MeanLuminance:    sumLuma / totalPx,
		MeanRoughness:    sumRough / totalPx,
		MeanMetallic:     sumMetal / totalPx,
		SeamlessEdgeDiff: txhcSeamlessEdgeDiff(albedoImg),
	}
	if w == h {
		report.Size = w
	}

	return txhcMaps{
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Metallic:  metalImg,
		Height:    heightImg,
		AO:        aoImg,
	}, report
}

func txhcNormalStrength(preset string, size, cells int) float64 {
	// Keep tangent-space slopes consistent across output resolutions and cell counts.
	base := float64(size) / float64(cells*48)
	if base < 0.75 {
		base = 0.75
	}
	if base > 4.0 {
		base = 4.0
	}
	switch preset {
	case "vent", "aerospace":
		return base * 1.45
	case "beeswax":
		return base * 1.2
	case "cyber":
		return base * 1.3
	case "tile":
		return base * 1.15
	default: // armor
		return base * 1.25
	}
}

// txhcEvalHex finds the nearest center in a periodic pointy-top hexagonal lattice
// of nx columns by ny (even) rows and returns wrapped cell indices and exact hex distances.
func txhcEvalHex(px, py float64, nx, ny int) txhcHexSample {
	j0 := int(math.Floor(py/txhcHalfSqrt3 + 0.5))

	bestDist2 := math.MaxFloat64
	var bestI, bestJ int
	var bestLX, bestLY float64

	for dj := -1; dj <= 1; dj++ {
		j := j0 + dj
		jWrap := txhcMod(j, ny)
		cy := float64(j) * txhcHalfSqrt3
		xOff := 0.5 * float64(jWrap&1)
		i0 := int(math.Floor(px - xOff + 0.5))
		for di := -1; di <= 1; di++ {
			i := i0 + di
			cx := float64(i) + xOff
			lx := px - cx
			ly := py - cy
			d2 := lx*lx + ly*ly
			if d2 < bestDist2 {
				bestDist2 = d2
				bestI = i
				bestJ = j
				bestLX = lx
				bestLY = ly
			}
		}
	}

	ax := math.Abs(bestLX)
	ay := math.Abs(bestLY)
	// Exact pointy-top regular hexagon distance: 0 at center, 1 on all six edges.
	hexDist := math.Max(ax, 0.5*ax+txhcHalfSqrt3*ay) * 2.0
	if hexDist > 1.0 {
		hexDist = 1.0
	}
	radialDist := math.Sqrt(bestLX*bestLX+bestLY*bestLY) * 2.0

	return txhcHexSample{
		cellX:      txhcMod(bestI, nx),
		cellY:      txhcMod(bestJ, ny),
		localX:     bestLX,
		localY:     bestLY,
		hexDist:    hexDist,
		edgeDist:   1.0 - hexDist,
		radialDist: radialDist,
	}
}

func txhcShadePixel(opts txhcOptions, u, v float64, hs txhcHexSample, nx, ny int) (txhcRGB, float64, float64, float64, float64) {
	cellHash1 := txhcHash2D(hs.cellX, hs.cellY, opts.Seed+17)
	cellHash2 := txhcHash2D(hs.cellX, hs.cellY, opts.Seed+53)
	cellHash3 := txhcHash2D(hs.cellX, hs.cellY, opts.Seed+97)

	bevel := opts.Bevel
	depth := opts.Depth

	switch opts.Preset {
	case "beeswax":
		return txhcShadeBeeswax(u, v, hs, nx, ny, bevel, depth, opts.Seed, cellHash1, cellHash2)
	case "vent":
		return txhcShadeVent(u, v, hs, nx, ny, bevel, depth, opts.Seed, cellHash1)
	case "cyber":
		return txhcShadeCyber(u, v, hs, nx, ny, bevel, depth, opts.Seed, cellHash1, cellHash2, cellHash3)
	case "aerospace":
		return txhcShadeAerospace(u, v, hs, nx, ny, bevel, depth, opts.Seed, cellHash1, cellHash2)
	case "tile":
		return txhcShadeTile(u, v, hs, nx, ny, bevel, depth, opts.Seed, cellHash1, cellHash2)
	default:
		return txhcShadeArmor(u, v, hs, nx, ny, bevel, depth, opts.Seed, cellHash1, cellHash2)
	}
}

func txhcShadeArmor(u, v float64, hs txhcHexSample, nx, ny int, bevel, depth float64, seed int64, h1, h2 float64) (txhcRGB, float64, float64, float64, float64) {
	// Raised beveled hexagonal carbon/kevlar pads separated by recessed seam grooves.
	grooveW := bevel * 0.42
	rampEnd := bevel * 1.45
	padMask := txhcSmoothstep(grooveW, rampEnd, hs.edgeDist)

	// Subtle pillowed dome across each hex pad.
	dome := math.Pow(txhcClamp(1.0-hs.radialDist*0.52, 0, 1), 1.6) * 0.08

	// Periodic diagonal micro-twill weave on the pad surface.
	weaveFreq := float64(nx * 6)
	twillA := math.Sin(2*math.Pi*(u*weaveFreq+v*weaveFreq))*0.5 + 0.5
	twillB := math.Sin(2*math.Pi*(u*weaveFreq-v*weaveFreq))*0.5 + 0.5
	weave := (twillA*0.6 + twillB*0.4)
	microGrain := txhcPeriodicFBM(u, v, nx*4, ny*4, 3, seed+307)

	height := (1.0 - depth*0.72) + padMask*(depth*0.72+dome) + padMask*(weave-0.5)*0.032 + (microGrain-0.5)*0.015
	height = txhcClamp(height, 0, 1)

	// Tactical matte-black charcoal with subtle per-cell and twill highlight variation.
	padBase := txhcRGB{0.105, 0.118, 0.138}
	padHi := txhcRGB{0.165, 0.184, 0.212}
	grooveCol := txhcRGB{0.042, 0.048, 0.058}
	cellTint := (h1 - 0.5) * 0.025
	padCol := txhcLerpRGB(padBase, padHi, weave*0.55+microGrain*0.25+h2*0.2)
	padCol = txhcRGB{
		txhcClamp(padCol.r+cellTint, 0, 1),
		txhcClamp(padCol.g+cellTint, 0, 1),
		txhcClamp(padCol.b+cellTint*1.1, 0, 1),
	}
	// Subtle specular rim highlight along the bevel shoulder.
	bevelRim := txhcBell(hs.edgeDist, rampEnd*0.88, bevel*0.35)
	albedo := txhcLerpRGB(grooveCol, padCol, padMask)
	albedo = txhcLerpRGB(albedo, txhcRGB{0.23, 0.255, 0.295}, bevelRim*0.28)

	rough := txhcLerp(0.74, 0.45+0.10*(1.0-weave), padMask) - bevelRim*0.09
	rough = txhcClamp(rough+(microGrain-0.5)*0.06, 0.18, 0.92)

	metal := txhcLerp(0.05, 0.18, padMask) + bevelRim*0.08
	ao := txhcLerp(1.0-0.58*depth, 1.0, padMask)

	return albedo, height, rough, txhcClamp(metal, 0, 1), txhcClamp(ao, 0.15, 1.0)
}

func txhcShadeBeeswax(u, v float64, hs txhcHexSample, nx, ny int, bevel, depth float64, seed int64, h1, h2 float64) (txhcRGB, float64, float64, float64, float64) {
	// Thick rounded waxy hexagonal walls surrounding concave amber honey cells.
	wallWidth := txhcClamp(bevel*1.35, 0.06, 0.52)
	// cavityMask = 0 on the wax ridge, 1 deep inside the cell cavity.
	cavityMask := txhcSmoothstep(wallWidth*0.45, wallWidth*1.45, hs.edgeDist)

	// Rounded wax crest profile.
	crest := math.Sqrt(txhcClamp(1.0-math.Pow(hs.edgeDist/math.Max(wallWidth*1.45, 0.01), 2.0), 0, 1))
	waxNoise := txhcPeriodicFBM(u, v, nx*3, ny*3, 3, seed+409)

	// Per-cell honey fill level and curved liquid meniscus (higher near walls due to surface tension).
	fillLevel := 0.35 + 0.38*h1
	meniscus := math.Pow(txhcClamp(hs.hexDist/(1.0-wallWidth*0.6+1e-4), 0, 1), 2.2) * 0.14
	honeyHeight := (1.0 - depth*0.85) + depth*(fillLevel*0.42+meniscus)
	waxHeight := 0.80 + 0.18*crest + (waxNoise-0.5)*0.045

	height := txhcLerp(waxHeight, honeyHeight, cavityMask)
	height = txhcClamp(height, 0, 1)

	// Golden-ochre beeswax walls and translucent warm amber honey interior.
	waxLight := txhcRGB{0.93, 0.80, 0.42}
	waxMid := txhcRGB{0.84, 0.67, 0.27}
	waxCol := txhcLerpRGB(waxMid, waxLight, crest*0.55+waxNoise*0.35+h2*0.1)

	honeyDeep := txhcRGB{0.58, 0.25, 0.03}
	honeyBright := txhcRGB{0.86, 0.49, 0.08}
	// Deeper amber toward cell center, warmer golden highlight near meniscus rim.
	honeyCol := txhcLerpRGB(honeyDeep, honeyBright, txhcClamp(0.25+0.45*h1+meniscus*2.4, 0, 1))

	albedo := txhcLerpRGB(waxCol, honeyCol, cavityMask)

	// Waxy satin walls vs glossy liquid honey meniscus.
	rough := txhcLerp(0.46+(waxNoise-0.5)*0.10, 0.11+0.05*(1.0-h1), cavityMask)
	rough = txhcClamp(rough, 0.06, 0.78)
	metal := 0.0
	ao := txhcLerp(1.0, 0.42+0.32*fillLevel, cavityMask*depth)

	return albedo, height, rough, metal, txhcClamp(ao, 0.18, 1.0)
}

func txhcShadeVent(u, v float64, hs txhcHexSample, nx, ny int, bevel, depth float64, seed int64, h1 float64) (txhcRGB, float64, float64, float64, float64) {
	// Industrial perforated gunmetal steel hexagonal intake grille.
	rimWidth := txhcClamp(bevel*1.25, 0.05, 0.48)
	holeMask := txhcSmoothstep(rimWidth*0.72, rimWidth*1.28, hs.edgeDist)
	metalMask := 1.0 - holeMask

	// Horizontal brushed-metal micro-streaks (periodic).
	brush := txhcPeriodicFBM(u, v, nx*2, ny*16, 2, seed+521)
	grit := txhcPeriodicFBM(u, v, nx*5, ny*5, 2, seed+613)

	// Crisp bevel chamfer around each perforation.
	chamfer := txhcBell(hs.edgeDist, rimWidth, rimWidth*0.32)

	holeFloor := 1.0 - depth*0.92
	webHeight := 0.94 + (brush-0.5)*0.018
	height := txhcLerp(webHeight, holeFloor, holeMask)
	height = txhcClamp(height, 0, 1)

	steelDark := txhcRGB{0.27, 0.30, 0.34}
	steelLight := txhcRGB{0.40, 0.44, 0.49}
	steelCol := txhcLerpRGB(steelDark, steelLight, brush*0.65+grit*0.25+0.1*h1)
	// Brighter machined chamfer highlight.
	steelCol = txhcLerpRGB(steelCol, txhcRGB{0.58, 0.62, 0.68}, chamfer*0.45)

	// Deep shadowed intake cavity with faint interior depth gradient.
	holeCol := txhcLerpRGB(txhcRGB{0.08, 0.09, 0.11}, txhcRGB{0.025, 0.03, 0.038}, txhcClamp(hs.edgeDist*1.3, 0, 1))
	albedo := txhcLerpRGB(steelCol, holeCol, holeMask)

	rough := txhcLerp(0.32+(brush-0.5)*0.10-chamfer*0.08, 0.92, holeMask)
	rough = txhcClamp(rough, 0.16, 0.96)
	metal := metalMask * (0.88 - 0.06*grit)
	ao := txhcLerp(1.0, 1.0-0.86*depth, holeMask)

	return albedo, height, rough, txhcClamp(metal, 0, 1), txhcClamp(ao, 0.08, 1.0)
}

func txhcShadeCyber(u, v float64, hs txhcHexSample, nx, ny int, bevel, depth float64, seed int64, h1, h2, h3 float64) (txhcRGB, float64, float64, float64, float64) {
	// Dark obsidian hex armor plates with glowing cyan/orange energy conduits tracing cell borders.
	conduitW := bevel * 0.48
	plateStart := bevel * 1.35
	plateMask := txhcSmoothstep(conduitW, plateStart, hs.edgeDist)
	conduitCore := 1.0 - txhcSmoothstep(0.0, conduitW*1.15, hs.edgeDist)
	conduitGlow := 1.0 - txhcSmoothstep(0.0, plateStart*1.15, hs.edgeDist)

	micro := txhcPeriodicFBM(u, v, nx*4, ny*4, 3, seed+733)
	// Subtle concentric inner hex etch line inside each armor plate.
	innerEtch := txhcBell(hs.hexDist, 0.56, 0.035) * plateMask

	trenchH := 1.0 - depth*0.72 + conduitCore*0.08
	plateH := 0.92 - innerEtch*0.09 + (micro-0.5)*0.015
	height := txhcLerp(trenchH, plateH, plateMask)
	height = txhcClamp(height, 0, 1)

	// Obsidian dark alloy plates.
	plateBase := txhcRGB{0.065, 0.080, 0.112}
	plateHi := txhcRGB{0.115, 0.142, 0.190}
	plateCol := txhcLerpRGB(plateBase, plateHi, micro*0.5+h1*0.35)
	plateCol = txhcLerpRGB(plateCol, txhcRGB{0.035, 0.045, 0.065}, innerEtch*0.65)

	// Electric cyan primary conduits with occasional warm orange energy accent cells.
	cyanCore := txhcRGB{0.14, 0.94, 1.00}
	cyanHalo := txhcRGB{0.03, 0.36, 0.52}
	orangeCore := txhcRGB{1.00, 0.52, 0.10}
	orangeHalo := txhcRGB{0.55, 0.18, 0.02}

	useOrange := h3 > 0.78
	coreCol, haloCol := cyanCore, cyanHalo
	if useOrange {
		coreCol, haloCol = orangeCore, orangeHalo
	}
	pulse := 0.72 + 0.28*h2
	energyCol := txhcLerpRGB(haloCol, coreCol, conduitCore)
	energyCol = txhcRGB{
		txhcClamp(energyCol.r*pulse, 0, 1),
		txhcClamp(energyCol.g*pulse, 0, 1),
		txhcClamp(energyCol.b*pulse, 0, 1),
	}

	albedo := txhcLerpRGB(plateCol, energyCol, txhcClamp(conduitGlow*0.85+conduitCore*0.35, 0, 1))
	rough := txhcLerp(0.11, 0.28+(micro-0.5)*0.08+innerEtch*0.18, plateMask)
	rough = txhcClamp(rough, 0.06, 0.70)
	metal := txhcLerp(0.06, 0.72-0.12*innerEtch, plateMask)
	ao := txhcLerp(0.75, 1.0-0.25*innerEtch, plateMask)

	return albedo, height, rough, txhcClamp(metal, 0, 1), txhcClamp(ao, 0.25, 1.0)
}

func txhcShadeAerospace(u, v float64, hs txhcHexSample, nx, ny int, bevel, depth float64, seed int64, h1, h2 float64) (txhcRGB, float64, float64, float64, float64) {
	// Lightweight metallic gold/aluminum thermal foil honeycomb core panel.
	foilWall := txhcClamp(bevel*0.85, 0.035, 0.35)
	cellMask := txhcSmoothstep(foilWall*0.55, foilWall*1.35, hs.edgeDist)
	wallMask := 1.0 - cellMask

	// Periodic crinkle / thermal foil micro-facets.
	crinkle := txhcPeriodicFBM(u, v, nx*5, ny*5, 3, seed+857)
	fineFoil := txhcPeriodicFBM(u, v, nx*10, ny*10, 2, seed+919)

	wallH := 0.96 + (crinkle-0.5)*0.035
	// Tapered interior honeycomb core cavity.
	cellH := (1.0 - depth*0.88) + depth*(1.0-txhcClamp(hs.edgeDist, 0, 1))*0.18 + (crinkle-0.5)*0.05
	height := txhcLerp(wallH, cellH, cellMask)
	height = txhcClamp(height, 0, 1)

	// Kapton gold & brushed aluminum thermal foil palette.
	goldRim := txhcRGB{0.93, 0.78, 0.39}
	goldWall := txhcRGB{0.82, 0.64, 0.25}
	aluTint := txhcRGB{0.80, 0.82, 0.85}
	rimCol := txhcLerpRGB(goldWall, goldRim, 0.45+0.4*crinkle+0.15*fineFoil)
	// Subtle silver-aluminum foil glint on some facets.
	rimCol = txhcLerpRGB(rimCol, aluTint, txhcSmoothstep(0.68, 0.92, crinkle)*0.22)

	coreDeep := txhcRGB{0.46, 0.34, 0.11}
	coreBounce := txhcRGB{0.70, 0.53, 0.19}
	coreCol := txhcLerpRGB(coreDeep, coreBounce, txhcClamp(0.25+0.45*h1+0.3*crinkle, 0, 1))

	albedo := txhcLerpRGB(rimCol, coreCol, cellMask)
	rough := txhcLerp(0.20+0.10*fineFoil, 0.36+0.12*(1.0-h2), cellMask)
	rough = txhcClamp(rough, 0.12, 0.65)
	metal := 0.92 - 0.04*fineFoil + 0.03*wallMask
	ao := txhcLerp(1.0, 1.0-0.68*depth, cellMask)

	return albedo, height, rough, txhcClamp(metal, 0, 1), txhcClamp(ao, 0.16, 1.0)
}

func txhcShadeTile(u, v float64, hs txhcHexSample, nx, ny int, bevel, depth float64, seed int64, h1, h2 float64) (txhcRGB, float64, float64, float64, float64) {
	// Clean ceramic white/slate architectural hex mosaic tiles with recessed matte grout.
	groutW := bevel * 0.55
	glazeEnd := bevel * 1.40
	tileMask := txhcSmoothstep(groutW, glazeEnd, hs.edgeDist)

	groutGrain := txhcPeriodicFBM(u, v, nx*8, ny*8, 3, seed+1031)
	glazeSubtle := txhcPeriodicFBM(u, v, nx*3, ny*3, 2, seed+1109)

	// Flat glazed tile with softly rounded ceramic edge bevel.
	groutH := (1.0 - depth*0.76) + (groutGrain-0.5)*0.045
	tileH := 0.93 + (glazeSubtle-0.5)*0.012
	height := txhcLerp(groutH, tileH, tileMask)
	height = txhcClamp(height, 0, 1)

	// Mostly crisp architectural off-white with ~18% cool slate accent tiles.
	var tileCol txhcRGB
	if h1 > 0.82 {
		slateA := txhcRGB{0.58, 0.62, 0.67}
		slateB := txhcRGB{0.68, 0.72, 0.77}
		tileCol = txhcLerpRGB(slateA, slateB, h2*0.7+glazeSubtle*0.3)
	} else {
		whiteA := txhcRGB{0.89, 0.90, 0.92}
		whiteB := txhcRGB{0.96, 0.96, 0.97}
		tileCol = txhcLerpRGB(whiteA, whiteB, h2*0.65+glazeSubtle*0.35)
	}

	groutBase := txhcRGB{0.44, 0.46, 0.49}
	groutLight := txhcRGB{0.54, 0.56, 0.59}
	groutCol := txhcLerpRGB(groutBase, groutLight, groutGrain)

	albedo := txhcLerpRGB(groutCol, tileCol, tileMask)
	rough := txhcLerp(0.84+(groutGrain-0.5)*0.10, 0.17+(glazeSubtle-0.5)*0.06, tileMask)
	rough = txhcClamp(rough, 0.10, 0.96)
	metal := 0.0
	ao := txhcLerp(1.0-0.48*depth, 1.0, tileMask)

	return albedo, height, rough, metal, txhcClamp(ao, 0.25, 1.0)
}

func txhcSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var lrSum, tbSum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		lrSum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		tbSum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	return 0.5 * (lrSum/float64(h) + tbSum/float64(w))
}

// txhcPeriodicFBM evaluates deterministic, strictly tileable 2D value FBM on [0,1)^2.
func txhcPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	var sum, norm float64
	amp := 1.0
	px, py := periodX, periodY
	for o := 0; o < octaves; o++ {
		sum += amp * txhcPeriodicValueNoise(u, v, px, py, seed+int64(o)*7919)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	return sum / norm
}

func txhcPeriodicValueNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := txhcMod(ix, periodX)
	x1 := txhcMod(ix+1, periodX)
	y0 := txhcMod(iy, periodY)
	y1 := txhcMod(iy+1, periodY)

	v00 := txhcHash2D(x0, y0, seed)
	v10 := txhcHash2D(x1, y0, seed)
	v01 := txhcHash2D(x0, y1, seed)
	v11 := txhcHash2D(x1, y1, seed)

	nx0 := txhcLerp(v00, v10, sx)
	nx1 := txhcLerp(v01, v11, sx)
	return txhcLerp(nx0, nx1, sy)
}

func txhcHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func txhcMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func txhcWrapFloat(v, period float64) float64 {
	r := math.Mod(v, period)
	if r < 0 {
		r += period
	}
	return r
}

func txhcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txhcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txhcLerpRGB(a, b txhcRGB, t float64) txhcRGB {
	t = txhcClamp(t, 0, 1)
	return txhcRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func txhcSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := txhcClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func txhcBell(x, center, width float64) float64 {
	if width <= 0 {
		return 0
	}
	d := math.Abs(x-center) / width
	if d >= 1 {
		return 0
	}
	t := 1.0 - d
	return t * t * (3.0 - 2.0*t)
}

func txhcToByte(v float64) uint8 {
	v = txhcClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}
