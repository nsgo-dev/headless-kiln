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
	"slices"
	"strconv"
	"strings"
)

const (
	ttwdwDefaultSize   = 512
	ttwdwMinSize       = 16
	ttwdwMaxSize       = 4096
	ttwdwDefaultRepeat = 4
	ttwdwMinRepeat     = 1
	ttwdwMaxRepeat     = 32
	ttwdwDefaultWear   = 0.15
	ttwdwMinWear       = 0.0
	ttwdwMaxWear       = 1.0
	ttwdwDefaultSeed   = int64(42)
	ttwdwNormalScale   = 2.6
)

type ttwdwStyle string

const (
	ttwdwStyleHerringbone ttwdwStyle = "harris-tweed"
	ttwdwStyleHoundstooth ttwdwStyle = "wool-suiting"
	ttwdwStyleTartan      ttwdwStyle = "highland-wool"
)

// The generator kiln gen tex tweedwool ran before each of its weaves became a style of the generator for that weave, where it draws what it drew, with the defaults and ranges it had.
var (
	ttwdwHerringbone = ttwdwVariant("herringbone", ttwdwStyleHerringbone)
	ttwdwHoundstooth = ttwdwVariant("houndstooth", ttwdwStyleHoundstooth)
	// TweedTartan is its Highland tartan, for gen tex tartan.
	TweedTartan = ttwdwVariant("tartan", ttwdwStyleTartan)
)

// ttwdwVariant is style as kiln gen tex kind has it.
func ttwdwVariant(kind string, style ttwdwStyle) clikit.Variant {
	return clikit.Variant{Values: []string{string(style)}, Command: &clikit.Command{Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		return ttwdwDefine(a, fs, kind, style)
	}}}
}

type ttwdwRGB struct {
	r, g, b float64
}

type ttwdwOptions struct {
	Width   int
	Height  int
	Style   ttwdwStyle
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB ttwdwRGB
	Wear    float64
	Seed    int64
}

type ttwdwSample struct {
	albedo    ttwdwRGB
	height    float64
	roughness float64
	creviceAO float64
}

type ttwdwMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
}

