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
	"strconv"
	"strings"
)

var TexhexpaverCommand = &clikit.Command{
	Name:    "texhexpaver",
	Summary: "Synthesize seamless procedural hexagonal concrete sidewalk pavers, Mediterranean terracotta hex tiles, and mossy weathered park path hex stones PBR textures",
	Define:  thxpvDefine,
}

const (
	thxpvDefaultStyle  = "concrete"
	thxpvDefaultSize   = 512
	thxpvMinSize       = 16
	thxpvMaxSize       = 2048
	thxpvDefaultRepeat = 4
	thxpvMinRepeat     = 2
	thxpvMaxRepeat     = 16
	thxpvDefaultWear   = 0.35
	thxpvDefaultSeed   = int64(42)
)

var thxpvValidStyles = []string{"concrete", "terracotta", "mossy"}

type thxpvRGB struct {
	r, g, b float64
}

type thxpvStyleSpec struct {
	name            string
	paverA          thxpvRGB
	paverB          thxpvRGB
	paverAccent     thxpvRGB
	glazeA          thxpvRGB
	glazeB          thxpvRGB
	jointColor      thxpvRGB
	mossColorA      thxpvRGB
	mossColorB      thxpvRGB
	baseRoughness   float64
	glazeRoughness  float64
	jointRoughness  float64
	glazeChance     float64
	jointHalf       float64
	chamferWidth    float64
	cornerRound     float64
	jitter          float64
	warpAmp         float64
	mossStrength    float64
	normalStrength  float64
	speckleStrength float64
	rimDarken       float64
}

type thxpvOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB thxpvRGB
	Wear    float64
	Seed    int64
}

type thxpvOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type thxpvReport struct {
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
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	JointFraction    float64 `json:"jointFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type thxpvResult struct {
	clikit.Result
	thxpvReport
}

type thxpvMaps struct {
	albedo        *image.NRGBA
	normal        *image.NRGBA
	roughness     *image.Gray
	ao            *image.Gray
	height        *image.Gray
	meanLuma      float64
	meanRough     float64
	meanAO        float64
	jointFraction float64
	seamDiff      float64
}

type thxpvHexSample struct {
	paverMask float64 // 0 in mortar/joint, 1 on paver face
	chamfer   float64 // 0..1 chamfered/beveled elevation profile
	edgeDist  float64 // distance to nearest hex boundary
	cellHash  uint64  // deterministic per-hex hash
	localU    float64 // local X offset inside hex (-0.5..0.5)
	localV    float64 // local Y offset inside hex (-0.5..0.5)
}

type thxpvPixelSample struct {
	col       thxpvRGB
	height    float64
	roughness float64
	paverMask float64
}

func thxpvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&out, "o", "", "output directory or primary albedo PNG `path` for PBR maps (required)")
	fs.StringVar(&styleStr, "style", thxpvDefaultStyle, "hexagonal paver `style` ("+strings.Join(thxpvValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, thxpvDefaultSize, thxpvMinSize, thxpvMaxSize)
	fs.IntVar(&repeat, "repeat", thxpvDefaultRepeat, fmt.Sprintf("periodic hex grid `repeat` count per tile (%d..%d)", thxpvMinRepeat, thxpvMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex paver albedo tint")
	fs.Float64Var(&wear, "wear", thxpvDefaultWear, "surface wear, edge chipping, and weathering `wear` factor (0..1)")
	fs.Int64Var(&seed, "seed", thxpvDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex hexpaver takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex hexpaver requires -o <dir-or-file.png>")
		}

		spec, err := thxpvResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := thxpvCheckIntRange("repeat", repeat, thxpvMinRepeat, thxpvMaxRepeat); err != nil {
			return err
		}
		if err := thxpvCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		var (
			hasTint  bool
			tintRGB  thxpvRGB
			normTint string
		)
		if strings.TrimSpace(tintStr) != "" {
			tintRGB, normTint, err = thxpvParseHexTint(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
		}

		opts := thxpvOptions{
			Style:   spec.name,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normTint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		paths, err := thxpvResolvePaths(out)
		if err != nil {
			return err
		}

		maps := thxpvSynthesize(opts, spec)
		if err := thxpvWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := thxpvWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := thxpvWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := thxpvWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := thxpvWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := thxpvReport{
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
			MeanLuminance:    thxpvRound4(maps.meanLuma),
			MeanRoughness:    thxpvRound4(maps.meanRough),
			MeanAO:           thxpvRound4(maps.meanAO),
			JointFraction:    thxpvRound4(maps.jointFraction),
			SeamlessEdgeDiff: thxpvRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := thxpvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texhexpaver"},
			thxpvReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, joints=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.JointFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thxpvResolveStyle(raw string) (thxpvStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "concrete":
		return thxpvStyleSpec{
			name:            "concrete",
			paverA:          thxpvRGB{0.61, 0.62, 0.61},
			paverB:          thxpvRGB{0.48, 0.50, 0.51},
			paverAccent:     thxpvRGB{0.66, 0.64, 0.60},
			jointColor:      thxpvRGB{0.24, 0.23, 0.21},
			mossColorA:      thxpvRGB{0.18, 0.27, 0.13},
			mossColorB:      thxpvRGB{0.26, 0.36, 0.17},
			baseRoughness:   0.74,
			glazeRoughness:  0.74,
			jointRoughness:  0.90,
			glazeChance:     0.0,
			jointHalf:       0.030,
			chamferWidth:    0.075,
			cornerRound:     0.028,
			jitter:          0.0,
			warpAmp:         0.0014,
			mossStrength:    0.04,
			normalStrength:  3.6,
			speckleStrength: 0.16,
			rimDarken:       0.08,
		}, nil
	case "terracotta":
		return thxpvStyleSpec{
			name:            "terracotta",
			paverA:          thxpvRGB{0.68, 0.34, 0.22},
			paverB:          thxpvRGB{0.77, 0.46, 0.29},
			paverAccent:     thxpvRGB{0.82, 0.57, 0.40},
			glazeA:          thxpvRGB{0.17, 0.37, 0.48},
			glazeB:          thxpvRGB{0.84, 0.80, 0.71},
			jointColor:      thxpvRGB{0.70, 0.65, 0.57},
			mossColorA:      thxpvRGB{0.18, 0.27, 0.13},
			mossColorB:      thxpvRGB{0.26, 0.36, 0.17},
			baseRoughness:   0.58,
			glazeRoughness:  0.20,
			jointRoughness:  0.84,
			glazeChance:     0.24,
			jointHalf:       0.040,
			chamferWidth:    0.085,
			cornerRound:     0.042,
			jitter:          0.008,
			warpAmp:         0.0022,
			mossStrength:    0.0,
			normalStrength:  3.4,
			speckleStrength: 0.10,
			rimDarken:       0.14,
		}, nil
	case "mossy":
		return thxpvStyleSpec{
			name:            "mossy",
			paverA:          thxpvRGB{0.44, 0.43, 0.39},
			paverB:          thxpvRGB{0.31, 0.33, 0.32},
			paverAccent:     thxpvRGB{0.52, 0.48, 0.40},
			jointColor:      thxpvRGB{0.13, 0.11, 0.08},
			mossColorA:      thxpvRGB{0.15, 0.28, 0.10},
			mossColorB:      thxpvRGB{0.30, 0.43, 0.15},
			baseRoughness:   0.68,
			glazeRoughness:  0.68,
			jointRoughness:  0.88,
			glazeChance:     0.0,
			jointHalf:       0.052,
			chamferWidth:    0.115,
			cornerRound:     0.068,
			jitter:          0.055,
			warpAmp:         0.0065,
			mossStrength:    0.72,
			normalStrength:  4.1,
			speckleStrength: 0.18,
			rimDarken:       0.16,
		}, nil
	default:
		return thxpvStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(thxpvValidStyles, ", "))
	}
}

func thxpvParseHexTint(raw string) (thxpvRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return thxpvRGB{}, "", fmt.Errorf("expected 6-digit hex color #RRGGBB, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return thxpvRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return thxpvRGB{r: r, g: g, b: b}, "#" + strings.ToLower(s), nil
}

func thxpvResolvePaths(out string) (thxpvOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return thxpvOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return thxpvOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return thxpvOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return thxpvOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func thxpvSynthesize(opts thxpvOptions, spec thxpvStyleSpec) thxpvMaps {
	w, h := opts.Width, opts.Height
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, w*h)
	paverMaskBuf := make([]float64, w*h)

	var sumLuma, sumRough, sumJoint float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			px := thxpvEvaluatePixel(u, v, opts, spec)

			idx := y*w + x
			heightBuf[idx] = px.height
			paverMaskBuf[idx] = px.paverMask

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: thxpvToByte(px.col.r),
				G: thxpvToByte(px.col.g),
				B: thxpvToByte(px.col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: thxpvToByte(px.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: thxpvToByte(px.height)})

			sumLuma += thxpvLuma(px.col)
			sumRough += px.roughness
			if px.paverMask < 0.5 {
				sumJoint += 1.0
			}
		}
	}

	normalImg := thxpvComputeNormals(heightBuf, w, h, spec.normalStrength)
	aoImg, meanAO := thxpvComputeAO(heightBuf, paverMaskBuf, w, h)
	seamDiff := thxpvComputeSeamDiff(albedoImg)

	total := float64(w * h)
	return thxpvMaps{
		albedo:        albedoImg,
		normal:        normalImg,
		roughness:     roughImg,
		ao:            aoImg,
		height:        heightImg,
		meanLuma:      sumLuma / total,
		meanRough:     sumRough / total,
		meanAO:        meanAO,
		jointFraction: sumJoint / total,
		seamDiff:      seamDiff,
	}
}

func thxpvEvaluatePixel(u, v float64, opts thxpvOptions, spec thxpvStyleSpec) thxpvPixelSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Strictly periodic domain warp for hand-laid joint irregularity.
	warpFreq := thxpvMaxInt(4, rep*2)
	wx := thxpvPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := thxpvPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpScale := spec.warpAmp * (1.0 + 0.85*opts.Wear)
	wu := thxpvWrap01(u + wx*warpScale)
	wv := thxpvWrap01(v + wy*warpScale)

	hx := thxpvSampleHexGrid(wu, wv, rep, opts.Wear, spec, seed)

	// Deterministic per-paver attributes.
	h1 := thxpvHashUnit(hx.cellHash ^ 0x1111111111111111)
	h2 := thxpvHashUnit(hx.cellHash ^ 0x2222222222222222)
	h3 := thxpvHashUnit(hx.cellHash ^ 0x3333333333333333)
	h4 := thxpvHashUnit(hx.cellHash ^ 0x4444444444444444)
	h5 := thxpvHashUnit(hx.cellHash ^ 0x5555555555555555)
	h6 := thxpvHashUnit(hx.cellHash ^ 0x6666666666666666)

	isGlazed := spec.glazeChance > 0 && h6 < spec.glazeChance

	// Strictly periodic multi-scale mineral grain, clay streaks, and fine aggregate speckle.
	coarseFreq := thxpvMaxInt(4, rep*2)
	fineFreq := thxpvMaxInt(12, rep*8)
	speckleFreq := thxpvMaxInt(24, rep*16)

	macroNoise := thxpvPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x1337beef)
	microNoise := thxpvPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x517cc1b7)
	speckle := thxpvPeriodicValueNoise(u, v, speckleFreq, speckleFreq, seed^0x6a09e667)

	// Per-paver base albedo.
	var paverCol thxpvRGB
	if isGlazed {
		if h1 < 0.62 {
			paverCol = thxpvScaleRGB(spec.glazeA, 0.90+0.20*h2)
		} else {
			paverCol = thxpvScaleRGB(spec.glazeB, 0.92+0.16*h2)
		}
		// Subtle hand-brushed ceramic glaze pooling along tile rims.
		rimBand := 1.0 - thxpvSmoothstep(0.03, 0.16, hx.edgeDist)
		paverCol = thxpvScaleRGB(paverCol, 1.0-0.14*rimBand+(macroNoise-0.5)*0.08)
	} else {
		paverCol = thxpvMixRGB(spec.paverA, spec.paverB, h1)
		if h2 > 0.60 {
			paverCol = thxpvMixRGB(paverCol, spec.paverAccent, (h2-0.60)/0.40*0.58)
		}
		// Kiln rim / chamfer edge darkening.
		rimBand := 1.0 - thxpvSmoothstep(0.02, 0.14, hx.edgeDist)
		paverCol = thxpvScaleRGB(paverCol, 1.0-spec.rimDarken*rimBand)
		paverCol = thxpvScaleRGB(paverCol, 0.89+0.22*macroNoise+(microNoise-0.5)*0.11+(speckle-0.5)*spec.speckleStrength)
	}

	if opts.HasTint {
		luma := thxpvLuma(paverCol)
		tinted := thxpvScaleRGB(opts.TintRGB, 0.38+1.25*luma)
		mixWeight := 0.65
		if isGlazed {
			mixWeight = 0.45
		}
		paverCol = thxpvMixRGB(paverCol, tinted, mixWeight)
	}

	// Subtle per-paver settling elevation and planar tilt.
	settleAmp := 0.08 + 0.09*opts.Wear
	if spec.name == "mossy" {
		settleAmp *= 1.45
	}
	paverHeightOffset := (h3 - 0.5) * settleAmp
	tilt := (h4-0.5)*0.07*hx.localU + (h5-0.5)*0.07*hx.localV

	// Joint / mortar bed height and color.
	jointNoise := thxpvPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x7777aaaa)
	jointH := 0.16 + (jointNoise-0.5)*0.05 - opts.Wear*0.04
	jointCol := thxpvScaleRGB(spec.jointColor, 0.82+0.30*jointNoise)
	if opts.Wear > 0.01 {
		// Foot-traffic dirt and damp silt darken joints with wear.
		jointCol = thxpvScaleRGB(jointCol, 1.0-0.22*opts.Wear)
	}

	// Paver top elevation with micro-porosity or ceramic glaze ripple.
	var topMicro float64
	if isGlazed {
		topMicro = (macroNoise-0.5)*0.025 + (microNoise-0.5)*0.010
	} else {
		topMicro = (macroNoise-0.5)*0.055 + (microNoise-0.5)*0.032 + (speckle-0.5)*0.016
	}
	paverTopH := 0.68 + paverHeightOffset + tilt + topMicro

	// Concrete / stone micro-pitting and edge chipping driven by wear.
	var chipMask float64
	if opts.Wear > 0.001 {
		chipNoise := thxpvPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x1f83d9ab)
		shoulder := 1.0 - thxpvSmoothstep(0.02, 0.14, hx.edgeDist)
		chipMask = shoulder * thxpvSmoothstep(0.56-0.20*opts.Wear, 0.84, chipNoise) * opts.Wear
		paverTopH -= chipMask * 0.14
		if isGlazed {
			// Chipped glaze reveals underlying warm terracotta clay body.
			paverCol = thxpvMixRGB(paverCol, spec.paverA, thxpvClamp(chipMask*1.6, 0, 0.90))
		} else {
			paverCol = thxpvScaleRGB(paverCol, 1.0-0.15*chipMask)
		}
	}

	// Subtle weathering grime / efflorescence patches across sidewalk pavers.
	if opts.Wear > 0.001 {
		grimeField := thxpvPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0xbb67ae85)
		grimeMask := thxpvSmoothstep(0.55, 0.88, grimeField) * opts.Wear
		if spec.name == "concrete" {
			// Urban grime darkens low spots while faint pale efflorescence dusts dry faces.
			paverCol = thxpvScaleRGB(paverCol, 1.0-0.14*grimeMask)
		} else if spec.name == "mossy" {
			// Pale lichen flecks on weathered stone tops.
			lichenField := thxpvPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x3c6ef372)
			lichenMask := thxpvSmoothstep(0.66, 0.86, lichenField) * thxpvSmoothstep(0.10, 0.24, hx.edgeDist) * (0.35 + 0.65*opts.Wear)
			if lichenMask > 0.001 {
				lichenCol := thxpvRGB{0.62, 0.66, 0.50}
				paverCol = thxpvMixRGB(paverCol, lichenCol, lichenMask*0.42)
			}
		}
	}

	baseH := thxpvLerp(jointH, paverTopH, hx.chamfer)

	// Paver roughness (glazed tiles stay glossy except where scuffed/chipped; concrete/stone matte with foot-polished centers).
	var paverRough float64
	if isGlazed {
		scuffNoise := thxpvPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0xa54ff53a)
		scuff := thxpvSmoothstep(0.52, 0.82, scuffNoise) * opts.Wear * 0.28
		paverRough = spec.glazeRoughness + (h2-0.5)*0.05 + scuff + chipMask*0.42
		paverRough = thxpvClamp(paverRough, 0.12, 0.72)
	} else {
		centerPolish := thxpvSmoothstep(0.14, 0.36, hx.edgeDist) * opts.Wear * 0.09
		paverRough = spec.baseRoughness + (h2-0.5)*0.08 + (microNoise-0.5)*0.10 + (speckle-0.5)*0.05 - centerPolish + chipMask*0.14
		paverRough = thxpvClamp(paverRough, 0.36, 0.94)
	}

	jointRough := thxpvClamp(spec.jointRoughness+(jointNoise-0.5)*0.10, 0.55, 0.96)

	col := thxpvMixRGB(jointCol, paverCol, hx.paverMask)
	rough := thxpvLerp(jointRough, paverRough, hx.paverMask)

	// Crevice moss creeping from hex joints onto weathered paver edges.
	effMoss := spec.mossStrength * (0.60 + 0.75*opts.Wear)
	if effMoss > 0.015 {
		mossField := thxpvPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x5be0cd19)
		mossFine := thxpvPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x243f6a88)
		creviceZone := 1.0 - thxpvSmoothstep(0.01, 0.14+0.12*effMoss, hx.edgeDist)
		mossSignal := creviceZone*0.78 + mossField*0.46 + (mossFine-0.5)*0.18
		threshold := 0.96 - effMoss*0.56
		mossMask := thxpvSmoothstep(threshold, threshold+0.20, mossSignal) * thxpvClamp(effMoss*1.25, 0, 1)
		if mossMask > 0.001 {
			mossCol := thxpvMixRGB(spec.mossColorA, spec.mossColorB, mossFine)
			col = thxpvMixRGB(col, mossCol, mossMask*0.88)
			baseH += mossMask * (0.045 + 0.025*mossFine)
			rough = thxpvLerp(rough, 0.86, mossMask*0.80)
		}
	}

	return thxpvPixelSample{
		col:       thxpvClampRGB(col),
		height:    thxpvClamp(baseH, 0.0, 1.0),
		roughness: thxpvClamp(rough, 0.08, 0.97),
		paverMask: hx.paverMask,
	}
}

// thxpvSampleHexGrid evaluates a strictly periodic staggered hexagonal paver lattice on [0, 1) x [0, 1).
// Exact perpendicular bisector distances yield crisp straight hex edges and uniform joint widths.
func thxpvSampleHexGrid(u, v float64, repeat int, wear float64, spec thxpvStyleSpec, seed uint64) thxpvHexSample {
	nx := repeat * 2
	// Choose an even vertical row count closest to the regular hexagon aspect ratio (2 / sqrt(3)).
	halfRows := int(math.Round(float64(nx) / math.Sqrt(3.0)))
	if halfRows < 1 {
		halfRows = 1
	}
	ny := halfRows * 2
	rowScale := float64(nx) / float64(ny) // isotropic Y distance per row in X-pitch units

	lx := thxpvWrap01(u) * float64(nx)
	ly := thxpvWrap01(v) * float64(ny)
	ix0 := int(math.Floor(lx))
	iy0 := int(math.Floor(ly))

	type thxpvCand struct {
		dx, dy float64
		distSq float64
		hash   uint64
	}

	var cands [25]thxpvCand
	count := 0
	bestIdx := 0
	bestDistSq := 1e18

	jitterAmp := spec.jitter * (0.65 + 0.70*wear)

	for oy := -2; oy <= 2; oy++ {
		iy := iy0 + oy
		wy := thxpvMod(iy, ny)
		stagger := 0.5 * float64(wy&1)
		for ox := -2; ox <= 2; ox++ {
			ix := ix0 + ox
			wx := thxpvMod(ix, nx)
			h := thxpvHash2D(wx, wy, seed^0x517cc1b727220a95)

			var jx, jy float64
			if jitterAmp > 0 {
				jx = (thxpvHashUnit(h^0x123456789abcdef0) - 0.5) * jitterAmp
				jy = (thxpvHashUnit(h^0xfedcba9876543210) - 0.5) * jitterAmp
			}

			cx := float64(ix) + stagger + jx
			cy := float64(iy) + jy
			dx := lx - cx
			dy := (ly - cy) * rowScale
			d2 := dx*dx + dy*dy

			cands[count] = thxpvCand{dx: dx, dy: dy, distSq: d2, hash: h}
			if d2 < bestDistSq {
				bestDistSq = d2
				bestIdx = count
			}
			count++
		}
	}

	best := cands[bestIdx]
	d1 := 1e9
	d2 := 1e9

	// Perpendicular distance from P to the bisector between the nearest hex center and each neighbor.
	for i := 0; i < count; i++ {
		if i == bestIdx {
			continue
		}
		mx := best.dx - cands[i].dx
		my := best.dy - cands[i].dy
		mLen := math.Hypot(mx, my)
		if mLen < 1e-9 {
			continue
		}
		dEdge := (cands[i].distSq - best.distSq) / (2.0 * mLen)
		if dEdge < d1 {
			d2 = d1
			d1 = dEdge
		} else if dEdge < d2 {
			d2 = dEdge
		}
	}

	// Order-independent smooth minimum of the two closest edges subtly rounds the 6 hex corners.
	edgeDist := d1
	k := spec.cornerRound * (1.0 + 0.45*wear)
	if k > 1e-6 && d2 < 1e8 {
		edgeDist = thxpvSmoothMin(d1, d2, k)
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	jointHalf := spec.jointHalf * (1.0 + 0.25*wear)
	paverMask := thxpvSmoothstep(jointHalf*0.75, jointHalf*1.25, edgeDist)

	chamferEnd := jointHalf + spec.chamferWidth*(1.0+0.30*wear)
	chamfer := thxpvSmoothstep(jointHalf*0.72, chamferEnd, edgeDist)
	if spec.name == "concrete" {
		// Architectural concrete pavers have a crisp, flatter chamfer profile.
		chamfer = math.Pow(chamfer, 0.85)
	} else {
		// Terracotta and mossy stones have slightly more pillowed shoulders.
		chamfer = math.Pow(chamfer, 0.68)
	}

	return thxpvHexSample{
		paverMask: paverMask,
		chamfer:   chamfer,
		edgeDist:  edgeDist,
		cellHash:  best.hash,
		localU:    thxpvClamp(best.dx, -0.5, 0.5),
		localV:    thxpvClamp(best.dy, -0.5, 0.5),
	}
}

func thxpvComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := thxpvMod(x, w)
		wy := thxpvMod(y, h)
		return heightBuf[wy*w+wx]
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := strength * (float64(w) / 512.0)
	if scaleX < strength*0.5 {
		scaleX = strength * 0.5
	}
	scaleY := strength * (float64(h) / 512.0)
	if scaleY < strength*0.5 {
		scaleY = strength * 0.5
	}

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
				R: thxpvToByte(nx*0.5 + 0.5),
				G: thxpvToByte(ny*0.5 + 0.5),
				B: thxpvToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func thxpvComputeAO(heightBuf, paverMaskBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[thxpvMod(y, h)*w+thxpvMod(x, w)]
	}

	n := min(w, h)
	r1 := thxpvMaxInt(1, n/128)
	r2 := thxpvMaxInt(2, n/48)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1, y+off[1]*r1) - hc
				if dh1 > 0 {
					occ += dh1 * 0.65
				}
				dh2 := sample(x+off[0]*r2, y+off[1]*r2) - hc
				if dh2 > 0 {
					occ += dh2 * 0.35
				}
			}
			occ = thxpvClamp(occ*0.55, 0, 0.85)
			creviceDark := (1.0 - paverMaskBuf[idx]) * 0.30
			ao := thxpvClamp(1.0-occ-creviceDark, 0.14, 1.0)
			img.SetGray(x, y, color.Gray{Y: thxpvToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func thxpvComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += thxpvRGBDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += thxpvRGBDiff(c0, c1)
		count++
	}
	return sum / count
}

func thxpvRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func thxpvPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * thxpvPeriodicValueNoise(u, v, fx, fy, seed^uint64(i+1)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func thxpvPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := thxpvWrap01(u) * float64(px)
	y := thxpvWrap01(v) * float64(py)
	x0 := thxpvMod(int(math.Floor(x)), px)
	y0 := thxpvMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	tx := fx * fx * fx * (fx*(fx*6-15) + 10)
	ty := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := thxpvHashUnit(thxpvHash2D(x0, y0, seed))
	n10 := thxpvHashUnit(thxpvHash2D(x1, y0, seed))
	n01 := thxpvHashUnit(thxpvHash2D(x0, y1, seed))
	n11 := thxpvHashUnit(thxpvHash2D(x1, y1, seed))

	nx0 := thxpvLerp(n00, n10, tx)
	nx1 := thxpvLerp(n01, n11, tx)
	return thxpvLerp(nx0, nx1, ty)
}

func thxpvHash2D(ix, iy int, seed uint64) uint64 {
	h := seed ^ (uint64(ix) * 0x9e3779b97f4a7c15) ^ (uint64(iy) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func thxpvHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func thxpvWritePNG(path string, img image.Image) error {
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

func thxpvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func thxpvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func thxpvMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func thxpvWrap01(x float64) float64 {
	return x - math.Floor(x)
}

func thxpvMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func thxpvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func thxpvLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func thxpvSmoothMin(a, b, k float64) float64 {
	h := math.Max(k-math.Abs(a-b), 0.0) / k
	return math.Min(a, b) - h*h*k*0.25
}

func thxpvSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := thxpvClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func thxpvMixRGB(a, b thxpvRGB, t float64) thxpvRGB {
	return thxpvRGB{
		r: thxpvLerp(a.r, b.r, t),
		g: thxpvLerp(a.g, b.g, t),
		b: thxpvLerp(a.b, b.b, t),
	}
}

func thxpvScaleRGB(c thxpvRGB, s float64) thxpvRGB {
	return thxpvRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func thxpvClampRGB(c thxpvRGB) thxpvRGB {
	return thxpvRGB{
		r: thxpvClamp(c.r, 0, 1),
		g: thxpvClamp(c.g, 0, 1),
		b: thxpvClamp(c.b, 0, 1),
	}
}

func thxpvLuma(c thxpvRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func thxpvToByte(v float64) uint8 {
	v = thxpvClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func thxpvRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
