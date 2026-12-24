package texd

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

var TexdiamondCommand = &clikit.Command{
	Name:    "texdiamond",
	Summary: "Synthesize seamless procedural industrial diamond-plate steel tread, checker-plate flooring, rusted deck, painted safety tread, and rubber mat PBR textures",
	Define:  txdmDefine,
}

type txdmPreset string

const (
	txdmPresetAluminum txdmPreset = "aluminum"
	txdmPresetSteel    txdmPreset = "steel"
	txdmPresetRusted   txdmPreset = "rusted"
	txdmPresetPainted  txdmPreset = "painted"
	txdmPresetRubber   txdmPreset = "rubber"
	txdmPresetFivebar  txdmPreset = "fivebar"
)

const (
	txdmDefaultSize   = 512
	txdmMinSize       = 16
	txdmMaxSize       = 4096
	txdmDefaultCells  = 8
	txdmMinCells      = 1
	txdmMaxCells      = 64
	txdmDefaultWear   = 0.35
	txdmMinWear       = 0.0
	txdmMaxWear       = 1.0
	txdmDefaultRelief = 1.0
	txdmMinRelief     = 0.0
	txdmMaxRelief     = 2.0
	txdmDefaultSeed   = int64(42)
)

type txdmOptions struct {
	Width  int
	Height int
	Cells  int
	Preset txdmPreset
	Wear   float64
	Relief float64
	Seed   int64
}

type txdmPaths struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	Metallic  string `json:"metallic"`
	Height    string `json:"height"`
	AO        string `json:"ao"`
}

type txdmReport struct {
	Preset           string    `json:"preset"`
	Size             int       `json:"size,omitempty"`
	Resolution       [2]int    `json:"resolution"`
	Cells            int       `json:"cells"`
	Wear             float64   `json:"wear"`
	Relief           float64   `json:"relief"`
	Seed             int64     `json:"seed"`
	Maps             txdmPaths `json:"maps"`
	LugCoverage      float64   `json:"lugCoverage"`
	MeanLuminance    float64   `json:"meanLuminance"`
	MeanRoughness    float64   `json:"meanRoughness"`
	MeanMetallic     float64   `json:"meanMetallic"`
	SeamlessEdgeDiff float64   `json:"seamlessEdgeDiff"`
}

type txdmResult struct {
	clikit.Result
	txdmReport
}

type txdmMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	metallic  *image.Gray
	height    *image.Gray
	ao        *image.Gray
	report    txdmReport
}

type txdmRGB struct {
	r, g, b float64
}

func txdmListPresets() []string {
	return []string{
		string(txdmPresetAluminum),
		string(txdmPresetSteel),
		string(txdmPresetRusted),
		string(txdmPresetPainted),
		string(txdmPresetRubber),
		string(txdmPresetFivebar),
	}
}

func txdmParsePreset(raw string) (txdmPreset, error) {
	p := txdmPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case txdmPresetAluminum, txdmPresetSteel, txdmPresetRusted, txdmPresetPainted, txdmPresetRubber, txdmPresetFivebar:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex diamond preset %q (want %s)", raw, strings.Join(append(txdmListPresets(), txdmMergedPresets...), ", "))
	}
}

// txdmMergedPresets are the -preset values that draw the plates of kiln gen tex checkerplate and checkplate, merged into diamond, in the order of their styles there.
var txdmMergedPresets = []string{"gunmetal-deck", "mirror-fivebar", "rusted-catwalk", "teardrop", "fivebar-checker", "studded"}

// txdmMergedArgs are the diamond flags the merged checker plate and tread plate presets read.
type txdmMergedArgs struct {
	preset, out, tint string
	size              *clikit.Size
	cells             int
	wear              float64
	seed              int64
	asJSON            bool
}

func txdmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		presetStr string
		cells     int
		wear      float64
		relief    float64
		seed      int64
		tint      string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output directory, file prefix, or albedo PNG `path` for synthesized PBR maps (required)")
	fs.StringVar(&presetStr, "preset", string(txdmPresetAluminum), "diamond-plate material `preset` ("+strings.Join(txdmListPresets(), ", ")+"), or a plate with -tint and without -relief: gunmetal-deck (heavy rolled-steel diamond tread), mirror-fivebar (brushed silver five-bar), rusted-catwalk (rust-pooled catwalk), teardrop (raised teardrop tread), fivebar-checker (five-bar checker plate) or studded (round studs with drain rings)")
	size := clikit.SizeVar(fs, txdmDefaultSize, txdmMinSize, txdmMaxSize)
	fs.IntVar(&cells, "cells", txdmDefaultCells, fmt.Sprintf("periodic tread cell repeat `count` per tile (%d..%d; with -preset gunmetal-deck, mirror-fivebar or rusted-catwalk %d by default and %d..%d, with teardrop, fivebar-checker or studded %d..%d)", txdmMinCells, txdmMaxCells, tchkpxDefaultRepeat, tchkpxMinRepeat, tchkpxMaxRepeat, tchkpMinRepeat, tchkpMaxRepeat))
	fs.Float64Var(&wear, "wear", txdmDefaultWear, fmt.Sprintf("crest polish, paint-chip, grime, and rust `contrast` (%g..%g; %g by default with the merged plate presets)", txdmMinWear, txdmMaxWear, tchkpxDefaultWear))
	fs.Float64Var(&relief, "relief", txdmDefaultRelief, fmt.Sprintf("normal map bump depth and height `relief` (%g..%g)", txdmMinRelief, txdmMaxRelief))
	fs.Int64Var(&seed, "seed", txdmDefaultSeed, "deterministic integer `seed` for scratches, grain, and weathering")
	fs.StringVar(&tint, "tint", "", "with the merged plate presets, optional metal `tint`: #RRGGBB, #RGB with gunmetal-deck, mirror-fivebar or rusted-catwalk, or with teardrop, fivebar-checker or studded one of steel, aluminum, gunmetal, galvanized, safety-yellow, oxide")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex diamond takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen tex diamond requires -o <path>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		merged := txdmMergedArgs{
			preset: strings.ToLower(strings.TrimSpace(presetStr)), out: outPath, tint: tint,
			size: size, cells: cells, wear: wear, seed: seed, asJSON: asJSON,
		}
		if _, ok := txdmCheckerplatePresets[merged.preset]; ok {
			return tchkpxRun(a, set, merged)
		}
		if _, ok := txdmCheckplatePresets[merged.preset]; ok {
			return tchkpRun(a, set, merged)
		}
		if set["tint"] {
			return clikit.Usagef("-tint applies to -preset %s only", strings.Join(txdmMergedPresets, ", "))
		}
		preset, err := txdmParsePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := txdmCheckIntRange("cells", cells, txdmMinCells, txdmMaxCells); err != nil {
			return err
		}
		if err := txdmCheckFloatRange("wear", wear, txdmMinWear, txdmMaxWear); err != nil {
			return err
		}
		if err := txdmCheckFloatRange("relief", relief, txdmMinRelief, txdmMaxRelief); err != nil {
			return err
		}

		opts := txdmOptions{
			Width:  size.W,
			Height: size.H,
			Cells:  cells,
			Preset: preset,
			Wear:   wear,
			Relief: relief,
			Seed:   seed,
		}

		paths := txdmResolvePaths(outPath)
		maps := txdmSynthesize(opts)
		maps.report.Maps = paths

		if err := txdmWriteMaps(paths, maps); err != nil {
			return err
		}

		doc := txdmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texdiamond"},
			txdmReport: maps.report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, cells=%d, wear=%.2f, relief=%.2f, seed=%d, lugs=%.3f, luma=%.4f, rough=%.4f, metal=%.4f, seam=%.4f)\n",
				paths.Albedo, size.W, size.H, preset, cells, wear, relief, seed,
				maps.report.LugCoverage, maps.report.MeanLuminance,
				maps.report.MeanRoughness, maps.report.MeanMetallic,
				maps.report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txdmCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txdmCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txdmResolvePaths(out string) txdmPaths {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return txdmPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			Metallic:  stem + "_metallic.png",
			Height:    stem + "_height.png",
			AO:        stem + "_ao.png",
		}
	}
	isDir := strings.HasSuffix(out, string(filepath.Separator)) || strings.HasSuffix(out, "/")
	if !isDir {
		if info, err := os.Stat(out); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return txdmPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			Metallic:  filepath.Join(out, "metallic.png"),
			Height:    filepath.Join(out, "height.png"),
			AO:        filepath.Join(out, "ao.png"),
		}
	}
	return txdmPaths{
		Albedo:    out + "_albedo.png",
		Normal:    out + "_normal.png",
		Roughness: out + "_roughness.png",
		Metallic:  out + "_metallic.png",
		Height:    out + "_height.png",
		AO:        out + "_ao.png",
	}
}

