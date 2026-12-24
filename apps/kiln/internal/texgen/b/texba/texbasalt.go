package texba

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

var TexbasaltCommand = &clikit.Command{
	Name:    "texbasalt",
	Summary: "Synthesize seamless procedural hexagonal columnar basalt, volcanic vesicular lava rock, and fractured cliff-face basalt PBR textures",
	Define:  tbsltDefine,
}

const (
	tbsltDefaultStyle  = "columnar"
	tbsltDefaultTint   = "charcoal"
	tbsltDefaultSize   = 512
	tbsltMinSize       = 16
	tbsltMaxSize       = 2048
	tbsltDefaultRepeat = 4
	tbsltMinRepeat     = 1
	tbsltMaxRepeat     = 16
	tbsltDefaultWear   = 0.35
	tbsltDefaultSeed   = int64(42)
)

var (
	tbsltValidStyles = []string{"columnar", "vesicular", "cliff"}
	tbsltValidTints  = []string{"charcoal", "obsidian", "iron", "ash", "mossy"}
)

type tbsltRGB struct {
	r, g, b float64
}

type tbsltTintSpec struct {
	name          string
	rockLight     tbsltRGB
	rockDark      tbsltRGB
	accentMineral tbsltRGB
	jointColor    tbsltRGB
	wearColorA    tbsltRGB
	wearColorB    tbsltRGB
	roughOffset   float64
	mossBoost     float64
}

type tbsltOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbsltOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tbsltReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbsltResult struct {
	clikit.Result
	tbsltReport
}

type tbsltMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	meanLuma  float64
	meanRough float64
	meanAO    float64
	seamDiff  float64
}

type tbsltPixelSample struct {
	color     tbsltRGB
	height    float64
	roughness float64
	cavity    float64 // 0 on exposed face, 1 inside deep joint/vesicle/crack
}

type tbsltHexCell struct {
	distToCenter float64
	edgeDist     float64
	cellHash     uint64
	dx           float64
	dy           float64
}

type tbsltVoronoiCell struct {
	f1       float64
	f2       float64
	cellHash uint64
	dx       float64
	dy       float64
}

func tbsltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output directory or primary albedo PNG `path` for PBR maps (required)")
	fs.StringVar(&style, "style", tbsltDefaultStyle, "volcanic basalt terrain `style` ("+strings.Join(tbsltValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbsltDefaultSize, tbsltMinSize, tbsltMaxSize)
	fs.IntVar(&repeat, "repeat", tbsltDefaultRepeat, fmt.Sprintf("periodic pattern `repeats` per tile (%d..%d)", tbsltMinRepeat, tbsltMaxRepeat))
	fs.StringVar(&tint, "tint", tbsltDefaultTint, "basalt mineral `tint` ("+strings.Join(tbsltValidTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tbsltDefaultWear, "surface chipping, lichen, and weathering `wear` factor (0..1)")
	fs.Int64Var(&seed, "seed", tbsltDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex basalt takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex basalt requires -o <dir-or-file.png>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tbsltIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tbsltValidStyles, ", "), style)
		}

		tintSpec, err := tbsltResolveTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if err := tbsltCheckIntRange("repeat", repeat, tbsltMinRepeat, tbsltMaxRepeat); err != nil {
			return err
		}
		if err := tbsltCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		opts := tbsltOptions{
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintSpec.name,
			Wear:   wear,
			Seed:   seed,
		}

		paths, err := tbsltResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tbsltSynthesize(opts, tintSpec)
		if err := tbsltWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tbsltWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tbsltWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tbsltWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tbsltWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tbsltReport{
			Output:           paths.Albedo,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tbsltRound4(maps.meanLuma),
			MeanRoughness:    tbsltRound4(maps.meanRough),
			MeanAO:           tbsltRound4(maps.meanAO),
			SeamlessEdgeDiff: tbsltRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tbsltResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbasalt"},
			tbsltReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat,
				report.Tint, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbsltIsValidStyle(style string) bool {
	for _, s := range tbsltValidStyles {
		if s == style {
			return true
		}
	}
	return false
}

func tbsltResolveTint(raw string) (tbsltTintSpec, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	switch t {
	case "charcoal":
		return tbsltTintSpec{
			name:          "charcoal",
			rockLight:     tbsltRGB{0.22, 0.23, 0.25},
			rockDark:      tbsltRGB{0.10, 0.11, 0.13},
			accentMineral: tbsltRGB{0.31, 0.28, 0.25},
			jointColor:    tbsltRGB{0.04, 0.04, 0.05},
			wearColorA:    tbsltRGB{0.37, 0.39, 0.32},
			wearColorB:    tbsltRGB{0.46, 0.45, 0.39},
			roughOffset:   0.0,
			mossBoost:     0.0,
		}, nil
	case "obsidian":
		return tbsltTintSpec{
			name:          "obsidian",
			rockLight:     tbsltRGB{0.13, 0.14, 0.17},
			rockDark:      tbsltRGB{0.05, 0.05, 0.07},
			accentMineral: tbsltRGB{0.21, 0.22, 0.28},
			jointColor:    tbsltRGB{0.02, 0.02, 0.03},
			wearColorA:    tbsltRGB{0.25, 0.26, 0.28},
			wearColorB:    tbsltRGB{0.34, 0.34, 0.35},
			roughOffset:   -0.16,
			mossBoost:     -0.10,
		}, nil
	case "iron":
		return tbsltTintSpec{
			name:          "iron",
			rockLight:     tbsltRGB{0.25, 0.21, 0.19},
			rockDark:      tbsltRGB{0.12, 0.10, 0.09},
			accentMineral: tbsltRGB{0.44, 0.26, 0.16},
			jointColor:    tbsltRGB{0.06, 0.04, 0.04},
			wearColorA:    tbsltRGB{0.45, 0.31, 0.20},
			wearColorB:    tbsltRGB{0.52, 0.40, 0.27},
			roughOffset:   0.05,
			mossBoost:     -0.05,
		}, nil
	case "ash":
		return tbsltTintSpec{
			name:          "ash",
			rockLight:     tbsltRGB{0.38, 0.38, 0.37},
			rockDark:      tbsltRGB{0.22, 0.22, 0.22},
			accentMineral: tbsltRGB{0.48, 0.46, 0.43},
			jointColor:    tbsltRGB{0.10, 0.10, 0.10},
			wearColorA:    tbsltRGB{0.54, 0.54, 0.50},
			wearColorB:    tbsltRGB{0.62, 0.60, 0.55},
			roughOffset:   0.08,
			mossBoost:     -0.05,
		}, nil
	case "mossy":
		return tbsltTintSpec{
			name:          "mossy",
			rockLight:     tbsltRGB{0.19, 0.21, 0.20},
			rockDark:      tbsltRGB{0.09, 0.11, 0.10},
			accentMineral: tbsltRGB{0.25, 0.29, 0.22},
			jointColor:    tbsltRGB{0.04, 0.06, 0.04},
			wearColorA:    tbsltRGB{0.20, 0.33, 0.14},
			wearColorB:    tbsltRGB{0.35, 0.45, 0.21},
			roughOffset:   0.03,
			mossBoost:     0.28,
		}, nil
	default:
		return tbsltTintSpec{}, fmt.Errorf("unknown tint %q (want one of: %s)", raw, strings.Join(tbsltValidTints, ", "))
	}
}

func tbsltResolvePaths(out string) (tbsltOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tbsltOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return tbsltOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tbsltOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tbsltOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tbsltSynthesize(opts tbsltOptions, tint tbsltTintSpec) tbsltMaps {
	w, h := opts.Width, opts.Height
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, w*h)
	cavityBuf := make([]float64, w*h)

	var sumLuma, sumRough float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			sample := tbsltEvaluatePixel(u, v, opts, tint)

			idx := y*w + x
			heightBuf[idx] = sample.height
			cavityBuf[idx] = sample.cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbsltToByte(sample.color.r),
				G: tbsltToByte(sample.color.g),
				B: tbsltToByte(sample.color.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tbsltToByte(sample.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tbsltToByte(sample.height)})

			sumLuma += tbsltLuma(sample.color)
			sumRough += sample.roughness
		}
	}

	normalStrength := 4.4
	switch opts.Style {
	case "vesicular":
		normalStrength = 4.8
	case "cliff":
		normalStrength = 5.0
	}

	normalImg := tbsltComputeNormals(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tbsltComputeAO(heightBuf, cavityBuf, w, h)
	seamDiff := tbsltComputeSeamDiff(albedoImg)

	total := float64(w * h)
	return tbsltMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		meanLuma:  sumLuma / total,
		meanRough: sumRough / total,
		meanAO:    meanAO,
		seamDiff:  seamDiff,
	}
}

func tbsltEvaluatePixel(u, v float64, opts tbsltOptions, tint tbsltTintSpec) tbsltPixelSample {
	u = tbsltWrap01(u)
	v = tbsltWrap01(v)

	switch opts.Style {
	case "vesicular":
		return tbsltEvalVesicular(u, v, opts, tint)
	case "cliff":
		return tbsltEvalCliff(u, v, opts, tint)
	default:
		return tbsltEvalColumnar(u, v, opts, tint)
	}
}

