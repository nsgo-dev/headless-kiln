package clitintmask

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

const (
	tcblwDefaultStyle  = "rain"
	tcblwDefaultSize   = 512
	tcblwMinSize       = 16
	tcblwMaxSize       = 4096
	tcblwDefaultRepeat = 4
	tcblwMinRepeat     = 1
	tcblwMaxRepeat     = 32
	tcblwDefaultWear   = 0.35
	tcblwMinWear       = 0.0
	tcblwMaxWear       = 1.0
	tcblwDefaultSeed   = int64(42)
)

var TcblwValidStyles = []string{"rain", "puddle", "mossy"}

func TexcobblewetCommand() *cliassemble2.Command {
	return &cliassemble2.Command{
		Name:    "texcobblewet",
		Summary: "Synthesize seamless procedural rain-slicked wet cobblestone, reflective puddle sett paving, and mossy rain-drenched medieval cobbles PBR maps",
		Define:  tcblwDefine,
	}
}

type TcblwRGB struct {
	R, G, B float64 `json:"-" yaml:"-" xml:"-"`
}

type TcblwOptions struct {
	OutDir string
	Style  string
	Size   int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type TcblwReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	PuddleFraction   float64 `json:"puddleFraction"`
	MossFraction     float64 `json:"mossFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type TcblwResult struct {
	clicore.JSONResult
	TcblwReport
}

type tcblwMaps struct {
	Albedo         *image.NRGBA `json:"-" yaml:"-" xml:"-"`
	normal         *image.NRGBA
	roughness      *image.Gray
	ao             *image.Gray
	height         *image.Gray
	meanLuma       float64
	meanRough      float64
	meanAO         float64
	PuddleFraction float64 `json:"-" yaml:"-" xml:"-"`
	MossFraction   float64 `json:"-" yaml:"-" xml:"-"`
	seamDiff       float64
}

type tcblwStoneSample struct {
	stoneMask  float64 // 0 in mortar/joint, 1 on stone face
	crown      float64 // 0..1 rounded dome height profile
	edgeDist   float64 // distance from nearest mortar joint
	cornerDist float64 // distance from nearest stone corner
	stoneHash  uint64  // deterministic per-stone hash
	localU     float64 // 0..1 local coordinate inside stone
	localV     float64 // 0..1 local coordinate inside stone
}

type tcblwPixelEval struct {
	Col        TcblwRGB `json:"-" yaml:"-" xml:"-"`
	Height     float64  `json:"-" yaml:"-" xml:"-"`
	Roughness  float64
	stoneMask  float64
	puddleMask float64
	mossMask   float64
	aoBias     float64
}

func tcblwDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		size     int
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for seamless PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tcblwDefaultStyle, "wet cobblestone surface `style` ("+strings.Join(TcblwValidStyles, ", ")+")")
	fs.IntVar(&size, "size", tcblwDefaultSize, fmt.Sprintf("square output texture `size` in pixels (%d..%d)", tcblwMinSize, tcblwMaxSize))
	fs.IntVar(&repeat, "repeat", tcblwDefaultRepeat, fmt.Sprintf("cobble course `repeat` factor per tile (%d..%d)", tcblwMinRepeat, tcblwMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base stone `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tcblwDefaultWear, fmt.Sprintf("surface wear, puddle pooling, and moss encroachment `factor` (%g..%g)", tcblwMinWear, tcblwMaxWear))
	fs.Int64Var(&seed, "seed", tcblwDefaultSeed, "deterministic integer `seed` for stone layout, puddles, and moss")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("gen tex cobblewet takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clicore.Usagef("gen tex cobblewet requires -o <dir>")
		}

		style, err := tcblwParseStyle(styleStr)
		if err != nil {
			return clicore.Usagef("-style: %v", err)
		}
		if err := tcblwCheckIntRange("size", size, tcblwMinSize, tcblwMaxSize); err != nil {
			return err
		}
		if err := tcblwCheckIntRange("repeat", repeat, tcblwMinRepeat, tcblwMaxRepeat); err != nil {
			return err
		}
		if err := tcblwCheckFloatRange("wear", wear, tcblwMinWear, tcblwMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tcblwParseHexColor(tintHex); err != nil {
				return clicore.Usagef("-tint: %v", err)
			}
		}

		opts := TcblwOptions{
			OutDir: outDir,
			Style:  style,
			Size:   size,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tcblwGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := TcblwResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "texcobblewet"},
			TcblwReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, puddle=%.4f, moss=%.4f)\n",
				report.Output, report.Size, report.Size, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.PuddleFraction, report.MossFraction)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func tcblwParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "rain", "puddle", "mossy":
		return s, nil
	default:
		return "", fmt.Errorf("expected one of %s, got %q", strings.Join(TcblwValidStyles, ", "), raw)
	}
}

func tcblwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clicore.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcblwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clicore.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcblwParseHexColor(s string) (TcblwRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return TcblwRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return TcblwRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return TcblwRGB{
		R: float64((v>>16)&0xFF) / 255.0,
		G: float64((v>>8)&0xFF) / 255.0,
		B: float64(v&0xFF) / 255.0,
	}, nil
}

func tcblwGenerateFiles(opts TcblwOptions) (TcblwReport, error) {
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return TcblwReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	maps, err := TcblwSynthesize(opts)
	if err != nil {
		return TcblwReport{}, err
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	files := []struct {
		path string
		img  image.Image
	}{
		{albedoPath, maps.Albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := tcblwWritePNG(f.path, f.img); err != nil {
			return TcblwReport{}, err
		}
	}

	return TcblwReport{
		Output:           opts.OutDir,
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughPath,
		AO:               aoPath,
		Height:           heightPath,
		Style:            opts.Style,
		Size:             opts.Size,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tcblwRound4(maps.meanLuma),
		MeanRoughness:    tcblwRound4(maps.meanRough),
		MeanAO:           tcblwRound4(maps.meanAO),
		PuddleFraction:   tcblwRound4(maps.PuddleFraction),
		MossFraction:     tcblwRound4(maps.MossFraction),
		SeamlessEdgeDiff: tcblwRound4(maps.seamDiff),
	}, nil
}

func tcblwWritePNG(path string, img image.Image) error {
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

func TcblwSynthesize(opts TcblwOptions) (*tcblwMaps, error) {
	hasTint := false
	var tintCol TcblwRGB
	if opts.Tint != "" {
		c, err := tcblwParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	n := opts.Size
	total := n * n
	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewGray(image.Rect(0, 0, n, n))
	heightImg := image.NewGray(image.Rect(0, 0, n, n))

	heightBuf := make([]float64, total)
	puddleBuf := make([]float64, total)
	stoneMaskBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)

	var (
		sumLuma      float64
		sumRough     float64
		puddlePixels int
		mossPixels   int
	)

	invN := 1.0 / float64(n)
	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			ev := TcblwEvaluatePixel(u, v, opts, hasTint, tintCol)

			idx := y*n + x
			heightBuf[idx] = ev.Height
			puddleBuf[idx] = ev.puddleMask
			stoneMaskBuf[idx] = ev.stoneMask
			aoBiasBuf[idx] = ev.aoBias

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcblwToByte(ev.Col.R),
				G: tcblwToByte(ev.Col.G),
				B: tcblwToByte(ev.Col.B),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tcblwToByte(ev.Roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tcblwToByte(ev.Height)})

			sumLuma += tcblwLuma(ev.Col)
			sumRough += ev.Roughness
			if ev.puddleMask >= 0.5 {
				puddlePixels++
			}
			if ev.mossMask >= 0.35 {
				mossPixels++
			}
		}
	}

	normStrength := 4.0
	switch opts.Style {
	case "puddle":
		normStrength = 3.6
	case "mossy":
		normStrength = 4.4
	}
	normalImg := tcblwComputeNormals(heightBuf, puddleBuf, n, normStrength)
	aoImg, meanAO := tcblwComputeAO(heightBuf, stoneMaskBuf, puddleBuf, aoBiasBuf, n)
	seamDiff := tcblwComputeSeamDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return &tcblwMaps{
		Albedo:         albedoImg,
		normal:         normalImg,
		roughness:      roughImg,
		ao:             aoImg,
		height:         heightImg,
		meanLuma:       sumLuma * invTotal,
		meanRough:      sumRough * invTotal,
		meanAO:         meanAO,
		PuddleFraction: float64(puddlePixels) * invTotal,
		MossFraction:   float64(mossPixels) * invTotal,
		seamDiff:       seamDiff,
	}, nil
}