func txdmWriteMaps(paths txdmPaths, maps txdmMaps) error {
	entries := []struct {
		path string
		img  image.Image
	}{
		{paths.Albedo, maps.albedo},
		{paths.Normal, maps.normal},
		{paths.Roughness, maps.roughness},
		{paths.Metallic, maps.metallic},
		{paths.Height, maps.height},
		{paths.AO, maps.ao},
	}
	for _, e := range entries {
		if err := txdmWritePNG(e.path, e.img); err != nil {
			return err
		}
	}
	return nil
}

func txdmWritePNG(path string, img image.Image) error {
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
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

// txdmSynthesize generates all six seamless tileable PBR maps for the given options.
func txdmSynthesize(opts txdmOptions) txdmMaps {
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedo := image.NewNRGBA(rect)
	normal := image.NewNRGBA(rect)
	roughness := image.NewGray(rect)
	metallic := image.NewGray(rect)
	heightImg := image.NewGray(rect)
	aoImg := image.NewGray(rect)

	heights := make([]float64, w*h)
	lugMasks := make([]float64, w*h)
	crevices := make([]float64, w*h)

	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	cellsF := float64(opts.Cells)

	var (
		lugSum   float64
		lumaSum  float64
		roughSum float64
		metalSum float64
	)

	// Pass 1: evaluate periodic height field, lug mask, crevice mask, and surface material channels.
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			var lugH, lugMask, crevice float64
			if opts.Preset == txdmPresetFivebar {
				lugH, lugMask, crevice = txdmFivebarProfile(u*cellsF, v*cellsF)
			} else {
				lugH, lugMask, crevice = txdmDiamondProfile(u*cellsF, v*cellsF, opts.Preset == txdmPresetRubber)
			}

			// Periodic multi-scale surface micro-variation.
			macroNoise := txdmFBMPeriodic(u, v, 4, 4, 4, seed+11)
			detailNoise := txdmFBMPeriodic(u, v, 16, 16, 3, seed+37)
			brushNoise := txdmFBMPeriodic(u, v, 6, 48, 3, seed+73)
			scratchNoise := txdmScratchPeriodic(u, v, opts.Cells*2, seed+109)

			// Base plate height plus lug elevation and preset micro-relief.
			baseH := 0.24
			lugSpan := 0.68
			microH := (detailNoise - 0.5) * 0.025
			switch opts.Preset {
			case txdmPresetAluminum:
				microH = (brushNoise-0.5)*0.014 + scratchNoise*0.012*opts.Wear
			case txdmPresetSteel:
				microH = (brushNoise-0.5)*0.022 + (detailNoise-0.5)*0.020 + scratchNoise*0.015*opts.Wear
			case txdmPresetRusted:
				rustPit := (txdmFBMPeriodic(u, v, 12, 12, 4, seed+151) - 0.5) * (0.045 + 0.04*opts.Wear)
				microH = rustPit*(1.0-0.55*lugMask) + scratchNoise*0.012
			case txdmPresetPainted:
				microH = (detailNoise-0.5)*0.015 + (macroNoise-0.5)*0.012
			case txdmPresetRubber:
				pebble := txdmFBMPeriodic(u, v, 32, 32, 3, seed+197) - 0.5
				microH = pebble * 0.045
			case txdmPresetFivebar:
				microH = (brushNoise-0.5)*0.018 + scratchNoise*0.012*opts.Wear
			}

			hgt := txdmClamp01(baseH + lugH*lugSpan + microH - crevice*0.04)
			heights[idx] = hgt
			lugMasks[idx] = lugMask
			crevices[idx] = crevice

			col, rough, metal := txdmShadeMaterial(
				opts.Preset, opts.Wear, lugH, lugMask, crevice,
				macroNoise, detailNoise, brushNoise, scratchNoise,
			)

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: txdmToByte(col.r),
				G: txdmToByte(col.g),
				B: txdmToByte(col.b),
				A: 255,
			})
			roughness.SetGray(x, y, color.Gray{Y: txdmToByte(rough)})
			metallic.SetGray(x, y, color.Gray{Y: txdmToByte(metal)})

			// Height map reflects relief scaling around midpoint 0.5 so relief=0 flattens cleanly.
			hOut := txdmClamp01(0.5 + (hgt-0.5)*txdmClamp(opts.Relief, 0.0, 2.0))
			heightImg.SetGray(x, y, color.Gray{Y: txdmToByte(hOut)})

			lugSum += lugMask
			lumaSum += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			roughSum += rough
			metalSum += metal
		}
	}

	// Pass 2: periodic Sobel tangent-space normal map and cavity AO map.
	// Each axis spans one tile, so the slope along it scales with that side; the AO radius is isotropic in pixels and follows the shorter side.
	normalScaleX := opts.Relief * float64(w) / 128.0 * 1.45
	normalScaleY := opts.Relief * float64(h) / 128.0 * 1.45
	aoRadius := 1
	if min(w, h) >= 256 {
		aoRadius = 2
	}
	if min(w, h) >= 1024 {
		aoRadius = 3
	}

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			hTL := heights[ym*w+xm]
			hTC := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hML := heights[y*w+xm]
			hMR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hBC := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := (hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)
			dy := (hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)

			nx := -dx * normalScaleX
			ny := -dy * normalScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normal.SetNRGBA(x, y, color.NRGBA{
				R: txdmToByte(nx*0.5 + 0.5),
				G: txdmToByte(ny*0.5 + 0.5),
				B: txdmToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Periodic neighborhood cavity occlusion combined with geometric lug shoulder crevice.
			centerH := heights[y*w+x]
			var occ float64
			samples := 0
			for oy := -aoRadius; oy <= aoRadius; oy++ {
				sy := (y + oy + h) % h
				for ox := -aoRadius; ox <= aoRadius; ox++ {
					if ox == 0 && oy == 0 {
						continue
					}
					sx := (x + ox + w) % w
					diff := heights[sy*w+sx] - centerH
					if diff > 0 {
						occ += diff
					}
					samples++
				}
			}
			avgOcc := occ / float64(samples)
			crevice := crevices[y*w+x]
			aoVal := txdmClamp01(1.0 - (avgOcc*1.85+crevice*0.28)*txdmClamp(opts.Relief, 0.25, 2.0))
			aoImg.SetGray(x, y, color.Gray{Y: txdmToByte(aoVal)})
		}
	}

	totalPixels := float64(w * h)
	seamDiff := txdmComputeSeamlessEdgeDiff(albedo)

	report := txdmReport{
		Preset:           string(opts.Preset),
		Resolution:       [2]int{opts.Width, opts.Height},
		Cells:            opts.Cells,
		Wear:             opts.Wear,
		Relief:           opts.Relief,
		Seed:             opts.Seed,
		LugCoverage:      lugSum / totalPixels,
		MeanLuminance:    lumaSum / totalPixels,
		MeanRoughness:    roughSum / totalPixels,
		MeanMetallic:     metalSum / totalPixels,
		SeamlessEdgeDiff: seamDiff,
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}

	return txdmMaps{
		albedo:    albedo,
		normal:    normal,
		roughness: roughness,
		metallic:  metallic,
		height:    heightImg,
		ao:        aoImg,
		report:    report,
	}
}