// tbsltEvalColumnar synthesizes Giant's Causeway / Icelandic interlocking hexagonal basalt column tops.
func tbsltEvalColumnar(u, v float64, opts tbsltOptions, tint tbsltTintSpec) tbsltPixelSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Subtle periodic domain warp so column walls have organic volcanic cooling fractures.
	warpFreq := tbsltMaxInt(4, rep*3)
	wx := tbsltPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := tbsltPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpAmp := 0.0045 + 0.004*opts.Wear
	wu := tbsltWrap01(u + wx*warpAmp)
	wv := tbsltWrap01(v + wy*warpAmp)

	// Staggered periodic hexagonal Voronoi lattice (cols=3*rep, rows=4*rep ensures even rows & near-regular hexes).
	cols := rep * 3
	rows := rep * 4
	hex := tbsltPeriodicHexVoronoi(wu, wv, cols, rows, 0.21, seed^0x517cc1b727220a95)

	// Normalize edge distance into approximate cell-radius units so joint/bevel widths scale cleanly with -repeat.
	cellScale := float64(cols)
	edgeDist := hex.edgeDist * cellScale
	centerDist := hex.distToCenter * cellScale

	// Deterministic per-column properties.
	hTone := tbsltHashUnit(hex.cellHash ^ 0x1111111111111111)
	hStep := tbsltHashUnit(hex.cellHash ^ 0x2222222222222222)
	hTiltX := tbsltHashUnit(hex.cellHash ^ 0x3333333333333333)
	hTiltY := tbsltHashUnit(hex.cellHash ^ 0x4444444444444444)
	hCup := tbsltHashUnit(hex.cellHash ^ 0x5555555555555555)
	hMineral := tbsltHashUnit(hex.cellHash ^ 0x6666666666666666)

	// Multi-scale periodic surface micro-detail.
	coarseFreq := tbsltMaxInt(4, rep*4)
	fineFreq := tbsltMaxInt(8, rep*10)
	macroNoise := tbsltPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x1337beef)
	microNoise := tbsltPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x5a5a5a5a)
	grainNoise := tbsltPeriodicNoise(u, v, tbsltMaxInt(16, rep*18), tbsltMaxInt(16, rep*18), seed^0x6a09e667)

	// Deep joint and crisp chipped beveled rim.
	jointW := 0.042 + 0.018*opts.Wear
	bevelW := 0.095 + 0.045*opts.Wear
	chipNoise := tbsltPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x1f83d9ab)
	chipOffset := (chipNoise - 0.5) * 0.055 * (0.35 + opts.Wear)

	adjEdge := edgeDist + chipOffset
	faceMask := tbsltSmoothstep(jointW*0.75, jointW*1.35, adjEdge)
	bevelMask := tbsltSmoothstep(jointW*0.7, jointW+bevelW, adjEdge)

	// Stepped column height (terraced Giant's Causeway heights) + subtle planar cleavage tilt + slight saucer cup.
	stepQuant := math.Floor(hStep*5.0) / 4.0 // 5 terraced height tiers
	stepH := 0.44 + 0.34*stepQuant + (hStep-0.5)*0.06
	tilt := (hTiltX-0.5)*0.09*(hex.dx*cellScale) + (hTiltY-0.5)*0.09*(hex.dy*cellScale)
	cup := (hCup - 0.45) * 0.05 * tbsltClamp(centerDist*centerDist, 0, 1)

	// Conchoidal cooling rings on basalt column tops.
	ringWave := 0.5 + 0.5*math.Sin(centerDist*16.0+hTone*6.2831853+(macroNoise-0.5)*2.0)
	topH := stepH + tilt + cup + (macroNoise-0.5)*0.055 + (microNoise-0.5)*0.032 + (ringWave-0.5)*0.016

	// Rim chipping gouges along column edges.
	rimZone := (1.0 - tbsltSmoothstep(jointW, jointW+bevelW*1.6, edgeDist)) * faceMask
	chipGouge := rimZone * tbsltSmoothstep(0.56-0.18*opts.Wear, 0.84, chipNoise) * opts.Wear
	topH -= chipGouge * 0.13

	// Deep shadowed inter-column joint floor.
	jointH := 0.06 + (microNoise-0.5)*0.03
	finalH := tbsltLerp(jointH, topH, bevelMask)

	// Basalt column top albedo.
	col := tbsltMixRGB(tint.rockDark, tint.rockLight, 0.25+0.70*hTone)
	if hMineral > 0.65 {
		col = tbsltMixRGB(col, tint.accentMineral, (hMineral-0.65)/0.35*0.32)
	}
	col = tbsltScaleRGB(col, 0.86+0.24*macroNoise+(grainNoise-0.5)*0.12)
	// Slightly lighten freshly fractured bevel rim highlights, darken gouges.
	rimHighlight := rimZone * (1.0 - chipGouge) * 0.10
	col = tbsltScaleRGB(col, 1.0+rimHighlight-0.22*chipGouge)

	// Blend column face and deep shadowed joint color.
	jointCol := tbsltScaleRGB(tint.jointColor, 0.85+0.30*microNoise)
	finalCol := tbsltMixRGB(jointCol, col, faceMask)

	// Roughness: crisp matte-satin volcanic basalt face, rougher joints and chipped rims.
	faceRough := 0.66 + tint.roughOffset + (hTone-0.5)*0.09 + (microNoise-0.5)*0.09 + chipGouge*0.14
	jointRough := 0.92 + (microNoise-0.5)*0.05
	finalRough := tbsltLerp(jointRough, faceRough, faceMask)

	// Sea-lichen, salt-dust, and mineral wear collecting near joints and weathered column tops.
	wearStrength := tbsltClamp(opts.Wear+tint.mossBoost, 0, 1)
	if wearStrength > 0.001 {
		lichenField := tbsltPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x5be0cd19)
		lichenFine := tbsltPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x243f6a88)
		edgeBias := 1.0 - tbsltSmoothstep(0.0, jointW+bevelW*2.2+0.12*wearStrength, edgeDist)
		wearSignal := edgeBias*0.62 + lichenField*0.48 + (lichenFine-0.5)*0.16
		thresh := 0.90 - 0.56*wearStrength
		wearMask := tbsltSmoothstep(thresh, thresh+0.22, wearSignal) * tbsltClamp(wearStrength*1.25, 0, 1)
		if wearMask > 0.001 {
			wCol := tbsltMixRGB(tint.wearColorA, tint.wearColorB, lichenFine)
			finalCol = tbsltMixRGB(finalCol, wCol, wearMask*0.78)
			finalH += wearMask * 0.018
			finalRough = tbsltLerp(finalRough, 0.91, wearMask*0.82)
		}
	}

	cavity := tbsltClamp((1.0-bevelMask)*0.92+chipGouge*0.35, 0, 1)
	return tbsltPixelSample{
		color:     tbsltClampRGB(finalCol),
		height:    tbsltClamp(finalH, 0, 1),
		roughness: tbsltClamp(finalRough, 0.08, 1.0),
		cavity:    cavity,
	}
}

