package texsa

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

const (
	tsndwDefaultStyle  = "ashlar"
	tsndwDefaultSize   = 512
	tsndwMinSize       = 16
	tsndwMaxSize       = 4096
	tsndwDefaultRepeat = 4
	tsndwMinRepeat     = 1
	tsndwMaxRepeat     = 32
	tsndwDefaultWear   = 0.35
	tsndwMinWear       = 0.0
	tsndwMaxWear       = 1.0
	tsndwDefaultSeed   = int64(42)
)

var tsndwValidStyles = []string{"ashlar", "petra", "adobe"}

var TexsandstonewallCommand = &clikit.Command{
	Name:    "texsandstonewall",
	Summary: "Synthesize seamless procedural Sahara ashlar sandstone, Petra rose-red stratified temple masonry, and sun-baked adobe mudbrick plaster PBR maps",
	Define:  tsndwDefine,
}

type tsndwRGB struct {
	r, g, b float64
}

type tsndwOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tsndwReport struct {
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
	MortarFraction   float64 `json:"mortarFraction"`
	ErosionFraction  float64 `json:"erosionFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsndwResult struct {
	clikit.Result
	tsndwReport
}

type tsndwMaps struct {
	albedo          *image.NRGBA
	normal          *image.NRGBA
	roughness       *image.Gray
	ao              *image.Gray
	height          *image.Gray
	meanLuma        float64
	meanRough       float64
	meanAO          float64
	mortarFraction  float64
	erosionFraction float64
	seamDiff        float64
}

type tsndwBlockSample struct {
	blockMask float64 // 0 in mortar/joint, 1 on block face
	bevel     float64 // 0..1 beveled face profile
	edgeDist  float64 // distance from nearest mortar joint
	horizDist float64 // distance from horizontal bed joint
	vertDist  float64 // distance from vertical head joint
	blockHash uint64  // deterministic per-block hash
	rowIndex  int     // course row index
	localU    float64 // 0..1 local coordinate inside block
	localV    float64 // 0..1 local coordinate inside block
}

type tsndwPixelEval struct {
	col         tsndwRGB
	height      float64
	roughness   float64
	blockMask   float64
	mortarMask  float64
	erosionMask float64
	aoBias      float64
}

func tsndwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for seamless PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tsndwDefaultStyle, "sandstone masonry `style` ("+strings.Join(tsndwValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tsndwDefaultSize, tsndwMinSize, tsndwMaxSize)
	fs.IntVar(&repeat, "repeat", tsndwDefaultRepeat, fmt.Sprintf("masonry course `repeat` factor per tile (%d..%d)", tsndwMinRepeat, tsndwMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base sandstone `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tsndwDefaultWear, fmt.Sprintf("wind erosion, plaster spalling, and mortar recession `factor` (%g..%g)", tsndwMinWear, tsndwMaxWear))
	fs.Int64Var(&seed, "seed", tsndwDefaultSeed, "deterministic integer `seed` for block layout, strata, and erosion")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex sandstonewall takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex sandstonewall requires -o <dir>")
		}

		style, err := tsndwParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tsndwCheckIntRange("repeat", repeat, tsndwMinRepeat, tsndwMaxRepeat); err != nil {
			return err
		}
		if err := tsndwCheckFloatRange("wear", wear, tsndwMinWear, tsndwMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tsndwParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tsndwOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tsndwGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tsndwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texsandstonewall"},
			tsndwReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, mortar=%.4f, erosion=%.4f)\n",
				report.Output, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.MortarFraction, report.ErosionFraction)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsndwParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "ashlar", "petra", "adobe":
		return s, nil
	default:
		return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tsndwValidStyles, ", "), raw)
	}
}

func tsndwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsndwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tsndwParseHexColor(s string) (tsndwRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tsndwRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tsndwRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tsndwRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tsndwGenerateFiles(opts tsndwOptions) (tsndwReport, error) {
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tsndwReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	maps, err := tsndwSynthesize(opts)
	if err != nil {
		return tsndwReport{}, err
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
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := tsndwWritePNG(f.path, f.img); err != nil {
			return tsndwReport{}, err
		}
	}

	report := tsndwReport{
		Output:           opts.OutDir,
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughPath,
		AO:               aoPath,
		Height:           heightPath,
		Style:            opts.Style,
		Resolution:       [2]int{opts.Width, opts.Height},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tsndwRound4(maps.meanLuma),
		MeanRoughness:    tsndwRound4(maps.meanRough),
		MeanAO:           tsndwRound4(maps.meanAO),
		MortarFraction:   tsndwRound4(maps.mortarFraction),
		ErosionFraction:  tsndwRound4(maps.erosionFraction),
		SeamlessEdgeDiff: tsndwRound4(maps.seamDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tsndwWritePNG(path string, img image.Image) error {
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

func tsndwSynthesize(opts tsndwOptions) (*tsndwMaps, error) {
	hasTint := false
	var tintCol tsndwRGB
	if opts.Tint != "" {
		c, err := tsndwParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	w, h := opts.Width, opts.Height
	total := w * h
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	blockMaskBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)

	var (
		sumLuma       float64
		sumRough      float64
		mortarPixels  int
		erosionPixels int
	)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			ev := tsndwEvaluatePixel(u, v, opts, hasTint, tintCol)

			idx := y*w + x
			heightBuf[idx] = ev.height
			blockMaskBuf[idx] = ev.blockMask
			aoBiasBuf[idx] = ev.aoBias

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tsndwToByte(ev.col.r),
				G: tsndwToByte(ev.col.g),
				B: tsndwToByte(ev.col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tsndwToByte(ev.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tsndwToByte(ev.height)})

			sumLuma += tsndwLuma(ev.col)
			sumRough += ev.roughness
			if ev.mortarMask >= 0.5 {
				mortarPixels++
			}
			if ev.erosionMask >= 0.35 {
				erosionPixels++
			}
		}
	}

	normStrength := 3.8
	switch opts.Style {
	case "petra":
		normStrength = 4.2
	case "adobe":
		normStrength = 4.0
	}
	normalImg := tsndwComputeNormals(heightBuf, w, h, normStrength)
	aoImg, meanAO := tsndwComputeAO(heightBuf, blockMaskBuf, aoBiasBuf, w, h)
	seamDiff := tsndwComputeSeamDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return &tsndwMaps{
		albedo:          albedoImg,
		normal:          normalImg,
		roughness:       roughImg,
		ao:              aoImg,
		height:          heightImg,
		meanLuma:        sumLuma * invTotal,
		meanRough:       sumRough * invTotal,
		meanAO:          meanAO,
		mortarFraction:  float64(mortarPixels) * invTotal,
		erosionFraction: float64(erosionPixels) * invTotal,
		seamDiff:        seamDiff,
	}, nil
}

func tsndwEvaluatePixel(u, v float64, opts tsndwOptions, hasTint bool, tintCol tsndwRGB) tsndwPixelEval {
	seed := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x6A09E667F3BCC908
	courses := opts.Repeat * 2
	if courses < 2 {
		courses = 2
	}
	wear := opts.Wear

	// Periodic domain warp for weathered masonry edge irregularity.
	warpFreq := tsndwMaxInt(4, courses)
	wx := tsndwPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x1A2B3C4D) - 0.5
	wy := tsndwPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x5E6F7A8B) - 0.5

	warpAmp := 0.0055
	switch opts.Style {
	case "petra":
		warpAmp = 0.0040
	case "adobe":
		warpAmp = 0.0115
	}
	warpAmp *= (0.65 + 0.85*wear)
	wu := tsndwWrap01(u + wx*warpAmp)
	wv := tsndwWrap01(v + wy*warpAmp)

	// Multi-scale strictly periodic sandstone grain and weathering fields.
	coarseFreq := tsndwMaxInt(4, courses*2)
	fineFreq := tsndwMaxInt(12, courses*6)
	microFreq := tsndwMaxInt(28, courses*14)

	macroNoise := tsndwPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x2010A01)
	detailNoise := tsndwPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x3020B02)
	microNoise := tsndwPeriodicValue(u, v, microFreq, microFreq, seed^0x4030C03)

	var blk tsndwBlockSample
	switch opts.Style {
	case "petra":
		blk = tsndwSamplePetraBlocks(wu, wv, courses, wear, seed)
	case "adobe":
		blk = tsndwSampleAdobeBricks(wu, wv, courses, wear, seed)
	default:
		blk = tsndwSampleAshlarBlocks(wu, wv, courses, wear, seed)
	}

	h1 := tsndwHashUnit(blk.blockHash ^ 0x1111111111111111)
	h2 := tsndwHashUnit(blk.blockHash ^ 0x2222222222222222)
	h3 := tsndwHashUnit(blk.blockHash ^ 0x3333333333333333)
	h4 := tsndwHashUnit(blk.blockHash ^ 0x4444444444444444)
	h5 := tsndwHashUnit(blk.blockHash ^ 0x5555555555555555)

	blockOffset := (h3 - 0.5) * 0.075
	blockTilt := (h4-0.5)*0.040*(blk.localU-0.5) + (h5-0.5)*0.040*(blk.localV-0.5)

	switch opts.Style {
	case "petra":
		return tsndwEvalPetra(u, v, blk, opts, hasTint, tintCol, seed, courses, h1, h2, blockOffset, blockTilt, macroNoise, detailNoise, microNoise)
	case "adobe":
		return tsndwEvalAdobe(u, v, blk, opts, hasTint, tintCol, seed, courses, h1, h2, blockOffset, blockTilt, macroNoise, detailNoise, microNoise)
	default:
		return tsndwEvalAshlar(u, v, blk, opts, hasTint, tintCol, seed, courses, h1, h2, blockOffset, blockTilt, macroNoise, detailNoise, microNoise)
	}
}

