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
	"strconv"
	"strings"
)

var TexcobblestreetCommand = &clikit.Command{
	Name:    "texcobblestreet",
	Summary: "Synthesize seamless procedural European fan-arch granite setts, medieval river-cobble alleyway, rain-slicked Victorian basalt, puddled sett and mossy cobble street PBR textures",
	Define:  tcbstDefine,
}

const (
	tcbstDefaultStyle  = "fan"
	tcbstDefaultSize   = 512
	tcbstMinSize       = 16
	tcbstMaxSize       = 2048
	tcbstDefaultRepeat = 4
	tcbstMinRepeat     = 2
	tcbstMaxRepeat     = 16
	tcbstDefaultWear   = 0.35
	tcbstDefaultSeed   = int64(42)
)

var tcbstValidStyles = []string{"fan", "medieval", "wet"}

type tcbstRGB struct {
	r, g, b float64
}

type tcbstStyleSpec struct {
	name            string
	stoneA          tcbstRGB
	stoneB          tcbstRGB
	stoneAccent     tcbstRGB
	mortarColor     tcbstRGB
	puddleTint      tcbstRGB
	mossColorA      tcbstRGB
	mossColorB      tcbstRGB
	baseRoughness   float64
	mortarRoughness float64
	puddleRoughness float64
	puddleStrength  float64
	puddleBias      float64
	mossStrength    float64
	normalStrength  float64
	warpAmp         float64
	porosityDarken  float64
	speckleStrength float64
}

type tcbstOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tcbstRGB
	Wear    float64
	Seed    int64
}

type tcbstOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tcbstReport struct {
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

type tcbstResult struct {
	clikit.Result
	tcbstReport
}

type tcbstMaps struct {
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

type tcbstStoneSample struct {
	stoneMask float64 // 0 in mortar joint, 1 on stone face
	crown     float64 // 0..1 domed stone crown profile
	edgeDist  float64 // distance to nearest mortar joint
	stoneHash uint64  // deterministic per-stone hash
	localU    float64 // 0..1 local coordinate inside stone
	localV    float64 // 0..1 local coordinate inside stone
}

type tcbstPixelSample struct {
	col        tcbstRGB
	height     float64
	roughness  float64
	stoneMask  float64
	puddleMask float64
}

func tcbstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", tcbstDefaultStyle, "cobblestone street pattern `style` ("+strings.Join(tcbstValidStyles, ", ")+"), or a wet style ("+strings.Join(tcblwValidStyles, ", ")+"): rain-slicked cobbles, reflective puddle setts or mossy medieval cobbles")
	size := clikit.SizeVar(fs, tcbstDefaultSize, tcbstMinSize, tcbstMaxSize)
	fs.IntVar(&repeat, "repeat", tcbstDefaultRepeat, fmt.Sprintf("periodic pattern `repeat` count per tile (%d..%d; %d..%d for the wet styles)", tcbstMinRepeat, tcbstMaxRepeat, tcblwMinRepeat, tcblwMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex stone albedo tint")
	fs.Float64Var(&wear, "wear", tcbstDefaultWear, "surface wear, edge chipping, and weathering `wear` factor (0..1)")
	fs.Int64Var(&seed, "seed", tcbstDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex cobblestreet takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex cobblestreet requires -o <dir-or-file.png>")
		}

		if tcblwIsStyle(styleStr) {
			return tcblwRun(a, out, styleStr, size, repeat, tintStr, wear, seed, asJSON)
		}
		spec, err := tcbstResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tcbstCheckIntRange("repeat", repeat, tcbstMinRepeat, tcbstMaxRepeat); err != nil {
			return err
		}
		if err := tcbstCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		var (
			hasTint  bool
			tintRGB  tcbstRGB
			normTint string
		)
		if strings.TrimSpace(tintStr) != "" {
			tintRGB, normTint, err = tcbstParseHexTint(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
		}

		opts := tcbstOptions{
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

		paths, err := tcbstResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tcbstSynthesize(opts, spec)
		if err := tcbstWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tcbstWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tcbstWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tcbstWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tcbstWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tcbstReport{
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
			MeanLuminance:    tcbstRound4(maps.meanLuma),
			MeanRoughness:    tcbstRound4(maps.meanRough),
			MeanAO:           tcbstRound4(maps.meanAO),
			PuddleFraction:   tcbstRound4(maps.puddleFraction),
			SeamlessEdgeDiff: tcbstRound4(maps.seamDiff),
		}

		if opts.Width == opts.Height {
			report.Size = opts.Width
		}
		doc := tcbstResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcobblestreet"},
			tcbstReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, puddles=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.PuddleFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcbstResolveStyle(raw string) (tcbstStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "fan":
		// Parisian Fan-Arch Granite Setts: interlocking peacock-tail porphyry and gray granite fans with dry sand-lime mortar.
		return tcbstStyleSpec{
			name:            "fan",
			stoneA:          tcbstRGB{0.48, 0.44, 0.42},
			stoneB:          tcbstRGB{0.34, 0.35, 0.38},
			stoneAccent:     tcbstRGB{0.58, 0.50, 0.44},
			mortarColor:     tcbstRGB{0.23, 0.21, 0.19},
			puddleTint:      tcbstRGB{0.16, 0.18, 0.20},
			mossColorA:      tcbstRGB{0.19, 0.27, 0.13},
			mossColorB:      tcbstRGB{0.27, 0.35, 0.17},
			baseRoughness:   0.48,
			mortarRoughness: 0.84,
			puddleRoughness: 0.05,
			puddleStrength:  0.0,
			puddleBias:      0.0,
			mossStrength:    0.16,
			normalStrength:  4.0,
			warpAmp:         0.0022,
			porosityDarken:  0.96,
			speckleStrength: 0.24,
		}, nil
	case "medieval":
		// Medieval Irregular Rounded River-Cobble Alleyway: hand-laid rounded cobbles in earthen grit with crevice moss.
		return tcbstStyleSpec{
			name:            "medieval",
			stoneA:          tcbstRGB{0.46, 0.42, 0.35},
			stoneB:          tcbstRGB{0.30, 0.29, 0.27},
			stoneAccent:     tcbstRGB{0.54, 0.46, 0.36},
			mortarColor:     tcbstRGB{0.17, 0.14, 0.10},
			puddleTint:      tcbstRGB{0.13, 0.15, 0.16},
			mossColorA:      tcbstRGB{0.15, 0.28, 0.10},
			mossColorB:      tcbstRGB{0.26, 0.39, 0.15},
			baseRoughness:   0.56,
			mortarRoughness: 0.88,
			puddleRoughness: 0.05,
			puddleStrength:  0.0,
			puddleBias:      0.0,
			mossStrength:    0.58,
			normalStrength:  4.4,
			warpAmp:         0.0105,
			porosityDarken:  0.93,
			speckleStrength: 0.18,
		}, nil
	case "wet":
		// Wet Rain-Slicked Victorian Basalt Street Blocks: dark Belgian-block basalt courses with glossy crowns and standing rainwater puddles.
		return tcbstStyleSpec{
			name:            "wet",
			stoneA:          tcbstRGB{0.23, 0.25, 0.29},
			stoneB:          tcbstRGB{0.13, 0.15, 0.19},
			stoneAccent:     tcbstRGB{0.30, 0.31, 0.34},
			mortarColor:     tcbstRGB{0.07, 0.07, 0.08},
			puddleTint:      tcbstRGB{0.09, 0.12, 0.16},
			mossColorA:      tcbstRGB{0.11, 0.20, 0.09},
			mossColorB:      tcbstRGB{0.18, 0.28, 0.12},
			baseRoughness:   0.22,
			mortarRoughness: 0.46,
			puddleRoughness: 0.035,
			puddleStrength:  1.0,
			puddleBias:      0.38,
			mossStrength:    0.12,
			normalStrength:  3.9,
			warpAmp:         0.0030,
			porosityDarken:  0.74,
			speckleStrength: 0.16,
		}, nil
	default:
		return tcbstStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(tcbstValidStyles, ", "))
	}
}

func tcbstParseHexTint(raw string) (tcbstRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tcbstRGB{}, "", fmt.Errorf("expected 6-digit hex color #RRGGBB, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tcbstRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tcbstRGB{r: r, g: g, b: b}, "#" + strings.ToLower(s), nil
}

func tcbstResolvePaths(out string) (tcbstOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tcbstOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return tcbstOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tcbstOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tcbstOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tcbstSynthesize(opts tcbstOptions, spec tcbstStyleSpec) tcbstMaps {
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
			px := tcbstEvaluatePixel(u, v, opts, spec)

			idx := y*w + x
			heightBuf[idx] = px.height
			stoneMaskBuf[idx] = px.stoneMask
			puddleBuf[idx] = px.puddleMask

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcbstToByte(px.col.r),
				G: tcbstToByte(px.col.g),
				B: tcbstToByte(px.col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tcbstToByte(px.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tcbstToByte(px.height)})

			sumLuma += tcbstLuma(px.col)
			sumRough += px.roughness
			if px.puddleMask > 0.5 {
				sumPuddle += 1.0
			}
		}
	}

	normalImg := tcbstComputeNormals(heightBuf, puddleBuf, w, h, spec.normalStrength)
	aoImg, meanAO := tcbstComputeAO(heightBuf, stoneMaskBuf, puddleBuf, w, h)
	seamDiff := tcbstComputeSeamDiff(albedoImg)

	total := float64(w * h)
	return tcbstMaps{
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

func tcbstEvaluatePixel(u, v float64, opts tcbstOptions, spec tcbstStyleSpec) tcbstPixelSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Periodic domain warp for organic hand-laid joint wobble.
	warpFreq := tcbstMaxInt(4, rep*2)
	wx := tcbstPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := tcbstPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpScale := spec.warpAmp * (1.0 + 0.65*opts.Wear)
	wu := tcbstWrap01(u + wx*warpScale)
	wv := tcbstWrap01(v + wy*warpScale)

	var st tcbstStoneSample
	switch spec.name {
	case "fan":
		st = tcbstSampleFan(wu, wv, rep, opts.Wear, seed)
	case "medieval":
		st = tcbstSampleMedieval(wu, wv, rep, opts.Wear, seed)
	default:
		st = tcbstSampleBelgianBlocks(wu, wv, rep, opts.Wear, seed)
	}

	// Deterministic per-stone attributes.
	h1 := tcbstHashUnit(st.stoneHash ^ 0x1111111111111111)
	h2 := tcbstHashUnit(st.stoneHash ^ 0x2222222222222222)
	h3 := tcbstHashUnit(st.stoneHash ^ 0x3333333333333333)
	h4 := tcbstHashUnit(st.stoneHash ^ 0x4444444444444444)
	h5 := tcbstHashUnit(st.stoneHash ^ 0x5555555555555555)

	// Per-stone mineral base albedo.
	stoneCol := tcbstMixRGB(spec.stoneA, spec.stoneB, h1)
	if h2 > 0.56 {
		stoneCol = tcbstMixRGB(stoneCol, spec.stoneAccent, (h2-0.56)/0.44*0.62)
	}
	if opts.HasTint {
		// Apply user tint while preserving per-stone mineral lightness variation.
		luma := tcbstLuma(stoneCol)
		tinted := tcbstScaleRGB(opts.TintRGB, 0.35+1.35*luma)
		stoneCol = tcbstMixRGB(stoneCol, tinted, 0.68)
	}

	// Strictly periodic multi-scale rock grain and granite crystalline speckle.
	coarseFreq := tcbstMaxInt(4, rep*2)
	fineFreq := tcbstMaxInt(12, rep*8)
	speckleFreq := tcbstMaxInt(24, rep*16)

	macroNoise := tcbstPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x1337beef)
	microNoise := tcbstPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x517cc1b7)
	speckle := tcbstPeriodicValueNoise(u, v, speckleFreq, speckleFreq, seed^0x6a09e667)

	stoneCol = tcbstScaleRGB(stoneCol, 0.88+0.24*macroNoise+(microNoise-0.5)*0.11+(speckle-0.5)*spec.speckleStrength)

	// Per-stone height offset, subtle planar tilt, and traffic-worn crown.
	stoneHeightOffset := (h3 - 0.5) * (0.14 + 0.08*opts.Wear)
	tilt := (h4-0.5)*0.08*(st.localU-0.5) + (h5-0.5)*0.08*(st.localV-0.5)

	// Recessed mortar / bedding sand elevation.
	mortarNoise := tcbstPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x7777aaaa)
	mortarH := 0.14 + (mortarNoise-0.5)*0.06 - opts.Wear*0.04

	// Stone face elevation with rounded/crowned profile.
	stoneTopH := 0.63 + stoneHeightOffset + tilt + (macroNoise-0.5)*0.07 + (microNoise-0.5)*0.04 + (speckle-0.5)*0.015

	// Edge chipping and traffic wear along stone shoulders.
	if opts.Wear > 0.001 {
		chipNoise := tcbstPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x1f83d9ab)
		shoulder := 1.0 - tcbstSmoothstep(0.02, 0.16, st.edgeDist)
		chip := shoulder * tcbstSmoothstep(0.55-0.18*opts.Wear, 0.82, chipNoise) * opts.Wear
		stoneTopH -= chip * 0.12
		stoneCol = tcbstScaleRGB(stoneCol, 1.0-0.16*chip)
	}

	baseH := tcbstLerp(mortarH, stoneTopH, st.crown)

	// Surface polish on foot/carriage-worn crowns and roughness micro-variation.
	wetField := tcbstPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0xbb67ae85)
	crownPolish := tcbstSmoothstep(0.45, 0.95, st.crown) * (0.25 + 0.55*opts.Wear)
	stoneRough := spec.baseRoughness + (h2-0.5)*0.08 + (microNoise-0.5)*0.09 - crownPolish*0.09
	if spec.puddleStrength > 0.001 {
		stoneRough -= (wetField - 0.5) * 0.07 * spec.puddleStrength
	}
	stoneRough = tcbstClamp(stoneRough, 0.08, 0.88)

	// Porosity darkening (subtle weathering on dry styles, strong damp darkening on wet basalt).
	dampFactor := tcbstLerp(spec.porosityDarken, 0.98, tcbstClamp(1.0-wetField*0.85, 0, 1))
	stoneCol = tcbstScaleRGB(stoneCol, dampFactor)

	// Mortar joint shading with crevice shadowing.
	mortarCol := tcbstScaleRGB(spec.mortarColor, 0.82+0.32*mortarNoise)
	mortarCol = tcbstScaleRGB(mortarCol, 0.82+0.18*st.crown)
	mortarRough := tcbstClamp(spec.mortarRoughness+(mortarNoise-0.5)*0.12, 0.25, 0.94)

	col := tcbstMixRGB(mortarCol, stoneCol, st.stoneMask)
	rough := tcbstLerp(mortarRough, stoneRough, st.stoneMask)

	// Crevice moss tucked into depressed mortar joints (strongest in medieval alley style).
	effMoss := spec.mossStrength * (0.65 + 0.70*opts.Wear)
	if effMoss > 0.02 {
		mossField := tcbstPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x5be0cd19)
		mossFine := tcbstPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x243f6a88)
		creviceZone := 1.0 - tcbstSmoothstep(0.01, 0.14+0.08*effMoss, st.edgeDist)
		mossSignal := creviceZone*0.75 + mossField*0.45 + (mossFine-0.5)*0.16
		threshold := 0.94 - effMoss*0.52
		mossMask := tcbstSmoothstep(threshold, threshold+0.20, mossSignal) * tcbstClamp(effMoss*1.2, 0, 1)
		if mossMask > 0.001 {
			mossCol := tcbstMixRGB(spec.mossColorA, spec.mossColorB, mossFine)
			mossDark := tcbstLerp(0.90, 0.76, spec.puddleStrength)
			mossCol = tcbstScaleRGB(mossCol, mossDark)
			col = tcbstMixRGB(col, mossCol, mossMask*0.85)
			baseH += mossMask * (0.028 + 0.016*mossFine)
			mossRough := tcbstLerp(0.84, 0.66, spec.puddleStrength)
			rough = tcbstLerp(rough, mossRough, mossMask*0.75)
		}
	}

	// Standing rainwater puddles for rain-slicked Victorian basalt street style.
	finalH := baseH
	puddleMask := 0.0
	if spec.puddleStrength > 0.001 {
		puddleFreq := tcbstMaxInt(2, rep)
		puddleMacro := tcbstPeriodicFBM(u, v, puddleFreq, puddleFreq, 3, seed^0xdeadbeef42)
		waterLevel := spec.puddleBias + (puddleMacro-0.5)*0.34 + (opts.Wear-0.35)*0.14

		puddleDepth := waterLevel - baseH
		puddleMask = tcbstSmoothstep(0.0, 0.048, puddleDepth) * spec.puddleStrength

		// Capillary damp meniscus ring immediately surrounding puddles.
		meniscus := tcbstSmoothstep(-0.075, 0.005, puddleDepth) * (1.0 - puddleMask) * spec.puddleStrength
		if meniscus > 0.001 {
			col = tcbstScaleRGB(col, 1.0-0.22*meniscus)
			rough = tcbstLerp(rough, 0.10, meniscus*0.65)
		}

		if puddleMask > 0.001 {
			finalH = tcbstLerp(baseH, waterLevel, puddleMask)
			submerged := tcbstMixRGB(tcbstScaleRGB(col, 0.62), spec.puddleTint, 0.28+0.22*tcbstClamp(puddleDepth*4.0, 0, 1))
			col = tcbstMixRGB(col, submerged, puddleMask)
			rough = tcbstLerp(rough, spec.puddleRoughness, puddleMask)
		}
	}

	return tcbstPixelSample{
		col:        tcbstClampRGB(col),
		height:     tcbstClamp(finalH, 0.0, 1.0),
		roughness:  tcbstClamp(rough, 0.03, 0.96),
		stoneMask:  st.stoneMask,
		puddleMask: puddleMask,
	}
}

