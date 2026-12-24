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

var TexlimestoneCommand = &clikit.Command{
	Name:    "texlimestone",
	Summary: "Synthesize seamless procedural limestone ashlar, karst cliff strata, and fossiliferous honed stone PBR textures",
	Define:  tlmstDefine,
}

const (
	tlmstDefaultStyle  = "ashlar"
	tlmstDefaultSize   = 512
	tlmstMinSize       = 16
	tlmstMaxSize       = 2048
	tlmstDefaultRepeat = 4
	tlmstMinRepeat     = 1
	tlmstMaxRepeat     = 32
	tlmstDefaultTint   = "natural"
	tlmstDefaultWear   = 0.30
	tlmstMinWear       = 0.0
	tlmstMaxWear       = 1.0
	tlmstDefaultSeed   = int64(42)
)

var (
	tlmstValidStyles = []string{"ashlar", "strata", "fossil"}
	tlmstValidTints  = []string{"natural", "cream", "honey", "chalk", "slate", "buff"}
)

type tlmstRGB struct {
	r, g, b float64
}

type tlmstTintSpec struct {
	name   string
	custom bool
	color  tlmstRGB
}

type tlmstStyleSpec struct {
	name           string
	baseA          tlmstRGB
	baseB          tlmstRGB
	accent         tlmstRGB
	seamColor      tlmstRGB
	baseRoughness  float64
	seamRoughness  float64
	normalStrength float64
}

type tlmstOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   tlmstTintSpec
	Wear   float64
	Seed   int64
}

type tlmstOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tlmstReport struct {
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

type tlmstResult struct {
	clikit.Result
	tlmstReport
}

type tlmstMaps struct {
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

type tlmstPixelSample struct {
	albedo    tlmstRGB
	height    float64
	roughness float64
	cavity    float64 // 0 on exposed stone, 1 in deep mortar/fissure/pit
}

type tlmstAshlarCell struct {
	stoneMask  float64
	bevel      float64
	edgeDist   float64
	cornerDist float64
	blockHash  uint64
	localU     float64
	localV     float64
}

func tlmstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", tlmstDefaultStyle, "limestone material `style` ("+strings.Join(tlmstValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tlmstDefaultSize, tlmstMinSize, tlmstMaxSize)
	fs.IntVar(&repeat, "repeat", tlmstDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", tlmstMinRepeat, tlmstMaxRepeat))
	fs.StringVar(&tintStr, "tint", tlmstDefaultTint, "mineral color `tint` ("+strings.Join(tlmstValidTints, ", ")+", or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tlmstDefaultWear, fmt.Sprintf("weathering, pitting, and erosion `wear` factor (%g..%g)", tlmstMinWear, tlmstMaxWear))
	fs.Int64Var(&seed, "seed", tlmstDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex limestone takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex limestone requires -o <dir-or-file.png>")
		}

		spec, err := tlmstResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		tint, err := tlmstResolveTint(tintStr)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tlmstCheckIntRange("repeat", repeat, tlmstMinRepeat, tlmstMaxRepeat); err != nil {
			return err
		}
		if err := tlmstCheckFloatRange("wear", wear, tlmstMinWear, tlmstMaxWear); err != nil {
			return err
		}

		opts := tlmstOptions{
			Style:  spec.name,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		paths, err := tlmstResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tlmstSynthesize(opts, spec)
		if err := tlmstWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tlmstWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tlmstWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tlmstWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tlmstWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tlmstReport{
			Output:           paths.Albedo,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint.name,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tlmstRound4(maps.meanLuma),
			MeanRoughness:    tlmstRound4(maps.meanRough),
			MeanAO:           tlmstRound4(maps.meanAO),
			SeamlessEdgeDiff: tlmstRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tlmstResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texlimestone"},
			tlmstReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Tint, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlmstResolveStyle(raw string) (tlmstStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "ashlar":
		return tlmstStyleSpec{
			name:           "ashlar",
			baseA:          tlmstRGB{0.83, 0.78, 0.69},
			baseB:          tlmstRGB{0.73, 0.67, 0.58},
			accent:         tlmstRGB{0.87, 0.80, 0.66},
			seamColor:      tlmstRGB{0.76, 0.73, 0.66},
			baseRoughness:  0.76,
			seamRoughness:  0.92,
			normalStrength: 3.1,
		}, nil
	case "strata":
		return tlmstStyleSpec{
			name:           "strata",
			baseA:          tlmstRGB{0.76, 0.73, 0.66},
			baseB:          tlmstRGB{0.58, 0.54, 0.47},
			accent:         tlmstRGB{0.85, 0.82, 0.76},
			seamColor:      tlmstRGB{0.26, 0.23, 0.19},
			baseRoughness:  0.82,
			seamRoughness:  0.96,
			normalStrength: 4.3,
		}, nil
	case "fossil":
		return tlmstStyleSpec{
			name:           "fossil",
			baseA:          tlmstRGB{0.66, 0.63, 0.57},
			baseB:          tlmstRGB{0.56, 0.54, 0.49},
			accent:         tlmstRGB{0.88, 0.86, 0.80},
			seamColor:      tlmstRGB{0.34, 0.32, 0.28},
			baseRoughness:  0.50,
			seamRoughness:  0.88,
			normalStrength: 2.1,
		}, nil
	default:
		return tlmstStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(tlmstValidStyles, ", "))
	}
}

func tlmstResolveTint(raw string) (tlmstTintSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "natural":
		return tlmstTintSpec{name: "natural", custom: false}, nil
	case "cream":
		return tlmstTintSpec{name: "cream", custom: true, color: tlmstRGB{0.90, 0.86, 0.77}}, nil
	case "honey":
		return tlmstTintSpec{name: "honey", custom: true, color: tlmstRGB{0.85, 0.74, 0.54}}, nil
	case "chalk":
		return tlmstTintSpec{name: "chalk", custom: true, color: tlmstRGB{0.91, 0.90, 0.86}}, nil
	case "slate":
		return tlmstTintSpec{name: "slate", custom: true, color: tlmstRGB{0.60, 0.63, 0.66}}, nil
	case "buff":
		return tlmstTintSpec{name: "buff", custom: true, color: tlmstRGB{0.78, 0.74, 0.66}}, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return tlmstTintSpec{}, fmt.Errorf("invalid hex tint %q", raw)
		}
		return tlmstTintSpec{
			name:   s,
			custom: true,
			color: tlmstRGB{
				r: float64((v>>16)&0xff) / 255.0,
				g: float64((v>>8)&0xff) / 255.0,
				b: float64(v&0xff) / 255.0,
			},
		}, nil
	}
	return tlmstTintSpec{}, fmt.Errorf("unknown tint %q (want one of: %s, or #RRGGBB)", raw, strings.Join(tlmstValidTints, ", "))
}

func tlmstResolvePaths(out string) (tlmstOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tlmstOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := out[:len(out)-len(filepath.Ext(out))]
		return tlmstOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tlmstOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tlmstOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tlmstSynthesize(opts tlmstOptions, spec tlmstStyleSpec) tlmstMaps {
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
			sample := tlmstEvaluatePixel(u, v, opts, spec)

			idx := y*w + x
			heightBuf[idx] = sample.height
			cavityBuf[idx] = sample.cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tlmstToByte(sample.albedo.r),
				G: tlmstToByte(sample.albedo.g),
				B: tlmstToByte(sample.albedo.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tlmstToByte(sample.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tlmstToByte(sample.height)})

			sumLuma += tlmstLuma(sample.albedo)
			sumRough += sample.roughness
		}
	}

	normalImg := tlmstComputeNormals(heightBuf, w, h, spec.normalStrength)
	aoImg, meanAO := tlmstComputeAO(heightBuf, cavityBuf, w, h)
	seamDiff := tlmstComputeSeamDiff(albedoImg)

	total := float64(w * h)
	return tlmstMaps{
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

func tlmstEvaluatePixel(u, v float64, opts tlmstOptions, spec tlmstStyleSpec) tlmstPixelSample {
	var sample tlmstPixelSample
	switch spec.name {
	case "strata":
		sample = tlmstEvaluateStrata(u, v, opts, spec)
	case "fossil":
		sample = tlmstEvaluateFossil(u, v, opts, spec)
	default:
		sample = tlmstEvaluateAshlar(u, v, opts, spec)
	}

	if opts.Tint.custom {
		sample.albedo = tlmstApplyTint(sample.albedo, opts.Tint.color)
	}
	sample.albedo = tlmstClampRGB(sample.albedo)
	sample.height = tlmstClamp(sample.height, 0.0, 1.0)
	sample.roughness = tlmstClamp(sample.roughness, 0.08, 1.0)
	sample.cavity = tlmstClamp(sample.cavity, 0.0, 1.0)
	return sample
}

// tlmstEvaluateAshlar synthesizes dressed French/Cotswold limestone cathedral & castle blocks
// with crisp lime-mortar courses, fine oolitic grain, tool-drag marks, and rainwater streaking.
func tlmstEvaluateAshlar(u, v float64, opts tlmstOptions, spec tlmstStyleSpec) tlmstPixelSample {
	seed := uint64(opts.Seed)
	rows := tlmstMaxInt(2, opts.Repeat*2)
	cols := tlmstMaxInt(1, opts.Repeat)

	// Slight periodic domain warp keeps hand-dressed edges organic without losing crisp courses.
	warpFreq := tlmstMaxInt(4, rows)
	wx := tlmstPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := tlmstPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpAmp := 0.0018 + 0.0026*opts.Wear
	wu := tlmstWrap01(u + wx*warpAmp)
	wv := tlmstWrap01(v + wy*warpAmp)

	mortarW := 0.028
	bevelW := 0.055
	cell := tlmstSampleAshlarGrid(wu, wv, rows, cols, mortarW, bevelW, seed)

	h1 := tlmstHashUnit(cell.blockHash ^ 0x1111111111111111)
	h2 := tlmstHashUnit(cell.blockHash ^ 0x2222222222222222)
	h3 := tlmstHashUnit(cell.blockHash ^ 0x3333333333333333)
	h4 := tlmstHashUnit(cell.blockHash ^ 0x4444444444444444)
	h5 := tlmstHashUnit(cell.blockHash ^ 0x5555555555555555)

	// Per-block warm Cotswold/French limestone base color.
	stoneCol := tlmstMixRGB(spec.baseA, spec.baseB, h1)
	if h2 > 0.58 {
		stoneCol = tlmstMixRGB(stoneCol, spec.accent, (h2-0.58)/0.42*0.48)
	}

	// Fine oolitic grain: periodic micro-Worley spheres + multi-scale sedimentary noise.
	macroFreq := tlmstMaxInt(4, rows)
	microFreq := tlmstMaxInt(16, rows*6)
	ooidFreq := tlmstMaxInt(24, rows*8)
	macroNoise := tlmstPeriodicFBM(u, v, macroFreq, macroFreq, 3, seed^0x1337beef)
	microNoise := tlmstPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0x517cc1b7)
	ooidF1, _, ooidHash, _, _ := tlmstPeriodicVoronoi(u, v, ooidFreq, ooidFreq, 0.82, seed^0x6a09e667)
	ooidGrain := (1.0 - tlmstSmoothstep(0.08, 0.44, ooidF1)) * (0.45 + 0.55*tlmstHashUnit(ooidHash))

	// Subtle directional dressed-stone tool-drag marks across each block face.
	dragFreqV := float64(rows * 12)
	dragPhase := h3 * 2.0 * math.Pi
	dragWarp := (macroNoise - 0.5) * 1.4
	dragWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*dragFreqV+dragPhase+dragWarp)
	dragEnvelope := 0.35 + 0.65*tlmstPeriodicNoise(u, v, tlmstMaxInt(4, cols*2), rows, seed^0xbb67ae85)
	toolDrag := (dragWave - 0.5) * dragEnvelope

	// Per-block elevation offset and subtle planar dressing tilt.
	blockOffset := (h3 - 0.5) * 0.08
	tilt := (h4-0.5)*0.045*(cell.localU-0.5) + (h5-0.5)*0.045*(cell.localV-0.5)

	stoneH := 0.68 + blockOffset + tilt + (macroNoise-0.5)*0.065 + (microNoise-0.5)*0.038 +
		(ooidGrain-0.35)*0.028 + toolDrag*0.022
	stoneRough := spec.baseRoughness + (h2-0.5)*0.06 + (microNoise-0.5)*0.07 + ooidGrain*0.04
	stoneCol = tlmstScaleRGB(stoneCol, 0.92+0.16*macroNoise+(microNoise-0.5)*0.06+(ooidGrain-0.3)*0.05)

	// Weathered rainwater streaking (vertically elongated periodic runoff bands).
	cavity := 1.0 - cell.stoneMask
	if opts.Wear > 0.001 {
		streakX := tlmstMaxInt(6, cols*4)
		streakY := tlmstMaxInt(1, rows/4)
		streakNoise := tlmstPeriodicFBM(u, v, streakX, streakY, 3, seed^0x3c6ef372)
		streakMod := tlmstPeriodicFBM(u, v, streakX*2, tlmstMaxInt(2, rows), 2, seed^0xa54ff53a)
		rainMask := tlmstSmoothstep(0.56-0.14*opts.Wear, 0.84, streakNoise*0.75+streakMod*0.25) * opts.Wear
		// Rainwater darkens porous limestone in leached vertical streaks and raises matte roughness.
		stoneCol = tlmstMixRGB(stoneCol, tlmstScaleRGB(stoneCol, 0.72), rainMask*0.68)
		stoneRough += rainMask * 0.08
		stoneH -= rainMask * 0.015

		// Subtle edge chipping along dressed chamfers.
		chipNoise := tlmstPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0x1f83d9ab)
		nearEdge := 1.0 - tlmstSmoothstep(0.0, bevelW*1.5, cell.edgeDist)
		chip := nearEdge * tlmstSmoothstep(0.58-0.18*opts.Wear, 0.82, chipNoise) * opts.Wear
		stoneH -= chip * 0.14
		stoneCol = tlmstScaleRGB(stoneCol, 1.0-0.15*chip)
		stoneRough += chip * 0.09
		cavity = math.Max(cavity, chip*0.65)
	}

	// Crisp lime-mortar joints with fine sand grit.
	mortarNoise := tlmstPeriodicFBM(u, v, microFreq, microFreq, 2, seed^0x7777aaaa)
	mortarH := 0.24 + (mortarNoise-0.5)*0.04 - opts.Wear*tlmstSmoothstep(0.45, 0.85, macroNoise)*0.06
	mortarCol := tlmstScaleRGB(spec.seamColor, 0.90+0.20*mortarNoise)
	mortarCol = tlmstScaleRGB(mortarCol, 0.86+0.14*cell.bevel)

	finalH := tlmstLerp(mortarH, stoneH, cell.bevel)
	finalCol := tlmstMixRGB(mortarCol, stoneCol, cell.stoneMask)
	finalRough := tlmstLerp(spec.seamRoughness, stoneRough, cell.stoneMask)

	return tlmstPixelSample{
		albedo:    finalCol,
		height:    finalH,
		roughness: finalRough,
		cavity:    cavity,
	}
}

// tlmstEvaluateStrata synthesizes natural karst limestone cliff & canyon sedimentary rock beds
// with undulating horizontal bedding fissures, chalky eroded ledges, and recessed shadow seams.
func tlmstEvaluateStrata(u, v float64, opts tlmstOptions, spec tlmstStyleSpec) tlmstPixelSample {
	seed := uint64(opts.Seed)
	beds := tlmstMaxInt(3, opts.Repeat*2)

	// Periodic horizontal undulation for natural sedimentary bedding planes.
	warpFreqX := tlmstMaxInt(2, opts.Repeat)
	warpFreqY := tlmstMaxInt(2, opts.Repeat)
	bedWarpLarge := (tlmstPeriodicFBM(u, v, warpFreqX, warpFreqY, 3, seed^0x9e3779b97f4a7c15) - 0.5) * 0.11
	bedWarpFine := (tlmstPeriodicFBM(u, v, warpFreqX*3, warpFreqY*2, 2, seed^0xc2b2ae3d27d4eb4f) - 0.5) * 0.025
	wv := tlmstWrap01(v + bedWarpLarge + bedWarpFine)

	// Discrete sedimentary beds along warped V.
	yf := wv * float64(beds)
	bedIdx := tlmstMod(int(math.Floor(yf)), beds)
	fy := yf - math.Floor(yf) // 0..1 within current bed

	bedHash := tlmstHash2D(0, bedIdx, seed^0x517cc1b727220a95)
	bh1 := tlmstHashUnit(bedHash ^ 0x1111111111111111)
	bh2 := tlmstHashUnit(bedHash ^ 0x2222222222222222)
	bh3 := tlmstHashUnit(bedHash ^ 0x3333333333333333)
	bh4 := tlmstHashUnit(bedHash ^ 0x4444444444444444)

	// Bedding plane fissure at top/bottom of each stratum.
	seamDist := math.Min(fy, 1.0-fy)
	seamNoise := tlmstPeriodicFBM(u, v, tlmstMaxInt(8, opts.Repeat*4), tlmstMaxInt(4, beds), 3, seed^0x1337beef)
	fissureWidth := 0.055 + 0.055*opts.Wear + (seamNoise-0.5)*0.03
	fissureWidth = tlmstClamp(fissureWidth, 0.02, 0.22)
	bedMask := tlmstSmoothstep(fissureWidth*0.45, fissureWidth*1.45, seamDist)

	// Stepped ledge overhang profile: harder cap near top of bed, chalky undercut near bottom.
	ledgeProfile := tlmstSmoothstep(0.0, 0.28, fy) * (1.0 - 0.28*tlmstSmoothstep(0.75, 1.0, fy))
	isChalkyBed := bh2 > 0.62

	// Multi-scale karst rock grain and horizontal micro-lamination.
	grainX := tlmstMaxInt(8, opts.Repeat*4)
	grainY := tlmstMaxInt(16, beds*4)
	macroRock := tlmstPeriodicFBM(u, v, grainX, tlmstMaxInt(4, beds), 3, seed^0x6a09e667)
	microLamina := tlmstPeriodicFBM(u, v, grainX*2, grainY, 3, seed^0xbb67ae85)
	laminaWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*wv*float64(beds*4)+bh3*6.2831853+(macroRock-0.5)*2.0)

	// Vertical karst stress joints terminating at bedding planes.
	jointCols := tlmstMaxInt(2, opts.Repeat*2)
	jointShift := bh4 * 0.85
	xf := tlmstWrap01(u + (macroRock-0.5)*0.03)
	gx := xf*float64(jointCols) + jointShift
	fx := gx - math.Floor(gx)
	vJointDist := math.Min(fx, 1.0-fx)
	vJointMask := 1.0 - tlmstSmoothstep(0.008, 0.032+0.025*opts.Wear, vJointDist)
	// Only some joints crack deeply.
	jointColIdx := tlmstMod(int(math.Floor(gx)), jointCols)
	jointActive := tlmstSmoothstep(0.42, 0.72, tlmstHashUnit(tlmstHash2D(jointColIdx, bedIdx, seed^0x3c6ef372)))
	vCrack := vJointMask * jointActive * bedMask

	// Bed mineral color: alternating dense ochre-buff limestone and pale chalky marl ledges.
	rockCol := tlmstMixRGB(spec.baseA, spec.baseB, bh1)
	if isChalkyBed {
		rockCol = tlmstMixRGB(rockCol, spec.accent, 0.55)
	}
	rockCol = tlmstScaleRGB(rockCol, 0.86+0.20*macroRock+0.10*(laminaWave-0.5)+0.08*(microLamina-0.5))

	bedElev := 0.54 + (bh3-0.5)*0.18
	if isChalkyBed {
		bedElev -= 0.08
	}
	rockH := bedElev + 0.14*ledgeProfile + (macroRock-0.5)*0.11 + (laminaWave-0.5)*0.035 + (microLamina-0.5)*0.045
	rockRough := spec.baseRoughness + (bh2-0.5)*0.06 + (microLamina-0.5)*0.08
	if isChalkyBed {
		rockRough += 0.09
	}

	// Karst dissolution pockets and rainwater runoff streaks controlled by wear.
	cavity := 1.0 - bedMask
	if opts.Wear > 0.001 {
		pitNoise := tlmstPeriodicFBM(u, v, grainX*2, grainY, 2, seed^0xa54ff53a)
		pitThresh := 0.76 - 0.16*opts.Wear
		if pitNoise > pitThresh {
			pit := tlmstSmoothstep(pitThresh, 0.96, pitNoise)
			rockH -= pit * 0.16
			rockCol = tlmstScaleRGB(rockCol, 1.0-0.26*pit)
			rockRough += pit * 0.10
			cavity = math.Max(cavity, pit*0.75)
		}
		// Vertical mineral wash streaks down cliff face.
		wash := tlmstPeriodicFBM(u, v, tlmstMaxInt(6, opts.Repeat*4), tlmstMaxInt(1, opts.Repeat/2), 3, seed^0x510e527f)
		washMask := tlmstSmoothstep(0.58-0.12*opts.Wear, 0.86, wash) * opts.Wear
		rockCol = tlmstMixRGB(rockCol, tlmstScaleRGB(rockCol, 0.76), washMask*0.55)
		rockRough += washMask * 0.05
	}

	// Apply vertical stress cracks and horizontal recessed shadow seams.
	rockH -= vCrack * 0.24
	rockCol = tlmstMixRGB(rockCol, spec.seamColor, vCrack*0.72)
	rockRough = tlmstLerp(rockRough, spec.seamRoughness, vCrack*0.75)
	cavity = math.Max(cavity, vCrack*0.85)

	seamH := 0.12 + (microLamina-0.5)*0.05
	finalH := tlmstLerp(seamH, rockH, bedMask)
	finalCol := tlmstMixRGB(spec.seamColor, rockCol, bedMask)
	finalRough := tlmstLerp(spec.seamRoughness, rockRough, bedMask)

	return tlmstPixelSample{
		albedo:    finalCol,
		height:    finalH,
		roughness: finalRough,
		cavity:    cavity,
	}
}