func tsndwEvalAshlar(
	u, v float64,
	blk tsndwBlockSample,
	opts tsndwOptions,
	hasTint bool,
	tintCol tsndwRGB,
	seed uint64,
	courses int,
	h1, h2, blockOffset, blockTilt, macroNoise, detailNoise, microNoise float64,
) tsndwPixelEval {
	wear := opts.Wear

	// Golden Sahara ashlar sandstone palette: warm honey-gold, desert buff, and sun-baked ochre.
	stoneA := tsndwRGB{0.78, 0.63, 0.42}
	stoneB := tsndwRGB{0.65, 0.49, 0.31}
	stoneAccent := tsndwRGB{0.84, 0.72, 0.53}
	if hasTint {
		stoneA = tsndwMixRGB(stoneA, tsndwScaleRGB(tintCol, 0.96), 0.72)
		stoneB = tsndwMixRGB(stoneB, tsndwScaleRGB(tintCol, 0.74), 0.72)
		stoneAccent = tsndwMixRGB(stoneAccent, tsndwScaleRGB(tintCol, 1.06), 0.60)
	}

	stoneCol := tsndwMixRGB(stoneA, stoneB, h1)
	if h2 > 0.58 {
		stoneCol = tsndwMixRGB(stoneCol, stoneAccent, ((h2-0.58)/0.42)*0.55)
	}

	// Sedimentary bedding layers flowing horizontally through each cut block (per-block phase shift).
	bedWarp := tsndwPeriodicFBM(u, v, tsndwMaxInt(2, courses/2), tsndwMaxInt(4, courses), 3, seed^0xA101)
	bedFreq := float64(tsndwMaxInt(6, courses*2))
	bedPhase := 2.0*math.Pi*(v*bedFreq+bedWarp*0.35) + h1*6.283185307179586
	bedding := 0.5 + 0.5*math.Sin(bedPhase)
	bedBand := 0.5 + 0.5*math.Sin(bedPhase*2.0+h2*3.141592653589793)

	// Warm iron-oxide sedimentary streaks within sandstone blocks.
	ironTint := tsndwRGB{0.62, 0.41, 0.23}
	if hasTint {
		ironTint = tsndwMixRGB(ironTint, tsndwScaleRGB(tintCol, 0.65), 0.55)
	}
	stoneCol = tsndwMixRGB(stoneCol, ironTint, bedding*0.16+bedBand*0.07)
	stoneCol = tsndwScaleRGB(stoneCol, 0.91+0.15*macroNoise+(detailNoise-0.5)*0.07)

	// Fine quartz sand grain speckle.
	quartzFreq := tsndwMaxInt(36, courses*18)
	quartz := tsndwPeriodicValue(u, v, quartzFreq, quartzFreq, seed^0xA202)
	quartzSparkle := tsndwSmoothstep(0.78, 0.97, quartz)
	stoneCol = tsndwMixRGB(stoneCol, tsndwRGB{0.93, 0.87, 0.74}, quartzSparkle*0.18)

	// Aeolian wind-scour fluting (anisotropic horizontal abrasion channels) + honeycomb tafoni pits.
	fluteNoise := tsndwPeriodicFBM(u, v, tsndwMaxInt(2, courses/2), tsndwMaxInt(12, courses*5), 3, seed^0xA303)
	pitF1, pitF2, _, _, _ := tsndwPeriodicVoronoi(u, v, tsndwMaxInt(8, courses*3), tsndwMaxInt(8, courses*3), 0.85, seed^0xA404)
	pitCell := tsndwClamp(1.0-pitF1*1.75, 0.0, 1.0)
	pitMask := tsndwSmoothstep(0.68-0.30*wear, 0.90-0.15*wear, pitCell*0.7+fluteNoise*0.45) * wear
	_ = pitF2

	// Edge spalling / rounding along wind-blasted block shoulders.
	nearEdge := 1.0 - tsndwSmoothstep(0.0, 0.10+0.06*wear, blk.edgeDist)
	edgeChip := nearEdge * tsndwSmoothstep(0.54-0.22*wear, 0.82, detailNoise) * (0.25 + 0.75*wear)

	erosionMask := tsndwClamp(pitMask*0.85+edgeChip*0.75+tsndwSmoothstep(0.58-0.24*wear, 0.86, fluteNoise)*wear*0.55, 0.0, 1.0)

	// Exposed wind-eroded interior is slightly paler/dustier and deeper.
	dustCol := tsndwRGB{0.83, 0.73, 0.56}
	if hasTint {
		dustCol = tsndwMixRGB(dustCol, tsndwScaleRGB(tintCol, 0.92), 0.50)
	}
	stoneCol = tsndwMixRGB(stoneCol, dustCol, erosionMask*0.26)

	// Recessed sandy lime mortar joints deepen with wear.
	mortarBaseH := 0.20 - 0.09*wear + (detailNoise-0.5)*0.045
	blockFaceH := 0.72 + blockOffset + blockTilt +
		(bedding-0.5)*0.025 +
		(macroNoise-0.5)*0.045 +
		(detailNoise-0.5)*0.030 +
		(microNoise-0.5)*0.015 -
		pitMask*0.16 -
		edgeChip*0.14 -
		(fluteNoise-0.5)*0.06*wear
	finalH := tsndwLerp(mortarBaseH, blockFaceH, blk.bevel)

	// Sandy desert mortar color with slight crevice darkening.
	mortarCol := tsndwRGB{0.54, 0.44, 0.31}
	if hasTint {
		mortarCol = tsndwMixRGB(mortarCol, tsndwScaleRGB(tintCol, 0.62), 0.50)
	}
	mortarCol = tsndwScaleRGB(mortarCol, 0.80+0.26*detailNoise)
	mortarCol = tsndwScaleRGB(mortarCol, 0.76+0.24*blk.bevel)

	// Matte porous sandstone roughness vs gritty mortar and eroded pits.
	stoneRough := tsndwClamp(0.74+0.11*erosionMask+(detailNoise-0.5)*0.08-quartzSparkle*0.10, 0.58, 0.94)
	mortarRough := tsndwClamp(0.88+(microNoise-0.5)*0.06+0.04*wear, 0.76, 0.96)

	finalCol := tsndwMixRGB(mortarCol, stoneCol, blk.blockMask)
	finalRough := tsndwLerp(mortarRough, stoneRough, blk.blockMask)
	mortarMask := 1.0 - blk.blockMask
	aoBias := mortarMask*(0.38+0.16*wear) + pitMask*0.28 + nearEdge*0.10

	return tsndwPixelEval{
		col:         tsndwClampRGB(finalCol),
		height:      tsndwClamp(finalH, 0.0, 1.0),
		roughness:   tsndwClamp(finalRough, 0.45, 0.97),
		blockMask:   blk.blockMask,
		mortarMask:  mortarMask,
		erosionMask: erosionMask * blk.blockMask,
		aoBias:      tsndwClamp(aoBias, 0.0, 0.85),
	}
}

