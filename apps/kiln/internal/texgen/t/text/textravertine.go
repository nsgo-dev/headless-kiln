package text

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

var TextravertineCommand = &clikit.Command{
	Name:    "textravertine",
	Summary: "Synthesize seamless procedural Roman pitted travertine limestone, vein-cut ashlar, and Versailles paver PBR textures",
	Define:  ttrvtDefine,
}

const (
	ttrvtDefaultStyle  = "veincut"
	ttrvtDefaultSize   = 512
	ttrvtMinSize       = 16
	ttrvtMaxSize       = 2048
	ttrvtDefaultRepeat = 2
	ttrvtMinRepeat     = 1
	ttrvtMaxRepeat     = 16
	ttrvtDefaultTint   = "roman"
	ttrvtDefaultWear   = 0.35
	ttrvtDefaultSeed   = int64(42)
)

var ttrvtValidStyles = []string{"veincut", "ashlar", "versailles"}
var ttrvtValidTints = []string{"roman", "ivory", "walnut", "silver", "gold"}

type ttrvtRGB struct {
	r, g, b float64
}

type ttrvtStyleSpec struct {
	name           string
	defaultWear    float64
	baseRoughness  float64
	pitRoughness   float64
	groutRoughness float64
	normalStrength float64
	jointWidth     float64
	bevelWidth     float64
	warpAmp        float64
	pitDensity     float64
	pitDepth       float64
	strataContrast float64
}

type ttrvtTintSpec struct {
	name       string
	stoneLight ttrvtRGB
	stoneMid   ttrvtRGB
	stoneDark  ttrvtRGB
	veinColor  ttrvtRGB
	pitDust    ttrvtRGB
	groutColor ttrvtRGB
}

type ttrvtOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type ttrvtOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type ttrvtReport struct {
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

type ttrvtResult struct {
	clikit.Result
	ttrvtReport
}

type ttrvtMaps struct {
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

type ttrvtTileSample struct {
	stoneMask  float64 // 0 in mortar/grout, 1 on stone face
	bevel      float64 // 0..1 elevation profile across bevel
	edgeDist   float64 // normalized distance from nearest joint
	cornerDist float64 // normalized distance from nearest corner
	blockHash  uint64  // deterministic per-slab/block hash
	localU     float64 // 0..1 local coordinate inside tile
	localV     float64 // 0..1 local coordinate inside tile
}

type ttrvtVersaillesRect struct {
	id     uint64
	x0, y0 int
	w, h   int
}

// 6x6 exact modular French / Versailles pattern (18 interlocking tiles, 36 cells, zero gaps or overlaps).
var ttrvtVersaillesTiles = []ttrvtVersaillesRect{
	{id: 1, x0: 0, y0: 0, w: 2, h: 2},
	{id: 2, x0: 2, y0: 0, w: 2, h: 1},
	{id: 3, x0: 4, y0: 0, w: 1, h: 2},
	{id: 4, x0: 5, y0: 0, w: 1, h: 1},
	{id: 5, x0: 2, y0: 1, w: 1, h: 1},
	{id: 6, x0: 3, y0: 1, w: 1, h: 2},
	{id: 7, x0: 5, y0: 1, w: 1, h: 2},
	{id: 8, x0: 0, y0: 2, w: 1, h: 2},
	{id: 9, x0: 1, y0: 2, w: 2, h: 2},
	{id: 10, x0: 4, y0: 2, w: 1, h: 1},
	{id: 11, x0: 3, y0: 3, w: 2, h: 2},
	{id: 12, x0: 5, y0: 3, w: 1, h: 2},
	{id: 13, x0: 0, y0: 4, w: 2, h: 1},
	{id: 14, x0: 2, y0: 4, w: 1, h: 1},
	{id: 15, x0: 0, y0: 5, w: 1, h: 1},
	{id: 16, x0: 1, y0: 5, w: 2, h: 1},
	{id: 17, x0: 3, y0: 5, w: 1, h: 1},
	{id: 18, x0: 4, y0: 5, w: 2, h: 1},
}

// Precomputed 6x6 lookup table mapping cell (gy*6 + gx) to index in ttrvtVersaillesTiles.
var ttrvtVersaillesGrid = ttrvtBuildVersaillesGrid()

func ttrvtBuildVersaillesGrid() [36]int {
	var grid [36]int
	for idx, rect := range ttrvtVersaillesTiles {
		for dy := 0; dy < rect.h; dy++ {
			for dx := 0; dx < rect.w; dx++ {
				grid[(rect.y0+dy)*6+(rect.x0+dx)] = idx
			}
		}
	}
	return grid
}

func ttrvtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", ttrvtDefaultStyle, "travertine stone `style` ("+strings.Join(ttrvtValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, ttrvtDefaultSize, ttrvtMinSize, ttrvtMaxSize)
	fs.IntVar(&repeat, "repeat", ttrvtDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", ttrvtMinRepeat, ttrvtMaxRepeat))
	fs.StringVar(&tintStr, "tint", ttrvtDefaultTint, "mineral color `tint` ("+strings.Join(ttrvtValidTints, ", ")+", or #RRGGBB)")
	fs.Float64Var(&wear, "wear", ttrvtDefaultWear, "surface pitting, chipping, and weathering `wear` (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", ttrvtDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex travertine takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex travertine requires -o <dir-or-file.png>")
		}

		styleSpec, err := ttrvtResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		tintSpec, err := ttrvtResolveTint(tintStr)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := ttrvtCheckIntRange("repeat", repeat, ttrvtMinRepeat, ttrvtMaxRepeat); err != nil {
			return err
		}
		if err := ttrvtCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		wearSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearSet = true
			}
		})

		effectiveWear := styleSpec.defaultWear
		if wearSet {
			effectiveWear = wear
		}

		opts := ttrvtOptions{
			Style:  styleSpec.name,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintSpec.name,
			Wear:   effectiveWear,
			Seed:   seed,
		}

		paths, err := ttrvtResolvePaths(out)
		if err != nil {
			return err
		}

		maps := ttrvtSynthesize(opts, styleSpec, tintSpec)
		if err := ttrvtWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := ttrvtWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := ttrvtWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := ttrvtWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := ttrvtWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := ttrvtReport{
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
			Wear:             ttrvtRound4(opts.Wear),
			Seed:             opts.Seed,
			MeanLuminance:    ttrvtRound4(maps.meanLuma),
			MeanRoughness:    ttrvtRound4(maps.meanRough),
			MeanAO:           ttrvtRound4(maps.meanAO),
			SeamlessEdgeDiff: ttrvtRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := ttrvtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "textravertine"},
			ttrvtReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttrvtResolveStyle(raw string) (ttrvtStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "veincut":
		return ttrvtStyleSpec{
			name:           "veincut",
			defaultWear:    0.30,
			baseRoughness:  0.40,
			pitRoughness:   0.88,
			groutRoughness: 0.82,
			normalStrength: 3.2,
			jointWidth:     0.012,
			bevelWidth:     0.025,
			warpAmp:        0.0014,
			pitDensity:     0.58,
			pitDepth:       0.24,
			strataContrast: 1.0,
		}, nil
	case "ashlar":
		return ttrvtStyleSpec{
			name:           "ashlar",
			defaultWear:    0.45,
			baseRoughness:  0.64,
			pitRoughness:   0.92,
			groutRoughness: 0.94,
			normalStrength: 4.0,
			jointWidth:     0.036,
			bevelWidth:     0.072,
			warpAmp:        0.0034,
			pitDensity:     0.68,
			pitDepth:       0.28,
			strataContrast: 0.85,
		}, nil
	case "versailles":
		return ttrvtStyleSpec{
			name:           "versailles",
			defaultWear:    0.50,
			baseRoughness:  0.58,
			pitRoughness:   0.90,
			groutRoughness: 0.93,
			normalStrength: 3.8,
			jointWidth:     0.044,
			bevelWidth:     0.125,
			warpAmp:        0.0046,
			pitDensity:     0.62,
			pitDepth:       0.26,
			strataContrast: 0.55,
		}, nil
	default:
		return ttrvtStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(ttrvtValidStyles, ", "))
	}
}