func TcblwEvaluatePixel(u, v float64, opts TcblwOptions, hasTint bool, tintCol TcblwRGB) tcblwPixelEval {
	seed := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x517CC1B727220A95
	courses := opts.Repeat * 2
	if courses < 2 {
		courses = 2
	}
	wear := opts.Wear

	// Periodic domain warp for natural hand-laid cobble irregularity.
	warpFreq := tcblwMaxInt(4, courses)
	wx := tcblwPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x1337C0B1) - 0.5
	wy := tcblwPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x2448D1C2) - 0.5

	warpAmp := 0.0085
	switch opts.Style {
	case "puddle":
		warpAmp = 0.0045
	case "mossy":
		warpAmp = 0.0155
	}
	warpAmp *= (0.85 + 0.45*wear)
	wu := tcblwWrap01(u + wx*warpAmp)
	wv := tcblwWrap01(v + wy*warpAmp)

	// Multi-scale strictly periodic noise fields.
	coarseFreq := tcblwMaxInt(4, courses*2)
	fineFreq := tcblwMaxInt(12, courses*6)
	microFreq := tcblwMaxInt(24, courses*12)

	macroNoise := tcblwPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x3010A01)
	detailNoise := tcblwPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x4020B02)
	microNoise := tcblwPeriodicValue(u, v, microFreq, microFreq, seed^0x5030C03)

	var st tcblwStoneSample
	switch opts.Style {
	case "mossy":
		st = tcblwSampleRiverCobbles(wu, wv, courses, wear, seed)
	case "puddle":
		st = tcblwSampleSettPaving(wu, wv, courses, wear, seed)
	default:
		st = tcblwSampleRainCobbles(wu, wv, courses, wear, seed)
	}

	// Deterministic per-stone random attributes.
	h1 := tcblwHashUnit(st.stoneHash ^ 0x1111111111111111)
	h2 := tcblwHashUnit(st.stoneHash ^ 0x2222222222222222)
	h3 := tcblwHashUnit(st.stoneHash ^ 0x3333333333333333)
	h4 := tcblwHashUnit(st.stoneHash ^ 0x4444444444444444)
	h5 := tcblwHashUnit(st.stoneHash ^ 0x5555555555555555)

	// Per-stone elevation and slight planar tilt.
	stoneOffset := (h3 - 0.5) * 0.09
	stoneTilt := (h4-0.5)*0.055*(st.localU-0.5) + (h5-0.5)*0.055*(st.localV-0.5)

	switch opts.Style {
	case "puddle":
		return tcblwEvalPuddle(u, v, st, opts, hasTint, tintCol, seed, courses, h1, h2, stoneOffset, stoneTilt, macroNoise, detailNoise, microNoise)
	case "mossy":
		return tcblwEvalMossy(u, v, st, opts, hasTint, tintCol, seed, courses, h1, h2, stoneOffset, stoneTilt, macroNoise, detailNoise, microNoise)
	default:
		return tcblwEvalRain(u, v, st, opts, hasTint, tintCol, seed, courses, h1, h2, stoneOffset, stoneTilt, macroNoise, detailNoise, microNoise)
	}
}

func tcblwEvalRain(
	u, v float64,
	st tcblwStoneSample,
	opts TcblwOptions,
	hasTint bool,
	tintCol TcblwRGB,
	seed uint64,
	courses int,
	h1, h2, stoneOffset, stoneTilt, macroNoise, detailNoise, microNoise float64,
) tcblwPixelEval {
	wear := opts.Wear

	// Dark rain-soaked granite cobble palette: wet charcoal, blue-slate, and dark porphyry.
	stoneA := TcblwRGB{0.17, 0.19, 0.22}
	stoneB := TcblwRGB{0.11, 0.12, 0.14}
	stoneAccent := TcblwRGB{0.23, 0.21, 0.20}
	if hasTint {
		stoneA = tcblwMixRGB(stoneA, tcblwScaleRGB(tintCol, 0.58), 0.72)
		stoneB = tcblwMixRGB(stoneB, tcblwScaleRGB(tintCol, 0.36), 0.72)
		stoneAccent = tcblwMixRGB(stoneAccent, tcblwScaleRGB(tintCol, 0.68), 0.60)
	}

	stoneCol := tcblwMixRGB(stoneA, stoneB, h1)
	if h2 > 0.64 {
		stoneCol = tcblwMixRGB(stoneCol, stoneAccent, ((h2-0.64)/0.36)*0.55)
	}

	// Fine granite crystalline speckle (quartz & mica glints).
	speckleFreq := tcblwMaxInt(32, courses*16)
	speckle := tcblwPeriodicValue(u, v, speckleFreq, speckleFreq, seed^0xA101)
	glint := tcblwSmoothstep(0.76, 0.96, speckle)
	stoneCol = tcblwScaleRGB(stoneCol, 0.88+0.20*macroNoise+(detailNoise-0.5)*0.08)
	stoneCol = tcblwMixRGB(stoneCol, TcblwRGB{0.42, 0.45, 0.49}, glint*0.24)

	// Edge chipping along stone shoulders controlled by wear.
	nearEdge := 1.0 - tcblwSmoothstep(0.0, 0.11, st.edgeDist)
	chip := nearEdge * tcblwSmoothstep(0.56-0.18*wear, 0.82, detailNoise) * wear

	// Deep recessed wet mortar seams.
	mortarBaseH := 0.14 + (detailNoise-0.5)*0.04 - wear*0.03*macroNoise
	stoneCrownH := 0.68 + stoneOffset + stoneTilt + (macroNoise-0.5)*0.06 + (detailNoise-0.5)*0.035 + (microNoise-0.5)*0.015 - chip*0.14
	finalH := tcblwLerp(mortarBaseH, stoneCrownH, st.crown)

	// Dark wet mortar grit with slight silt tint.
	mortarCol := TcblwRGB{0.075, 0.078, 0.082}
	mortarCol = tcblwScaleRGB(mortarCol, 0.84+0.30*detailNoise)
	// Contact darkening along the stone-mortar recess.
	mortarCol = tcblwScaleRGB(mortarCol, 0.78+0.22*st.crown)

	// Subtle water-film sheen: macro rain wetness modulation across crowns and seams.
	wetFilm := tcblwPeriodicFBM(u, v, tcblwMaxInt(2, courses/2), tcblwMaxInt(2, courses/2), 3, seed^0xA202)
	wetSheen := tcblwClamp(0.58+0.42*wetFilm, 0.35, 1.0)

	// Wet stone crowns are glossy and low roughness; mortar is wetter in deepest troughs and grittier on flanks.
	crownFactor := tcblwSmoothstep(0.35, 0.95, st.crown)
	stoneRough := tcblwLerp(0.24, 0.10, wetSheen*crownFactor) + (detailNoise-0.5)*0.05 + chip*0.14
	stoneRough = tcblwClamp(stoneRough, 0.08, 0.42)

	// Deepest seam crevice holds thin rainwater film.
	seamWater := (1.0 - st.stoneMask) * tcblwSmoothstep(0.35, 0.75, wetFilm)
	mortarRough := tcblwLerp(0.46, 0.14, seamWater*0.85) + (microNoise-0.5)*0.04

	// Subtle worn polish on cobble crowns + wet darkening.
	stoneCol = tcblwScaleRGB(stoneCol, 0.92-0.14*wetSheen+0.08*crownFactor*wear)

	finalCol := tcblwMixRGB(mortarCol, stoneCol, st.stoneMask)
	finalRough := tcblwLerp(mortarRough, stoneRough, st.stoneMask)
	aoBias := (1.0-st.stoneMask)*0.48 + nearEdge*0.12

	return tcblwPixelEval{
		Col:        tcblwClampRGB(finalCol),
		Height:     tcblwClamp(finalH, 0.0, 1.0),
		Roughness:  tcblwClamp(finalRough, 0.05, 0.96),
		stoneMask:  st.stoneMask,
		puddleMask: 0.0,
		mossMask:   0.0,
		aoBias:     tcblwClamp(aoBias, 0.0, 0.85),
	}
}