func tsndwEvalPetra(
	u, v float64,
	blk tsndwBlockSample,
	opts tsndwOptions,
	hasTint bool,
	tintCol tsndwRGB,
	seed uint64,
	courses int,
	h1, h2, blockOffset, blockTilt, macroNoise, detailNoise, microNoise float64,
) tsndwPixelEval {
	wear := opts.Wear

	// Iconic Petra rose-red cliff-cut sandstone geological strata palette.
	roseDeep := tsndwRGB{0.56, 0.24, 0.19}
	roseMid := tsndwRGB{0.73, 0.37, 0.28}
	apricot := tsndwRGB{0.82, 0.54, 0.37}
	creamBand := tsndwRGB{0.86, 0.73, 0.59}
	if hasTint {
		roseDeep = tsndwMixRGB(roseDeep, tsndwScaleRGB(tintCol, 0.68), 0.65)
		roseMid = tsndwMixRGB(roseMid, tsndwScaleRGB(tintCol, 0.86), 0.65)
		apricot = tsndwMixRGB(apricot, tsndwScaleRGB(tintCol, 0.98), 0.58)
		creamBand = tsndwMixRGB(creamBand, tsndwScaleRGB(tintCol, 1.05), 0.45)
	}

	// Flowing strictly periodic geological stratification waves across the rock-cut facade.
	strataWarpA := tsndwPeriodicFBM(u, v, tsndwMaxInt(2, courses/2), tsndwMaxInt(2, courses/2), 3, seed^0xB101)
	strataWarpB := tsndwPeriodicFBM(u, v, tsndwMaxInt(4, courses), tsndwMaxInt(4, courses), 2, seed^0xB202)
	strataCoord := v*float64(tsndwMaxInt(4, courses*2)) + (strataWarpA-0.5)*1.35 + (strataWarpB-0.5)*0.32 + (h1-0.5)*0.18

	w1 := 0.5 + 0.5*math.Sin(2.0*math.Pi*strataCoord)
	w2 := 0.5 + 0.5*math.Sin(2.0*math.Pi*strataCoord*2.0+1.1)
	w3 := 0.5 + 0.5*math.Sin(2.0*math.Pi*strataCoord*5.0+2.3)

	// Layer geological hues smoothly.
	stoneCol := tsndwMixRGB(roseDeep, roseMid, w1)
	stoneCol = tsndwMixRGB(stoneCol, apricot, tsndwSmoothstep(0.45, 0.92, w2)*0.65)
	stoneCol = tsndwMixRGB(stoneCol, creamBand, tsndwSmoothstep(0.76, 0.98, w3)*0.45)
	// Subtle per-block tonal shift.
	stoneCol = tsndwScaleRGB(stoneCol, 0.92+0.14*h2+(macroNoise-0.5)*0.10)

	// Nabataean diagonal dressed-stone chisel tooling marks (fade away under heavy wind erosion).
	chiselFreq := float64(tsndwMaxInt(24, courses*10))
	chiselWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*((u+v*0.5)*chiselFreq)+h1*6.283185307179586)
	chiselStrength := (1.0 - wear*0.65) * blk.blockMask

	// Carved architectural relief band on every 4th course (cornice / dado groove).
	carvedGroove := 0.0
	if tsndwMod(blk.rowIndex, 4) == 0 {
		// Recessed double-stepped horizontal molding near top & bottom of the accent course.
		g1 := math.Exp(-math.Pow((blk.localV-0.22)/0.045, 2.0))
		g2 := math.Exp(-math.Pow((blk.localV-0.78)/0.045, 2.0))
		carvedGroove = tsndwClamp(g1+g2, 0.0, 1.0)
	}

	// Wind-carved erosion along softer strata layers and block edges.
	softStrata := tsndwSmoothstep(0.52-0.22*wear, 0.88, w2*0.6+detailNoise*0.5)
	nearEdge := 1.0 - tsndwSmoothstep(0.0, 0.09+0.05*wear, blk.edgeDist)
	edgeChip := nearEdge * tsndwSmoothstep(0.56-0.22*wear, 0.84, detailNoise) * (0.20 + 0.80*wear)
	erosionMask := tsndwClamp(softStrata*wear*0.85+edgeChip*0.80, 0.0, 1.0)

	// Vertical desert varnish / mineral runoff streaks darkening weathered temple walls.
	varnishNoise := tsndwPeriodicFBM(u, v, tsndwMaxInt(8, courses*4), tsndwMaxInt(2, courses/2), 3, seed^0xB303)
	varnishMask := tsndwSmoothstep(0.62-0.16*wear, 0.88, varnishNoise) * (0.20 + 0.55*wear)
	varnishCol := tsndwRGB{0.26, 0.14, 0.12}
	stoneCol = tsndwMixRGB(stoneCol, varnishCol, varnishMask*0.42)

	// Eroded soft strata reveals slightly paler dusty rose-sandstone.
	dustRose := tsndwRGB{0.79, 0.55, 0.43}
	if hasTint {
		dustRose = tsndwMixRGB(dustRose, tsndwScaleRGB(tintCol, 0.90), 0.45)
	}
	stoneCol = tsndwMixRGB(stoneCol, dustRose, erosionMask*0.20)

	// Tight architectural cut-stone joints that deepen with wear.
	mortarBaseH := 0.22 - 0.10*wear + (detailNoise-0.5)*0.035
	blockFaceH := 0.74 + blockOffset*0.7 + blockTilt*0.7 +
		(w2-0.5)*0.040 +
		(chiselWave-0.5)*0.022*chiselStrength -
		carvedGroove*0.13 +
		(detailNoise-0.5)*0.028 +
		(microNoise-0.5)*0.012 -
		erosionMask*0.13
	finalH := tsndwLerp(mortarBaseH, blockFaceH, blk.bevel)

	// Recessed rose-red dust and mortar in joints.
	mortarCol := tsndwRGB{0.34, 0.18, 0.15}
	if hasTint {
		mortarCol = tsndwMixRGB(mortarCol, tsndwScaleRGB(tintCol, 0.46), 0.50)
	}
	mortarCol = tsndwScaleRGB(mortarCol, 0.78+0.28*detailNoise)
	mortarCol = tsndwScaleRGB(mortarCol, 0.74+0.26*blk.bevel)

	// Chisel-dressed rose sandstone is moderately matte; desert varnish is slightly smoother; eroded pits are rougher.
	stoneRough := tsndwClamp(0.71+0.13*erosionMask-0.10*varnishMask+(detailNoise-0.5)*0.07, 0.52, 0.94)
	mortarRough := tsndwClamp(0.87+(microNoise-0.5)*0.06+0.04*wear, 0.75, 0.96)

	finalCol := tsndwMixRGB(mortarCol, stoneCol, blk.blockMask)
	finalRough := tsndwLerp(mortarRough, stoneRough, blk.blockMask)
	mortarMask := 1.0 - blk.blockMask
	aoBias := mortarMask*(0.42+0.16*wear) + carvedGroove*0.30 + erosionMask*0.18

	return tsndwPixelEval{
		col:         tsndwClampRGB(finalCol),
		height:      tsndwClamp(finalH, 0.0, 1.0),
		roughness:   tsndwClamp(finalRough, 0.45, 0.97),
		blockMask:   blk.blockMask,
		mortarMask:  mortarMask,
		erosionMask: erosionMask * blk.blockMask,
		aoBias:      tsndwClamp(aoBias, 0.0, 0.85),
	}
}

