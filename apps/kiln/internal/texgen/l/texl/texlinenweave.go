package texl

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

var TexlinenweaveCommand = &clikit.Command{
	Name:    "texlinenweave",
	Summary: "Synthesize seamless procedural unbleached flax, fine ivory table linen, and coarse medieval homespun linen PBR textures",
	Define:  tlnnwDefine,
}

const (
	tlnnwDefaultStyle  = "flax"
	tlnnwDefaultSize   = 512
	tlnnwMinSize       = 16
	tlnnwMaxSize       = 2048
	tlnnwDefaultRepeat = 4
	tlnnwMinRepeat     = 1
	tlnnwMaxRepeat     = 32
	tlnnwDefaultWear   = 0.2
	tlnnwMinWear       = 0.0
	tlnnwMaxWear       = 1.0
	tlnnwDefaultSeed   = int64(42)
)

var tlnnwValidStyles = []string{"flax", "ivory", "homespun"}

type tlnnwRGB struct {
	r, g, b float64
}

type tlnnwStyleSpec struct {
	name             string
	warpA            tlnnwRGB
	warpB            tlnnwRGB
	weftA            tlnnwRGB
	weftB            tlnnwRGB
	slubAccent       tlnnwRGB
	stripeColor      tlnnwRGB
	poreColor        tlnnwRGB
	threadsPerRepeat int // must be even so 1-over-1 plain weave tiles seamlessly
	threadRadius     float64
	slubAmp          float64
	slubFreq         float64
	loomWarpAmp      float64
	drapeAmp         float64
	creaseAmp        float64
	fuzzBase         float64
	baseRoughness    float64
	poreRoughness    float64
	normalStrength   float64
	stripeStrength   float64
	twistFreq        float64
}

type tlnnwOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tlnnwRGB
	Wear    float64
	Seed    int64
}

type tlnnwOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tlnnwReport struct {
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tlnnwResult struct {
	clikit.Result
	tlnnwReport
}

type tlnnwSample struct {
	albedo    tlnnwRGB
	height    float64
	roughness float64
	poreMask  float64 // 0 in open pore, 1 on thread body
}

type tlnnwMaps struct {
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

func tlnnwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", tlnnwDefaultStyle, "linen fabric `style` ("+strings.Join(tlnnwValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tlnnwDefaultSize, tlnnwMinSize, tlnnwMaxSize)
	fs.IntVar(&repeat, "repeat", tlnnwDefaultRepeat, fmt.Sprintf("macro weave `repeat` count per tile (%d..%d)", tlnnwMinRepeat, tlnnwMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex color override for the fabric base tone")
	fs.Float64Var(&wear, "wear", tlnnwDefaultWear, fmt.Sprintf("pilling, crease fray, and fading `wear` intensity (%g..%g)", tlnnwMinWear, tlnnwMaxWear))
	fs.Int64Var(&seed, "seed", tlnnwDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex linenweave takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex linenweave requires -o <dir-or-file.png>")
		}

		spec, err := tlnnwResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tlnnwCheckIntRange("repeat", repeat, tlnnwMinRepeat, tlnnwMaxRepeat); err != nil {
			return err
		}
		if err := tlnnwCheckFloatRange("wear", wear, tlnnwMinWear, tlnnwMaxWear); err != nil {
			return err
		}

		var tintRGB tlnnwRGB
		var normTint string
		hasTint := false
		if strings.TrimSpace(tintStr) != "" {
			parsed, hexNorm, err := tlnnwParseHexColor(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			normTint = hexNorm
			hasTint = true
		}

		opts := tlnnwOptions{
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

		paths, err := tlnnwResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tlnnwSynthesize(opts, spec)
		if err := tlnnwWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tlnnwWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tlnnwWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tlnnwWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tlnnwWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tlnnwReport{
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
			MeanLuminance:    tlnnwRound4(maps.meanLuma),
			MeanRoughness:    tlnnwRound4(maps.meanRough),
			MeanAO:           tlnnwRound4(maps.meanAO),
			SeamlessEdgeDiff: tlnnwRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tlnnwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texlinenweave"},
			tlnnwReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlnnwResolveStyle(raw string) (tlnnwStyleSpec, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "flax":
		return tlnnwStyleSpec{
			name:             "flax",
			warpA:            tlnnwRGB{0.76, 0.70, 0.59}, // warm oatmeal flax
			warpB:            tlnnwRGB{0.68, 0.61, 0.50},
			weftA:            tlnnwRGB{0.81, 0.75, 0.64}, // slightly lighter unbleached weft
			weftB:            tlnnwRGB{0.72, 0.65, 0.54},
			slubAccent:       tlnnwRGB{0.51, 0.44, 0.34}, // natural flax husk slubs
			stripeColor:      tlnnwRGB{0.64, 0.57, 0.46},
			poreColor:        tlnnwRGB{0.27, 0.23, 0.18},
			threadsPerRepeat: 12,
			threadRadius:     0.83,
			slubAmp:          0.22,
			slubFreq:         3.0,
			loomWarpAmp:      0.0022,
			drapeAmp:         0.045,
			creaseAmp:        0.025,
			fuzzBase:         0.16,
			baseRoughness:    0.84,
			poreRoughness:    0.96,
			normalStrength:   2.9,
			stripeStrength:   0.0,
			twistFreq:        2.0,
		}, nil
	case "ivory":
		return tlnnwStyleSpec{
			name:             "ivory",
			warpA:            tlnnwRGB{0.93, 0.90, 0.85}, // crisp bleached ivory
			warpB:            tlnnwRGB{0.88, 0.85, 0.79},
			weftA:            tlnnwRGB{0.95, 0.92, 0.87},
			weftB:            tlnnwRGB{0.90, 0.87, 0.81},
			slubAccent:       tlnnwRGB{0.82, 0.78, 0.71},
			stripeColor:      tlnnwRGB{0.89, 0.86, 0.80},
			poreColor:        tlnnwRGB{0.58, 0.55, 0.49},
			threadsPerRepeat: 20,
			threadRadius:     0.91,
			slubAmp:          0.07,
			slubFreq:         2.0,
			loomWarpAmp:      0.0008,
			drapeAmp:         0.095,
			creaseAmp:        0.04,
			fuzzBase:         0.06,
			baseRoughness:    0.68,
			poreRoughness:    0.86,
			normalStrength:   2.3,
			stripeStrength:   0.0,
			twistFreq:        2.5,
		}, nil
	case "homespun":
		return tlnnwStyleSpec{
			name:             "homespun",
			warpA:            tlnnwRGB{0.64, 0.51, 0.34}, // rustic ochre-tan homespun
			warpB:            tlnnwRGB{0.53, 0.41, 0.26},
			weftA:            tlnnwRGB{0.69, 0.56, 0.39},
			weftB:            tlnnwRGB{0.57, 0.44, 0.29},
			slubAccent:       tlnnwRGB{0.39, 0.29, 0.18},
			stripeColor:      tlnnwRGB{0.34, 0.28, 0.23}, // muted medieval woven stripe band
			poreColor:        tlnnwRGB{0.18, 0.14, 0.10},
			threadsPerRepeat: 8,
			threadRadius:     0.79,
			slubAmp:          0.34,
			slubFreq:         4.0,
			loomWarpAmp:      0.0042,
			drapeAmp:         0.06,
			creaseAmp:        0.085,
			fuzzBase:         0.34,
			baseRoughness:    0.88,
			poreRoughness:    0.98,
			normalStrength:   3.6,
			stripeStrength:   0.38,
			twistFreq:        1.5,
		}, nil
	default:
		return tlnnwStyleSpec{}, fmt.Errorf("unknown style %q (want %s)", raw, strings.Join(tlnnwValidStyles, ", "))
	}
}

func tlnnwResolvePaths(out string) (tlnnwOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tlnnwOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return tlnnwOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tlnnwOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tlnnwOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tlnnwSynthesize(opts tlnnwOptions, spec tlnnwStyleSpec) tlnnwMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	poreBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tlnnwEvalSample(u, v, opts, spec)
			idx := row + x

			heightBuf[idx] = s.height
			poreBuf[idx] = s.poreMask

			r := tlnnwClamp(s.albedo.r, 0, 1)
			g := tlnnwClamp(s.albedo.g, 0, 1)
			b := tlnnwClamp(s.albedo.b, 0, 1)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tlnnwToByte(r),
				G: tlnnwToByte(g),
				B: tlnnwToByte(b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tlnnwToByte(s.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tlnnwToByte(s.height)})

			sumLuma += 0.2126*r + 0.7152*g + 0.0722*b
			sumRough += s.roughness
		}
	}

	normalImg := tlnnwComputeNormal(heightBuf, w, h, spec.normalStrength)
	aoImg, meanAO := tlnnwComputeAO(heightBuf, poreBuf, w, h)
	seamDiff := tlnnwComputeSeamDiff(albedoImg)

	return tlnnwMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		meanLuma:  sumLuma / float64(total),
		meanRough: sumRough / float64(total),
		meanAO:    meanAO,
		seamDiff:  seamDiff,
	}
}

func tlnnwEvalSample(u, v float64, opts tlnnwOptions, spec tlnnwStyleSpec) tlnnwSample {
	u = tlnnwWrapUnit(u)
	v = tlnnwWrapUnit(v)
	seed := uint64(opts.Seed)
	wear := opts.Wear
	threads := opts.Repeat * spec.threadsPerRepeat
	fThreads := float64(threads)

	// Periodic loom tension warp so yarns wander organically without breaking tileability.
	warpPeriod := tlnnwMaxInt(2, opts.Repeat*2)
	warpU := (tlnnwPeriodicFBM(u, v, warpPeriod, warpPeriod, 2, seed^0x1101) - 0.5) * 2.0
	warpV := (tlnnwPeriodicFBM(u, v, warpPeriod, warpPeriod, 2, seed^0x2202) - 0.5) * 2.0
	uW := tlnnwWrapUnit(u + warpU*spec.loomWarpAmp)
	vW := tlnnwWrapUnit(v + warpV*spec.loomWarpAmp)

	gx := uW * fThreads
	gy := vW * fThreads
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)
	ixMod := tlnnwModInt(ix, threads)
	iyMod := tlnnwModInt(iy, threads)

	// Per-thread deterministic traits (strictly periodic via ixMod / iyMod).
	warpHash := tlnnwHash2(ixMod, 0, seed^0x3303)
	weftHash := tlnnwHash2(0, iyMod, seed^0x4404)
	warpTone := tlnnwHashUnit(warpHash)
	weftTone := tlnnwHashUnit(weftHash)
	warpWidthJitter := (tlnnwHashUnit(warpHash^0x9e3779b97f4a7c15) - 0.5) * 0.14
	weftWidthJitter := (tlnnwHashUnit(weftHash^0xbf58476d1ce4e5b9) - 0.5) * 0.14

	// Irregular slubbed yarn thickness along each individual thread.
	slubPeriod := tlnnwMaxInt(2, int(math.Round(float64(opts.Repeat)*spec.slubFreq)))
	warpSlubRaw := tlnnwPeriodicNoise1D(vW, slubPeriod, warpHash^0x5505)
	weftSlubRaw := tlnnwPeriodicNoise1D(uW, slubPeriod, weftHash^0x6606)
	warpSlub := tlnnwSmoothstep(0.55, 0.92, warpSlubRaw) * spec.slubAmp
	weftSlub := tlnnwSmoothstep(0.55, 0.92, weftSlubRaw) * spec.slubAmp
	warpThin := (warpSlubRaw - 0.5) * spec.slubAmp * 0.45
	weftThin := (weftSlubRaw - 0.5) * spec.slubAmp * 0.45

	// Wear thins frayed threads slightly in worn patches.
	wearPeriod := tlnnwMaxInt(2, opts.Repeat)
	wearField := tlnnwPeriodicFBM(u, v, wearPeriod, wearPeriod, 3, seed^0x7707)
	wearPatch := tlnnwSmoothstep(0.35, 0.82, wearField) * wear

	warpRadius := tlnnwClamp(spec.threadRadius+warpWidthJitter+warpSlub*0.35+warpThin*0.25-wearPatch*0.07, 0.48, 0.96)
	weftRadius := tlnnwClamp(spec.threadRadius+weftWidthJitter+weftSlub*0.35+weftThin*0.25-wearPatch*0.07, 0.48, 0.96)

	dx := math.Abs(fx-0.5) * 2.0
	dy := math.Abs(fy-0.5) * 2.0

	warpNormD := dx / warpRadius
	weftNormD := dy / weftRadius

	// Smooth thread cross-section mask and cylindrical height profile.
	warpMask := 1.0 - tlnnwSmoothstep(0.86, 1.04, warpNormD)
	weftMask := 1.0 - tlnnwSmoothstep(0.86, 1.04, weftNormD)

	warpCyl := 0.0
	if warpNormD < 1.0 {
		warpCyl = math.Sqrt(math.Max(0, 1.0-warpNormD*warpNormD))
	}
	weftCyl := 0.0
	if weftNormD < 1.0 {
		weftCyl = math.Sqrt(math.Max(0, 1.0-weftNormD*weftNormD))
	}

	// Continuous 1-over-1 plain weave arch (even thread count ensures exact periodicity).
	warpSign := 1.0
	if ixMod&1 == 1 {
		warpSign = -1.0
	}
	weftSign := -1.0
	if iyMod&1 == 1 {
		weftSign = 1.0
	}
	warpArch := 0.5 + 0.5*warpSign*math.Cos((gy-0.5)*math.Pi)
	weftArch := 0.5 + 0.5*weftSign*math.Cos((gx-0.5)*math.Pi)

	// Fine twisted-ply fiber striations along each yarn.
	warpPhase := tlnnwHashUnit(warpHash^0x123456789abcdef) * 2.0 * math.Pi
	weftPhase := tlnnwHashUnit(weftHash^0xfedcba987654321) * 2.0 * math.Pi
	warpTwist := math.Sin(2.0*math.Pi*(spec.twistFreq*gy+0.42*(fx-0.5))+warpPhase) * warpCyl
	weftTwist := math.Sin(2.0*math.Pi*(spec.twistFreq*gx+0.42*(fy-0.5))+weftPhase) * weftCyl

	warpH := warpMask * (0.24 + 0.42*warpArch + 0.22*warpCyl + 0.035*warpTwist + 0.14*warpSlub)
	weftH := weftMask * (0.24 + 0.42*weftArch + 0.22*weftCyl + 0.035*weftTwist + 0.14*weftSlub)

	// Determine dominant thread at crossings with soft anti-aliased transition.
	diffH := warpH - weftH
	warpWeight := tlnnwSmoothstep(-0.045, 0.045, diffH)
	threadCover := math.Max(warpMask, weftMask)
	weaveH := tlnnwLerp(weftH, warpH, warpWeight)

	// Macro soft drape wrinkles and weathered crease ridges.
	drapePeriod := tlnnwMaxInt(1, opts.Repeat/2)
	drapeWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(float64(drapePeriod)*u+float64(drapePeriod)*v*0.5)+
		2.5*tlnnwPeriodicFBM(u, v, tlnnwMaxInt(2, opts.Repeat), tlnnwMaxInt(2, opts.Repeat), 2, seed^0x8808))
	drapeH := (drapeWave - 0.5) * spec.drapeAmp

	creaseNoise := tlnnwPeriodicFBM(u, v, tlnnwMaxInt(2, opts.Repeat), tlnnwMaxInt(2, opts.Repeat), 3, seed^0x9909)
	creaseRidge := 1.0 - math.Abs(creaseNoise*2.0-1.0)
	creaseMask := tlnnwSmoothstep(0.76, 0.96, creaseRidge) * (spec.creaseAmp + wear*0.06)

	// High-frequency fiber pilling / surface fuzz.
	fuzzPeriod := tlnnwMaxInt(8, threads*2)
	fuzzNoise := tlnnwPeriodicNoise2D(u, v, fuzzPeriod, fuzzPeriod, seed^0xaa0a)
	fuzzAmount := (spec.fuzzBase + wear*0.35 + wearPatch*0.25) * tlnnwSmoothstep(0.58, 0.94, fuzzNoise)

	// Base yarn colors.
	warpCol := tlnnwLerpRGB(spec.warpA, spec.warpB, warpTone)
	weftCol := tlnnwLerpRGB(spec.weftA, spec.weftB, weftTone)

	// Subtle woven stripe bands (prominent on medieval homespun tunic linen).
	if spec.stripeStrength > 0 {
		bandPeriod := spec.threadsPerRepeat
		inWarpStripe := (ixMod%bandPeriod == 1) || (ixMod%bandPeriod == 2)
		inWeftStripe := (iyMod%bandPeriod == 1)
		if inWarpStripe {
			warpCol = tlnnwLerpRGB(warpCol, spec.stripeColor, spec.stripeStrength)
		}
		if inWeftStripe {
			weftCol = tlnnwLerpRGB(weftCol, spec.stripeColor, spec.stripeStrength*0.55)
		}
	}

	// Slub husk flecks darken thick slub knots slightly.
	warpCol = tlnnwLerpRGB(warpCol, spec.slubAccent, tlnnwClamp(warpSlub*1.15, 0, 0.55))
	weftCol = tlnnwLerpRGB(weftCol, spec.slubAccent, tlnnwClamp(weftSlub*1.15, 0, 0.55))

	// Apply optional -tint override while preserving relative yarn & slub contrast.
	if opts.HasTint {
		refBase := tlnnwLerpRGB(spec.warpA, spec.weftA, 0.5)
		warpCol = tlnnwApplyTint(warpCol, refBase, opts.TintRGB)
		weftCol = tlnnwApplyTint(weftCol, refBase, opts.TintRGB)
	}

	// Fine micro-variation along fibers.
	microGrain := (tlnnwPeriodicNoise2D(u, v, fuzzPeriod, fuzzPeriod, seed^0xbb0b) - 0.5) * 0.06
	threadCol := tlnnwLerpRGB(weftCol, warpCol, warpWeight)
	threadCol = tlnnwAddScalarRGB(threadCol, microGrain)

	// Subtle self-shadowing where yarn dips under perpendicular crossing.
	activeArch := tlnnwLerp(weftArch, warpArch, warpWeight)
	underShade := 0.86 + 0.14*activeArch
	threadCol = tlnnwScaleRGB(threadCol, underShade)

	// Blend thread color with shadowed inter-thread pore color.
	poreCol := spec.poreColor
	if opts.HasTint {
		poreCol = tlnnwScaleRGB(opts.TintRGB, 0.36)
	}
	albedo := tlnnwLerpRGB(poreCol, threadCol, threadCover)

	// Wear fading, frayed crease whitening, and subtle pilling highlights.
	if wear > 0 || spec.fuzzBase > 0.2 {
		// Sun/abrasion fading shifts worn crowns slightly lighter and less saturated.
		luma := 0.2126*albedo.r + 0.7152*albedo.g + 0.0722*albedo.b
		faded := tlnnwRGB{
			r: tlnnwClamp(luma*0.82+albedo.r*0.18+0.05, 0, 1),
			g: tlnnwClamp(luma*0.82+albedo.g*0.18+0.045, 0, 1),
			b: tlnnwClamp(luma*0.82+albedo.b*0.18+0.04, 0, 1),
		}
		albedo = tlnnwLerpRGB(albedo, faded, tlnnwClamp(wearPatch*0.42+creaseMask*1.6, 0, 0.55))

		// Pilling fuzz creates pale stray fiber flecks.
		fuzzHighlight := tlnnwAddScalarRGB(albedo, 0.09)
		albedo = tlnnwLerpRGB(albedo, fuzzHighlight, tlnnwClamp(fuzzAmount*0.35, 0, 0.28))
	}

	// Combine height: weave + drape + crease ridge + fuzz micro-relief.
	height := tlnnwClamp(weaveH+drapeH-creaseMask*0.75+fuzzAmount*0.045, 0.02, 0.99)

	// Roughness: smooth satin-matte on ivory crowns, high matte roughness on flax/homespun,
	// elevated in pores, slubs, creases, and worn fuzzy regions.
	activeSlub := tlnnwLerp(weftSlub, warpSlub, warpWeight)
	activeCyl := tlnnwLerp(weftCyl, warpCyl, warpWeight)
	crownSmooth := -0.055 * activeCyl * activeArch
	if spec.name == "ivory" {
		crownSmooth = -0.08 * activeCyl * activeArch
	}
	rough := tlnnwLerp(spec.poreRoughness, spec.baseRoughness, threadCover) +
		crownSmooth +
		activeSlub*0.12 +
		fuzzAmount*0.10 +
		wearPatch*0.08 +
		creaseMask*0.45 +
		(fuzzNoise-0.5)*0.03
	rough = tlnnwClamp(rough, 0.45, 0.99)

	return tlnnwSample{
		albedo:    albedo,
		height:    height,
		roughness: rough,
		poreMask:  threadCover * (0.45 + 0.55*activeArch),
	}
}

func tlnnwComputeNormal(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tlnnwModInt(y, h)*w+tlnnwModInt(x, w)]
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := max(strength*float64(w)/512.0, 0.8)
	scaleY := max(strength*float64(h)/512.0, 0.8)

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
				R: tlnnwToByte(nx*0.5 + 0.5),
				G: tlnnwToByte(ny*0.5 + 0.5),
				B: tlnnwToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tlnnwComputeAO(heightBuf, poreBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tlnnwModInt(y, h)*w+tlnnwModInt(x, w)]
	}

	// The horizon rings reach the same fraction of the tile along each axis.
	r1x, r1y := tlnnwMaxInt(1, w/160), tlnnwMaxInt(1, h/160)
	r2x, r2y := tlnnwMaxInt(2, w/64), tlnnwMaxInt(2, h/64)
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
					occ += dh1
				}
				dh2 := sample(x+off[0]*r2x, y+off[1]*r2y) - hc
				if dh2 > 0 {
					occ += dh2 * 0.6
				}
			}
			occ /= float64(len(offsets))

			porePenalty := (1.0 - poreBuf[idx]) * 0.34
			ao := tlnnwClamp(1.0-occ*2.4-porePenalty, 0.14, 1.0)
			img.SetGray(x, y, color.Gray{Y: tlnnwToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tlnnwComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum, count float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	return (sum / count) / 255.0
}

func tlnnwWritePNG(path string, img image.Image) error {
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

func tlnnwParseHexColor(raw string) (tlnnwRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tlnnwRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tlnnwRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r := float64((val>>16)&0xff) / 255.0
	g := float64((val>>8)&0xff) / 255.0
	b := float64(val&0xff) / 255.0
	return tlnnwRGB{r: r, g: g, b: b}, "#" + strings.ToLower(s), nil
}

func tlnnwApplyTint(col, refBase, tint tlnnwRGB) tlnnwRGB {
	refLuma := 0.2126*refBase.r + 0.7152*refBase.g + 0.0722*refBase.b
	if refLuma < 1e-4 {
		refLuma = 0.5
	}
	colLuma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
	ratio := tlnnwClamp(colLuma/refLuma, 0.35, 1.45)
	return tlnnwRGB{
		r: tlnnwClamp(tint.r*ratio, 0, 1),
		g: tlnnwClamp(tint.g*ratio, 0, 1),
		b: tlnnwClamp(tint.b*ratio, 0, 1),
	}
}

func tlnnwPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	for i := 0; i < octaves; i++ {
		sum += amp * tlnnwPeriodicNoise2D(u, v, px, py, seed+uint64(i)*0x9e3779b97f4a7c15)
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

func tlnnwPeriodicNoise2D(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tlnnwWrapUnit(u) * float64(px)
	y := tlnnwWrapUnit(v) * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := x - float64(x0)
	ty := y - float64(y0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := tlnnwModInt(x0, px)
	iy0 := tlnnwModInt(y0, py)
	ix1 := tlnnwModInt(x0+1, px)
	iy1 := tlnnwModInt(y0+1, py)

	v00 := tlnnwHashUnit(tlnnwHash2(ix0, iy0, seed))
	v10 := tlnnwHashUnit(tlnnwHash2(ix1, iy0, seed))
	v01 := tlnnwHashUnit(tlnnwHash2(ix0, iy1, seed))
	v11 := tlnnwHashUnit(tlnnwHash2(ix1, iy1, seed))

	nx0 := tlnnwLerp(v00, v10, sx)
	nx1 := tlnnwLerp(v01, v11, sx)
	return tlnnwLerp(nx0, nx1, sy)
}

func tlnnwPeriodicNoise1D(t float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	x := tlnnwWrapUnit(t) * float64(period)
	x0 := int(math.Floor(x))
	f := x - float64(x0)
	sf := f * f * (3.0 - 2.0*f)
	i0 := tlnnwModInt(x0, period)
	i1 := tlnnwModInt(x0+1, period)
	v0 := tlnnwHashUnit(tlnnwHash2(i0, 17, seed))
	v1 := tlnnwHashUnit(tlnnwHash2(i1, 17, seed))
	return tlnnwLerp(v0, v1, sf)
}

func tlnnwHash2(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b97f4a7c15) ^ (uint64(uint32(y)) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tlnnwHashUnit(h uint64) float64 {
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tlnnwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlnnwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tlnnwWrapUnit(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tlnnwModInt(v, m int) int {
	r := v % m
	if r < 0 {
		r += m
	}
	return r
}

func tlnnwMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tlnnwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tlnnwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlnnwLerpRGB(a, b tlnnwRGB, t float64) tlnnwRGB {
	return tlnnwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tlnnwScaleRGB(c tlnnwRGB, s float64) tlnnwRGB {
	return tlnnwRGB{
		r: tlnnwClamp(c.r*s, 0, 1),
		g: tlnnwClamp(c.g*s, 0, 1),
		b: tlnnwClamp(c.b*s, 0, 1),
	}
}

func tlnnwAddScalarRGB(c tlnnwRGB, d float64) tlnnwRGB {
	return tlnnwRGB{
		r: tlnnwClamp(c.r+d, 0, 1),
		g: tlnnwClamp(c.g+d, 0, 1),
		b: tlnnwClamp(c.b+d, 0, 1),
	}
}

func tlnnwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlnnwClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tlnnwToByte(v float64) uint8 {
	v = tlnnwClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tlnnwRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