// tcbstSampleBelgianBlocks evaluates strictly periodic staggered Belgian-block / Victorian basalt street courses on [0, 1) x [0, 1).
func tcbstSampleBelgianBlocks(u, v float64, repeat int, wear float64, seed uint64) tcbstStoneSample {
	rows := repeat * 3
	cols := repeat * 2

	yf := tcbstWrap01(v) * float64(rows)
	row := tcbstMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tcbstHash2D(0, row, seed^0x6c62272e07bb0142)
	stagger := 0.5*float64(row&1) + (tcbstHashUnit(rowHash^0x9e3779b9)-0.5)*0.16
	xf := tcbstWrap01(u)*float64(cols) + stagger
	col := tcbstMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)

	// Rounded rectangular corner distance for traffic-worn basalt block shoulders.
	cornerR := 0.14 + 0.07*wear
	edgeDist := math.Min(dx, dy)
	if dx < cornerR && dy < cornerR {
		cx := cornerR - dx
		cy := cornerR - dy
		edgeDist = cornerR - math.Hypot(cx, cy)
	}

	jointHalf := 0.055 + 0.015*wear
	stoneMask := tcbstSmoothstep(jointHalf*0.75, jointHalf*1.25, edgeDist)
	bevel := tcbstSmoothstep(jointHalf*0.70, jointHalf+0.16+0.05*wear, edgeDist)

	// Subtle pillowed crown across each basalt block face.
	rx := (fx - 0.5) * 2.0
	ry := (fy - 0.5) * 2.0
	dome := 1.0 - 0.16*(rx*rx+ry*ry)
	crown := math.Pow(bevel, 0.72) * tcbstClamp(dome, 0.72, 1.0)

	stoneHash := tcbstHash2D(col, row, seed^0x517cc1b727220a95)
	return tcbstStoneSample{
		stoneMask: stoneMask,
		crown:     crown,
		edgeDist:  math.Max(0, edgeDist),
		stoneHash: stoneHash,
		localU:    fx,
		localV:    fy,
	}
}