// txdmDiamondProfile evaluates one periodic 2x2 alternating 90-degree diamond-plate unit cell.
// Because each integer cell contains a complete 2x2 alternating sub-tile block, any integer
// cell count tiles seamlessly across both axes.
func txdmDiamondProfile(gx, gy float64, isRubber bool) (lugH, lugMask, crevice float64) {
	sx := gx * 2.0
	sy := gy * 2.0
	ix := int(math.Floor(sx))
	iy := int(math.Floor(sy))
	lx := (sx-math.Floor(sx))*2.0 - 1.0
	ly := (sy-math.Floor(sy))*2.0 - 1.0

	// Rotate local coordinates by +45 deg or -45 deg depending on checkerboard parity.
	const invSqrt2 = 0.7071067811865475
	var rx, ry float64
	if ((ix + iy) & 1) == 0 {
		rx = (lx + ly) * invSqrt2
		ry = (-lx + ly) * invSqrt2
	} else {
		rx = (lx - ly) * invSqrt2
		ry = (lx + ly) * invSqrt2
	}

	// Pointed almond/diamond lug superellipse SDF.
	a := 0.76
	b := 0.25
	if isRubber {
		a = 0.78
		b = 0.29
	}
	ax := math.Abs(rx) / a
	ay := math.Abs(ry) / b
	d := math.Pow(ax, 1.55) + math.Pow(ay, 2.0)

	// Stamped plateau with beveled shoulder and gentle spine crown.
	shoulder := 1.0 - txdmSmoothstep(0.68, 1.02, d)
	crown := (1.0 - txdmSmoothstep(0.0, 0.75, d)) * 0.22
	if isRubber {
		shoulder = 1.0 - txdmSmoothstep(0.58, 1.05, d)
		crown = (1.0 - txdmSmoothstep(0.0, 0.85, d)) * 0.16
	}
	lugH = txdmClamp01(shoulder*0.80 + crown)
	lugMask = txdmSmoothstep(0.18, 0.72, lugH)

	// Crevice ring immediately surrounding the stamped lug base.
	crevice = txdmSmoothstep(0.88, 1.08, d) * (1.0 - txdmSmoothstep(1.08, 1.48, d))
	return lugH, lugMask, crevice
}