func ttrvtResolveTint(raw string) (ttrvtTintSpec, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	switch t {
	case "roman":
		return ttrvtTintSpec{
			name:       "roman",
			stoneLight: ttrvtRGB{0.84, 0.77, 0.65},
			stoneMid:   ttrvtRGB{0.73, 0.64, 0.51},
			stoneDark:  ttrvtRGB{0.58, 0.49, 0.37},
			veinColor:  ttrvtRGB{0.91, 0.86, 0.76},
			pitDust:    ttrvtRGB{0.44, 0.37, 0.28},
			groutColor: ttrvtRGB{0.53, 0.47, 0.39},
		}, nil
	case "ivory":
		return ttrvtTintSpec{
			name:       "ivory",
			stoneLight: ttrvtRGB{0.91, 0.88, 0.80},
			stoneMid:   ttrvtRGB{0.82, 0.78, 0.69},
			stoneDark:  ttrvtRGB{0.68, 0.63, 0.54},
			veinColor:  ttrvtRGB{0.96, 0.94, 0.88},
			pitDust:    ttrvtRGB{0.54, 0.49, 0.41},
			groutColor: ttrvtRGB{0.65, 0.61, 0.54},
		}, nil
	case "walnut":
		return ttrvtTintSpec{
			name:       "walnut",
			stoneLight: ttrvtRGB{0.58, 0.46, 0.35},
			stoneMid:   ttrvtRGB{0.45, 0.35, 0.26},
			stoneDark:  ttrvtRGB{0.31, 0.23, 0.17},
			veinColor:  ttrvtRGB{0.70, 0.60, 0.48},
			pitDust:    ttrvtRGB{0.23, 0.17, 0.12},
			groutColor: ttrvtRGB{0.34, 0.28, 0.22},
		}, nil
	case "silver":
		return ttrvtTintSpec{
			name:       "silver",
			stoneLight: ttrvtRGB{0.76, 0.75, 0.72},
			stoneMid:   ttrvtRGB{0.61, 0.60, 0.58},
			stoneDark:  ttrvtRGB{0.44, 0.44, 0.43},
			veinColor:  ttrvtRGB{0.86, 0.85, 0.82},
			pitDust:    ttrvtRGB{0.34, 0.33, 0.32},
			groutColor: ttrvtRGB{0.46, 0.45, 0.43},
		}, nil
	case "gold":
		return ttrvtTintSpec{
			name:       "gold",
			stoneLight: ttrvtRGB{0.87, 0.75, 0.52},
			stoneMid:   ttrvtRGB{0.75, 0.60, 0.37},
			stoneDark:  ttrvtRGB{0.57, 0.43, 0.24},
			veinColor:  ttrvtRGB{0.94, 0.86, 0.68},
			pitDust:    ttrvtRGB{0.43, 0.31, 0.17},
			groutColor: ttrvtRGB{0.56, 0.46, 0.32},
		}, nil
	}

	if strings.HasPrefix(t, "#") {
		base, err := ttrvtParseHexRGB(t)
		if err != nil {
			return ttrvtTintSpec{}, err
		}
		return ttrvtTintSpec{
			name:       t,
			stoneLight: ttrvtMixRGB(base, ttrvtRGB{0.97, 0.95, 0.90}, 0.25),
			stoneMid:   base,
			stoneDark:  ttrvtScaleRGB(base, 0.72),
			veinColor:  ttrvtMixRGB(base, ttrvtRGB{0.98, 0.96, 0.92}, 0.48),
			pitDust:    ttrvtScaleRGB(base, 0.52),
			groutColor: ttrvtMixRGB(ttrvtScaleRGB(base, 0.68), ttrvtRGB{0.48, 0.45, 0.40}, 0.35),
		}, nil
	}

	return ttrvtTintSpec{}, fmt.Errorf("unknown tint %q (want one of: %s, or #RRGGBB)", raw, strings.Join(ttrvtValidTints, ", "))
}