// tbsltEvalVesicular synthesizes porous volcanic scoria / lava rock studded with irregular gas-bubble vesicles.
func tbsltEvalVesicular(u, v float64, opts tbsltOptions, tint tbsltTintSpec) tbsltPixelSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Periodic lava-flow undulation and domain warp.
	flowFreq := tbsltMaxInt(2, rep*2)
	wx := tbsltPeriodicFBM(u, v, flowFreq, flowFreq, 3, seed^0x7f4a7c159e3779b9) - 0.5
	wy := tbsltPeriodicFBM(u, v, flowFreq, flowFreq, 3, seed^0x27d4eb4fc2b2ae3d) - 0.5
	wu := tbsltWrap01(u + wx*0.032)
	wv := tbsltWrap01(v + wy*0.032)

	macroFlow := tbsltPeriodicFBM(wu, wv, flowFreq, flowFreq, 4, seed^0x12345678)
	midNoise := tbsltPeriodicFBM(u, v, tbsltMaxInt(4, rep*5), tbsltMaxInt(4, rep*5), 3, seed^0x87654321)
	fineGrit := tbsltPeriodicFBM(u, v, tbsltMaxInt(8, rep*12), tbsltMaxInt(8, rep*12), 3, seed^0xabcdef01)
	microGrain := tbsltPeriodicNoise(u, v, tbsltMaxInt(16, rep*22), tbsltMaxInt(16, rep*22), seed^0x31415926)

	// Base scoria crust height.
	baseH := 0.58 + (macroFlow-0.5)*0.22 + (midNoise-0.5)*0.10 + (fineGrit-0.5)*0.06

	// Three scales of periodic gas-bubble vesicles (macro, medium, micro).
	macroVes := tbsltSampleVesicleLayer(wu, wv, tbsltMaxInt(3, rep*3), 0.78, 0.34, 0.55, seed^0x10101010)
	midVes := tbsltSampleVesicleLayer(u, v, tbsltMaxInt(6, rep*7), 0.82, 0.30, 0.65, seed^0x20202020)
	microVes := tbsltSampleVesicleLayer(u, v, tbsltMaxInt(10, rep*13), 0.85, 0.28, 0.72, seed^0x30303030)

	// Combine cavity depths and subtle raised glassy bubble rims.
	vesDepth := macroVes.depth*0.36 + midVes.depth*0.21 + microVes.depth*0.11
	vesRim := macroVes.rim*0.055 + midVes.rim*0.032 + microVes.rim*0.016
	finalH := baseH + vesRim - vesDepth

	cavity := tbsltClamp(macroVes.depth*0.95+midVes.depth*0.65+microVes.depth*0.38, 0, 1)

	// Dark matte scoria albedo with volcanic mineral mottling.
	col := tbsltMixRGB(tint.rockDark, tint.rockLight, 0.22+0.68*macroFlow)
	col = tbsltScaleRGB(col, 0.85+0.26*midNoise+(microGrain-0.5)*0.14)

	// Warm iron-oxide / olivine mineral flecks embedded in lava matrix.
	fleckNoise := tbsltPeriodicNoise(u, v, tbsltMaxInt(16, rep*20), tbsltMaxInt(16, rep*20), seed^0xfe01c0de)
	fleckMask := tbsltSmoothstep(0.84-0.08*opts.Wear, 0.96, fleckNoise) * (1.0 - cavity*0.6)
	ironFleck := tbsltMixRGB(tint.accentMineral, tbsltRGB{0.52, 0.28, 0.14}, 0.55)
	col = tbsltMixRGB(col, ironFleck, fleckMask*0.72)

	// Darken vesicle interiors and add subtle rim highlight on sharp lava edges.
	col = tbsltMixRGB(col, tint.jointColor, cavity*0.72)
	rimGlow := tbsltClamp(macroVes.rim+midVes.rim*0.6, 0, 1)
	col = tbsltScaleRGB(col, 1.0+0.12*rimGlow)

	// Roughness: rough pitted matte scoria, slightly smoother glassy lava rims.
	finalRough := 0.80 + tint.roughOffset + (fineGrit-0.5)*0.12 + cavity*0.14 - rimGlow*0.10

	// Weathering: dusty volcanic ash / iron-oxide patina settling inside vesicles and troughs.
	wearStrength := tbsltClamp(opts.Wear+tint.mossBoost*0.6, 0, 1)
	if wearStrength > 0.001 {
		dustNoise := tbsltPeriodicFBM(u, v, tbsltMaxInt(4, rep*5), tbsltMaxInt(4, rep*5), 3, seed^0x55aa33cc)
		dustMask := tbsltClamp((cavity*0.65+(1.0-macroFlow)*0.35)*dustNoise*1.45*wearStrength, 0, 1)
		dustCol := tbsltMixRGB(tint.wearColorA, ironFleck, 0.40)
		col = tbsltMixRGB(col, dustCol, dustMask*0.62)
		finalRough = tbsltLerp(finalRough, 0.95, dustMask*0.75)
		finalH += dustMask * 0.02
	}

	return tbsltPixelSample{
		color:     tbsltClampRGB(col),
		height:    tbsltClamp(finalH, 0, 1),
		roughness: tbsltClamp(finalRough, 0.12, 1.0),
		cavity:    cavity,
	}
}