func tsndwEvalAdobe(
	u, v float64,
	blk tsndwBlockSample,
	opts tsndwOptions,
	hasTint bool,
	tintCol tsndwRGB,
	seed uint64,
	courses int,
	h1, h2, blockOffset, blockTilt, macroNoise, detailNoise, microNoise float64,
) tsndwPixelEval {
	wear := opts.Wear

	// Sun-baked adobe mudbrick palette (exposed beneath chipped sandstone plaster).
	brickA := tsndwRGB{0.61, 0.42, 0.28}
	brickB := tsndwRGB{0.48, 0.32, 0.21}
	brickSand := tsndwRGB{0.70, 0.54, 0.36}
	if hasTint {
		brickA = tsndwMixRGB(brickA, tsndwScaleRGB(tintCol, 0.78), 0.65)
		brickB = tsndwMixRGB(brickB, tsndwScaleRGB(tintCol, 0.58), 0.65)
		brickSand = tsndwMixRGB(brickSand, tsndwScaleRGB(tintCol, 0.88), 0.55)
	}

	brickCol := tsndwMixRGB(brickA, brickB, h1)
	if h2 > 0.64 {
		// Occasional embedded pale sandstone rubble block inside mudbrick courses.
		brickCol = tsndwMixRGB(brickCol, brickSand, ((h2-0.64)/0.36)*0.75)
	}
	brickCol = tsndwScaleRGB(brickCol, 0.88+0.20*macroNoise+(detailNoise-0.5)*0.09)

	// Thick earthen mud mortar between adobe bricks.
	mudMortarCol := tsndwRGB{0.44, 0.33, 0.23}
	if hasTint {
		mudMortarCol = tsndwMixRGB(mudMortarCol, tsndwScaleRGB(tintCol, 0.55), 0.50)
	}
	mudMortarCol = tsndwScaleRGB(mudMortarCol, 0.82+0.28*detailNoise)

	// Exposed underlying masonry height and color.
	mortarH := 0.20 - 0.07*wear + (detailNoise-0.5)*0.045
	brickH := 0.52 + blockOffset*0.8 + blockTilt + (macroNoise-0.5)*0.045 + (detailNoise-0.5)*0.035 + (microNoise-0.5)*0.015
	underlyingH := tsndwLerp(mortarH, brickH, blk.bevel)
	underlyingCol := tsndwMixRGB(mudMortarCol, brickCol, blk.blockMask)
	underlyingRough := tsndwLerp(0.92, 0.84+(detailNoise-0.5)*0.06, blk.blockMask)

	// Chipped sun-baked sandstone-lime plaster coat: wears away in organic spalled patches as -wear rises.
	spallMacro := tsndwPeriodicFBM(u, v, tsndwMaxInt(2, opts.Repeat/2), tsndwMaxInt(2, opts.Repeat/2), 3, seed^0xC101)
	spallEdge := tsndwPeriodicFBM(u, v, tsndwMaxInt(8, courses*3), tsndwMaxInt(8, courses*3), 3, seed^0xC202)
	// Plaster fails more readily over recessed mortar seams.
	spallField := spallMacro + (spallEdge-0.5)*0.35 + (1.0-blk.blockMask)*0.08
	// Threshold calibrated so wear=0 keeps ~88% plaster intact and wear=1 strips ~85% plaster.
	spallThresh := 0.68 - 0.42*wear
	exposedMask := tsndwSmoothstep(spallThresh-0.055, spallThresh+0.055, spallField)
	plasterMask := 1.0 - exposedMask

	// Crisp chipped plaster lip where the outer stucco coat breaks away.
	plasterLip := math.Exp(-math.Pow((spallField-spallThresh)/0.045, 2.0)) * (0.25 + 0.75*wear)

	// Outer hand-troweled desert sandstone plaster color and height.
	plasterBase := tsndwRGB{0.83, 0.73, 0.57}
	plasterWarm := tsndwRGB{0.77, 0.63, 0.46}
	if hasTint {
		plasterBase = tsndwMixRGB(plasterBase, tsndwScaleRGB(tintCol, 1.02), 0.62)
		plasterWarm = tsndwMixRGB(plasterWarm, tsndwScaleRGB(tintCol, 0.88), 0.62)
	}
	trowelWave := tsndwPeriodicFBM(u, v, tsndwMaxInt(3, courses/2), tsndwMaxInt(6, courses), 3, seed^0xC303)
	plasterCol := tsndwMixRGB(plasterBase, plasterWarm, trowelWave)
	plasterCol = tsndwScaleRGB(plasterCol, 0.93+0.12*macroNoise+(detailNoise-0.5)*0.05)

	// Fine dried straw-fleck inclusions in adobe plaster.
	strawFreq := tsndwMaxInt(24, courses*12)
	straw := tsndwPeriodicValue(u, v, strawFreq, strawFreq/2, seed^0xC404)
	strawFleck := tsndwSmoothstep(0.84, 0.97, straw)
	plasterCol = tsndwMixRGB(plasterCol, tsndwRGB{0.86, 0.78, 0.54}, strawFleck*0.28)

	// Hairline shrinkage cracks on sun-baked plaster via periodic Voronoi edge distance.
	crF1, crF2, _, _, _ := tsndwPeriodicVoronoi(u, v, tsndwMaxInt(4, courses), tsndwMaxInt(4, courses), 0.82, seed^0xC505)
	crackDist := math.Max(0, crF2-crF1)
	crackMask := (1.0 - tsndwSmoothstep(0.0, 0.022+0.018*wear, crackDist)) * tsndwSmoothstep(0.35, 0.75, macroNoise) * plasterMask
	plasterCol = tsndwScaleRGB(plasterCol, 1.0-0.32*crackMask)

	// Plaster height sits cleanly above underlying adobe bricks, with subtle ghosting of brick undulations.
	plasterH := 0.79 + (trowelWave-0.5)*0.055 + (underlyingH-0.45)*0.12 + (microNoise-0.5)*0.015 - crackMask*0.08
	plasterRough := tsndwClamp(0.77+(detailNoise-0.5)*0.08+crackMask*0.14-trowelWave*0.05, 0.62, 0.94)

	finalH := tsndwLerp(underlyingH, plasterH, plasterMask)
	finalCol := tsndwMixRGB(underlyingCol, plasterCol, plasterMask)
	// Slightly lighter dry chalky fracture edge along chipped plaster lip.
	finalCol = tsndwMixRGB(finalCol, tsndwRGB{0.88, 0.81, 0.69}, plasterLip*0.22)
	finalRough := tsndwLerp(underlyingRough, plasterRough, plasterMask)

	// Mortar is only visibly exposed where plaster has chipped away.
	visibleMortar := (1.0 - blk.blockMask) * exposedMask
	visibleBlock := tsndwLerp(blk.blockMask, 1.0, plasterMask)
	erosionMask := tsndwClamp(exposedMask*0.85+crackMask*0.65, 0.0, 1.0)
	aoBias := visibleMortar*(0.42+0.14*wear) + plasterLip*0.36 + crackMask*0.32

	return tsndwPixelEval{
		col:         tsndwClampRGB(finalCol),
		height:      tsndwClamp(finalH, 0.0, 1.0),
		roughness:   tsndwClamp(finalRough, 0.50, 0.97),
		blockMask:   visibleBlock,
		mortarMask:  visibleMortar,
		erosionMask: erosionMask,
		aoBias:      tsndwClamp(aoBias, 0.0, 0.85),
	}
}