// tlmstEvaluateFossil synthesizes a honed warm gray-buff architectural limestone slab studded
// with pale shell/calcite fossil inclusions, subtle calcite veins, micro-pitting, and satin sheen.
func tlmstEvaluateFossil(u, v float64, opts tlmstOptions, spec tlmstStyleSpec) tlmstPixelSample {
	seed := uint64(opts.Seed)
	rep := tlmstMaxInt(1, opts.Repeat)

	// Smooth sedimentary clouding and subtle slab-cut mineral movement.
	cloudFreq := tlmstMaxInt(2, rep)
	wx := (tlmstPeriodicFBM(u, v, cloudFreq, cloudFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5) * 0.14
	wy := (tlmstPeriodicFBM(u, v, cloudFreq, cloudFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5) * 0.14
	wu := tlmstWrap01(u + wx)
	wv := tlmstWrap01(v + wy)

	macroCloud := tlmstPeriodicFBM(wu, wv, tlmstMaxInt(3, rep*2), tlmstMaxInt(2, rep), 4, seed^0x1337beef)
	fineGrain := tlmstPeriodicFBM(u, v, tlmstMaxInt(16, rep*10), tlmstMaxInt(16, rep*10), 3, seed^0x517cc1b7)

	// Warm gray-buff honed matrix.
	stoneCol := tlmstMixRGB(spec.baseB, spec.baseA, macroCloud)
	stoneCol = tlmstScaleRGB(stoneCol, 0.94+0.12*fineGrain)
	stoneH := 0.62 + (macroCloud-0.5)*0.035 + (fineGrain-0.5)*0.022
	// Honed architectural limestone has a satin mineral sheen.
	stoneRough := spec.baseRoughness + (macroCloud-0.5)*0.09 + (fineGrain-0.5)*0.06

	// Subtle wispy pale calcite veins.
	veinField := tlmstPeriodicRidged(wu, wv, tlmstMaxInt(3, rep*2), tlmstMaxInt(3, rep*2), 3, seed^0x6a09e667)
	veinMask := tlmstSmoothstep(0.84, 0.97, veinField) * 0.55
	if veinMask > 0.001 {
		stoneCol = tlmstMixRGB(stoneCol, spec.accent, veinMask*0.72)
		stoneRough = tlmstLerp(stoneRough, 0.34, veinMask*0.65)
		stoneH += veinMask * 0.012
	}

	// Primary shell / brachiopod arc fossil inclusions (periodic Voronoi cells).
	fossilMask := 0.0
	fGrid1 := tlmstMaxInt(4, rep*4)
	_, _, fHash1, fdx1, fdy1 := tlmstPeriodicVoronoi(u, v, fGrid1, fGrid1, 0.80, seed^0xbb67ae85)
	fhSel1 := tlmstHashUnit(fHash1 ^ 0x11111111)
	if fhSel1 > 0.64 {
		angle := tlmstHashUnit(fHash1^0x22222222) * 2.0 * math.Pi
		ca, sa := math.Cos(angle), math.Sin(angle)
		lx := fdx1*ca + fdy1*sa
		ly := -fdx1*sa + fdy1*ca
		radius := 0.16 + 0.13*tlmstHashUnit(fHash1^0x33333333)
		r := math.Hypot(lx, ly*1.25)
		// Curved bivalve shell cross-section arc (crescent segment).
		ring := 1.0 - tlmstSmoothstep(0.018, 0.052, math.Abs(r-radius))
		arcHalf := tlmstSmoothstep(-0.04, 0.08, ly+0.02)
		shellArc := ring * arcHalf
		// Faint inner calcite fill inside shell curvature.
		innerFill := (1.0 - tlmstSmoothstep(radius*0.75, radius*1.05, r)) * arcHalf * 0.25
		fossilMask = math.Max(fossilMask, tlmstClamp(shellArc*0.92+innerFill, 0.0, 1.0))
	}

	// Secondary small crinoid / calcite ring & fleck fossils.
	fGrid2 := tlmstMaxInt(8, rep*8)
	_, _, fHash2, fdx2, fdy2 := tlmstPeriodicVoronoi(u, v, fGrid2, fGrid2, 0.85, seed^0x3c6ef372)
	fhSel2 := tlmstHashUnit(fHash2 ^ 0x44444444)
	if fhSel2 > 0.68 {
		r2 := math.Hypot(fdx2, fdy2)
		rad2 := 0.11 + 0.09*tlmstHashUnit(fHash2^0x55555555)
		if fhSel2 > 0.84 {
			// Crinoid stem cross-section ring.
			crinoid := 1.0 - tlmstSmoothstep(0.02, 0.055, math.Abs(r2-rad2))
			fossilMask = math.Max(fossilMask, crinoid*0.85)
		} else {
			// Small crystalline calcite fleck.
			fleck := 1.0 - tlmstSmoothstep(rad2*0.45, rad2*1.05, r2)
			fossilMask = math.Max(fossilMask, fleck*0.65)
		}
	}

	if fossilMask > 0.001 {
		calciteCol := tlmstMixRGB(spec.accent, tlmstRGB{0.93, 0.91, 0.85}, 0.45)
		stoneCol = tlmstMixRGB(stoneCol, calciteCol, fossilMask*0.78)
		// Crystalline calcite inclusions polish slightly smoother than surrounding matrix.
		stoneRough = tlmstLerp(stoneRough, 0.34, fossilMask*0.68)
		stoneH += fossilMask * 0.018
	}

	// Characteristic micro-pitting / karstic pinholes in honed fossil limestone.
	cavity := 0.0
	pitFreq := tlmstMaxInt(18, rep*12)
	pitF1, _, pitHash, _, _ := tlmstPeriodicVoronoi(u, v, pitFreq, pitFreq, 0.88, seed^0xa54ff53a)
	pitSel := tlmstHashUnit(pitHash ^ 0x66666666)
	pitChance := 0.84 - 0.24*opts.Wear
	if pitSel > pitChance {
		pitRad := 0.09 + 0.14*tlmstHashUnit(pitHash^0x77777777)*(0.5+0.8*opts.Wear)
		pitMask := 1.0 - tlmstSmoothstep(pitRad*0.35, pitRad, pitF1)
		if pitMask > 0.001 {
			stoneH -= pitMask * (0.14 + 0.12*opts.Wear)
			stoneCol = tlmstMixRGB(stoneCol, spec.seamColor, pitMask*0.78)
			stoneRough = tlmstLerp(stoneRough, spec.seamRoughness, pitMask*0.88)
			cavity = math.Max(cavity, pitMask*0.92)
		}
	}

	// Additional wear-driven surface dulling and faint mineral patina.
	if opts.Wear > 0.001 {
		patina := tlmstPeriodicFBM(u, v, tlmstMaxInt(6, rep*4), tlmstMaxInt(6, rep*4), 3, seed^0x510e527f)
		wearMask := tlmstSmoothstep(0.48, 0.84, patina) * opts.Wear
		stoneRough += wearMask * 0.14
		stoneCol = tlmstScaleRGB(stoneCol, 1.0-0.08*wearMask)
	}

	return tlmstPixelSample{
		albedo:    stoneCol,
		height:    stoneH,
		roughness: stoneRough,
		cavity:    cavity,
	}
}

// tlmstSampleAshlarGrid evaluates a strictly periodic running-bond ashlar course grid on [0, 1) x [0, 1).
func tlmstSampleAshlarGrid(u, v float64, rows, cols int, mortar, bevelWidth float64, seed uint64) tlmstAshlarCell {
	yf := v * float64(rows)
	row := tlmstMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tlmstHash2D(0, row, seed^0x6c62272e07bb0142)
	// Classical running-bond half-block stagger with subtle per-row mason variation.
	stagger := 0.5*float64(row&1) + (tlmstHashUnit(rowHash^0x9e3779b9)-0.5)*0.14
	xf := u*float64(cols) + stagger
	col := tlmstMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	dyJoint := math.Min(fy, 1.0-fy)
	aspect := float64(rows) / float64(cols)
	dxJoint := math.Min(fx, 1.0-fx) * aspect

	edgeDist := math.Min(dxJoint, dyJoint)
	cornerDist := math.Hypot(dxJoint, dyJoint)

	halfMortar := mortar * 0.5
	stoneMask := tlmstSmoothstep(halfMortar*0.80, halfMortar*1.20, edgeDist)
	bevel := tlmstSmoothstep(halfMortar*0.75, halfMortar+bevelWidth, edgeDist)

	blockHash := tlmstHash2D(col, row, seed^0x517cc1b727220a95)
	return tlmstAshlarCell{
		stoneMask:  stoneMask,
		bevel:      bevel,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		blockHash:  blockHash,
		localU:     fx,
		localV:     fy,
	}
}

func tlmstApplyTint(base, tint tlmstRGB) tlmstRGB {
	baseLuma := tlmstLuma(base)
	tintLuma := math.Max(0.08, tlmstLuma(tint))
	// Preserve natural limestone luminance structure while shifting hue/chroma to the requested tint.
	scale := baseLuma / tintLuma
	recolored := tlmstRGB{
		r: tint.r * scale,
		g: tint.g * scale,
		b: tint.b * scale,
	}
	return tlmstMixRGB(base, recolored, 0.72)
}

func tlmstComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tlmstMod(y, h)*w+tlmstMod(x, w)]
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
				R: tlmstToByte(nx*0.5 + 0.5),
				G: tlmstToByte(ny*0.5 + 0.5),
				B: tlmstToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tlmstComputeAO(heightBuf, cavityBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tlmstMod(y, h)*w+tlmstMod(x, w)]
	}

	// The horizon rings reach the same fraction of the tile along each axis.
	r1x, r1y := tlmstMaxInt(1, w/128), tlmstMaxInt(1, h/128)
	r2x, r2y := tlmstMaxInt(2, w/48), tlmstMaxInt(2, h/48)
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
					occ += dh1 * 1.15
				}
				dh2 := sample(x+off[0]*r2x, y+off[1]*r2y) - hc
				if dh2 > 0 {
					occ += dh2 * 0.65
				}
			}
			occ /= 8.0
			ao := 1.0 - tlmstClamp(occ*2.6+cavityBuf[idx]*0.34, 0.0, 0.85)
			img.SetGray(x, y, color.Gray{Y: tlmstToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tlmstComputeSeamDiff(img *image.NRGBA) float64 {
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
		sum += tlmstColorDist(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += tlmstColorDist(c0, c1)
		count++
	}
	return sum / float64(count)
}

func tlmstColorDist(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

// tlmstPeriodicNoise returns smooth 2D value noise strictly periodic with integer periods px, py.
func tlmstPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	xf := u * float64(px)
	yf := v * float64(py)
	x0 := tlmstMod(int(math.Floor(xf)), px)
	y0 := tlmstMod(int(math.Floor(yf)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := xf - math.Floor(xf)
	fy := yf - math.Floor(yf)
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := tlmstHashUnit(tlmstHash2D(x0, y0, seed))
	n10 := tlmstHashUnit(tlmstHash2D(x1, y0, seed))
	n01 := tlmstHashUnit(tlmstHash2D(x0, y1, seed))
	n11 := tlmstHashUnit(tlmstHash2D(x1, y1, seed))

	nx0 := tlmstLerp(n00, n10, sx)
	nx1 := tlmstLerp(n01, n11, sx)
	return tlmstLerp(nx0, nx1, sy)
}

func tlmstPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if octaves < 1 {
		octaves = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tlmstPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	return sum / ampSum
}

func tlmstPeriodicRidged(u, v float64, px, py, octaves int, seed uint64) float64 {
	if octaves < 1 {
		octaves = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		n := tlmstPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0xbf58476d1ce4e5b9)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	return sum / ampSum
}

// tlmstPeriodicVoronoi returns F1, F2 distances, nearest cell hash, and local displacement (dx, dy).
func tlmstPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (float64, float64, uint64, float64, float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	xf := u * float64(px)
	yf := v * float64(py)
	ix := int(math.Floor(xf))
	iy := int(math.Floor(yf))
	fx := xf - float64(ix)
	fy := yf - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestHash uint64
	var bestDX, bestDY float64

	for dy := -1; dy <= 1; dy++ {
		cy := tlmstMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tlmstMod(ix+dx, px)
			h := tlmstHash2D(cx, cy, seed)
			jx := 0.5 + (tlmstHashUnit(h^0x12345678)-0.5)*jitter
			jy := 0.5 + (tlmstHashUnit(h^0x87654321)-0.5)*jitter

			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				bestHash = h
				bestDX = -rx
				bestDY = -ry
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestHash, bestDX, bestDY
}

func tlmstHash64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tlmstHash2D(ix, iy int, seed uint64) uint64 {
	ux := uint64(uint32(ix))
	uy := uint64(uint32(iy))
	return tlmstHash64((ux << 32) ^ uy ^ seed)
}

func tlmstHashUnit(h uint64) float64 {
	return float64(tlmstHash64(h)>>11) * (1.0 / float64(uint64(1)<<53))
}

func tlmstWritePNG(path string, img image.Image) error {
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

func tlmstCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlmstCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tlmstMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tlmstWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tlmstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tlmstLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlmstSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlmstClamp((x-edge0)/(edge1-edge0), 0.0, 1.0)
	return t * t * (3.0 - 2.0*t)
}

func tlmstMixRGB(a, b tlmstRGB, t float64) tlmstRGB {
	return tlmstRGB{
		r: tlmstLerp(a.r, b.r, t),
		g: tlmstLerp(a.g, b.g, t),
		b: tlmstLerp(a.b, b.b, t),
	}
}

func tlmstScaleRGB(c tlmstRGB, s float64) tlmstRGB {
	return tlmstRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tlmstClampRGB(c tlmstRGB) tlmstRGB {
	return tlmstRGB{
		r: tlmstClamp(c.r, 0.0, 1.0),
		g: tlmstClamp(c.g, 0.0, 1.0),
		b: tlmstClamp(c.b, 0.0, 1.0),
	}
}

func tlmstLuma(c tlmstRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tlmstToByte(v float64) uint8 {
	return uint8(math.Round(tlmstClamp(v, 0.0, 1.0) * 255.0))
}

func tlmstMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tlmstRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