// txdmFivebarProfile evaluates a classic British/industrial 5-bar parallel checker tread unit cell.
func txdmFivebarProfile(gx, gy float64) (lugH, lugMask, crevice float64) {
	sx := gx * 2.0
	sy := gy * 2.0
	ix := int(math.Floor(sx))
	iy := int(math.Floor(sy))
	lx := (sx-math.Floor(sx))*2.0 - 1.0
	ly := (sy-math.Floor(sy))*2.0 - 1.0

	var rx, ry float64
	if ((ix + iy) & 1) == 0 {
		rx, ry = lx, ly
	} else {
		rx, ry = ly, -lx
	}

	// Five parallel raised capsule bars spaced across ry in [-0.66, 0.66].
	const (
		barHalfLen   = 0.64
		barHalfWidth = 0.088
		barSpacing   = 0.31
	)
	minDist := 1e9
	for i := -2; i <= 2; i++ {
		cy := float64(i) * barSpacing
		dx := math.Max(math.Abs(rx)-barHalfLen, 0.0)
		dy := ry - cy
		dist := math.Hypot(dx, dy) / barHalfWidth
		if dist < minDist {
			minDist = dist
		}
	}

	shoulder := 1.0 - txdmSmoothstep(0.62, 1.06, minDist)
	crown := (1.0 - txdmSmoothstep(0.0, 0.70, minDist)) * 0.18
	lugH = txdmClamp01(shoulder*0.84 + crown)
	lugMask = txdmSmoothstep(0.20, 0.72, lugH)
	crevice = txdmSmoothstep(0.92, 1.15, minDist) * (1.0 - txdmSmoothstep(1.15, 1.75, minDist))
	return lugH, lugMask, crevice
}