// tsndwSampleAshlarBlocks evaluates a strictly periodic running-bond Sahara ashlar sandstone masonry grid.
func tsndwSampleAshlarBlocks(u, v float64, rows int, wear float64, seed uint64) tsndwBlockSample {
	yf := v * float64(rows)
	row := tsndwMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tsndwHash2D(0, row, seed^0x6C62272E07BB0142)
	// Stately ashlar blocks (~2:1 width:height), with occasional slightly shorter courses.
	cols := tsndwMaxInt(2, (rows+1)/2)
	if (rowHash & 3) == 0 {
		cols = tsndwMaxInt(2, cols+1)
	}

	stagger := 0.5*float64(row&1) + (tsndwHashUnit(rowHash^0x9E3779B9)-0.5)*0.16
	xf := u*float64(cols) + stagger
	col := tsndwMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)

	// Slight wind-worn corner rounding increasing with wear.
	cornerRad := 0.05 + 0.07*wear
	cx := math.Max(0, cornerRad-dx)
	cy := math.Max(0, cornerRad-dy)
	roundDist := cornerRad - math.Hypot(cx, cy)
	edgeDist := math.Min(math.Min(dx, dy), roundDist)
	if edgeDist < 0 {
		edgeDist = 0
	}

	mortarHalf := 0.036 + 0.022*wear
	blockMask := tsndwSmoothstep(mortarHalf*0.72, mortarHalf*1.22, edgeDist)
	bevel := tsndwSmoothstep(mortarHalf*0.65, mortarHalf+0.09+0.05*wear, edgeDist)
	bevel = math.Pow(bevel, 0.68)

	return tsndwBlockSample{
		blockMask: blockMask,
		bevel:     bevel,
		edgeDist:  edgeDist,
		horizDist: dy,
		vertDist:  dx,
		blockHash: tsndwHash2D(col, row, seed^0x517CC1B727220A95),
		rowIndex:  row,
		localU:    fx,
		localV:    fy,
	}
}