func ttrvtParseHexRGB(hexStr string) (ttrvtRGB, error) {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return ttrvtRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", hexStr)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return ttrvtRGB{}, fmt.Errorf("invalid hex color %q: %w", hexStr, err)
	}
	return ttrvtRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func ttrvtResolvePaths(out string) (ttrvtOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return ttrvtOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return ttrvtOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return ttrvtOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return ttrvtOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func ttrvtSynthesize(opts ttrvtOptions, style ttrvtStyleSpec, tint ttrvtTintSpec) ttrvtMaps {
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
			col, hVal, rough, cavity := ttrvtEvaluatePixel(u, v, opts, style, tint)

			idx := y*w + x
			heightBuf[idx] = hVal
			cavityBuf[idx] = cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: ttrvtToByte(col.r),
				G: ttrvtToByte(col.g),
				B: ttrvtToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: ttrvtToByte(rough)})
			heightImg.SetGray(x, y, color.Gray{Y: ttrvtToByte(hVal)})

			sumLuma += ttrvtLuma(col)
			sumRough += rough
		}
	}

	normalImg := ttrvtComputeNormals(heightBuf, w, h, style.normalStrength)
	aoImg, meanAO := ttrvtComputeAO(heightBuf, cavityBuf, w, h)
	seamDiff := ttrvtComputeSeamDiff(albedoImg)

	total := float64(w * h)
	return ttrvtMaps{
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

func ttrvtEvaluatePixel(u, v float64, opts ttrvtOptions, style ttrvtStyleSpec, tint ttrvtTintSpec) (ttrvtRGB, float64, float64, float64) {
	u = ttrvtWrap01(u)
	v = ttrvtWrap01(v)
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	wear := opts.Wear

	// Periodic domain warp for organic edge variation and chipped stone outlines.
	warpFreq := ttrvtMaxInt(4, rep*4)
	wx := ttrvtPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := ttrvtPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpScale := style.warpAmp * (0.65 + 1.15*wear)
	wu := ttrvtWrap01(u + wx*warpScale)
	wv := ttrvtWrap01(v + wy*warpScale)

	var ts ttrvtTileSample
	switch style.name {
	case "veincut":
		ts = ttrvtSampleVeinCutSlabs(wu, wv, rep, style.jointWidth, style.bevelWidth, seed)
	case "ashlar":
		ts = ttrvtSampleAshlarBlocks(wu, wv, rep, style.jointWidth, style.bevelWidth, seed)
	default:
		ts = ttrvtSampleVersaillesPavers(wu, wv, rep, style.jointWidth, style.bevelWidth, seed)
	}

	// Deterministic per-block attributes.
	h1 := ttrvtHashUnit(ts.blockHash ^ 0x1111111111111111)
	h2 := ttrvtHashUnit(ts.blockHash ^ 0x2222222222222222)
	h3 := ttrvtHashUnit(ts.blockHash ^ 0x3333333333333333)
	h4 := ttrvtHashUnit(ts.blockHash ^ 0x4444444444444444)
	h5 := ttrvtHashUnit(ts.blockHash ^ 0x5555555555555555)

	// Per-slab base limestone color variation.
	stoneBase := ttrvtMixRGB(tint.stoneLight, tint.stoneMid, 0.25+0.55*h1)
	if h2 > 0.65 {
		stoneBase = ttrvtMixRGB(stoneBase, tint.stoneDark, (h2-0.65)/0.35*0.35)
	}

	// Multi-scale periodic limestone micro-grain and cloudy calcite mottling.
	macroFreq := ttrvtMaxInt(4, rep*3)
	microFreq := ttrvtMaxInt(12, rep*10)
	macroCloud := ttrvtPeriodicFBM(u, v, macroFreq, macroFreq, 4, seed^0x1337beefcafe)
	microGrain := ttrvtPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0x517cc1b72722)

	// Sedimentary mineral bedding bands (periodic along V with warped flow along U).
	strataPeriodU := ttrvtMaxInt(2, rep*2)
	strataPeriodV := ttrvtMaxInt(6, rep*6)
	strataWarp := (ttrvtPeriodicFBM(u, v, strataPeriodU, strataPeriodV/2, 3, seed^0x7f4a7c152233) - 0.5) * 0.85
	blockPhase := h3 * 2.0 * math.Pi
	bandFreq := float64(ttrvtMaxInt(4, rep*4))

	var strataVal, calciteVein float64
	if style.name == "versailles" {
		// Cross-cut & tumbled courtyard travertine: cloudy swirling calcite with softer bedding.
		swirlU := ttrvtWrap01(u + (macroCloud-0.5)*0.08)
		swirlV := ttrvtWrap01(v + (microGrain-0.5)*0.04)
		cloudBand := ttrvtPeriodicFBM(swirlU, swirlV, strataPeriodU*2, strataPeriodV, 4, seed^0xa5a5a5a51234)
		wave := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*bandFreq+blockPhase+strataWarp*2.2)
		strataVal = 0.62*cloudBand + 0.38*wave
		calciteVein = ttrvtSmoothstep(0.74, 0.94, cloudBand)
	} else {
		// Vein-cut & Roman ashlar: strong horizontal sedimentary travertine strata.
		w1 := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*bandFreq+blockPhase+strataWarp*2.4)
		w2 := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*bandFreq*2.0+blockPhase*1.7-strataWarp*1.5)
		w3 := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*bandFreq*4.0+blockPhase*0.6+strataWarp*3.1)
		strataVal = 0.52*w1 + 0.30*w2 + 0.18*w3
		// Thin pale calcite mineral veins between bedding planes.
		calciteVein = ttrvtSmoothstep(0.82, 0.96, w2*0.65+w3*0.35)
	}

	// Blend limestone color through strata dark/mid/light and pale calcite streaks.
	darkTone := ttrvtMixRGB(stoneBase, tint.stoneDark, 0.55*style.strataContrast)
	lightTone := ttrvtMixRGB(stoneBase, tint.stoneLight, 0.45*style.strataContrast)
	stoneCol := ttrvtMixRGB(darkTone, lightTone, strataVal)
	stoneCol = ttrvtMixRGB(stoneCol, tint.veinColor, calciteVein*0.42)
	stoneCol = ttrvtScaleRGB(stoneCol, 0.92+0.14*macroCloud+(microGrain-0.5)*0.06)

	// Signature travertine dissolution pits (anisotropic elongated pores along bedding planes).
	pitFreqU := ttrvtMaxInt(6, rep*5)
	pitFreqV := ttrvtMaxInt(18, rep*16)
	if style.name == "versailles" {
		// Slightly more rounded irregular pits for cross-cut tumbled pavers.
		pitFreqU = ttrvtMaxInt(10, rep*8)
		pitFreqV = ttrvtMaxInt(14, rep*12)
	}
	pitWarpU := ttrvtWrap01(u + (macroCloud-0.5)*0.03)
	pitWarpV := ttrvtWrap01(v + strataWarp*0.015)

	// Primary elongated vugs via periodic Worley cellular distance + bedding-plane modulation.
	f1, f2, pitCellHash := ttrvtPeriodicWorley(pitWarpU, pitWarpV, pitFreqU, pitFreqV, 0.85, seed^0xd1b54a32d192ed03)
	pitCellRand := ttrvtHashUnit(pitCellHash ^ 0xabcdef012345)

	// Concentrate dissolution cavities preferentially along softer sedimentary bands.
	strataSoftness := 1.0 - ttrvtSmoothstep(0.25, 0.78, strataVal)
	pitAllowance := style.pitDensity*(0.55+0.65*wear) + 0.25*strataSoftness
	pitMask := 0.0
	if pitCellRand < ttrvtClamp(pitAllowance, 0.08, 0.92) {
		// Crisp recessed cavity rim where cellular F1 is small.
		cavityRadius := 0.22 + 0.16*wear + 0.10*h4
		pitMask = 1.0 - ttrvtSmoothstep(cavityRadius*0.35, cavityRadius, f1)
		// Slightly attenuate pits right on Voronoi borders so cavities stay organic.
		rimGuard := ttrvtSmoothstep(0.02, 0.14, f2-f1)
		pitMask *= 0.45 + 0.55*rimGuard
	}

	// Secondary fine micro-pitting (travertine pinholes) across the stone face.
	pinFreqU := ttrvtMaxInt(16, rep*14)
	pinFreqV := ttrvtMaxInt(32, rep*28)
	pinNoise := ttrvtPeriodicFBM(u, v, pinFreqU, pinFreqV, 2, seed^0x94d049bb133111eb)
	pinThreshold := 0.77 - 0.13*wear
	pinMask := ttrvtSmoothstep(pinThreshold, 0.95, pinNoise) * 0.65

	combinedPit := ttrvtClamp(math.Max(pitMask, pinMask), 0, 1)

	// Edge chipping and tumbled wear along block/tile perimeters.
	chipNoise := ttrvtPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0x3c6ef372fe94f82b)
	edgeZone := 1.0 - ttrvtSmoothstep(0.0, 0.13, ts.edgeDist)
	cornerZone := 1.0 - ttrvtSmoothstep(0.0, 0.16, ts.cornerDist)
	chipMask := ttrvtSmoothstep(0.54-0.18*wear, 0.86, chipNoise) * ttrvtClamp(edgeZone*0.75+cornerZone*0.55, 0, 1) * wear

	// Subtle vertical rainwater / mineral weathering streaks on ashlar and worn stone.
	weatherStreak := 0.0
	if style.name == "ashlar" || wear > 0.35 {
		streakFreqU := ttrvtMaxInt(8, rep*8)
		streakFreqV := ttrvtMaxInt(2, rep*2)
		streakNoise := ttrvtPeriodicFBM(u, v, streakFreqU, streakFreqV, 3, seed^0x6a09e667f3bcc908)
		weatherStreak = ttrvtSmoothstep(0.58, 0.88, streakNoise) * wear * 0.45
	}

	// Stone height composition: flat honed face + per-block relief + subtle bedding + pits + edge bevel/chipping.
	blockRelief := (h4 - 0.5) * 0.06
	blockTilt := (h5-0.5)*0.03*(ts.localU-0.5) + (h3-0.5)*0.03*(ts.localV-0.5)
	if style.name == "veincut" {
		// Honed architectural slabs are much flatter.
		blockRelief *= 0.35
		blockTilt *= 0.30
	}
	stoneH := 0.74 + blockRelief + blockTilt + (strataVal-0.5)*0.025*style.strataContrast + (microGrain-0.5)*0.022
	stoneH -= combinedPit * style.pitDepth * (0.75 + 0.45*wear)
	stoneH -= chipMask * 0.14

	// Grout / recessed mortar height and color.
	groutNoise := ttrvtPeriodicFBM(u, v, microFreq, microFreq, 2, seed^0xbb67ae8584caa73b)
	groutBaseH := 0.22
	if style.name == "veincut" {
		groutBaseH = 0.46 // Tight hairline architectural miter/grout
	}
	groutH := groutBaseH + (groutNoise-0.5)*0.04 - wear*0.05*ttrvtSmoothstep(0.45, 0.85, macroCloud)
	groutCol := ttrvtScaleRGB(tint.groutColor, 0.88+0.24*groutNoise)

	// Darken and warm-dust inside dissolution pits and chipped edges.
	stoneCol = ttrvtMixRGB(stoneCol, tint.pitDust, combinedPit*0.72)
	stoneCol = ttrvtMixRGB(stoneCol, tint.stoneLight, chipMask*0.28)
	stoneCol = ttrvtScaleRGB(stoneCol, 1.0-weatherStreak*0.22)

	// Roughness: satin-honed face vs matte porous pits vs dusty mortar grout.
	stoneRough := style.baseRoughness + (h2-0.5)*0.06 + (microGrain-0.5)*0.07 + wear*0.14
	stoneRough = ttrvtLerp(stoneRough, style.pitRoughness, combinedPit)
	stoneRough = ttrvtClamp(stoneRough+chipMask*0.16+weatherStreak*0.10, 0.15, 0.98)
	groutRough := ttrvtClamp(style.groutRoughness+(groutNoise-0.5)*0.06, 0.55, 0.99)

	// Combine stone face and recessed joint via bevel profile.
	finalH := ttrvtLerp(groutH, stoneH, ts.bevel)
	finalCol := ttrvtMixRGB(groutCol, stoneCol, ts.stoneMask)
	// Slight ambient darkening right at the mortar lip.
	lipDarken := 1.0 - (1.0-ts.bevel)*0.16*ts.stoneMask
	finalCol = ttrvtScaleRGB(finalCol, lipDarken)
	finalRough := ttrvtLerp(groutRough, stoneRough, ts.stoneMask)

	// Cavity factor (0 = deep recessed pit/joint, 1 = exposed face) for AO modulation.
	cavity := ts.stoneMask * (1.0 - combinedPit*0.65) * (0.65 + 0.35*ts.bevel)

	return ttrvtClampRGB(finalCol), ttrvtClamp(finalH, 0, 1), ttrvtClamp(finalRough, 0.05, 1.0), ttrvtClamp(cavity, 0, 1)
}