type tbsltVesicleResult struct {
	depth float64
	rim   float64
}

func tbsltSampleVesicleLayer(u, v float64, freq int, jitter, maxRadius, density float64, seed uint64) tbsltVesicleResult {
	cell := tbsltPeriodicVoronoi(u, v, freq, freq, jitter, seed)
	hPresence := tbsltHashUnit(cell.cellHash ^ 0x13579bdf)
	if hPresence > density {
		return tbsltVesicleResult{}
	}

	hSize := tbsltHashUnit(cell.cellHash ^ 0x2468ace0)
	hAniso := tbsltHashUnit(cell.cellHash ^ 0x369cf258)
	hAngle := tbsltHashUnit(cell.cellHash^0x48151623) * math.Pi

	// Elongate gas bubbles slightly along random flow orientation.
	ca := math.Cos(hAngle)
	sa := math.Sin(hAngle)
	lx := cell.dx*ca + cell.dy*sa
	ly := -cell.dx*sa + cell.dy*ca
	stretch := 0.72 + 0.56*hAniso
	dist := math.Hypot(lx/stretch, ly*stretch) * float64(freq)

	radius := maxRadius * (0.45 + 0.55*hSize)
	if dist >= radius*1.38 {
		return tbsltVesicleResult{}
	}

	var depth, rim float64
	if dist < radius {
		t := dist / radius
		// Steep-walled spherical/bowl vesicle depression.
		depth = math.Sqrt(math.Max(0, 1.0-t*t))
		depth = math.Pow(depth, 0.72)
	}
	// Raised lava bubble rim around perimeter.
	rimDist := math.Abs(dist - radius*1.04)
	rimW := radius * 0.34
	if rimDist < rimW {
		rt := 1.0 - rimDist/rimW
		rim = rt * rt * (3.0 - 2.0*rt)
	}
	return tbsltVesicleResult{depth: depth, rim: rim}
}