// tsndwSamplePetraBlocks evaluates a strictly periodic monumental temple ashlar grid with tighter dressed joints.
func tsndwSamplePetraBlocks(u, v float64, rows int, wear float64, seed uint64) tsndwBlockSample {
	yf := v * float64(rows)
	row := tsndwMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tsndwHash2D(0, row, seed^0x7D73383F18CC1253)
	// Monumental temple courses (~2.2:1 aspect ratio).
	cols := tsndwMaxInt(2, (rows+1)/2)
	stagger := 0.5*float64(row&1) + (tsndwHashUnit(rowHash^0x85EBCA6B)-0.5)*0.10
	xf := u*float64(cols) + stagger
	col := tsndwMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)

	// Crisp carved masonry corners, subtly eroded at higher wear.
	cornerRad := 0.03 + 0.05*wear
	cx := math.Max(0, cornerRad-dx)
	cy := math.Max(0, cornerRad-dy)
	roundDist := cornerRad - math.Hypot(cx, cy)
	edgeDist := math.Min(math.Min(dx, dy), roundDist)
	if edgeDist < 0 {
		edgeDist = 0
	}

	mortarHalf := 0.026 + 0.018*wear
	blockMask := tsndwSmoothstep(mortarHalf*0.70, mortarHalf*1.20, edgeDist)
	bevel := tsndwSmoothstep(mortarHalf*0.62, mortarHalf+0.075+0.04*wear, edgeDist)
	bevel = math.Pow(bevel, 0.62)

	return tsndwBlockSample{
		blockMask: blockMask,
		bevel:     bevel,
		edgeDist:  edgeDist,
		horizDist: dy,
		vertDist:  dx,
		blockHash: tsndwHash2D(col, row, seed^0x628DD2C838331BA6),
		rowIndex:  row,
		localU:    fx,
		localV:    fy,
	}
}