// tcbstSampleFan evaluates a strictly periodic Parisian peacock-tail / fish-scale radial fan-arch granite sett pattern.
func tcbstSampleFan(u, v float64, repeat int, wear float64, seed uint64) tcbstStoneSample {
	nx := repeat
	ny := repeat * 2 // Even row count guarantees alternating 0.5 row stagger wraps seamlessly across v=0 and v=1.

	x := tcbstWrap01(u) * float64(nx)
	y := tcbstWrap01(v) * float64(ny)

	baseRow := int(math.Floor(y))
	baseCol := int(math.Floor(x))

	const fanRadius = 0.72
	const ringCount = 5

	// Select the frontmost fan arch covering (x, y): highest row center with dy >= 0, tie-broken by smallest radius.
	bestFound := false
	bestRowMetric := -1e9
	bestR := 1e9
	secondR := 1e9
	var bestDX, bestDY float64
	var bestIX, bestIY int

	for rowOff := -2; rowOff <= 1; rowOff++ {
		iy := baseRow + rowOff
		wy := tcbstMod(iy, ny)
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
				bestFound = true
				bestRowMetric = rowMetric
				secondR = 1e9
				bestR = r
				bestDX = dx
				bestDY = dy
				bestIX = tcbstMod(ix, nx)
				bestIY = wy
			} else if math.Abs(rowMetric-bestRowMetric) < 1e-9 {
				if r < bestR {
					secondR = bestR
					bestR = r
					bestDX = dx
					bestDY = dy
					bestIX = tcbstMod(ix, nx)
					bestIY = wy
				} else if r < secondR {
					secondR = r
				}
			}
		}
	}

	if !bestFound {
		return tcbstStoneSample{}
	}

	// Concentric granite sett rings radiating from the fan center.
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
	stoneMask := tcbstSmoothstep(jointHalf*0.75, jointHalf*1.25, edgeDist)
	bevel := tcbstSmoothstep(jointHalf*0.70, jointHalf+0.19+0.05*wear, edgeDist)
	crown := math.Pow(bevel, 0.74)

	stoneHash := tcbstHash2D(bestIX*31+ringIdx*7+stoneIdx, bestIY*37+ringIdx, seed^0x3c6ef372fe94f82b)
	return tcbstStoneSample{
		stoneMask: stoneMask,
		crown:     crown,
		edgeDist:  math.Max(0, edgeDist),
		stoneHash: stoneHash,
		localU:    fa,
		localV:    fr,
	}
}