func tcblwEvalPuddle(
	u, v float64,
	st tcblwStoneSample,
	opts TcblwOptions,
	hasTint bool,
	tintCol TcblwRGB,
	seed uint64,
	courses int,
	h1, h2, stoneOffset, stoneTilt, macroNoise, detailNoise, microNoise float64,
) tcblwPixelEval {
	wear := opts.Wear

	// Worn European granite sett palette: medium-dark weathered gray-taupe and cool blue-gray granite.
	stoneA := TcblwRGB{0.34, 0.35, 0.37}
	stoneB := TcblwRGB{0.23, 0.24, 0.27}
	stoneAccent := TcblwRGB{0.39, 0.36, 0.32}
	if hasTint {
		stoneA = tcblwMixRGB(stoneA, tcblwScaleRGB(tintCol, 0.78), 0.72)
		stoneB = tcblwMixRGB(stoneB, tcblwScaleRGB(tintCol, 0.52), 0.72)
		stoneAccent = tcblwMixRGB(stoneAccent, tcblwScaleRGB(tintCol, 0.84), 0.60)
	}

	stoneCol := tcblwMixRGB(stoneA, stoneB, h1)
	if h2 > 0.60 {
		stoneCol = tcblwMixRGB(stoneCol, stoneAccent, ((h2-0.60)/0.40)*0.55)
	}
	stoneCol = tcblwScaleRGB(stoneCol, 0.90+0.18*macroNoise+(detailNoise-0.5)*0.07)

	// Macro basin topography (strictly periodic at frequency 2x2) creates natural shallow street depressions.
	basinFreq := tcblwMaxInt(2, opts.Repeat/2)
	basin := tcblwPeriodicFBM(u, v, basinFreq, basinFreq, 3, seed^0xB101)
	// Center basin variation so depressions dip smoothly below waterLevel.
	basinOffset := (basin - 0.50) * (0.42 + 0.14*wear)

	// Worn sett geometry: tighter joints, smoothly worn flat-crowned granite tops.
	mortarH := 0.22 + (detailNoise-0.5)*0.035
	stoneH := 0.64 + stoneOffset*0.75 + stoneTilt*0.7 + (macroNoise-0.5)*0.045 + (microNoise-0.5)*0.015
	terrainH := tcblwLerp(mortarH, stoneH, st.crown) + basinOffset
	terrainH = tcblwClamp(terrainH, 0.04, 0.96)

	// Water level rises slightly with wear (deeper worn depressions collect larger puddles).
	waterLevel := 0.44 + 0.11*wear
	depth := waterLevel - terrainH // > 0 inside puddle, <= 0 above water

	// Crisp meniscus transition at the shoreline.
	meniscusWidth := 0.014
	puddleMask := tcblwSmoothstep(-meniscusWidth*0.25, meniscusWidth*0.75, depth)
	// Wet capillary halo creeping slightly above the puddle rim onto stone edges.
	wetRim := tcblwSmoothstep(0.09+0.04*wear, 0.0, math.Max(0, -depth)) * (1.0 - puddleMask)

	// Mortar color and dry/damp stone roughness.
	mortarCol := TcblwRGB{0.15, 0.15, 0.145}
	mortarCol = tcblwScaleRGB(mortarCol, 0.86+0.26*detailNoise)

	dryStoneRough := tcblwClamp(0.42-0.10*wear+(detailNoise-0.5)*0.08+(h2-0.5)*0.06, 0.24, 0.58)
	dryMortarRough := tcblwClamp(0.66+(microNoise-0.5)*0.06, 0.48, 0.80)

	baseCol := tcblwMixRGB(mortarCol, stoneCol, st.stoneMask)
	baseRough := tcblwLerp(dryMortarRough, dryStoneRough, st.stoneMask)

	// Capillary wet halo darkens stone albedo and drops roughness sharply around puddle rims.
	baseCol = tcblwScaleRGB(baseCol, 1.0-0.36*wetRim)
	baseRough = tcblwLerp(baseRough, 0.14, wetRim*0.85)

	// Inside puddles: water absorbs light, darkens submerged stones, and tints slightly toward cool overcast sky-slate.
	waterDepthNorm := tcblwClamp(depth/0.22, 0.0, 1.0)
	submergedCol := tcblwScaleRGB(baseCol, 0.56-0.18*waterDepthNorm)
	waterTint := TcblwRGB{0.08, 0.10, 0.13}
	puddleCol := tcblwMixRGB(submergedCol, waterTint, 0.25+0.40*waterDepthNorm)

	finalCol := tcblwMixRGB(baseCol, puddleCol, puddleMask)
	// Ultra-low mirror-smooth roughness in puddles (0.02..0.045).
	puddleRough := 0.022 + 0.018*(1.0-waterDepthNorm)
	finalRough := tcblwLerp(baseRough, puddleRough, puddleMask)

	// Heightfield clamps flat at waterLevel inside puddles, with a tiny upward meniscus lip at the shoreline.
	meniscusLip := math.Exp(-math.Pow(depth/0.010, 2.0)) * 0.008 * st.stoneMask
	finalH := terrainH
	if depth > 0 {
		finalH = waterLevel
	} else {
		finalH = terrainH + meniscusLip
	}

	aoBias := (1.0 - st.stoneMask) * 0.40 * (1.0 - puddleMask*0.75)

	return tcblwPixelEval{
		Col:        tcblwClampRGB(finalCol),
		Height:     tcblwClamp(finalH, 0.0, 1.0),
		Roughness:  tcblwClamp(finalRough, 0.02, 0.96),
		stoneMask:  st.stoneMask,
		puddleMask: puddleMask,
		mossMask:   0.0,
		aoBias:     tcblwClamp(aoBias, 0.0, 0.85),
	}
}