func txdmShadeMaterial(
	preset txdmPreset,
	wear, lugH, lugMask, crevice float64,
	macroNoise, detailNoise, brushNoise, scratchNoise float64,
) (txdmRGB, float64, float64) {
	crest := txdmSmoothstep(0.55, 0.96, lugH)
	grimeMask := txdmClamp01((crevice*0.85 + (1.0-lugMask)*0.45*macroNoise) * (0.30 + 0.90*wear))

	switch preset {
	case txdmPresetAluminum:
		base := txdmRGB{0.77, 0.80, 0.84}
		polished := txdmRGB{0.91, 0.93, 0.96}
		recess := txdmRGB{0.58, 0.62, 0.67}
		c := txdmLerpRGB(base, polished, crest*(0.55+0.40*wear))
		c = txdmLerpRGB(c, recess, grimeMask*0.65)
		c = txdmScaleRGB(c, 0.94+0.10*brushNoise+0.04*scratchNoise*wear)
		rough := txdmLerp(0.34, 0.16, crest*(0.60+0.35*wear))
		rough = txdmLerp(rough, 0.52, grimeMask*0.55) + (brushNoise-0.5)*0.08
		metal := txdmLerp(0.95, 0.99, crest) - grimeMask*0.14
		return txdmClampRGB(c), txdmClamp01(rough), txdmClamp01(metal)

	case txdmPresetSteel:
		base := txdmRGB{0.27, 0.30, 0.33}
		worn := txdmRGB{0.54, 0.58, 0.62}
		oil := txdmRGB{0.14, 0.15, 0.17}
		c := txdmLerpRGB(base, worn, crest*(0.35+0.60*wear)+scratchNoise*0.25*wear)
		c = txdmLerpRGB(c, oil, grimeMask*0.75)
		c = txdmScaleRGB(c, 0.90+0.16*brushNoise)
		rough := txdmLerp(0.46, 0.24, crest*(0.45+0.50*wear))
		rough = txdmLerp(rough, 0.68, grimeMask*0.65) + (detailNoise-0.5)*0.10
		metal := txdmLerp(0.88, 0.96, crest) - grimeMask*0.42
		return txdmClampRGB(c), txdmClamp01(rough), txdmClamp01(metal)

	case txdmPresetRusted:
		bareSteel := txdmRGB{0.52, 0.55, 0.59}
		darkRust := txdmRGB{0.31, 0.15, 0.09}
		orangeRust := txdmRGB{0.62, 0.29, 0.13}
		// Rust pools in valleys and climbs lug flanks; scuffed bare metal peeks through on crests.
		rustField := txdmClamp01((1.0-crest*0.85)*(0.45+0.55*wear) + crevice*0.45 + (macroNoise-0.45)*0.55 + (detailNoise-0.5)*0.25)
		rustMask := txdmSmoothstep(0.28, 0.72, rustField)
		rustCol := txdmLerpRGB(darkRust, orangeRust, txdmClamp01(detailNoise*0.75+macroNoise*0.35))
		metalCol := txdmScaleRGB(bareSteel, 0.88+0.20*brushNoise+0.10*scratchNoise)
		c := txdmLerpRGB(metalCol, rustCol, rustMask)
		rough := txdmLerp(0.29, 0.88, rustMask) + (detailNoise-0.5)*0.08
		metal := txdmLerp(0.91, 0.06, rustMask)
		return txdmClampRGB(c), txdmClamp01(rough), txdmClamp01(metal)

	case txdmPresetPainted:
		paintYellow := txdmRGB{0.87, 0.67, 0.11}
		paintDark := txdmRGB{0.73, 0.53, 0.08}
		primer := txdmRGB{0.32, 0.34, 0.36}
		bareSteel := txdmRGB{0.64, 0.68, 0.72}
		// Chipping concentrates on high lug tips and shoulders, modulated by wear and noise.
		chipSignal := crest*(0.30+0.95*wear) + (detailNoise-0.42)*0.48 + (macroNoise-0.45)*0.30 + scratchNoise*0.25*wear
		chipMask := txdmSmoothstep(0.66, 0.82, chipSignal)
		primerRing := txdmSmoothstep(0.56, 0.68, chipSignal) * (1.0 - chipMask)

		paintCol := txdmLerpRGB(paintDark, paintYellow, 0.55+0.45*macroNoise)
		paintCol = txdmLerpRGB(paintCol, txdmRGB{0.25, 0.22, 0.15}, grimeMask*0.45)
		c := txdmLerpRGB(paintCol, primer, primerRing*0.85)
		c = txdmLerpRGB(c, txdmScaleRGB(bareSteel, 0.92+0.14*brushNoise), chipMask)

		rough := txdmLerp(0.42, 0.58, grimeMask*0.60)
		rough = txdmLerp(rough, 0.62, primerRing)
		rough = txdmLerp(rough, 0.26, chipMask) + (detailNoise-0.5)*0.06
		metal := txdmLerp(0.03, 0.92, chipMask)
		return txdmClampRGB(c), txdmClamp01(rough), txdmClamp01(metal)

	case txdmPresetRubber:
		base := txdmRGB{0.13, 0.14, 0.15}
		scuff := txdmRGB{0.21, 0.22, 0.24}
		valley := txdmRGB{0.08, 0.09, 0.10}
		c := txdmLerpRGB(base, scuff, crest*(0.35+0.55*wear))
		c = txdmLerpRGB(c, valley, crevice*0.65)
		c = txdmScaleRGB(c, 0.88+0.22*detailNoise)
		rough := txdmLerp(0.86, 0.68, crest*(0.35+0.45*wear)) + (detailNoise-0.5)*0.08
		metal := 0.0
		return txdmClampRGB(c), txdmClamp01(rough), metal

	case txdmPresetFivebar:
		base := txdmRGB{0.68, 0.72, 0.76}
		barTop := txdmRGB{0.85, 0.88, 0.91}
		grime := txdmRGB{0.42, 0.45, 0.49}
		c := txdmLerpRGB(base, barTop, crest*(0.55+0.40*wear))
		c = txdmLerpRGB(c, grime, grimeMask*0.70)
		c = txdmScaleRGB(c, 0.92+0.14*brushNoise+0.05*scratchNoise*wear)
		rough := txdmLerp(0.38, 0.20, crest*(0.55+0.40*wear))
		rough = txdmLerp(rough, 0.58, grimeMask*0.60) + (brushNoise-0.5)*0.08
		metal := txdmLerp(0.92, 0.98, crest) - grimeMask*0.20
		return txdmClampRGB(c), txdmClamp01(rough), txdmClamp01(metal)
	}

	return txdmRGB{0.5, 0.5, 0.5}, 0.5, 0.5
}

func txdmComputeSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += txdmColorDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += txdmColorDiff(c0, c1)
		count++
	}
	return sum / float64(count)
}

func txdmColorDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

// txdmFBMPeriodic evaluates multi-octave toroidal periodic value noise over u, v in [0, 1).
func txdmFBMPeriodic(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	var (
		sum  float64
		norm float64
		amp  = 0.5
		px   = periodX
		py   = periodY
	)
	for o := 0; o < octaves; o++ {
		sum += amp * txdmValueNoisePeriodic(u, v, px, py, seed+uint64(o)*0x517cc1b727220a95)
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

func txdmValueNoisePeriodic(u, v float64, periodX, periodY int, seed uint64) float64 {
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
	tx := fx - math.Floor(fx)
	ty := fy - math.Floor(fy)

	// Quintic C2 fade curve.
	ux := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	uy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := txdmMod(ix, periodX)
	x1 := txdmMod(ix+1, periodX)
	y0 := txdmMod(iy, periodY)
	y1 := txdmMod(iy+1, periodY)

	n00 := txdmHash2(x0, y0, seed)
	n10 := txdmHash2(x1, y0, seed)
	n01 := txdmHash2(x0, y1, seed)
	n11 := txdmHash2(x1, y1, seed)

	nx0 := txdmLerp(n00, n10, ux)
	nx1 := txdmLerp(n01, n11, ux)
	return txdmLerp(nx0, nx1, uy)
}

// txdmScratchPeriodic synthesizes subtle periodic micro-scratches across metal surfaces.
func txdmScratchPeriodic(u, v float64, period int, seed uint64) float64 {
	if period < 2 {
		period = 2
	}
	a := txdmValueNoisePeriodic(u, v, period*3, period, seed+3)
	b := txdmValueNoisePeriodic(u, v, period, period*3, seed+19)
	s1 := txdmSmoothstep(0.80, 0.96, a)
	s2 := txdmSmoothstep(0.82, 0.97, b)
	return txdmClamp01(math.Max(s1, s2))
}

func txdmHash2(x, y int, seed uint64) float64 {
	h := uint64(uint32(x))*0x9e3779b185ebca87 ^ uint64(uint32(y))*0xc2b2ae3d27d4eb4f ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func txdmMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func txdmSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := txdmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func txdmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txdmLerpRGB(a, b txdmRGB, t float64) txdmRGB {
	t = txdmClamp01(t)
	return txdmRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func txdmScaleRGB(c txdmRGB, s float64) txdmRGB {
	return txdmRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func txdmClampRGB(c txdmRGB) txdmRGB {
	return txdmRGB{r: txdmClamp01(c.r), g: txdmClamp01(c.g), b: txdmClamp01(c.b)}
}

func txdmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func txdmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txdmToByte(v float64) uint8 {
	v = txdmClamp01(v)
	return uint8(math.Round(v * 255.0))
}