// tcbstSampleMedieval evaluates strictly periodic irregular hand-laid rounded river-cobble alleyway stones.
func tcbstSampleMedieval(u, v float64, repeat int, wear float64, seed uint64) tcbstStoneSample {
	px := repeat * 3
	py := repeat * 3
	f1, f2, cellHash, dx, dy := tcbstPeriodicVoronoi(u, v, px, py, 0.82, seed^0xd475704e)
	edgeDist := math.Max(0, f2-f1)

	jointHalf := 0.078 + 0.025*wear
	stoneMask := tcbstSmoothstep(jointHalf*0.72, jointHalf*1.28, edgeDist)
	bevel := tcbstSmoothstep(jointHalf*0.65, jointHalf+0.26+0.06*wear, edgeDist)
	crown := math.Pow(bevel, 0.60)

	return tcbstStoneSample{
		stoneMask: stoneMask,
		crown:     crown,
		edgeDist:  edgeDist,
		stoneHash: cellHash,
		localU:    tcbstClamp(dx+0.5, 0, 1),
		localV:    tcbstClamp(dy+0.5, 0, 1),
	}
}

func tcbstComputeNormals(heightBuf, puddleBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := tcbstMod(x, w)
		wy := tcbstMod(y, h)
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
				R: tcbstToByte(nx*0.5 + 0.5),
				G: tcbstToByte(ny*0.5 + 0.5),
				B: tcbstToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tcbstComputeAO(heightBuf, stoneMaskBuf, puddleBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tcbstMod(y, h)*w+tcbstMod(x, w)]
	}

	// The probe radii are fractions of the tile, so each axis takes its own side.
	r1x, r1y := tcbstMaxInt(1, w/128), tcbstMaxInt(1, h/128)
	r2x, r2y := tcbstMaxInt(2, w/48), tcbstMaxInt(2, h/48)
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
				dh1 := sample(x+off[0]*r1x, y+off[1]*r1y) - hc
				if dh1 > 0 {
					occ += dh1 * 0.65
				}
				dh2 := sample(x+off[0]*r2x, y+off[1]*r2y) - hc
				if dh2 > 0 {
					occ += dh2 * 0.35
				}
			}
			occ = tcbstClamp(occ*0.55, 0, 0.85)
			creviceDark := (1.0 - stoneMaskBuf[idx]) * 0.32
			puddleLift := puddleBuf[idx] * 0.06
			ao := tcbstClamp(1.0-occ-creviceDark+puddleLift, 0.12, 1.0)
			img.SetGray(x, y, color.Gray{Y: tcbstToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tcbstComputeSeamDiff(img *image.NRGBA) float64 {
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
		sum += tcbstRGBDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += tcbstRGBDiff(c0, c1)
		count++
	}
	return sum / count
}

func tcbstRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tcbstPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, dx, dy float64) {
	x := tcbstWrap01(u) * float64(px)
	y := tcbstWrap01(v) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := tcbstMod(ix+ox, px)
			cy := tcbstMod(iy+oy, py)
			h := tcbstHash2D(cx, cy, seed)
			rx := 0.5 + (tcbstHashUnit(h^0x123456789abcdef0)-0.5)*jitter
			ry := 0.5 + (tcbstHashUnit(h^0xfedcba9876543210)-0.5)*jitter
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

func tcbstPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tcbstPeriodicValueNoise(u, v, fx, fy, seed^uint64(i+1)*0x9e3779b97f4a7c15)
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

func tcbstPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tcbstWrap01(u) * float64(px)
	y := tcbstWrap01(v) * float64(py)
	x0 := tcbstMod(int(math.Floor(x)), px)
	y0 := tcbstMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	tx := fx * fx * fx * (fx*(fx*6-15) + 10)
	ty := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := tcbstHashUnit(tcbstHash2D(x0, y0, seed))
	n10 := tcbstHashUnit(tcbstHash2D(x1, y0, seed))
	n01 := tcbstHashUnit(tcbstHash2D(x0, y1, seed))
	n11 := tcbstHashUnit(tcbstHash2D(x1, y1, seed))

	nx0 := tcbstLerp(n00, n10, tx)
	nx1 := tcbstLerp(n01, n11, tx)
	return tcbstLerp(nx0, nx1, ty)
}

func tcbstHash2D(ix, iy int, seed uint64) uint64 {
	h := seed ^ (uint64(ix) * 0x9e3779b97f4a7c15) ^ (uint64(iy) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tcbstHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcbstWritePNG(path string, img image.Image) error {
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

func tcbstCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcbstCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcbstMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcbstWrap01(x float64) float64 {
	return x - math.Floor(x)
}

func tcbstMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tcbstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcbstLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcbstSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := tcbstClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func tcbstMixRGB(a, b tcbstRGB, t float64) tcbstRGB {
	return tcbstRGB{
		r: tcbstLerp(a.r, b.r, t),
		g: tcbstLerp(a.g, b.g, t),
		b: tcbstLerp(a.b, b.b, t),
	}
}

func tcbstScaleRGB(c tcbstRGB, s float64) tcbstRGB {
	return tcbstRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tcbstClampRGB(c tcbstRGB) tcbstRGB {
	return tcbstRGB{
		r: tcbstClamp(c.r, 0, 1),
		g: tcbstClamp(c.g, 0, 1),
		b: tcbstClamp(c.b, 0, 1),
	}
}

func tcbstLuma(c tcbstRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tcbstToByte(v float64) uint8 {
	v = tcbstClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tcbstRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