// tsndwSampleAdobeBricks evaluates a strictly periodic hand-molded sun-dried adobe mudbrick layout.
func tsndwSampleAdobeBricks(u, v float64, rows int, wear float64, seed uint64) tsndwBlockSample {
	// Adobe mudbricks are slightly smaller and more numerous than monumental ashlar blocks.
	brickRows := tsndwMaxInt(4, (rows*3)/2)
	yf := v * float64(brickRows)
	row := tsndwMod(int(math.Floor(yf)), brickRows)
	fy := yf - math.Floor(yf)

	rowHash := tsndwHash2D(0, row, seed^0x8E84495029DD2364)
	cols := tsndwMaxInt(2, (brickRows+1)/2)
	if (rowHash & 1) == 1 {
		cols = tsndwMaxInt(2, cols+1)
	}
	stagger := 0.5*float64(row&1) + (tsndwHashUnit(rowHash^0xC2B2AE35)-0.5)*0.22
	xf := u*float64(cols) + stagger
	col := tsndwMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(brickRows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)

	// Softly rounded hand-molded mudbrick edges.
	cornerRad := 0.11 + 0.06*wear
	cx := math.Max(0, cornerRad-dx)
	cy := math.Max(0, cornerRad-dy)
	roundDist := cornerRad - math.Hypot(cx, cy)
	edgeDist := math.Min(math.Min(dx, dy), roundDist)
	if edgeDist < 0 {
		edgeDist = 0
	}

	mortarHalf := 0.065 + 0.025*wear
	blockMask := tsndwSmoothstep(mortarHalf*0.72, mortarHalf*1.25, edgeDist)
	bevel := tsndwSmoothstep(mortarHalf*0.65, mortarHalf+0.15, edgeDist)
	bevel = math.Pow(bevel, 0.74)

	return tsndwBlockSample{
		blockMask: blockMask,
		bevel:     bevel,
		edgeDist:  edgeDist,
		horizDist: dy,
		vertDist:  dx,
		blockHash: tsndwHash2D(col, row, seed^0x739EE3D949442CB7),
		rowIndex:  row,
		localU:    fx,
		localV:    fy,
	}
}

func tsndwComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tsndwMod(y, h)*w+tsndwMod(x, w)]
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
				R: tsndwToByte(nx*0.5 + 0.5),
				G: tsndwToByte(ny*0.5 + 0.5),
				B: tsndwToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tsndwComputeAO(heightBuf, blockMaskBuf, aoBiasBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tsndwMod(y, h)*w+tsndwMod(x, w)]
	}

	// The occlusion ring is isotropic in pixels, so its radii follow the shorter side.
	r1 := tsndwMaxInt(1, min(w, h)/128)
	r2 := tsndwMaxInt(2, min(w, h)/48)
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
			occ /= 8.0

			crevice := (1.0 - blockMaskBuf[idx]) * 0.16
			aoVal := tsndwClamp(1.0-occ*2.5-aoBiasBuf[idx]*0.32-crevice, 0.16, 1.0)

			sumAO += aoVal
			img.SetGray(x, y, color.Gray{Y: tsndwToByte(aoVal)})
		}
	}
	return img, sumAO / float64(w*h)
}

func tsndwComputeSeamDiff(img *image.NRGBA) float64 {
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

func tsndwPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, bestDX, bestDY float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	ux := tsndwWrap01(u) * float64(px)
	vy := tsndwWrap01(v) * float64(py)
	ix := int(math.Floor(ux))
	iy := int(math.Floor(vy))
	fx := ux - float64(ix)
	fy := vy - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		cy := tsndwMod(iy+oy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := tsndwMod(ix+ox, px)
			h := tsndwHash2D(cx, cy, seed)
			jx := 0.5 + (tsndwHashUnit(h^0xA5A5A5A5)-0.5)*jitter
			jy := 0.5 + (tsndwHashUnit(h^0x5A5A5A5A)-0.5)*jitter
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

func tsndwPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tsndwPeriodicValue(u, v, fx, fy, seed+uint64(i)*0x9E3779B97F4A7C15)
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

func tsndwPeriodicValue(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tsndwWrap01(u) * float64(px)
	y := tsndwWrap01(v) * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := tsndwFade(x - float64(x0))
	ty := tsndwFade(y - float64(y0))

	ix0 := tsndwMod(x0, px)
	ix1 := tsndwMod(x0+1, px)
	iy0 := tsndwMod(y0, py)
	iy1 := tsndwMod(y0+1, py)

	v00 := tsndwHashUnit(tsndwHash2D(ix0, iy0, seed))
	v10 := tsndwHashUnit(tsndwHash2D(ix1, iy0, seed))
	v01 := tsndwHashUnit(tsndwHash2D(ix0, iy1, seed))
	v11 := tsndwHashUnit(tsndwHash2D(ix1, iy1, seed))

	return tsndwLerp(tsndwLerp(v00, v10, tx), tsndwLerp(v01, v11, tx), ty)
}

func tsndwHash2D(x, y int, seed uint64) uint64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9 ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tsndwHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tsndwFade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func tsndwWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1
	}
	return x
}

func tsndwMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsndwMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tsndwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsndwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsndwSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tsndwClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func tsndwMixRGB(a, b tsndwRGB, t float64) tsndwRGB {
	return tsndwRGB{
		r: tsndwLerp(a.r, b.r, t),
		g: tsndwLerp(a.g, b.g, t),
		b: tsndwLerp(a.b, b.b, t),
	}
}

func tsndwScaleRGB(c tsndwRGB, s float64) tsndwRGB {
	return tsndwRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tsndwClampRGB(c tsndwRGB) tsndwRGB {
	return tsndwRGB{
		r: tsndwClamp(c.r, 0, 1),
		g: tsndwClamp(c.g, 0, 1),
		b: tsndwClamp(c.b, 0, 1),
	}
}

func tsndwLuma(c tsndwRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tsndwToByte(v float64) uint8 {
	v = tsndwClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tsndwRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