func ttrvtSampleVeinCutSlabs(u, v float64, repeat int, jointWidth, bevelWidth float64, seed uint64) ttrvtTileSample {
	// Architectural vein-cut travertine: wide horizontal slabs (repeat cols x 2*repeat rows), subtle half-slab stagger.
	rows := ttrvtMaxInt(2, repeat*2)
	cols := ttrvtMaxInt(1, repeat)

	yScaled := v * float64(rows)
	rowIdx := int(math.Floor(yScaled)) % rows
	if rowIdx < 0 {
		rowIdx += rows
	}
	localV := yScaled - math.Floor(yScaled)

	rowOffset := 0.0
	if rowIdx%2 == 1 {
		rowOffset = 0.5
	}
	xScaled := ttrvtWrap01(u+rowOffset/float64(cols)) * float64(cols)
	colIdx := int(math.Floor(xScaled)) % cols
	if colIdx < 0 {
		colIdx += cols
	}
	localU := xScaled - math.Floor(xScaled)

	// Scale horizontal joint thickness by aspect ratio so U and V joints have uniform pixel width.
	aspect := float64(rows) / float64(cols)
	jointV := jointWidth
	jointU := jointWidth / aspect
	bevelV := bevelWidth
	bevelU := bevelWidth / aspect

	distU := math.Min(localU, 1.0-localU)
	distV := math.Min(localV, 1.0-localV)

	maskU := ttrvtSmoothstep(jointU*0.45, jointU*0.65, distU)
	maskV := ttrvtSmoothstep(jointV*0.45, jointV*0.65, distV)
	stoneMask := maskU * maskV

	bevU := ttrvtSmoothstep(jointU*0.5, jointU*0.5+bevelU, distU)
	bevV := ttrvtSmoothstep(jointV*0.5, jointV*0.5+bevelV, distV)
	bevel := math.Pow(bevU*bevV, 0.72)

	normDistU := distU * aspect
	edgeDist := math.Min(normDistU, distV)
	cornerDist := math.Hypot(normDistU, distV)

	return ttrvtTileSample{
		stoneMask:  stoneMask,
		bevel:      bevel,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		blockHash:  ttrvtHash2D(colIdx, rowIdx, seed^0x243f6a8885a308d3),
		localU:     localU,
		localV:     localV,
	}
}

