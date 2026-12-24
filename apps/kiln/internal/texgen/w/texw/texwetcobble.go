package texw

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

var TexwetcobbleCommand = &clikit.Command{
	Name:    "texwetcobble",
	Summary: "Synthesize seamless procedural rain-soaked European fan-pattern, granite setts, and medieval puddled cobblestone PBR textures",
	Define:  twcblDefine,
}

const (
	twcblDefaultStyle  = "setts"
	twcblDefaultSize   = 512
	twcblMinSize       = 16
	twcblMaxSize       = 2048
	twcblDefaultRepeat = 4
	twcblMinRepeat     = 2
	twcblMaxRepeat     = 16
	twcblDefaultWear   = 0.35
	twcblDefaultSeed   = int64(42)
)

var twcblValidStyles = []string{"setts", "fan", "medieval"}

type twcblRGB struct {
	r, g, b float64
}

type twcblStyleSpec struct {
	name            string
	stoneA          twcblRGB
	stoneB          twcblRGB
	stoneAccent     twcblRGB
	mortarColor     twcblRGB
	puddleTint      twcblRGB
	mossColorA      twcblRGB
	mossColorB      twcblRGB
	baseRoughness   float64
	mortarRoughness float64
	puddleRoughness float64
	puddleBias      float64
	mossStrength    float64
	normalStrength  float64
	warpAmp         float64
	porosityDarken  float64
	speckleStrength float64
}

type twcblOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB twcblRGB
	Wear    float64
	Seed    int64
}

type twcblOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type twcblReport struct {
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
	PuddleFraction   float64 `json:"puddleFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type twcblResult struct {
	clikit.Result
	twcblReport
}

type twcblMaps struct {
	albedo         *image.NRGBA
	normal         *image.NRGBA
	roughness      *image.Gray
	ao             *image.Gray
	height         *image.Gray
	meanLuma       float64
	meanRough      float64
	meanAO         float64
	puddleFraction float64
	seamDiff       float64
}

type twcblStoneSample struct {
	stoneMask float64 // 0 in mortar/seam, 1 on stone face
	crown     float64 // 0..1 domed stone crown profile
	edgeDist  float64 // distance to nearest mortar joint
	stoneHash uint64  // deterministic per-stone hash
	localU    float64 // 0..1 local coordinate inside stone
	localV    float64 // 0..1 local coordinate inside stone
}

type twcblPixelSample struct {
	col        twcblRGB
	height     float64
	roughness  float64
	stoneMask  float64
	puddleMask float64
}

func twcblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", twcblDefaultStyle, "wet cobblestone pattern `style` ("+strings.Join(twcblValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, twcblDefaultSize, twcblMinSize, twcblMaxSize)
	fs.IntVar(&repeat, "repeat", twcblDefaultRepeat, fmt.Sprintf("periodic pattern `repeat` count per tile (%d..%d)", twcblMinRepeat, twcblMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex stone albedo tint")
	fs.Float64Var(&wear, "wear", twcblDefaultWear, "surface wear, edge rounding, and rainwater pooling `wear` factor (0..1)")
	fs.Int64Var(&seed, "seed", twcblDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex wetcobble takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex wetcobble requires -o <dir-or-file.png>")
		}

		spec, err := twcblResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := twcblCheckIntRange("repeat", repeat, twcblMinRepeat, twcblMaxRepeat); err != nil {
			return err
		}
		if err := twcblCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		var (
			hasTint  bool
			tintRGB  twcblRGB
			normTint string
		)
		if strings.TrimSpace(tintStr) != "" {
			tintRGB, normTint, err = twcblParseHexTint(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
		}

		opts := twcblOptions{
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

		paths, err := twcblResolvePaths(out)
		if err != nil {
			return err
		}

		maps := twcblSynthesize(opts, spec)
		if err := twcblWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := twcblWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := twcblWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := twcblWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := twcblWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := twcblReport{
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
			MeanLuminance:    twcblRound4(maps.meanLuma),
			MeanRoughness:    twcblRound4(maps.meanRough),
			MeanAO:           twcblRound4(maps.meanAO),
			PuddleFraction:   twcblRound4(maps.puddleFraction),
			SeamlessEdgeDiff: twcblRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := twcblResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texwetcobble"},
			twcblReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, puddles=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.PuddleFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twcblResolveStyle(raw string) (twcblStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "setts":
		return twcblStyleSpec{
			name:            "setts",
			stoneA:          twcblRGB{0.26, 0.27, 0.29},
			stoneB:          twcblRGB{0.16, 0.17, 0.20},
			stoneAccent:     twcblRGB{0.34, 0.33, 0.31},
			mortarColor:     twcblRGB{0.08, 0.08, 0.07},
			puddleTint:      twcblRGB{0.10, 0.12, 0.15},
			mossColorA:      twcblRGB{0.12, 0.21, 0.09},
			mossColorB:      twcblRGB{0.19, 0.29, 0.12},
			baseRoughness:   0.23,
			mortarRoughness: 0.48,
			puddleRoughness: 0.04,
			puddleBias:      0.34,
			mossStrength:    0.10,
			normalStrength:  3.8,
			warpAmp:         0.0032,
			porosityDarken:  0.76,
			speckleStrength: 0.18,
		}, nil
	case "fan":
		return twcblStyleSpec{
			name:            "fan",
			stoneA:          twcblRGB{0.33, 0.27, 0.27},
			stoneB:          twcblRGB{0.21, 0.20, 0.23},
			stoneAccent:     twcblRGB{0.41, 0.34, 0.30},
			mortarColor:     twcblRGB{0.09, 0.08, 0.07},
			puddleTint:      twcblRGB{0.11, 0.12, 0.14},
			mossColorA:      twcblRGB{0.14, 0.22, 0.10},
			mossColorB:      twcblRGB{0.22, 0.31, 0.14},
			baseRoughness:   0.20,
			mortarRoughness: 0.52,
			puddleRoughness: 0.04,
			puddleBias:      0.30,
			mossStrength:    0.14,
			normalStrength:  4.0,
			warpAmp:         0.0024,
			porosityDarken:  0.78,
			speckleStrength: 0.22,
		}, nil
	case "medieval":
		return twcblStyleSpec{
			name:            "medieval",
			stoneA:          twcblRGB{0.32, 0.30, 0.26},
			stoneB:          twcblRGB{0.19, 0.19, 0.18},
			stoneAccent:     twcblRGB{0.39, 0.34, 0.27},
			mortarColor:     twcblRGB{0.08, 0.07, 0.05},
			puddleTint:      twcblRGB{0.09, 0.11, 0.13},
			mossColorA:      twcblRGB{0.13, 0.25, 0.09},
			mossColorB:      twcblRGB{0.24, 0.36, 0.13},
			baseRoughness:   0.26,
			mortarRoughness: 0.58,
			puddleRoughness: 0.035,
			puddleBias:      0.42,
			mossStrength:    0.55,
			normalStrength:  4.3,
			warpAmp:         0.011,
			porosityDarken:  0.74,
			speckleStrength: 0.16,
		}, nil
	default:
		return twcblStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(twcblValidStyles, ", "))
	}
}

func twcblParseHexTint(raw string) (twcblRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return twcblRGB{}, "", fmt.Errorf("expected 6-digit hex color #RRGGBB, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return twcblRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return twcblRGB{r: r, g: g, b: b}, "#" + strings.ToLower(s), nil
}

func twcblResolvePaths(out string) (twcblOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return twcblOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return twcblOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return twcblOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return twcblOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func twcblSynthesize(opts twcblOptions, spec twcblStyleSpec) twcblMaps {
	w, h := opts.Width, opts.Height
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, w*h)
	stoneMaskBuf := make([]float64, w*h)
	puddleBuf := make([]float64, w*h)

	var sumLuma, sumRough, sumPuddle float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			px := twcblEvaluatePixel(u, v, opts, spec)

			idx := y*w + x
			heightBuf[idx] = px.height
			stoneMaskBuf[idx] = px.stoneMask
			puddleBuf[idx] = px.puddleMask

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: twcblToByte(px.col.r),
				G: twcblToByte(px.col.g),
				B: twcblToByte(px.col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: twcblToByte(px.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: twcblToByte(px.height)})

			sumLuma += twcblLuma(px.col)
			sumRough += px.roughness
			if px.puddleMask > 0.5 {
				sumPuddle += 1.0
			}
		}
	}

	normalImg := twcblComputeNormals(heightBuf, puddleBuf, w, h, spec.normalStrength)
	aoImg, meanAO := twcblComputeAO(heightBuf, stoneMaskBuf, puddleBuf, w, h)
	seamDiff := twcblComputeSeamDiff(albedoImg)

	total := float64(w * h)
	return twcblMaps{
		albedo:         albedoImg,
		normal:         normalImg,
		roughness:      roughImg,
		ao:             aoImg,
		height:         heightImg,
		meanLuma:       sumLuma / total,
		meanRough:      sumRough / total,
		meanAO:         meanAO,
		puddleFraction: sumPuddle / total,
		seamDiff:       seamDiff,
	}
}

func twcblEvaluatePixel(u, v float64, opts twcblOptions, spec twcblStyleSpec) twcblPixelSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Periodic domain warp for organic hand-laid joint wobble.
	warpFreq := twcblMaxInt(4, rep*2)
	wx := twcblPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := twcblPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpScale := spec.warpAmp * (1.0 + 0.65*opts.Wear)
	wu := twcblWrap01(u + wx*warpScale)
	wv := twcblWrap01(v + wy*warpScale)

	var st twcblStoneSample
	switch spec.name {
	case "fan":
		st = twcblSampleFan(wu, wv, rep, opts.Wear, seed)
	case "medieval":
		st = twcblSampleMedieval(wu, wv, rep, opts.Wear, seed)
	default:
		st = twcblSampleSetts(wu, wv, rep, opts.Wear, seed)
	}

	// Deterministic per-stone attributes.
	h1 := twcblHashUnit(st.stoneHash ^ 0x1111111111111111)
	h2 := twcblHashUnit(st.stoneHash ^ 0x2222222222222222)
	h3 := twcblHashUnit(st.stoneHash ^ 0x3333333333333333)
	h4 := twcblHashUnit(st.stoneHash ^ 0x4444444444444444)
	h5 := twcblHashUnit(st.stoneHash ^ 0x5555555555555555)

	// Per-stone mineral base albedo.
	stoneCol := twcblMixRGB(spec.stoneA, spec.stoneB, h1)
	if h2 > 0.58 {
		stoneCol = twcblMixRGB(stoneCol, spec.stoneAccent, (h2-0.58)/0.42*0.60)
	}
	if opts.HasTint {
		// Apply user tint while preserving per-stone mineral lightness variation.
		luma := twcblLuma(stoneCol)
		tinted := twcblScaleRGB(opts.TintRGB, 0.35+1.35*luma)
		stoneCol = twcblMixRGB(stoneCol, tinted, 0.68)
	}

	// Strictly periodic multi-scale rock grain and granite crystalline speckle.
	coarseFreq := twcblMaxInt(4, rep*2)
	fineFreq := twcblMaxInt(12, rep*8)
	speckleFreq := twcblMaxInt(24, rep*16)

	macroNoise := twcblPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x1337beef)
	microNoise := twcblPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x517cc1b7)
	speckle := twcblPeriodicValueNoise(u, v, speckleFreq, speckleFreq, seed^0x6a09e667)

	stoneCol = twcblScaleRGB(stoneCol, 0.88+0.24*macroNoise+(microNoise-0.5)*0.10+(speckle-0.5)*spec.speckleStrength)

	// Per-stone height offset, subtle planar tilt, and worn crown polish.
	stoneHeightOffset := (h3 - 0.5) * (0.14 + 0.08*opts.Wear)
	tilt := (h4-0.5)*0.08*(st.localU-0.5) + (h5-0.5)*0.08*(st.localV-0.5)

	// Mortar bed elevation with damp silt roughness.
	mortarNoise := twcblPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x7777aaaa)
	mortarH := 0.14 + (mortarNoise-0.5)*0.06 - opts.Wear*0.04

	// Stone face elevation with rounded/crowned profile.
	stoneTopH := 0.62 + stoneHeightOffset + tilt + (macroNoise-0.5)*0.07 + (microNoise-0.5)*0.04 + (speckle-0.5)*0.015

	// Edge chipping and traffic wear along stone shoulders.
	if opts.Wear > 0.001 {
		chipNoise := twcblPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x1f83d9ab)
		shoulder := 1.0 - twcblSmoothstep(0.02, 0.16, st.edgeDist)
		chip := shoulder * twcblSmoothstep(0.55-0.18*opts.Wear, 0.82, chipNoise) * opts.Wear
		stoneTopH -= chip * 0.12
		stoneCol = twcblScaleRGB(stoneCol, 1.0-0.16*chip)
	}

	baseH := twcblLerp(mortarH, stoneTopH, st.crown)

	// Rain-slicked wetness variation across stone crowns (glossy polished peaks, slightly rougher micro-pits).
	wetField := twcblPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0xbb67ae85)
	crownGloss := twcblSmoothstep(0.45, 0.95, st.crown) * (0.25 + 0.55*opts.Wear)
	stoneRough := spec.baseRoughness + (h2-0.5)*0.07 + (microNoise-0.5)*0.08 - crownGloss*0.07 - (wetField-0.5)*0.06
	stoneRough = twcblClamp(stoneRough, 0.09, 0.58)

	// Damp porosity darkening on wet stone surfaces.
	dampFactor := twcblLerp(spec.porosityDarken, 0.94, twcblClamp(1.0-wetField*0.85, 0, 1))
	stoneCol = twcblScaleRGB(stoneCol, dampFactor)

	// Darkened damp mortar joints.
	mortarCol := twcblScaleRGB(spec.mortarColor, 0.80+0.32*mortarNoise)
	mortarCol = twcblScaleRGB(mortarCol, 0.82+0.18*st.crown)
	mortarRough := twcblClamp(spec.mortarRoughness+(mortarNoise-0.5)*0.12, 0.25, 0.82)

	col := twcblMixRGB(mortarCol, stoneCol, st.stoneMask)
	rough := twcblLerp(mortarRough, stoneRough, st.stoneMask)

	// Mossy edge mortar tucked into depressed crevices (strongest in medieval style).
	effMoss := spec.mossStrength * (0.65 + 0.70*opts.Wear)
	if effMoss > 0.02 {
		mossField := twcblPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x5be0cd19)
		mossFine := twcblPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x243f6a88)
		creviceZone := 1.0 - twcblSmoothstep(0.01, 0.14+0.08*effMoss, st.edgeDist)
		mossSignal := creviceZone*0.75 + mossField*0.45 + (mossFine-0.5)*0.16
		threshold := 0.94 - effMoss*0.52
		mossMask := twcblSmoothstep(threshold, threshold+0.20, mossSignal) * twcblClamp(effMoss*1.2, 0, 1)
		if mossMask > 0.001 {
			mossCol := twcblMixRGB(spec.mossColorA, spec.mossColorB, mossFine)
			// Damp moss is darker and slightly glistening.
			mossCol = twcblScaleRGB(mossCol, 0.78)
			col = twcblMixRGB(col, mossCol, mossMask*0.85)
			baseH += mossMask * (0.028 + 0.016*mossFine)
			rough = twcblLerp(rough, 0.68, mossMask*0.75)
		}
	}

	// Standing rainwater puddles flooding depressed seams and low alley pockets.
	puddleFreq := twcblMaxInt(2, rep)
	puddleMacro := twcblPeriodicFBM(u, v, puddleFreq, puddleFreq, 3, seed^0xdeadbeef42)
	waterLevel := spec.puddleBias + (puddleMacro-0.5)*0.36 + (opts.Wear-0.35)*0.14

	puddleDepth := waterLevel - baseH
	puddleMask := twcblSmoothstep(0.0, 0.048, puddleDepth)

	// Capillary damp meniscus ring immediately surrounding puddles.
	meniscus := twcblSmoothstep(-0.075, 0.005, puddleDepth) * (1.0 - puddleMask)
	if meniscus > 0.001 {
		col = twcblScaleRGB(col, 1.0-0.22*meniscus)
		rough = twcblLerp(rough, 0.11, meniscus*0.65)
	}

	finalH := baseH
	if puddleMask > 0.001 {
		// Standing water flattens height to the local water plane.
		finalH = twcblLerp(baseH, waterLevel, puddleMask)
		// Submerged stone/mortar darkens and picks up subtle cool sky/silt reflection tint.
		submerged := twcblMixRGB(twcblScaleRGB(col, 0.64), spec.puddleTint, 0.28+0.22*twcblClamp(puddleDepth*4.0, 0, 1))
		col = twcblMixRGB(col, submerged, puddleMask)
		rough = twcblLerp(rough, spec.puddleRoughness, puddleMask)
	}

	return twcblPixelSample{
		col:        twcblClampRGB(col),
		height:     twcblClamp(finalH, 0.0, 1.0),
		roughness:  twcblClamp(rough, 0.03, 0.95),
		stoneMask:  st.stoneMask,
		puddleMask: puddleMask,
	}
}

// twcblSampleSetts evaluates strictly periodic running-bond granite cobblestone setts on [0, 1) x [0, 1).
func twcblSampleSetts(u, v float64, repeat int, wear float64, seed uint64) twcblStoneSample {
	rows := repeat * 3
	cols := repeat * 2

	yf := v * float64(rows)
	row := twcblMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := twcblHash2D(0, row, seed^0x6c62272e07bb0142)
	stagger := 0.5*float64(row&1) + (twcblHashUnit(rowHash^0x9e3779b9)-0.5)*0.16
	xf := u*float64(cols) + stagger
	col := twcblMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)

	// Rounded rectangle corner distance for worn granite sett corners.
	cornerR := 0.14 + 0.07*wear
	edgeDist := math.Min(dx, dy)
	if dx < cornerR && dy < cornerR {
		cx := cornerR - dx
		cy := cornerR - dy
		edgeDist = cornerR - math.Hypot(cx, cy)
	}

	jointHalf := 0.055 + 0.015*wear
	stoneMask := twcblSmoothstep(jointHalf*0.75, jointHalf*1.25, edgeDist)
	bevel := twcblSmoothstep(jointHalf*0.70, jointHalf+0.16+0.05*wear, edgeDist)

	// Subtle pillowed crown across the stone top.
	rx := (fx - 0.5) * 2.0
	ry := (fy - 0.5) * 2.0
	dome := 1.0 - 0.16*(rx*rx+ry*ry)
	crown := math.Pow(bevel, 0.72) * twcblClamp(dome, 0.72, 1.0)

	stoneHash := twcblHash2D(col, row, seed^0x517cc1b727220a95)
	return twcblStoneSample{
		stoneMask: stoneMask,
		crown:     crown,
		edgeDist:  math.Max(0, edgeDist),
		stoneHash: stoneHash,
		localU:    fx,
		localV:    fy,
	}
}

// twcblSampleFan evaluates a strictly periodic European peacock-tail / fish-scale radial fan cobblestone pattern.
func twcblSampleFan(u, v float64, repeat int, wear float64, seed uint64) twcblStoneSample {
	nx := repeat
	ny := repeat * 2 // Always even so alternating 0.5 row stagger wraps seamlessly across v=0 and v=1.

	x := twcblWrap01(u) * float64(nx)
	y := twcblWrap01(v) * float64(ny)

	baseRow := int(math.Floor(y))
	baseCol := int(math.Floor(x))

	const fanRadius = 0.72
	const ringCount = 5

	// Find the frontmost fan arch covering (x, y): highest row center with dy >= 0, tie-broken by smallest radius.
	bestFound := false
	bestRowMetric := -1e9
	bestR := 1e9
	secondR := 1e9
	var bestDX, bestDY float64
	var bestIX, bestIY int

	for rowOff := -2; rowOff <= 1; rowOff++ {
		iy := baseRow + rowOff
		wy := twcblMod(iy, ny)
		xShift := 0.5 * float64(wy&1)

		// Metric dy in fan-width units (vertical row pitch is 0.5).
		dy := (y - float64(iy)) * 0.5
		if dy < 0 || dy > fanRadius {
			continue
		}

		for colOff := -1; colOff <= 2; colOff++ {
			ix := baseCol + colOff
			cx := float64(ix) + xShift
			dx := x - cx
			r := math.Hypot(dx, dy)
			if r > fanRadius {
				continue
			}

			rowMetric := float64(iy)
			if !bestFound || rowMetric > bestRowMetric+1e-9 {
				if bestFound && math.Abs(rowMetric-bestRowMetric) < 1e-9 && r < secondR {
					secondR = r
				}
				bestFound = true
				bestRowMetric = rowMetric
				secondR = 1e9
				bestR = r
				bestDX = dx
				bestDY = dy
				bestIX = twcblMod(ix, nx)
				bestIY = wy
			} else if math.Abs(rowMetric-bestRowMetric) < 1e-9 {
				if r < bestR {
					secondR = bestR
					bestR = r
					bestDX = dx
					bestDY = dy
					bestIX = twcblMod(ix, nx)
					bestIY = wy
				} else if r < secondR {
					secondR = r
				}
			}
		}
	}

	if !bestFound {
		return twcblStoneSample{}
	}

	// Concentric stone rings radiating from the fan center.
	rf := (bestR / fanRadius) * float64(ringCount)
	ringIdx := int(math.Floor(rf))
	if ringIdx >= ringCount {
		ringIdx = ringCount - 1
	}
	fr := rf - float64(ringIdx)

	stonesInRing := 3 + ringIdx*3
	if ringIdx == 4 {
		stonesInRing = 16
	}

	theta := math.Atan2(bestDY, bestDX) // 0..pi
	if theta < 0 {
		theta = 0
	}
	stagger := 0.5 * float64(ringIdx&1)
	af := (theta/math.Pi)*float64(stonesInRing) + stagger
	stoneIdx := int(math.Floor(af))
	fa := af - math.Floor(af)

	// Joint distances normalized to ring-thickness units.
	ringThick := fanRadius / float64(ringCount)
	drJoint := math.Min(fr, 1.0-fr)

	ringMidR := (float64(ringIdx) + 0.5) * ringThick
	arcPerStone := math.Pi * ringMidR / float64(stonesInRing)
	arcAspect := arcPerStone / ringThick
	daJoint := math.Min(fa, 1.0-fa) * arcAspect

	// Seam distances to the fan's bottom chord (dy=0) and adjacent fan in the same row.
	bottomSeam := bestDY / ringThick
	sideSeam := 1e9
	if secondR < 1e8 {
		sideSeam = (secondR - bestR) * 0.5 / ringThick
	}

	edgeDist := math.Min(math.Min(drJoint, daJoint), math.Min(bottomSeam, sideSeam))

	jointHalf := 0.075 + 0.018*wear
	stoneMask := twcblSmoothstep(jointHalf*0.75, jointHalf*1.25, edgeDist)
	bevel := twcblSmoothstep(jointHalf*0.70, jointHalf+0.19+0.05*wear, edgeDist)
	crown := math.Pow(bevel, 0.74)

	stoneHash := twcblHash2D(bestIX*31+ringIdx*7+stoneIdx, bestIY*37+ringIdx, seed^0x3c6ef372fe94f82b)
	return twcblStoneSample{
		stoneMask: stoneMask,
		crown:     crown,
		edgeDist:  math.Max(0, edgeDist),
		stoneHash: stoneHash,
		localU:    fa,
		localV:    fr,
	}
}

// twcblSampleMedieval evaluates strictly periodic irregular hand-laid rounded river-cobble alley stones.
func twcblSampleMedieval(u, v float64, repeat int, wear float64, seed uint64) twcblStoneSample {
	px := repeat * 3
	py := repeat * 3
	f1, f2, cellHash, dx, dy := twcblPeriodicVoronoi(u, v, px, py, 0.82, seed^0xd475704e)
	edgeDist := math.Max(0, f2-f1)

	jointHalf := 0.075 + 0.025*wear
	stoneMask := twcblSmoothstep(jointHalf*0.72, jointHalf*1.28, edgeDist)
	bevel := twcblSmoothstep(jointHalf*0.65, jointHalf+0.25+0.06*wear, edgeDist)
	crown := math.Pow(bevel, 0.62)

	return twcblStoneSample{
		stoneMask: stoneMask,
		crown:     crown,
		edgeDist:  edgeDist,
		stoneHash: cellHash,
		localU:    twcblClamp(dx+0.5, 0, 1),
		localV:    twcblClamp(dy+0.5, 0, 1),
	}
}

func twcblComputeNormals(heightBuf, puddleBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := twcblMod(x, w)
		wy := twcblMod(y, h)
		return heightBuf[wy*w+wx]
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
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

			// Standing rainwater puddles damp residual micro-slope to glassy flat +Z normals.
			puddle := puddleBuf[y*w+x]
			slopeAtten := 1.0 - 0.96*puddle

			nx := -gx * scaleX * slopeAtten
			ny := gy * scaleY * slopeAtten // OpenGL +Y up convention
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: twcblToByte(nx*0.5 + 0.5),
				G: twcblToByte(ny*0.5 + 0.5),
				B: twcblToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func twcblComputeAO(heightBuf, stoneMaskBuf, puddleBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[twcblMod(y, h)*w+twcblMod(x, w)]
	}

	r1 := twcblMaxInt(1, min(w, h)/128)
	r2 := twcblMaxInt(2, min(w, h)/48)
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
			occ = twcblClamp(occ*0.55, 0, 0.85)
			creviceDark := (1.0 - stoneMaskBuf[idx]) * 0.32
			// Shallow standing puddles soften extreme bottom-of-joint occlusion slightly.
			puddleLift := puddleBuf[idx] * 0.06
			ao := twcblClamp(1.0-occ-creviceDark+puddleLift, 0.12, 1.0)
			img.SetGray(x, y, color.Gray{Y: twcblToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func twcblComputeSeamDiff(img *image.NRGBA) float64 {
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
		sum += twcblRGBDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += twcblRGBDiff(c0, c1)
		count++
	}
	return sum / count
}

func twcblRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func twcblPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, dx, dy float64) {
	x := twcblWrap01(u) * float64(px)
	y := twcblWrap01(v) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := twcblMod(ix+ox, px)
			cy := twcblMod(iy+oy, py)
			h := twcblHash2D(cx, cy, seed)
			rx := 0.5 + (twcblHashUnit(h^0x123456789abcdef0)-0.5)*jitter
			ry := 0.5 + (twcblHashUnit(h^0xfedcba9876543210)-0.5)*jitter
			pxPos := float64(ix+ox) + rx
			pyPos := float64(iy+oy) + ry
			vx := x - pxPos
			vy := y - pyPos
			d := math.Hypot(vx, vy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
				dx = vx
				dy = vy
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash, dx, dy
}

func twcblPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * twcblPeriodicValueNoise(u, v, fx, fy, seed^uint64(i+1)*0x9e3779b97f4a7c15)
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

func twcblPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := twcblWrap01(u) * float64(px)
	y := twcblWrap01(v) * float64(py)
	x0 := twcblMod(int(math.Floor(x)), px)
	y0 := twcblMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	tx := fx * fx * fx * (fx*(fx*6-15) + 10)
	ty := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := twcblHashUnit(twcblHash2D(x0, y0, seed))
	n10 := twcblHashUnit(twcblHash2D(x1, y0, seed))
	n01 := twcblHashUnit(twcblHash2D(x0, y1, seed))
	n11 := twcblHashUnit(twcblHash2D(x1, y1, seed))

	nx0 := twcblLerp(n00, n10, tx)
	nx1 := twcblLerp(n01, n11, tx)
	return twcblLerp(nx0, nx1, ty)
}

func twcblHash2D(ix, iy int, seed uint64) uint64 {
	h := seed ^ (uint64(ix) * 0x9e3779b97f4a7c15) ^ (uint64(iy) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func twcblHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twcblWritePNG(path string, img image.Image) error {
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

func twcblCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twcblCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func twcblMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twcblWrap01(x float64) float64 {
	return x - math.Floor(x)
}

func twcblMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func twcblClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func twcblLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twcblSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := twcblClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func twcblMixRGB(a, b twcblRGB, t float64) twcblRGB {
	return twcblRGB{
		r: twcblLerp(a.r, b.r, t),
		g: twcblLerp(a.g, b.g, t),
		b: twcblLerp(a.b, b.b, t),
	}
}

func twcblScaleRGB(c twcblRGB, s float64) twcblRGB {
	return twcblRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func twcblClampRGB(c twcblRGB) twcblRGB {
	return twcblRGB{
		r: twcblClamp(c.r, 0, 1),
		g: twcblClamp(c.g, 0, 1),
		b: twcblClamp(c.b, 0, 1),
	}
}

func twcblLuma(c twcblRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func twcblToByte(v float64) uint8 {
	v = twcblClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func twcblRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