type ttwdwReport struct {
	OutDir           string  `json:"out_dir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanHeight       float64 `json:"mean_height"`
	MeanRoughness    float64 `json:"mean_roughness"`
	MeanAO           float64 `json:"mean_ao"`
	MeanLuminance    float64 `json:"mean_luminance"`
	ContrastStdDev   float64 `json:"contrast_std_dev"`
	SeamlessEdgeDiff float64 `json:"seamless_edge_diff"`
}

type ttwdwResult struct {
	clikit.Result
	ttwdwReport
}

func ttwdwDefine(a *clikit.IO, fs *flag.FlagSet, kind string, styles ...ttwdwStyle) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "style", string(styles[0]), "wool weave `style`")
	size := clikit.SizeVar(fs, ttwdwDefaultSize, ttwdwMinSize, ttwdwMaxSize)
	fs.IntVar(&repeat, "repeat", ttwdwDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", ttwdwMinRepeat, ttwdwMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional hex color `override` (e.g. #4a6b52 or #7a3b2e)")
	fs.Float64Var(&wear, "wear", ttwdwDefaultWear, fmt.Sprintf("fabric nap wear, pilling, and fading `intensity` (%g..%g)", ttwdwMinWear, ttwdwMaxWear))
	fs.Int64Var(&seed, "seed", ttwdwDefaultSeed, "deterministic integer `seed` for yarn, fleck, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex %s takes no positional arguments, got %d", kind, len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex %s requires -o <folder or albedo.png>", kind)
		}

		style := ttwdwStyle(strings.ToLower(strings.TrimSpace(styleStr)))
		if !slices.Contains(styles, style) {
			return clikit.Usagef("-style must be one of %v, got %q", styles, styleStr)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := ttwdwCheckIntRange("repeat", repeat, ttwdwMinRepeat, ttwdwMaxRepeat); err != nil {
			return err
		}
		if err := ttwdwCheckFloatRange("wear", wear, ttwdwMinWear, ttwdwMaxWear); err != nil {
			return err
		}

		var (
			hasTint bool
			tintRGB ttwdwRGB
			normHex string
		)
		if strings.TrimSpace(tintStr) != "" {
			var err error
			if tintRGB, normHex, err = ttwdwParseHexColor(tintStr); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
		}

		opts := ttwdwOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			Tint:    normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := ttwdwGenerateDir(outDir, opts)
		if err != nil {
			return err
		}

		doc := ttwdwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "tex" + kind},
			ttwdwReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttwdwParseHexColor(s string) (ttwdwRGB, string, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return ttwdwRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return ttwdwRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return ttwdwRGB{r: r, g: g, b: b}, "#" + strings.ToLower(raw), nil
}

func ttwdwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttwdwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttwdwGenerateDir(outDir string, opts ttwdwOptions) (ttwdwReport, error) {
	if err := os.MkdirAll(clikit.MapDir(outDir), 0o755); err != nil {
		return ttwdwReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(outDir), err)
	}

	maps, report := ttwdwSynthesize(opts)
	report.OutDir = clikit.MapDir(outDir)
	report.Albedo = clikit.MapPath(outDir, "albedo")
	report.Normal = clikit.MapPath(outDir, "normal")
	report.Roughness = clikit.MapPath(outDir, "roughness")
	report.AO = clikit.MapPath(outDir, "ao")
	report.Height = clikit.MapPath(outDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{report.Albedo, maps.albedo},
		{report.Normal, maps.normal},
		{report.Roughness, maps.roughness},
		{report.AO, maps.ao},
		{report.Height, maps.height},
	}
	for _, item := range files {
		if err := ttwdwWritePNG(item.path, item.img); err != nil {
			return ttwdwReport{}, err
		}
	}

	return report, nil
}

func ttwdwWritePNG(path string, img *image.NRGBA) error {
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

func ttwdwSynthesize(opts ttwdwOptions) (ttwdwMaps, ttwdwReport) {
	w, h := opts.Width, opts.Height
	n := w * h

	albedos := make([]ttwdwRGB, n)
	heights := make([]float64, n)
	roughs := make([]float64, n)
	creviceAOs := make([]float64, n)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := ttwdwEvalSample(u, v, opts)
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = ttwdwClamp01(s.height)
			roughs[idx] = ttwdwClamp01(s.roughness)
			creviceAOs[idx] = ttwdwClamp01(s.creviceAO)
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Resolution-scaled gradient factor keeps yarn bump depth consistent across output sizes; each axis spans one tile, so its slope scales with its own side.
	gradScaleX := ttwdwNormalScale * float64(w) * 0.014
	gradScaleY := ttwdwNormalScale * float64(h) * 0.014

	// Toroidal horizon/cavity AO offsets scaled with texture resolution.
	aoRad := max(1, min(w, h)/96)
	aoOffsets := [8][2]int{
		{aoRad, 0}, {-aoRad, 0}, {0, aoRad}, {0, -aoRad},
		{aoRad, aoRad}, {-aoRad, aoRad}, {aoRad, -aoRad}, {-aoRad, -aoRad},
	}

	var sumH, sumR, sumAO, sumLum, sumLum2 float64

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			idx := row + x

			c := albedos[idx]
			r8 := ttwdwToByte(ttwdwClamp01(c.r))
			g8 := ttwdwToByte(ttwdwClamp01(c.g))
			b8 := ttwdwToByte(ttwdwClamp01(c.b))
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			lum := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLum += lum
			sumLum2 += lum * lum

			hv := heights[idx]
			rv := roughs[idx]
			sumH += hv
			sumR += rv

			hb := ttwdwToByte(hv)
			rb := ttwdwToByte(rv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			// Toroidal Sobel gradient for seamless OpenGL (+Y up) tangent-space normal map.
			hTL := heights[ym1*w+xm1]
			hT := heights[ym1*w+x]
			hTR := heights[ym1*w+xp1]
			hL := heights[row+xm1]
			hR := heights[row+xp1]
			hBL := heights[yp1*w+xm1]
			hB := heights[yp1*w+x]
			hBR := heights[yp1*w+xp1]

			dx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.125
			dy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.125

			nx := -dx * gradScaleX
			ny := dy * gradScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: ttwdwToByte(nx*0.5 + 0.5),
				G: ttwdwToByte(ny*0.5 + 0.5),
				B: ttwdwToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := 0.0
			for _, off := range aoOffsets {
				ox := (x + off[0] + w) % w
				oy := (y + off[1] + h) % h
				diff := heights[oy*w+ox] - hv
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := ttwdwClamp01(1.0 - (occ/8.0)*2.4)
			ao := ttwdwClamp01(creviceAOs[idx]*0.68 + horizonAO*0.32)
			sumAO += ao
			aob := ttwdwToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aob, G: aob, B: aob, A: 255})
		}
	}

	invN := 1.0 / float64(n)
	meanLum := sumLum * invN
	variance := sumLum2*invN - meanLum*meanLum
	if variance < 0 {
		variance = 0
	}

	seamDiff := ttwdwComputeSeamMAE(albedos, w, h)

	report := ttwdwReport{
		Resolution:       [2]int{w, h},
		Style:            string(opts.Style),
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanHeight:       sumH * invN,
		MeanRoughness:    sumR * invN,
		MeanAO:           sumAO * invN,
		MeanLuminance:    meanLum,
		ContrastStdDev:   math.Sqrt(variance),
		SeamlessEdgeDiff: seamDiff,
	}
	if w == h {
		report.Size = w
	}

	return ttwdwMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
	}, report
}

func ttwdwEvalSample(u, v float64, opts ttwdwOptions) ttwdwSample {
	var s ttwdwSample
	switch opts.Style {
	case ttwdwStyleHerringbone:
		s = ttwdwEvalHerringbone(u, v, opts)
	case ttwdwStyleHoundstooth:
		s = ttwdwEvalHoundstooth(u, v, opts)
	case ttwdwStyleTartan:
		s = ttwdwEvalTartan(u, v, opts)
	default:
		s = ttwdwEvalHerringbone(u, v, opts)
	}
	if opts.HasTint {
		s.albedo = ttwdwApplyTint(s.albedo, opts.TintRGB)
	}
	return s
}

// ttwdwApplyTint shifts wool albedo toward the user-specified hex tint while
// preserving weave luminance contrast and yarn highlight/shadow structure.
func ttwdwApplyTint(base, tint ttwdwRGB) ttwdwRGB {
	lum := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLum := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	// Normalize tint brightness slightly so dark or saturated tints keep pattern contrast.
	scale := 1.0
	if tintLum > 0.05 {
		scale = ttwdwClamp(0.62/tintLum, 0.55, 1.85)
	}
	recolored := ttwdwRGB{
		r: ttwdwClamp01(lum * tint.r * scale),
		g: ttwdwClamp01(lum * tint.g * scale),
		b: ttwdwClamp01(lum * tint.b * scale),
	}
	return ttwdwLerpRGB(base, recolored, 0.68)
}

// ttwdwTwill2x2 evaluates a physical 2/2 twill yarn crossing at thread cell (ix, iy)
// with local cell coordinates fx, fy in [0, 1) and twill phase in {0, 1, 2, 3}.
// When phase is 0 or 1, the warp (vertical) thread floats over the weft (horizontal);
// when phase is 2 or 3, the weft floats over the warp.
func ttwdwTwill2x2(fx, fy float64, phase int, halfW float64) (isWarp bool, height, arch, across, along float64) {
	xu := fx - 0.5
	xv := fy - 0.5

	// Warp thread runs vertically (along y), cross-section along xu.
	// Weft thread runs horizontally (along x), cross-section along xv.
	profWarp := ttwdwYarnProfile(xu, halfW)
	profWeft := ttwdwYarnProfile(xv, halfW)

	// Continuous 2-over-2-under arch along each thread's float cycle.
	// Phase 0: warp entering over-float; Phase 1: warp exiting over-float.
	// Phase 2: weft entering over-float; Phase 3: weft exiting over-float.
	var warpArch, weftArch float64
	switch phase {
	case 0:
		// Warp rises from crossing at fy=0 toward crest at fy=1.
		warpArch = 0.5 + 0.5*math.Sin(math.Pi*(fy-0.15)*0.65)
		weftArch = 0.22 + 0.16*(1.0-math.Cos(math.Pi*fx))
	case 1:
		// Warp stays high from fy=0 and dips toward crossing at fy=1.
		warpArch = 0.5 + 0.5*math.Sin(math.Pi*(0.85-fy)*0.65)
		weftArch = 0.22 + 0.16*(1.0-math.Cos(math.Pi*(1.0-fx)))
	case 2:
		// Weft rises from crossing at fx=0 toward crest at fx=1.
		weftArch = 0.5 + 0.5*math.Sin(math.Pi*(fx-0.15)*0.65)
		warpArch = 0.22 + 0.16*(1.0-math.Cos(math.Pi*fy))
	default: // phase == 3
		// Weft stays high from fx=0 and dips toward crossing at fx=1.
		weftArch = 0.5 + 0.5*math.Sin(math.Pi*(0.85-fx)*0.65)
		warpArch = 0.22 + 0.16*(1.0-math.Cos(math.Pi*(1.0-fy)))
	}
	warpArch = ttwdwClamp01(warpArch)
	weftArch = ttwdwClamp01(weftArch)

	hWarp := profWarp * (0.24 + 0.70*warpArch)
	hWeft := profWeft * (0.24 + 0.70*weftArch)

	if hWarp >= hWeft {
		return true, hWarp, warpArch, xu, fy
	}
	return false, hWeft, weftArch, xv, fx
}

// ttwdwEvalHerringbone synthesizes classic Scottish Harris tweed chevron twill
// reversing direction across vertical columns with heathered moss-brown, oatmeal,
// and flecked rust-orange spun wool yarns and fuzzy matte roughness.
func ttwdwEvalHerringbone(u, v float64, opts ttwdwOptions) ttwdwSample {
	// 16 threads per full herringbone chevron cycle (8 left-twill + 8 right-twill).
	threadsPerCycle := 16
	nThreads := threadsPerCycle * opts.Repeat
	nf := float64(nThreads)
	seed := uint64(opts.Seed) ^ 0x5c07715477eed001

	// Subtle organic hand-loomed yarn wander, strictly periodic on [0,1)^2.
	warpU := (ttwdwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 2, seed+13) - 0.5) * 0.0045
	warpV := (ttwdwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 2, seed+29) - 0.5) * 0.0045
	wu := u + warpU
	wv := v + warpV

	pu := wu * nf
	pv := wv * nf
	ix, fx := ttwdwFloorFrac(pu)
	iy, fy := ttwdwFloorFrac(pv)

	ixW := ttwdwWrapInt(ix, nThreads)
	iyW := ttwdwWrapInt(iy, nThreads)

	// Column index within chevron cycle: 0..7 leans right, 8..15 leans left with a crisp reversal.
	inCycle := ixW % threadsPerCycle
	var phase int
	if inCycle < 8 {
		phase = ttwdwWrapInt(inCycle+iyW, 4)
	} else {
		localRev := 15 - inCycle
		phase = ttwdwWrapInt(localRev+iyW+2, 4)
	}

	// Spun wool slub (organic yarn thickness variation along the thread).
	slub := ttwdwPeriodicFBM(u, v, nThreads/2, nThreads/2, 2, seed+53)
	halfW := 0.495 + (slub-0.5)*0.045

	isWarp, baseH, arch, across, along := ttwdwTwill2x2(fx, fy, phase, halfW)

	// Helical 2-ply yarn twist + fuzzy wool fiber micro-relief.
	var twist float64
	var threadID int
	if isWarp {
		twist = 0.5 + 0.5*math.Sin(2.0*math.Pi*(pv*1.25+across*2.8))
		threadID = ixW
	} else {
		twist = 0.5 + 0.5*math.Sin(2.0*math.Pi*(pu*1.25+across*2.8))
		threadID = iyW + nThreads
	}

	// Fuzzy Harris tweed nap and micro-fibers (strictly periodic).
	fuzz := ttwdwPeriodicFBM(u, v, nThreads*2, nThreads*2, 3, seed+89)
	fineNap := ttwdwPeriodicValueNoise(u, v, nThreads*4, nThreads*4, seed+131)
	heather := ttwdwPeriodicValueNoise(u, v, nThreads, nThreads, seed+179)

	// Per-yarn dye-lot variation.
	yarnTone := ttwdwHash1D(uint64(threadID), seed+211)

	inYarn := ttwdwSmoothstep(0.03, 0.16, baseH)
	height := ttwdwClamp01(baseH + inYarn*((twist-0.5)*0.09+(fuzz-0.5)*0.075+(fineNap-0.5)*0.04))

	// Heathered Harris tweed palette:
	// Warp yarns: peat moss-brown / olive heather.
	// Weft yarns: warm oatmeal / natural undyed wool.
	mossDark := ttwdwRGB{0.28, 0.27, 0.18}
	mossMid := ttwdwRGB{0.43, 0.41, 0.28}
	mossLight := ttwdwRGB{0.55, 0.52, 0.37}

	oatDark := ttwdwRGB{0.62, 0.56, 0.45}
	oatMid := ttwdwRGB{0.76, 0.70, 0.58}
	oatLight := ttwdwRGB{0.86, 0.80, 0.69}

	var yarnCol ttwdwRGB
	if isWarp {
		yarnCol = ttwdwLerpRGB(mossDark, mossMid, 0.40*yarnTone+0.35*twist+0.25*heather)
		yarnCol = ttwdwLerpRGB(yarnCol, mossLight, ttwdwSmoothstep(0.55, 0.92, fuzz)*0.45)
	} else {
		yarnCol = ttwdwLerpRGB(oatDark, oatMid, 0.40*yarnTone+0.35*twist+0.25*heather)
		yarnCol = ttwdwLerpRGB(yarnCol, oatLight, ttwdwSmoothstep(0.55, 0.92, fuzz)*0.45)
	}

	// Signature Harris tweed multicolored wool flecks / neps (rust-orange, heather-plum, ochre).
	fleckRust := ttwdwPeriodicValueNoise(u, v, nThreads*2, nThreads*2, seed+257)
	fleckOchre := ttwdwPeriodicValueNoise(u, v, nThreads*2, nThreads*2, seed+311)
	fleckPlum := ttwdwPeriodicValueNoise(u, v, nThreads*2, nThreads*2, seed+373)

	rustMask := ttwdwSmoothstep(0.84, 0.95, fleckRust) * inYarn
	ochreMask := ttwdwSmoothstep(0.86, 0.96, fleckOchre) * inYarn
	plumMask := ttwdwSmoothstep(0.88, 0.97, fleckPlum) * inYarn

	yarnCol = ttwdwLerpRGB(yarnCol, ttwdwRGB{0.66, 0.30, 0.14}, rustMask*0.78)
	yarnCol = ttwdwLerpRGB(yarnCol, ttwdwRGB{0.72, 0.56, 0.24}, ochreMask*0.65)
	yarnCol = ttwdwLerpRGB(yarnCol, ttwdwRGB{0.42, 0.24, 0.30}, plumMask*0.58)

	// Wear adds pale fuzzy pilling/lint and gentle sun-fading on raised crowns.
	wearNoise := ttwdwPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat*4, 3, seed+419)
	pillNoise := ttwdwPeriodicValueNoise(u, v, nThreads*3, nThreads*3, seed+461)
	wearMask := ttwdwClamp01(ttwdwSmoothstep(0.32, 0.80, wearNoise) * opts.Wear * (0.45 + 0.55*arch))
	pillMask := ttwdwClamp01(ttwdwSmoothstep(0.76, 0.93, pillNoise) * opts.Wear * arch)
	lintCol := ttwdwRGB{0.76, 0.72, 0.64}
	yarnCol = ttwdwLerpRGB(yarnCol, lintCol, wearMask*0.30+pillMask*0.38)

	// Deep shadowed weave interstices.
	crevice := ttwdwClamp01(inYarn * (0.38 + 0.62*arch))
	shadowCol := ttwdwRGB{0.12, 0.11, 0.08}
	albedo := ttwdwLerpRGB(shadowCol, yarnCol, ttwdwSmoothstep(0.03, 0.80, crevice))

	// Harris tweed is heavily matte and fuzzy; raised worn areas get slightly more fuzzy nap.
	_ = along
	roughness := ttwdwClamp01(0.95 - 0.09*inYarn*arch + (fineNap-0.5)*0.05 + wearMask*0.04)

	return ttwdwSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: ttwdwClamp01(0.18 + 0.82*crevice),
	}
}

// ttwdwEvalHoundstooth synthesizes crisp interlocking charcoal-black and warm-cream
// broken-check houndstooth 2x2 twill suiting fabric with fine twisted yarn thread relief.
func ttwdwEvalHoundstooth(u, v float64, opts ttwdwOptions) ttwdwSample {
	// Authentic houndstooth = 2/2 twill with 4-dark / 4-light warp and weft stripes (8 threads per check).
	threadsPerCheck := 8
	nThreads := threadsPerCheck * opts.Repeat
	nf := float64(nThreads)
	seed := uint64(opts.Seed) ^ 0x400d570074005017

	// Very subtle tailoring weave micro-organic drift (tighter than Harris tweed).
	warpU := (ttwdwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 2, seed+19) - 0.5) * 0.0022
	warpV := (ttwdwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 2, seed+37) - 0.5) * 0.0022
	wu := u + warpU
	wv := v + warpV

	pu := wu * nf
	pv := wv * nf
	ix, fx := ttwdwFloorFrac(pu)
	iy, fy := ttwdwFloorFrac(pv)

	ixW := ttwdwWrapInt(ix, nThreads)
	iyW := ttwdwWrapInt(iy, nThreads)

	// Classic 2/2 diagonal twill phase.
	phase := ttwdwWrapInt(ixW+iyW, 4)

	// Tightly spun worsted suiting yarn width.
	slub := ttwdwPeriodicValueNoise(u, v, nThreads, nThreads, seed+61)
	halfW := 0.485 + (slub-0.5)*0.03

	isWarp, baseH, arch, across, _ := ttwdwTwill2x2(fx, fy, phase, halfW)

	// Crisp 2-ply worsted suiting twist striations along the yarn axis.
	var twist, fineRib float64
	var threadID int
	if isWarp {
		twist = 0.5 + 0.5*math.Sin(2.0*math.Pi*(pv*1.75+across*3.4))
		fineRib = 0.5 + 0.5*math.Sin(2.0*math.Pi*(across*7.0+pv*2.5))
		threadID = ixW
	} else {
		twist = 0.5 + 0.5*math.Sin(2.0*math.Pi*(pu*1.75+across*3.4))
		fineRib = 0.5 + 0.5*math.Sin(2.0*math.Pi*(across*7.0+pu*2.5))
		threadID = iyW + nThreads
	}

	microFiber := ttwdwPeriodicFBM(u, v, nThreads*2, nThreads*2, 2, seed+97)
	yarnTone := ttwdwHash1D(uint64(threadID), seed+149)

	inYarn := ttwdwSmoothstep(0.03, 0.14, baseH)
	height := ttwdwClamp01(baseH + inYarn*((twist-0.5)*0.085+(fineRib-0.5)*0.035+(microFiber-0.5)*0.03))

	// Houndstooth color assignment: 4 dark threads, 4 light threads in both warp and weft.
	warpDark := (ixW % threadsPerCheck) < 4
	weftDark := (iyW % threadsPerCheck) < 4
	isDark := (isWarp && warpDark) || (!isWarp && weftDark)

	charcoalDeep := ttwdwRGB{0.09, 0.095, 0.11}
	charcoalMid := ttwdwRGB{0.15, 0.155, 0.175}
	charcoalHi := ttwdwRGB{0.21, 0.215, 0.235}

	ivoryShadow := ttwdwRGB{0.73, 0.69, 0.61}
	ivoryMid := ttwdwRGB{0.86, 0.82, 0.74}
	ivoryHi := ttwdwRGB{0.93, 0.90, 0.83}

	var yarnCol ttwdwRGB
	if isDark {
		yarnCol = ttwdwLerpRGB(charcoalDeep, charcoalMid, 0.45*twist+0.35*yarnTone+0.20*microFiber)
		yarnCol = ttwdwLerpRGB(yarnCol, charcoalHi, ttwdwSmoothstep(0.55, 0.95, arch*twist)*0.45)
	} else {
		yarnCol = ttwdwLerpRGB(ivoryShadow, ivoryMid, 0.45*twist+0.35*yarnTone+0.20*microFiber)
		yarnCol = ttwdwLerpRGB(yarnCol, ivoryHi, ttwdwSmoothstep(0.55, 0.95, arch*twist)*0.45)
	}

	// Wear on worsted suiting: subtle burnished sheen on crowns + soft lint/fuzz on dark yarns.
	wearField := ttwdwPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat*4, 3, seed+223)
	wearMask := ttwdwClamp01(ttwdwSmoothstep(0.35, 0.82, wearField) * opts.Wear * arch)
	if isDark {
		yarnCol = ttwdwLerpRGB(yarnCol, ttwdwRGB{0.34, 0.34, 0.35}, wearMask*0.32)
	} else {
		yarnCol = ttwdwLerpRGB(yarnCol, ttwdwRGB{0.76, 0.72, 0.64}, wearMask*0.24)
	}

	crevice := ttwdwClamp01(inYarn * (0.26 + 0.74*arch))
	pocketCol := ttwdwRGB{0.05, 0.05, 0.06}
	if !isDark {
		pocketCol = ttwdwRGB{0.32, 0.29, 0.24}
	}
	albedo := ttwdwLerpRGB(pocketCol, yarnCol, ttwdwSmoothstep(0.03, 0.84, crevice))

	// Worsted suiting wool has slightly tighter, smoother matte finish than coarse Harris tweed;
	// heavy wear subtly polishes pressed wool crowns (classic tailored-suit sheen).
	roughness := ttwdwClamp01(0.86 - 0.11*inYarn*arch - wearMask*0.10 + (microFiber-0.5)*0.05)

	return ttwdwSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: ttwdwClamp01(0.16 + 0.84*crevice),
	}
}

// ttwdwTartanSett returns the traditional Highland tartan thread color index for
// a symmetric 24-thread sett:
// 0 = deep forest green, 1 = Highland navy, 2 = crimson red, 3 = gold overcheck, 4 = black guard.
func ttwdwTartanSett(idx int) int {
	// Symmetric 24-thread Highland sett (divisible by 4 for seamless 2/2 twill).
	var sett = [24]int{
		0, 0, 0, // forest green
		3,       // gold overcheck
		0, 0, 0, // forest green
		4, 4, // black guard
		1, 1, // Highland navy
		2, 2, // crimson center
		1, 1, // Highland navy
		4, 4, // black guard
		0, 0, 0, // forest green
		3,       // gold overcheck
		0, 0, 0, // forest green
	}
	return sett[ttwdwWrapInt(idx, 24)]
}

func ttwdwTartanPalette(colorIdx int) (dark, mid, light ttwdwRGB) {
	switch colorIdx {
	case 0: // deep forest green
		return ttwdwRGB{0.06, 0.17, 0.11}, ttwdwRGB{0.10, 0.26, 0.17}, ttwdwRGB{0.16, 0.35, 0.23}
	case 1: // Highland navy
		return ttwdwRGB{0.06, 0.10, 0.20}, ttwdwRGB{0.10, 0.16, 0.31}, ttwdwRGB{0.16, 0.23, 0.41}
	case 2: // crimson red
		return ttwdwRGB{0.34, 0.06, 0.08}, ttwdwRGB{0.55, 0.11, 0.14}, ttwdwRGB{0.68, 0.18, 0.20}
	case 3: // warm gold overcheck
		return ttwdwRGB{0.58, 0.42, 0.11}, ttwdwRGB{0.78, 0.60, 0.19}, ttwdwRGB{0.89, 0.74, 0.30}
	default: // charcoal-black guard
		return ttwdwRGB{0.05, 0.06, 0.08}, ttwdwRGB{0.09, 0.10, 0.12}, ttwdwRGB{0.14, 0.15, 0.18}
	}
}

// ttwdwEvalTartan synthesizes traditional Highland wool plaid with intersecting
// deep-forest-green, navy, crimson, and gold-accented sett stripes woven over a 2x2 diagonal twill ground.
func ttwdwEvalTartan(u, v float64, opts ttwdwOptions) ttwdwSample {
	const settLen = 24
	nThreads := settLen * opts.Repeat
	nf := float64(nThreads)
	seed := uint64(opts.Seed) ^ 0x7a27a441941a4d01

	// Subtle brushed wool loom irregularity (strictly periodic).
	warpU := (ttwdwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 2, seed+23) - 0.5) * 0.0032
	warpV := (ttwdwPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 2, seed+41) - 0.5) * 0.0032
	wu := u + warpU
	wv := v + warpV

	pu := wu * nf
	pv := wv * nf
	ix, fx := ttwdwFloorFrac(pu)
	iy, fy := ttwdwFloorFrac(pv)

	ixW := ttwdwWrapInt(ix, nThreads)
	iyW := ttwdwWrapInt(iy, nThreads)

	// 2/2 diagonal twill ground.
	phase := ttwdwWrapInt(ixW+iyW, 4)

	slub := ttwdwPeriodicFBM(u, v, nThreads/2, nThreads/2, 2, seed+67)
	halfW := 0.49 + (slub-0.5)*0.04

	isWarp, baseH, arch, across, _ := ttwdwTwill2x2(fx, fy, phase, halfW)

	var twist float64
	var threadID, colorIdx int
	if isWarp {
		twist = 0.5 + 0.5*math.Sin(2.0*math.Pi*(pv*1.5+across*3.0))
		threadID = ixW
		colorIdx = ttwdwTartanSett(ixW)
	} else {
		twist = 0.5 + 0.5*math.Sin(2.0*math.Pi*(pu*1.5+across*3.0))
		threadID = iyW + nThreads
		colorIdx = ttwdwTartanSett(iyW)
	}

	brushedNap := ttwdwPeriodicFBM(u, v, nThreads*2, nThreads*2, 3, seed+109)
	fineFuzz := ttwdwPeriodicValueNoise(u, v, nThreads*3, nThreads*3, seed+163)
	yarnTone := ttwdwHash1D(uint64(threadID), seed+199)

	inYarn := ttwdwSmoothstep(0.03, 0.15, baseH)
	height := ttwdwClamp01(baseH + inYarn*((twist-0.5)*0.08+(brushedNap-0.5)*0.065+(fineFuzz-0.5)*0.035))

	colDark, colMid, colLight := ttwdwTartanPalette(colorIdx)
	yarnCol := ttwdwLerpRGB(colDark, colMid, 0.40*yarnTone+0.35*twist+0.25*brushedNap)
	yarnCol = ttwdwLerpRGB(yarnCol, colLight, ttwdwSmoothstep(0.52, 0.92, arch*0.6+brushedNap*0.4)*0.48)

	// Subtle wool color bleed at crossings where orthogonal threads brush together.
	otherIdx := ttwdwTartanSett(iyW)
	if !isWarp {
		otherIdx = ttwdwTartanSett(ixW)
	}
	if otherIdx != colorIdx {
		_, otherMid, _ := ttwdwTartanPalette(otherIdx)
		bleed := (1.0 - arch) * 0.22
		yarnCol = ttwdwLerpRGB(yarnCol, otherMid, bleed)
	}

	// Wear gently softens colors and introduces pale brushed-wool nap fuzz.
	wearNoise := ttwdwPeriodicFBM(u, v, opts.Repeat*4, opts.Repeat*4, 3, seed+277)
	wearMask := ttwdwClamp01(ttwdwSmoothstep(0.30, 0.80, wearNoise) * opts.Wear * (0.4 + 0.6*arch))
	fadeCol := ttwdwRGB{0.62, 0.60, 0.56}
	yarnCol = ttwdwLerpRGB(yarnCol, fadeCol, wearMask*0.28)

	crevice := ttwdwClamp01(inYarn * (0.28 + 0.72*arch))
	pocketCol := ttwdwRGB{0.04, 0.04, 0.05}
	albedo := ttwdwLerpRGB(pocketCol, yarnCol, ttwdwSmoothstep(0.03, 0.85, crevice))

	roughness := ttwdwClamp01(0.92 - 0.10*inYarn*arch + (fineFuzz-0.5)*0.05 + wearMask*0.04)

	return ttwdwSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: ttwdwClamp01(0.17 + 0.83*crevice),
	}
}

// ttwdwYarnProfile computes a rounded elliptical wool yarn cross-section in [0, 1].
func ttwdwYarnProfile(d, halfW float64) float64 {
	ad := math.Abs(d)
	if ad >= halfW || halfW <= 1e-6 {
		return 0.0
	}
	t := ad / halfW
	return math.Sqrt(math.Max(0.0, 1.0-t*t))
}

func ttwdwComputeSeamMAE(albedos []ttwdwRGB, w, h int) float64 {
	if w <= 1 || h <= 1 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		a := albedos[y*w]
		b := albedos[y*w+(w-1)]
		sum += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
		count += 3
	}
	for x := 0; x < w; x++ {
		a := albedos[x]
		b := albedos[(h-1)*w+x]
		sum += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
		count += 3
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func ttwdwPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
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
		sum += amp * ttwdwPeriodicValueNoise(u, v, fx, fy, seed+uint64(o)*0x9e3779b97f4a7c15)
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

func ttwdwPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix, fx := ttwdwFloorFrac(x)
	iy, fy := ttwdwFloorFrac(y)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := ttwdwWrapInt(ix, px)
	x1 := ttwdwWrapInt(ix+1, px)
	y0 := ttwdwWrapInt(iy, py)
	y1 := ttwdwWrapInt(iy+1, py)

	n00 := ttwdwHash2D(x0, y0, seed)
	n10 := ttwdwHash2D(x1, y0, seed)
	n01 := ttwdwHash2D(x0, y1, seed)
	n11 := ttwdwHash2D(x1, y1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func ttwdwHash1D(x, seed uint64) float64 {
	h := x*0xbf58476d1ce4e5b9 ^ seed*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func ttwdwHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ seed
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / (1 << 53))
}

func ttwdwFloorFrac(x float64) (int, float64) {
	f := math.Floor(x)
	return int(f), x - f
}

func ttwdwWrapInt(v, m int) int {
	if m <= 0 {
		return 0
	}
	r := v % m
	if r < 0 {
		r += m
	}
	return r
}

func ttwdwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ttwdwClamp01(v float64) float64 {
	return ttwdwClamp(v, 0.0, 1.0)
}

func ttwdwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ttwdwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func ttwdwLerpRGB(a, b ttwdwRGB, t float64) ttwdwRGB {
	t = ttwdwClamp01(t)
	return ttwdwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func ttwdwToByte(v float64) uint8 {
	c := ttwdwClamp01(v)
	return uint8(math.Round(c * 255.0))
}