func ttrvtSampleAshlarBlocks(u, v float64, repeat int, jointWidth, bevelWidth float64, seed uint64) ttrvtTileSample {
	// Classical Roman Colosseum running-bond travertine blocks.
	rows := ttrvtMaxInt(4, repeat*3)
	cols := ttrvtMaxInt(2, repeat*2)

	yScaled := v * float64(rows)
	rowIdx := int(math.Floor(yScaled)) % rows
	if rowIdx < 0 {
		rowIdx += rows
	}
	localV := yScaled - math.Floor(yScaled)

	// Deterministic per-row stagger that wraps seamlessly around the tile.
	rowHash := ttrvtHash2D(rowIdx, 19, seed^0x13198a2e03707344)
	rowStagger := 0.5 * float64(rowIdx%2)
	rowStagger += (ttrvtHashUnit(rowHash) - 0.5) * 0.16

	xScaled := ttrvtWrap01(u+rowStagger/float64(cols)) * float64(cols)
	colIdx := int(math.Floor(xScaled)) % cols
	if colIdx < 0 {
		colIdx += cols
	}
	localU := xScaled - math.Floor(xScaled)

	aspect := float64(rows) / float64(cols)
	jointV := jointWidth
	jointU := jointWidth / aspect
	bevelV := bevelWidth
	bevelU := bevelWidth / aspect

	distU := math.Min(localU, 1.0-localU)
	distV := math.Min(localV, 1.0-localV)

	maskU := ttrvtSmoothstep(jointU*0.42, jointU*0.62, distU)
	maskV := ttrvtSmoothstep(jointV*0.42, jointV*0.62, distV)
	stoneMask := maskU * maskV

	bevU := ttrvtSmoothstep(jointU*0.48, jointU*0.48+bevelU, distU)
	bevV := ttrvtSmoothstep(jointV*0.48, jointV*0.48+bevelV, distV)
	bevel := math.Pow(bevU*bevV, 0.80)

	normDistU := distU * aspect
	edgeDist := math.Min(normDistU, distV)
	cornerDist := math.Hypot(normDistU, distV)

	return ttrvtTileSample{
		stoneMask:  stoneMask,
		bevel:      bevel,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		blockHash:  ttrvtHash2D(colIdx, rowIdx, seed^0xa4093822299f31d0),
		localU:     localU,
		localV:     localV,
	}
}