// tbsltEvalCliff synthesizes a vertical fractured columnar basalt cliff face with sheared prism flutes and horizontal cooling joints.
func tbsltEvalCliff(u, v float64, opts tbsltOptions, tint tbsltTintSpec) tbsltPixelSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	cols := tbsltMaxInt(4, rep*3)
	rows := tbsltMaxInt(3, rep*2)

	// Gentle periodic horizontal warp so vertical column flutes stay parallel yet natural.
	warpU := (tbsltPeriodicFBM(u, v, cols, rows, 3, seed^0x9e3779b9) - 0.5) * (0.012 + 0.008*opts.Wear)
	wu := tbsltWrap01(u + warpU)

	xf := wu * float64(cols)
	colIdx := tbsltMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf) // 0..1 across vertical prism column

	colHash := tbsltHash2D(colIdx, 0, seed^0x517cc1b727220a95)
	cDepth := tbsltHashUnit(colHash ^ 0x11111111)
	cTone := tbsltHashUnit(colHash ^ 0x22222222)
	cPhase := tbsltHashUnit(colHash ^ 0x33333333)
	cFacetSplit := 0.22 + 0.14*tbsltHashUnit(colHash^0x44444444)

	// Vertical cooling fissure between adjacent columns.
	vertEdge := math.Min(fx, 1.0-fx)
	vertJointW := 0.045 + 0.02*opts.Wear
	vertMask := tbsltSmoothstep(vertJointW*0.7, vertJointW*1.4, vertEdge)

	// 3-facet hexagonal prism cross-section viewed from the side (left bevel, front face, right bevel).
	var prismProfile float64
	switch {
	case fx < cFacetSplit:
		prismProfile = 0.62 + 0.38*(fx/cFacetSplit)
	case fx > 1.0-cFacetSplit:
		prismProfile = 0.62 + 0.38*((1.0-fx)/cFacetSplit)
	default:
		// Slight planar tilt across the front prism face.
		frontT := (fx - cFacetSplit) / (1.0 - 2.0*cFacetSplit)
		prismProfile = 1.0 + (cTone-0.5)*0.08*(frontT-0.5)
	}

	// Per-column staggered horizontal cooling-joint cracks (strictly periodic in V).
	crackWarp := (tbsltPeriodicFBM(u, v, tbsltMaxInt(6, cols*2), rows*2, 3, seed^0xc2b2ae3d) - 0.5) * 0.16
	vf := v*float64(rows) + cPhase*float64(rows) + crackWarp
	rowIdx := tbsltMod(int(math.Floor(vf)), rows)
	fy := vf - math.Floor(vf) // 0..1 within vertical column segment

	segHash := tbsltHash2D(colIdx, rowIdx, seed^0xa54ff53a5f1d36f1)
	sTone := tbsltHashUnit(segHash ^ 0x55555555)
	sStep := tbsltHashUnit(segHash ^ 0x66666666)
	sTilt := tbsltHashUnit(segHash ^ 0x77777777)

	horizEdge := math.Min(fy, 1.0-fy)
	horizJointW := 0.032 + 0.022*opts.Wear
	horizMask := tbsltSmoothstep(horizJointW*0.65, horizJointW*1.45, horizEdge)

	// Anisotropic vertical cleavage striations + fine volcanic grain.
	striation := tbsltPeriodicFBM(u, v, tbsltMaxInt(12, cols*4), tbsltMaxInt(2, rows), 3, seed^0x3c6ef372)
	fineRock := tbsltPeriodicFBM(u, v, tbsltMaxInt(8, rep*10), tbsltMaxInt(8, rep*10), 3, seed^0xbb67ae85)
	microSpeck := tbsltPeriodicNoise(u, v, tbsltMaxInt(16, rep*18), tbsltMaxInt(16, rep*18), seed^0x9b05688c)

	// Combine prism elevation, per-column depth stepping, horizontal segment offset, and cleavage striations.
	columnBaseH := 0.34 + 0.24*cDepth + 0.12*sStep + (sTilt-0.5)*0.06*(fy-0.5)
	prismH := columnBaseH*prismProfile + (striation-0.5)*0.065 + (fineRock-0.5)*0.035

	// Deep vertical fissures and horizontal cooling-joint cracks.
	jointMask := vertMask * horizMask
	fissureH := 0.05 + (fineRock-0.5)*0.03
	finalH := tbsltLerp(fissureH, prismH, jointMask)

	// Subtle sheared bevel shading across left/front/right prism faces.
	facetShade := 0.88 + 0.20*prismProfile
	col := tbsltMixRGB(tint.rockDark, tint.rockLight, 0.20+0.55*cTone+0.25*sTone)
	col = tbsltScaleRGB(col, facetShade*(0.88+0.20*striation+(microSpeck-0.5)*0.10))

	// Darken vertical fissures and horizontal cracks.
	jointCol := tbsltScaleRGB(tint.jointColor, 0.85+0.28*fineRock)
	finalCol := tbsltMixRGB(jointCol, col, jointMask)

	// Roughness: sharper cleaved basalt prism faces, rougher cracks.
	faceRough := 0.64 + tint.roughOffset + (fineRock-0.5)*0.10 + (1.0-prismProfile)*0.12
	finalRough := tbsltLerp(0.93, faceRough, jointMask)

	// Mossy / weathered ledges accumulating right above horizontal cooling joints and in vertical seams.
	wearStrength := tbsltClamp(opts.Wear+tint.mossBoost, 0, 1)
	if wearStrength > 0.001 {
		mossNoise := tbsltPeriodicFBM(u, v, tbsltMaxInt(6, cols*2), tbsltMaxInt(4, rows*2), 3, seed^0x510e527f)
		mossFine := tbsltPeriodicFBM(u, v, tbsltMaxInt(8, rep*10), tbsltMaxInt(8, rep*10), 2, seed^0x1f83d9ab)
		// Ledge band sits near the top of each horizontal crack (small fy or near 1-fy).
		ledgeZone := 1.0 - tbsltSmoothstep(horizJointW*0.5, horizJointW+0.16+0.14*wearStrength, fy)
		seamZone := 1.0 - tbsltSmoothstep(0.0, vertJointW+0.09*wearStrength, vertEdge)
		mossSignal := math.Max(ledgeZone*0.82, seamZone*0.60) + mossNoise*0.42 + (mossFine-0.5)*0.16
		thresh := 0.90 - 0.55*wearStrength
		mossMask := tbsltSmoothstep(thresh, thresh+0.22, mossSignal) * tbsltClamp(wearStrength*1.3, 0, 1)
		if mossMask > 0.001 {
			mCol := tbsltMixRGB(tint.wearColorA, tint.wearColorB, mossFine)
			finalCol = tbsltMixRGB(finalCol, mCol, mossMask*0.84)
			finalH += mossMask * (0.025 + 0.015*mossFine)
			finalRough = tbsltLerp(finalRough, 0.92, mossMask*0.88)
		}
	}

	cavity := tbsltClamp((1.0-jointMask)*0.94, 0, 1)
	return tbsltPixelSample{
		color:     tbsltClampRGB(finalCol),
		height:    tbsltClamp(finalH, 0, 1),
		roughness: tbsltClamp(finalRough, 0.08, 1.0),
		cavity:    cavity,
	}
}