func tcblwEvalMossy(
	u, v float64,
	st tcblwStoneSample,
	opts TcblwOptions,
	hasTint bool,
	tintCol TcblwRGB,
	seed uint64,
	courses int,
	h1, h2, stoneOffset, stoneTilt, macroNoise, detailNoise, microNoise float64,
) tcblwPixelEval {
	wear := opts.Wear

	// Dark wet medieval river stones: slate, mossy river basalt, and dark olive-gray granite.
	stoneA := TcblwRGB{0.19, 0.20, 0.19}
	stoneB := TcblwRGB{0.11, 0.12, 0.12}
	stoneAccent := TcblwRGB{0.23, 0.21, 0.17}
	if hasTint {
		stoneA = tcblwMixRGB(stoneA, tcblwScaleRGB(tintCol, 0.62), 0.68)
		stoneB = tcblwMixRGB(stoneB, tcblwScaleRGB(tintCol, 0.38), 0.68)
		stoneAccent = tcblwMixRGB(stoneAccent, tcblwScaleRGB(tintCol, 0.70), 0.55)
	}

	stoneCol := tcblwMixRGB(stoneA, stoneB, h1)
	if h2 > 0.58 {
		stoneCol = tcblwMixRGB(stoneCol, stoneAccent, ((h2-0.58)/0.42)*0.50)
	}
	stoneCol = tcblwScaleRGB(stoneCol, 0.88+0.22*macroNoise+(detailNoise-0.5)*0.08)

	// Rounded river stone elevation above damp earthen silt joints.
	mortarH := 0.15 + (detailNoise-0.5)*0.045
	stoneH := 0.66 + stoneOffset + stoneTilt + (macroNoise-0.5)*0.055 + (detailNoise-0.5)*0.03
	finalH := tcblwLerp(mortarH, stoneH, st.crown)

	// Wet silt & dark mud in mortar joints.
	siltCol := TcblwRGB{0.10, 0.095, 0.075}
	siltCol = tcblwScaleRGB(siltCol, 0.82+0.34*detailNoise)

	// Wet silt runoff streaks flowing across stone edges and joints.
	streakX := tcblwMaxInt(4, courses*2)
	streakY := tcblwMaxInt(2, courses/2)
	runoffNoise := tcblwPeriodicFBM(u, v, streakX, streakY, 3, seed^0xC101)
	runoffMask := tcblwSmoothstep(0.54-0.14*wear, 0.82, runoffNoise) * (0.35 + 0.65*(1.0-st.crown))
	siltRunoffCol := TcblwRGB{0.11, 0.105, 0.08}

	// Base wet river stone roughness (damp & slick) vs wet silt.
	stoneRough := tcblwClamp(0.20+0.10*(1.0-st.crown)+(detailNoise-0.5)*0.06, 0.12, 0.38)
	siltRough := tcblwClamp(0.30+0.12*detailNoise, 0.18, 0.50)

	finalCol := tcblwMixRGB(siltCol, stoneCol, st.stoneMask)
	finalRough := tcblwLerp(siltRough, stoneRough, st.stoneMask)

	// Apply wet silt runoff film.
	finalCol = tcblwMixRGB(finalCol, siltRunoffCol, runoffMask*0.42)
	finalRough = tcblwLerp(finalRough, 0.22, runoffMask*0.45)

	// Rich green moss tufts filling mortar joints and creeping onto adjacent stone shoulders.
	mossFreq := tcblwMaxInt(6, courses*2)
	mossMacro := tcblwPeriodicFBM(u, v, mossFreq, mossFreq, 3, seed^0xC202)
	mossClump := tcblwPeriodicFBM(u, v, tcblwMaxInt(18, courses*8), tcblwMaxInt(18, courses*8), 3, seed^0xC303)

	// Moss thrives in joints and expands outward onto stone edges with higher wear.
	mossReach := 0.13 + 0.14*wear
	jointBias := 1.0 - tcblwSmoothstep(0.0, mossReach, st.edgeDist)
	mossSignal := jointBias*0.78 + mossMacro*0.44 + (mossClump-0.5)*0.22
	mossThreshold := 0.72 - 0.26*wear
	mossMask := tcblwSmoothstep(mossThreshold, mossThreshold+0.20, mossSignal)

	if mossMask > 0.001 {
		deepMoss := TcblwRGB{0.08, 0.19, 0.06}
		brightMoss := TcblwRGB{0.20, 0.34, 0.10}
		oliveMoss := TcblwRGB{0.25, 0.31, 0.11}
		mossCol := tcblwMixRGB(deepMoss, brightMoss, mossClump)
		if macroNoise > 0.55 {
			mossCol = tcblwMixRGB(mossCol, oliveMoss, ((macroNoise-0.55)/0.45)*0.45)
		}
		// Slight moisture sheen darkening at moss base.
		mossCol = tcblwScaleRGB(mossCol, 0.85+0.28*microNoise)

		finalCol = tcblwMixRGB(finalCol, mossCol, mossMask*0.92)
		// Fluffy elevated moss tufts fill recessed joints.
		finalH += mossMask * (0.075 + 0.055*mossClump)
		// Moss is fibrous and matte, contrasting with wet glossy river stones.
		finalRough = tcblwLerp(finalRough, 0.88+0.06*(microNoise-0.5), mossMask*0.92)
	}

	aoBias := (1.0-st.stoneMask)*0.46 + mossMask*0.18

	return tcblwPixelEval{
		Col:        tcblwClampRGB(finalCol),
		Height:     tcblwClamp(finalH, 0.0, 1.0),
		Roughness:  tcblwClamp(finalRough, 0.08, 0.96),
		stoneMask:  st.stoneMask,
		puddleMask: 0.0,
		mossMask:   mossMask,
		aoBias:     tcblwClamp(aoBias, 0.0, 0.85),
	}
}