func ttrvtSampleVersaillesPavers(u, v float64, repeat int, jointWidth, bevelWidth float64, seed uint64) ttrvtTileSample {
	// Tile the exact 6x6 French / Versailles modular paver pattern `repeat` times in U and V.
	modU := u * float64(repeat)
	modV := v * float64(repeat)
	tileX := int(math.Floor(modU)) % repeat
	tileY := int(math.Floor(modV)) % repeat
	if tileX < 0 {
		tileX += repeat
	}
	if tileY < 0 {
		tileY += repeat
	}

	// Coordinate inside the 6x6 unit module.
	gxF := (modU - math.Floor(modU)) * 6.0
	gyF := (modV - math.Floor(modV)) * 6.0
	gx := int(math.Floor(gxF))
	gy := int(math.Floor(gyF))
	if gx < 0 {
		gx = 0
	} else if gx > 5 {
		gx = 5
	}
	if gy < 0 {
		gy = 0
	} else if gy > 5 {
		gy = 5
	}

	rect := ttrvtVersaillesTiles[ttrvtVersaillesGrid[gy*6+gx]]

	// Exact coordinates inside this Versailles tile in unit-cell space.
	inX := gxF - float64(rect.x0)
	inY := gyF - float64(rect.y0)
	wF := float64(rect.w)
	hF := float64(rect.h)

	localU := ttrvtClamp(inX/wF, 0, 1)
	localV := ttrvtClamp(inY/hF, 0, 1)

	// Distance to nearest tile edge in unit-cell space (uniform joint width across 1x1, 1x2, 2x1, 2x2 tiles!).
	distX := math.Min(inX, wF-inX)
	distY := math.Min(inY, hF-inY)

	// Rounded-box SDF for tumbled antique paver corners.
	cornerR := 0.085
	halfJ := jointWidth * 0.5
	qX := math.Max(cornerR-distX, 0)
	qY := math.Max(cornerR-distY, 0)
	// Signed distance inward from the rounded tile boundary.
	roundedDist := math.Min(distX, distY)
	if qX > 0 && qY > 0 {
		roundedDist = cornerR - math.Hypot(qX, qY)
	}

	stoneMask := ttrvtSmoothstep(halfJ*0.85, halfJ*1.25, roundedDist)
	bevel := ttrvtSmoothstep(halfJ, halfJ+bevelWidth, roundedDist)
	// Soft tumbled dome roll-off.
	bevel = math.Pow(bevel, 0.65)

	edgeDist := math.Min(distX, distY)
	cornerDist := math.Hypot(distX, distY)

	// Unique deterministic hash per tile instance across repeated modules.
	bHash := ttrvtHash2D(tileX*32+int(rect.id), tileY*32+rect.x0*6+rect.y0, seed^0x082efa98ec4e6c89)

	return ttrvtTileSample{
		stoneMask:  stoneMask,
		bevel:      bevel,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		blockHash:  bHash,
		localU:     localU,
		localV:     localV,
	}
}

func ttrvtComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := ((x % w) + w) % w
		wy := ((y % h) + h) % h
		return heightBuf[wy*w+wx]
	}

	// Scale gradient strength with resolution so normals remain consistent across sizes; each axis spans one tile, so its slope scales with its own side.
	resScaleX := max(strength*(float64(w)/512.0), strength*0.5)
	resScaleY := max(strength*(float64(h)/512.0), strength*0.5)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tl := sample(x-1, y-1)
			t := sample(x, y-1)
			tr := sample(x+1, y-1)
			l := sample(x-1, y)
			r := sample(x+1, y)
			bl := sample(x-1, y+1)
			b := sample(x, y+1)
			br := sample(x+1, y+1)

			// 3x3 periodic Sobel operator.
			dhdx := (tr + 2*r + br) - (tl + 2*l + bl)
			dhdy := (bl + 2*b + br) - (tl + 2*t + tr)

			nx := -dhdx * resScaleX
			ny := dhdy * resScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: ttrvtToByte(nx*0.5 + 0.5),
				G: ttrvtToByte(ny*0.5 + 0.5),
				B: ttrvtToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func ttrvtComputeAO(heightBuf, cavityBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sampleH := func(x, y int) float64 {
		wx := ((x % w) + w) % w
		wy := ((y % h) + h) % h
		return heightBuf[wy*w+wx]
	}

	r1 := ttrvtMaxInt(1, min(w, h)/128)
	r2 := ttrvtMaxInt(2, min(w, h)/48)
	offsets := [][2]int{
		{r1, 0}, {-r1, 0}, {0, r1}, {0, -r1},
		{r1, r1}, {-r1, r1}, {r1, -r1}, {-r1, -r1},
		{r2, 0}, {-r2, 0}, {0, r2}, {0, -r2},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hCenter := heightBuf[idx]
			occ := 0.0
			for _, off := range offsets {
				diff := sampleH(x+off[0], y+off[1]) - hCenter
				if diff > 0 {
					occ += diff
				}
			}
			occ /= float64(len(offsets))

			// Combine horizon occlusion with direct pit/joint cavity darkening.
			ao := 1.0 - ttrvtClamp(occ*3.2, 0, 0.72)
			ao *= 0.42 + 0.58*cavityBuf[idx]
			ao = ttrvtClamp(ao, 0.08, 1.0)

			img.SetGray(x, y, color.Gray{Y: ttrvtToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func ttrvtComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += ttrvtPixelDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += ttrvtPixelDiff(c0, c1)
		count++
	}
	return sum / float64(count)
}

func ttrvtPixelDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

// --- Periodic procedural noise primitives (strictly tileable on [0, 1) x [0, 1)) ---

func ttrvtPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px, py := periodX, periodY
	for i := 0; i < octaves; i++ {
		sum += amp * ttrvtPeriodicValueNoise(u, v, px, py, seed+uint64(i)*0x9e3779b97f4a7c15)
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

func ttrvtPeriodicValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	fx := ttrvtWrap01(u) * float64(periodX)
	fy := ttrvtWrap01(v) * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	// Quintic fade curve for C2-continuous interpolation.
	ux := tx * tx * tx * (tx*(tx*6-15) + 10)
	uy := ty * ty * ty * (ty*(ty*6-15) + 10)

	x0 := ((ix % periodX) + periodX) % periodX
	x1 := (x0 + 1) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	y1 := (y0 + 1) % periodY

	v00 := ttrvtHashUnit(ttrvtHash2D(x0, y0, seed))
	v10 := ttrvtHashUnit(ttrvtHash2D(x1, y0, seed))
	v01 := ttrvtHashUnit(ttrvtHash2D(x0, y1, seed))
	v11 := ttrvtHashUnit(ttrvtHash2D(x1, y1, seed))

	nx0 := ttrvtLerp(v00, v10, ux)
	nx1 := ttrvtLerp(v01, v11, ux)
	return ttrvtLerp(nx0, nx1, uy)
}

func ttrvtPeriodicWorley(u, v float64, periodX, periodY int, jitter float64, seed uint64) (float64, float64, uint64) {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := ttrvtWrap01(u) * float64(periodX)
	fy := ttrvtWrap01(v) * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestHash uint64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ((ix+dx)%periodX + periodX) % periodX
			cy := ((iy+dy)%periodY + periodY) % periodY
			h := ttrvtHash2D(cx, cy, seed)
			ox := 0.5 + (ttrvtHashUnit(h^0x123456789abcdef0)-0.5)*jitter
			oy := 0.5 + (ttrvtHashUnit(h^0xfedcba9876543210)-0.5)*jitter
			px := float64(dx) + ox - lx
			py := float64(dy) + oy - ly
			dist := math.Hypot(px, py)
			if dist < f1 {
				f2 = f1
				f1 = dist
				bestHash = h
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2, bestHash
}

// --- Deterministic hashing, color, and math helpers ---

func ttrvtHash2D(x, y int, seed uint64) uint64 {
	z := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func ttrvtHashUnit(h uint64) float64 {
	// Top 53 bits mapped uniformly to [0, 1).
	return float64(h>>11) * (1.0 / (1 << 53))
}

func ttrvtWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x >= 1.0 || x < 0.0 {
		return 0.0
	}
	return x
}

func ttrvtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ttrvtSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ttrvtClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func ttrvtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ttrvtMixRGB(a, b ttrvtRGB, t float64) ttrvtRGB {
	t = ttrvtClamp(t, 0, 1)
	return ttrvtRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func ttrvtScaleRGB(c ttrvtRGB, s float64) ttrvtRGB {
	return ttrvtRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func ttrvtClampRGB(c ttrvtRGB) ttrvtRGB {
	return ttrvtRGB{
		r: ttrvtClamp(c.r, 0, 1),
		g: ttrvtClamp(c.g, 0, 1),
		b: ttrvtClamp(c.b, 0, 1),
	}
}

func ttrvtLuma(c ttrvtRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func ttrvtToByte(v float64) uint8 {
	v = ttrvtClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func ttrvtRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func ttrvtMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func ttrvtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttrvtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttrvtWritePNG(path string, img image.Image) error {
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