// tbsltPeriodicHexVoronoi computes exact polygonal Voronoi distance on a staggered hexagonal lattice
// strictly periodic on [0, 1) x [0, 1). rows must be even and >= 4; cols must be >= 3.
func tbsltPeriodicHexVoronoi(u, v float64, cols, rows int, jitter float64, seed uint64) tbsltHexCell {
	invCols := 1.0 / float64(cols)
	invRows := 1.0 / float64(rows)

	baseY := int(math.Floor(v * float64(rows)))

	type siteInfo struct {
		dx, dy float64
		dist2  float64
		hash   uint64
	}
	var sites [9]siteInfo
	count := 0
	bestIdx := 0
	bestDist2 := math.MaxFloat64

	for dy := -1; dy <= 1; dy++ {
		iy := tbsltMod(baseY+dy, rows)
		rowShift := 0.0
		if (iy & 1) == 1 {
			rowShift = 0.5
		}
		baseX := int(math.Floor(u*float64(cols) - rowShift))
		for dx := -1; dx <= 1; dx++ {
			ix := tbsltMod(baseX+dx, cols)
			h := tbsltHash2D(ix, iy, seed)
			jx := (tbsltHashUnit(h^0x9e3779b97f4a7c15) - 0.5) * 2.0 * jitter
			jy := (tbsltHashUnit(h^0xc2b2ae3d27d4eb4f) - 0.5) * 2.0 * jitter

			cx := tbsltWrap01((float64(ix) + rowShift + 0.5 + jx) * invCols)
			cy := tbsltWrap01((float64(iy) + 0.5 + jy) * invRows)

			ddx := tbsltPeriodicDelta(u, cx)
			ddy := tbsltPeriodicDelta(v, cy)
			d2 := ddx*ddx + ddy*ddy

			sites[count] = siteInfo{dx: ddx, dy: ddy, dist2: d2, hash: h}
			if d2 < bestDist2 {
				bestDist2 = d2
				bestIdx = count
			}
			count++
		}
	}

	best := sites[bestIdx]
	edgeDist := math.MaxFloat64
	for i := 0; i < count; i++ {
		if i == bestIdx {
			continue
		}
		ox := sites[i].dx - best.dx
		oy := sites[i].dy - best.dy
		oLen := math.Hypot(ox, oy)
		if oLen < 1e-12 {
			continue
		}
		mx := 0.5 * (best.dx + sites[i].dx)
		my := 0.5 * (best.dy + sites[i].dy)
		d := (mx*ox + my*oy) / oLen
		if d < edgeDist {
			edgeDist = d
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	return tbsltHexCell{
		distToCenter: math.Sqrt(best.dist2),
		edgeDist:     edgeDist,
		cellHash:     best.hash,
		dx:           best.dx,
		dy:           best.dy,
	}
}

// tbsltPeriodicVoronoi computes strictly periodic 2D Voronoi F1/F2 on [0, 1) x [0, 1).
func tbsltPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) tbsltVoronoiCell {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	invX := 1.0 / float64(px)
	invY := 1.0 / float64(py)
	baseX := int(math.Floor(u * float64(px)))
	baseY := int(math.Floor(v * float64(py)))

	f1 := math.MaxFloat64
	f2 := math.MaxFloat64
	var bestHash uint64
	var bestDX, bestDY float64

	for dy := -1; dy <= 1; dy++ {
		iy := tbsltMod(baseY+dy, py)
		for dx := -1; dx <= 1; dx++ {
			ix := tbsltMod(baseX+dx, px)
			h := tbsltHash2D(ix, iy, seed)
			jx := 0.5 + (tbsltHashUnit(h^0x9e3779b97f4a7c15)-0.5)*jitter
			jy := 0.5 + (tbsltHashUnit(h^0xc2b2ae3d27d4eb4f)-0.5)*jitter

			cx := tbsltWrap01((float64(ix) + jx) * invX)
			cy := tbsltWrap01((float64(iy) + jy) * invY)

			ddx := tbsltPeriodicDelta(u, cx)
			ddy := tbsltPeriodicDelta(v, cy)
			d := math.Hypot(ddx, ddy)

			if d < f1 {
				f2 = f1
				f1 = d
				bestHash = h
				bestDX = ddx
				bestDY = ddy
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return tbsltVoronoiCell{
		f1:       f1,
		f2:       f2,
		cellHash: bestHash,
		dx:       bestDX,
		dy:       bestDY,
	}
}

func tbsltComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tbsltMod(y, h)*w+tbsltMod(x, w)]
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := max(strength*(float64(w)/512.0), strength*0.5)
	scaleY := max(strength*(float64(h)/512.0), strength*0.5)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tl := sample(x-1, y-1)
			tc := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			bc := sample(x, y+1)
			br := sample(x+1, y+1)

			gx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			gy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -gx * scaleX
			ny := gy * scaleY // OpenGL +Y up convention
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tbsltToByte(nx*0.5 + 0.5),
				G: tbsltToByte(ny*0.5 + 0.5),
				B: tbsltToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tbsltComputeAO(heightBuf, cavityBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tbsltMod(y, h)*w+tbsltMod(x, w)]
	}

	r1 := tbsltMaxInt(1, min(w, h)/128)
	r2 := tbsltMaxInt(2, min(w, h)/48)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1, y+off[1]*r1) - h0
				if dh1 > 0 {
					occ += dh1 * 1.15
				}
				dh2 := sample(x+off[0]*r2, y+off[1]*r2) - h0
				if dh2 > 0 {
					occ += dh2 * 0.65
				}
			}
			occ /= float64(len(offsets))

			ao := 1.0 - tbsltClamp(occ*2.4+cavityBuf[idx]*0.48, 0, 0.88)
			img.SetGray(x, y, color.Gray{Y: tbsltToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tbsltComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}

	var sum float64
	var count int
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += tbsltRGBDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += tbsltRGBDiff(c0, c1)
		count++
	}
	return sum / float64(count)
}

func tbsltRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tbsltPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for o := 0; o < octaves; o++ {
		sum += amp * tbsltPeriodicNoise(u, v, fx, fy, seed+uint64(o)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tbsltPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	xf := u * float64(px)
	yf := v * float64(py)
	x0 := int(math.Floor(xf))
	y0 := int(math.Floor(yf))
	tx := xf - float64(x0)
	ty := yf - float64(y0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := tbsltMod(x0, px)
	ix1 := tbsltMod(x0+1, px)
	iy0 := tbsltMod(y0, py)
	iy1 := tbsltMod(y0+1, py)

	n00 := tbsltHashUnit(tbsltHash2D(ix0, iy0, seed))
	n10 := tbsltHashUnit(tbsltHash2D(ix1, iy0, seed))
	n01 := tbsltHashUnit(tbsltHash2D(ix0, iy1, seed))
	n11 := tbsltHashUnit(tbsltHash2D(ix1, iy1, seed))

	nx0 := tbsltLerp(n00, n10, sx)
	nx1 := tbsltLerp(n01, n11, sx)
	return tbsltLerp(nx0, nx1, sy)
}

func tbsltHash2D(x, y int, seed uint64) uint64 {
	h := seed
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h ^= uint64(int64(y)) * 0xc2b2ae3d27d4eb4f
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func tbsltHashUnit(h uint64) float64 {
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tbsltPeriodicDelta(a, b float64) float64 {
	d := b - a
	if d > 0.5 {
		d -= 1.0
	} else if d < -0.5 {
		d += 1.0
	}
	return d
}

func tbsltWrap01(v float64) float64 {
	r := math.Mod(v, 1.0)
	if r < 0 {
		r += 1.0
	}
	if r >= 1.0 {
		r = 0
	}
	return r
}

func tbsltMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbsltMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tbsltLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbsltClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tbsltSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tbsltClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tbsltMixRGB(a, b tbsltRGB, t float64) tbsltRGB {
	t = tbsltClamp(t, 0, 1)
	return tbsltRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbsltScaleRGB(c tbsltRGB, s float64) tbsltRGB {
	return tbsltRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tbsltClampRGB(c tbsltRGB) tbsltRGB {
	return tbsltRGB{
		r: tbsltClamp(c.r, 0, 1),
		g: tbsltClamp(c.g, 0, 1),
		b: tbsltClamp(c.b, 0, 1),
	}
}

func tbsltLuma(c tbsltRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tbsltToByte(v float64) uint8 {
	v = tbsltClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tbsltRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tbsltWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tbsltCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbsltCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