// tcblwSampleRainCobbles evaluates a strictly periodic staggered granite cobblestone layout.
func tcblwSampleRainCobbles(u, v float64, rows int, wear float64, seed uint64) tcblwStoneSample {
	yf := v * float64(rows)
	row := tcblwMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tcblwHash2D(0, row, seed^0x6C62272E07BB0142)
	cols := rows
	if (rowHash & 3) == 0 {
		cols = rows + 1
	}

	stagger := 0.5*float64(row&1) + (tcblwHashUnit(rowHash^0x9E3779B9)-0.5)*0.24
	xf := u*float64(cols) + stagger
	col := tcblwMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)

	// Rounded cobble corner SDF so stones look hand-shaped rather than sharp bricks.
	cornerRad := 0.14 + 0.06*wear
	cx := math.Max(0, cornerRad-dx)
	cy := math.Max(0, cornerRad-dy)
	roundDist := cornerRad - math.Hypot(cx, cy)
	edgeDist := math.Min(math.Min(dx, dy), roundDist)
	if edgeDist < 0 {
		edgeDist = 0
	}

	mortarHalf := 0.055 + 0.015*wear
	stoneMask := tcblwSmoothstep(mortarHalf*0.75, mortarHalf*1.25, edgeDist)
	crown := tcblwSmoothstep(mortarHalf*0.70, mortarHalf+0.18, edgeDist)
	crown = math.Pow(crown, 0.72)

	return tcblwStoneSample{
		stoneMask:  stoneMask,
		crown:      crown,
		edgeDist:   edgeDist,
		cornerDist: math.Hypot(dx, dy),
		stoneHash:  tcblwHash2D(col, row, seed^0x517CC1B727220A95),
		localU:     fx,
		localV:     fy,
	}
}

// tcblwSampleSettPaving evaluates a strictly periodic European granite sett paving grid.
func tcblwSampleSettPaving(u, v float64, rows int, wear float64, seed uint64) tcblwStoneSample {
	yf := v * float64(rows)
	row := tcblwMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tcblwHash2D(0, row, seed^0x7D73383F18CC1253)
	// European setts are slightly elongated rectangular blocks (~1.5:1).
	cols := tcblwMaxInt(2, (rows*2+1)/3)
	stagger := 0.5*float64(row&1) + (tcblwHashUnit(rowHash^0x85EBCA6B)-0.5)*0.12
	xf := u*float64(cols) + stagger
	col := tcblwMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)

	// Tighter, more geometric sett corners with subtle worn rounding.
	cornerRad := 0.08 + 0.05*wear
	cx := math.Max(0, cornerRad-dx)
	cy := math.Max(0, cornerRad-dy)
	roundDist := cornerRad - math.Hypot(cx, cy)
	edgeDist := math.Min(math.Min(dx, dy), roundDist)
	if edgeDist < 0 {
		edgeDist = 0
	}

	mortarHalf := 0.040 + 0.010*wear
	stoneMask := tcblwSmoothstep(mortarHalf*0.75, mortarHalf*1.20, edgeDist)
	// Flatter worn-smooth tops with crisp shoulders.
	crown := tcblwSmoothstep(mortarHalf*0.70, mortarHalf+0.12+0.04*wear, edgeDist)
	crown = math.Pow(crown, 0.65)

	return tcblwStoneSample{
		stoneMask:  stoneMask,
		crown:      crown,
		edgeDist:   edgeDist,
		cornerDist: math.Hypot(dx, dy),
		stoneHash:  tcblwHash2D(col, row, seed^0x628DD2C838331BA6),
		localU:     fx,
		localV:     fy,
	}
}

// tcblwSampleRiverCobbles evaluates a strictly periodic organic river-stone layout via periodic Voronoi.
func tcblwSampleRiverCobbles(u, v float64, cells int, wear float64, seed uint64) tcblwStoneSample {
	f1, f2, cellHash, dx, dy := tcblwPeriodicVoronoi(u, v, cells, cells, 0.78, seed^0xD475704E)
	edgeDist := math.Max(0, f2-f1)

	jointW := 0.075 + 0.025*wear
	stoneMask := tcblwSmoothstep(jointW*0.70, jointW*1.25, edgeDist)
	// Pillowed river-stone dome profile.
	crown := tcblwSmoothstep(jointW*0.65, jointW+0.20, edgeDist)
	crown = math.Pow(crown, 0.70)

	return tcblwStoneSample{
		stoneMask:  stoneMask,
		crown:      crown,
		edgeDist:   edgeDist,
		cornerDist: edgeDist,
		stoneHash:  cellHash,
		localU:     tcblwClamp(dx+0.5, 0, 1),
		localV:     tcblwClamp(dy+0.5, 0, 1),
	}
}

func tcblwComputeNormals(heightBuf, puddleBuf []float64, n int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	sample := func(x, y int) float64 {
		return heightBuf[tcblwMod(y, n)*n+tcblwMod(x, n)]
	}

	scale := strength * (float64(n) / 512.0)
	if scale < strength*0.5 {
		scale = strength * 0.5
	}

	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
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

			nx := -gx * scale
			ny := gy * scale // OpenGL +Y up convention
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Flatten normal to level (0, 0, 1) cleanly inside standing water pools.
			pm := puddleBuf[y*n+x]
			if pm > 0.001 {
				flat := tcblwSmoothstep(0.35, 0.85, pm)
				nx = tcblwLerp(nx, 0.0, flat)
				ny = tcblwLerp(ny, 0.0, flat)
				nz = tcblwLerp(nz, 1.0, flat)
				invLen2 := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen2
				ny *= invLen2
				nz *= invLen2
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: tcblwToByte(nx*0.5 + 0.5),
				G: tcblwToByte(ny*0.5 + 0.5),
				B: tcblwToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tcblwComputeAO(heightBuf, stoneMaskBuf, puddleBuf, aoBiasBuf []float64, n int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, n, n))
	sample := func(x, y int) float64 {
		return heightBuf[tcblwMod(y, n)*n+tcblwMod(x, n)]
	}

	r1 := tcblwMaxInt(1, n/128)
	r2 := tcblwMaxInt(2, n/48)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			idx := y*n + x
			h := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1, y+off[1]*r1) - h
				if dh1 > 0 {
					occ += dh1 * 0.65
				}
				dh2 := sample(x+off[0]*r2, y+off[1]*r2) - h
				if dh2 > 0 {
					occ += dh2 * 0.35
				}
			}
			occ /= 8.0

			crevice := (1.0 - stoneMaskBuf[idx]) * 0.18 * (1.0 - puddleBuf[idx]*0.7)
			aoVal := tcblwClamp(1.0-occ*2.6-aoBiasBuf[idx]*0.32-crevice, 0.14, 1.0)
			// Standing mirror water surface is open to the sky hemisphere.
			if pm := puddleBuf[idx]; pm > 0.001 {
				aoVal = tcblwLerp(aoVal, tcblwClamp(aoVal+0.12, 0.72, 1.0), pm)
			}

			sumAO += aoVal
			img.SetGray(x, y, color.Gray{Y: tcblwToByte(aoVal)})
		}
	}
	return img, sumAO / float64(n*n)
}

func tcblwComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	return sum / (float64(w+h) * 3.0 * 255.0)
}

func tcblwPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, bestDX, bestDY float64) {
	ux := tcblwWrap01(u) * float64(px)
	vy := tcblwWrap01(v) * float64(py)
	ix := int(math.Floor(ux))
	iy := int(math.Floor(vy))
	fx := ux - float64(ix)
	fy := vy - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		cy := tcblwMod(iy+oy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := tcblwMod(ix+ox, px)
			h := tcblwHash2D(cx, cy, seed)
			jx := 0.5 + (tcblwHashUnit(h^0xA5A5A5A5)-0.5)*jitter
			jy := 0.5 + (tcblwHashUnit(h^0x5A5A5A5A)-0.5)*jitter
			dx := float64(ox) + jx - fx
			dy := float64(oy) + jy - fy
			d := math.Hypot(dx, dy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
				bestDX = dx
				bestDY = dy
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash, bestDX, bestDY
}

func tcblwPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tcblwPeriodicValue(u, v, fx, fy, seed+uint64(i)*0x9E3779B97F4A7C15)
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

func tcblwPeriodicValue(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tcblwWrap01(u) * float64(px)
	y := tcblwWrap01(v) * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := tcblwFade(x - float64(x0))
	ty := tcblwFade(y - float64(y0))

	ix0 := tcblwMod(x0, px)
	ix1 := tcblwMod(x0+1, px)
	iy0 := tcblwMod(y0, py)
	iy1 := tcblwMod(y0+1, py)

	v00 := tcblwHashUnit(tcblwHash2D(ix0, iy0, seed))
	v10 := tcblwHashUnit(tcblwHash2D(ix1, iy0, seed))
	v01 := tcblwHashUnit(tcblwHash2D(ix0, iy1, seed))
	v11 := tcblwHashUnit(tcblwHash2D(ix1, iy1, seed))

	return tcblwLerp(tcblwLerp(v00, v10, tx), tcblwLerp(v01, v11, tx), ty)
}

func tcblwHash2D(x, y int, seed uint64) uint64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9 ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tcblwHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcblwFade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func tcblwWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1
	}
	return x
}

func tcblwMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcblwMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tcblwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcblwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcblwSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tcblwClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func tcblwMixRGB(a, b TcblwRGB, t float64) TcblwRGB {
	return TcblwRGB{
		R: tcblwLerp(a.R, b.R, t),
		G: tcblwLerp(a.G, b.G, t),
		B: tcblwLerp(a.B, b.B, t),
	}
}

func tcblwScaleRGB(c TcblwRGB, s float64) TcblwRGB {
	return TcblwRGB{R: c.R * s, G: c.G * s, B: c.B * s}
}

func tcblwClampRGB(c TcblwRGB) TcblwRGB {
	return TcblwRGB{
		R: tcblwClamp(c.R, 0, 1),
		G: tcblwClamp(c.G, 0, 1),
		B: tcblwClamp(c.B, 0, 1),
	}
}

func tcblwLuma(c TcblwRGB) float64 {
	return 0.2126*c.R + 0.7152*c.G + 0.0722*c.B
}

func tcblwToByte(v float64) uint8 {
	v = tcblwClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tcblwRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
