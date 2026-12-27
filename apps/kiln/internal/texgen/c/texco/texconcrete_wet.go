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
	"strconv"
	"strings"
)

const (
	twtcnDefaultStyle  = "wet-sidewalk"
	twtcnDefaultSize   = 512
	twtcnMinSize       = 16
	twtcnMaxSize       = 4096
	twtcnDefaultRepeat = 4
	twtcnMinRepeat     = 1
	twtcnMaxRepeat     = 32
	twtcnDefaultWear   = 0.35
	twtcnMinWear       = 0.0
	twtcnMaxWear       = 1.0
	twtcnDefaultSeed   = int64(42)
)

var twtcnValidStyles = []string{"wet-sidewalk", "wet-garage", "wet-rooftop"}

// twtcnVariant is the generator kiln gen tex wetconcrete ran before it was merged into concrete: these values draw what it drew, with the defaults and ranges it had.
var twtcnVariant = clikit.Variant{Command: &clikit.Command{Define: twtcnDefine, Out: clikit.OutMaps}, Values: twtcnValidStyles}

type twtcnRGB struct {
	r, g, b float64
}

type twtcnOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type twtcnReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"mode"`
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
	WetFraction      float64 `json:"wetFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type twtcnResult struct {
	clikit.Result
	twtcnReport
}

type twtcnMaps struct {
	albedo         *image.NRGBA
	normal         *image.NRGBA
	roughness      *image.Gray
	ao             *image.Gray
	height         *image.Gray
	meanLuma       float64
	meanRough      float64
	meanAO         float64
	puddleFraction float64
	wetFraction    float64
	seamDiff       float64
}

type twtcnSlabSample struct {
	slabMask float64 // 0 in expansion/control joint, 1 on slab surface
	bevel    float64 // 0..1 chamfered slab shoulder profile
	edgeDist float64 // distance from nearest slab joint
	slabHash uint64  // deterministic per-slab hash
	localU   float64 // 0..1 local coordinate inside slab
	localV   float64 // 0..1 local coordinate inside slab
	tieHole  float64 // 0..1 formwork tie-cone dimple mask (rooftop)
}

type twtcnPixelEval struct {
	col        twtcnRGB
	height     float64
	roughness  float64
	slabMask   float64
	puddleMask float64
	wetMask    float64
	aoBias     float64
}

func twtcnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "mode", twtcnDefaultStyle, "wet concrete surface `style` ("+strings.Join(twtcnValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, twtcnDefaultSize, twtcnMinSize, twtcnMaxSize)
	fs.IntVar(&repeat, "repeat", twtcnDefaultRepeat, fmt.Sprintf("concrete slab `repeat` count per tile (%d..%d)", twtcnMinRepeat, twtcnMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base concrete `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", twtcnDefaultWear, fmt.Sprintf("puddle coverage, wetness contrast, and surface wear `factor` (%g..%g)", twtcnMinWear, twtcnMaxWear))
	fs.Int64Var(&seed, "seed", twtcnDefaultSeed, "deterministic integer `seed` for slab variation, cracks, and puddles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex concrete takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex concrete requires -o <folder or albedo.png>")
		}

		style, err := twtcnParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := twtcnCheckIntRange("repeat", repeat, twtcnMinRepeat, twtcnMaxRepeat); err != nil {
			return err
		}
		if err := twtcnCheckFloatRange("wear", wear, twtcnMinWear, twtcnMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := twtcnParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := twtcnOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := twtcnGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := twtcnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texconcrete"},
			twtcnReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, puddle=%.4f, wet=%.4f)\n",
				report.Output, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.PuddleFraction, report.WetFraction)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twtcnParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "wet-sidewalk", "wet-garage", "wet-rooftop":
		return s, nil
	default:
		return "", fmt.Errorf("expected one of %s, got %q", strings.Join(twtcnValidStyles, ", "), raw)
	}
}

func twtcnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twtcnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func twtcnParseHexColor(s string) (twtcnRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return twtcnRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return twtcnRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return twtcnRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func twtcnGenerateFiles(opts twtcnOptions) (twtcnReport, error) {
	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return twtcnReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	maps, err := twtcnSynthesize(opts)
	if err != nil {
		return twtcnReport{}, err
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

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
		if err := twtcnWritePNG(f.path, f.img); err != nil {
			return twtcnReport{}, err
		}
	}

	report := twtcnReport{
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
		MeanLuminance:    twtcnRound4(maps.meanLuma),
		MeanRoughness:    twtcnRound4(maps.meanRough),
		MeanAO:           twtcnRound4(maps.meanAO),
		PuddleFraction:   twtcnRound4(maps.puddleFraction),
		WetFraction:      twtcnRound4(maps.wetFraction),
		SeamlessEdgeDiff: twtcnRound4(maps.seamDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func twtcnWritePNG(path string, img image.Image) error {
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

func twtcnSynthesize(opts twtcnOptions) (*twtcnMaps, error) {
	hasTint := false
	var tintCol twtcnRGB
	if opts.Tint != "" {
		c, err := twtcnParseHexColor(opts.Tint)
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
	puddleBuf := make([]float64, total)
	slabMaskBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)

	var (
		sumLuma      float64
		sumRough     float64
		puddlePixels int
		wetPixels    int
	)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			ev := twtcnEvaluatePixel(u, v, opts, hasTint, tintCol)

			idx := y*w + x
			heightBuf[idx] = ev.height
			puddleBuf[idx] = ev.puddleMask
			slabMaskBuf[idx] = ev.slabMask
			aoBiasBuf[idx] = ev.aoBias

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: twtcnToByte(ev.col.r),
				G: twtcnToByte(ev.col.g),
				B: twtcnToByte(ev.col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: twtcnToByte(ev.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: twtcnToByte(ev.height)})

			sumLuma += twtcnLuma(ev.col)
			sumRough += ev.roughness
			if ev.puddleMask >= 0.5 {
				puddlePixels++
			}
			if ev.wetMask >= 0.35 || ev.puddleMask >= 0.5 {
				wetPixels++
			}
		}
	}

	normStrength := 3.4
	switch opts.Style {
	case "wet-garage":
		normStrength = 2.6
	case "wet-rooftop":
		normStrength = 4.0
	}
	normalImg := twtcnComputeNormals(heightBuf, puddleBuf, w, h, normStrength)
	aoImg, meanAO := twtcnComputeAO(heightBuf, slabMaskBuf, puddleBuf, aoBiasBuf, w, h)
	seamDiff := twtcnComputeSeamDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return &twtcnMaps{
		albedo:         albedoImg,
		normal:         normalImg,
		roughness:      roughImg,
		ao:             aoImg,
		height:         heightImg,
		meanLuma:       sumLuma * invTotal,
		meanRough:      sumRough * invTotal,
		meanAO:         meanAO,
		puddleFraction: float64(puddlePixels) * invTotal,
		wetFraction:    float64(wetPixels) * invTotal,
		seamDiff:       seamDiff,
	}, nil
}

func twtcnEvaluatePixel(u, v float64, opts twtcnOptions, hasTint bool, tintCol twtcnRGB) twtcnPixelEval {
	seed := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x7F4A7C159E3779B9
	slabs := opts.Repeat
	if slabs < 1 {
		slabs = 1
	}
	wear := opts.Wear

	// Subtle strictly periodic domain warp for weathered concrete joint edge erosion.
	warpFreq := twtcnMaxInt(4, slabs*2)
	wx := twtcnPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x142857A1) - 0.5
	wy := twtcnPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x285714B2) - 0.5

	warpAmp := 0.0022
	switch opts.Style {
	case "wet-garage":
		warpAmp = 0.0010
	case "wet-rooftop":
		warpAmp = 0.0038
	}
	warpAmp *= (0.75 + 0.65*wear)
	wu := twtcnWrap01(u + wx*warpAmp)
	wv := twtcnWrap01(v + wy*warpAmp)

	// Multi-scale strictly periodic noise fields for aggregate, mottling, and micro-pores.
	coarseFreq := twtcnMaxInt(4, slabs*2)
	fineFreq := twtcnMaxInt(16, slabs*8)
	microFreq := twtcnMaxInt(32, slabs*16)

	macroNoise := twtcnPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x3011C01)
	detailNoise := twtcnPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x4022D02)
	microNoise := twtcnPeriodicValue(u, v, microFreq, microFreq, seed^0x5033E03)

	var slab twtcnSlabSample
	switch opts.Style {
	case "wet-garage":
		slab = twtcnSampleGarageSlabs(wu, wv, slabs, wear, seed)
	case "wet-rooftop":
		slab = twtcnSampleRooftopPanels(wu, wv, slabs, wear, seed)
	default:
		slab = twtcnSampleSidewalkSlabs(wu, wv, slabs, wear, seed)
	}

	h1 := twtcnHashUnit(slab.slabHash ^ 0x1111111111111111)
	h2 := twtcnHashUnit(slab.slabHash ^ 0x2222222222222222)
	h3 := twtcnHashUnit(slab.slabHash ^ 0x3333333333333333)
	h4 := twtcnHashUnit(slab.slabHash ^ 0x4444444444444444)

	slabOffset := (h3 - 0.5) * 0.045
	slabTilt := (h4-0.5)*0.025*(slab.localU-0.5) + (h2-0.5)*0.025*(slab.localV-0.5)

	switch opts.Style {
	case "wet-garage":
		return twtcnEvalGarage(u, v, slab, opts, hasTint, tintCol, seed, slabs, h1, h2, slabOffset, slabTilt, macroNoise, detailNoise, microNoise)
	case "wet-rooftop":
		return twtcnEvalRooftop(u, v, slab, opts, hasTint, tintCol, seed, slabs, h1, h2, slabOffset, slabTilt, macroNoise, detailNoise, microNoise)
	default:
		return twtcnEvalSidewalk(u, v, slab, opts, hasTint, tintCol, seed, slabs, h1, h2, slabOffset, slabTilt, macroNoise, detailNoise, microNoise)
	}
}

func twtcnEvalSidewalk(
	u, v float64,
	slab twtcnSlabSample,
	opts twtcnOptions,
	hasTint bool,
	tintCol twtcnRGB,
	seed uint64,
	slabs int,
	h1, h2, slabOffset, slabTilt, macroNoise, detailNoise, microNoise float64,
) twtcnPixelEval {
	wear := opts.Wear

	// Rain-soaked sidewalk concrete palette: cool light-medium cement gray with warm aggregate undertones.
	baseA := twtcnRGB{0.52, 0.53, 0.54}
	baseB := twtcnRGB{0.41, 0.42, 0.44}
	warmVar := twtcnRGB{0.50, 0.48, 0.45}
	if hasTint {
		baseA = twtcnMixRGB(baseA, twtcnScaleRGB(tintCol, 0.92), 0.72)
		baseB = twtcnMixRGB(baseB, twtcnScaleRGB(tintCol, 0.70), 0.72)
		warmVar = twtcnMixRGB(warmVar, twtcnScaleRGB(tintCol, 0.85), 0.60)
	}

	concCol := twtcnMixRGB(baseA, baseB, h1)
	if h2 > 0.55 {
		concCol = twtcnMixRGB(concCol, warmVar, ((h2-0.55)/0.45)*0.42)
	}

	// Fine broom-finished brush striations running horizontally across sidewalk slabs.
	broomFreqY := twtcnMaxInt(48, slabs*24)
	broomFreqX := twtcnMaxInt(6, slabs*3)
	broom := twtcnPeriodicValue(u, v, broomFreqX, broomFreqY, seed^0xA101)
	broomStripe := (broom - 0.5) * 0.035

	// Exposed sand/quartz aggregate micro-speckle.
	aggFreq := twtcnMaxInt(40, slabs*20)
	aggNoise := twtcnPeriodicValue(u, v, aggFreq, aggFreq, seed^0xA202)
	lightSpeck := twtcnSmoothstep(0.78, 0.96, aggNoise)
	darkPore := 1.0 - twtcnSmoothstep(0.04, 0.20, aggNoise)

	concCol = twtcnScaleRGB(concCol, 0.90+0.18*macroNoise+(detailNoise-0.5)*0.08+broomStripe)
	concCol = twtcnMixRGB(concCol, twtcnRGB{0.68, 0.69, 0.70}, lightSpeck*0.18)
	concCol = twtcnScaleRGB(concCol, 1.0-darkPore*0.16)

	// Hairline shrinkage cracks via periodic Voronoi edge distance.
	crackFreq := twtcnMaxInt(2, slabs)
	cf1, cf2, _, _, _ := twtcnPeriodicVoronoi(u, v, crackFreq, crackFreq, 0.82, seed^0xA303)
	crackEdge := cf2 - cf1
	crackMaskNoise := twtcnPeriodicFBM(u, v, twtcnMaxInt(3, slabs), twtcnMaxInt(3, slabs), 2, seed^0xA404)
	crackMask := (1.0 - twtcnSmoothstep(0.0, 0.012+0.008*wear, crackEdge)) *
		twtcnSmoothstep(0.56-0.20*wear, 0.78, crackMaskNoise) * slab.slabMask

	// Edge spalling along expansion joints controlled by wear.
	nearJoint := 1.0 - twtcnSmoothstep(0.0, 0.06, slab.edgeDist)
	spall := nearJoint * twtcnSmoothstep(0.60-0.18*wear, 0.86, detailNoise) * wear

	// Macro shallow basin topography (strictly periodic) for natural rain puddles.
	basinFreq := twtcnMaxInt(2, (slabs+1)/2)
	basin := twtcnPeriodicFBM(u, v, basinFreq, basinFreq, 3, seed^0xA505)
	basinOffset := (basin - 0.50) * (0.36 + 0.16*wear)

	// Slab heightfield: recessed expansion joints + broom-finished concrete + hairline cracks.
	jointH := 0.24 + (detailNoise-0.5)*0.03
	slabH := 0.64 + slabOffset + slabTilt + (macroNoise-0.5)*0.045 + (detailNoise-0.5)*0.024 + (microNoise-0.5)*0.012 + broomStripe*0.35 - spall*0.10 - crackMask*0.09
	terrainH := twtcnLerp(jointH, slabH, slab.bevel) + basinOffset
	terrainH = twtcnClamp(terrainH, 0.04, 0.96)

	// Water level rises with wear so higher wear creates larger mirror-smooth puddles.
	waterLevel := 0.42 + 0.17*wear
	depth := waterLevel - terrainH // > 0 inside puddle

	meniscusW := 0.013
	puddleMask := twtcnSmoothstep(-meniscusW*0.25, meniscusW*0.75, depth)
	// Capillary moisture halo creeping into porous concrete around puddle shorelines and joints.
	haloDist := 0.085 + 0.075*wear
	wetHalo := twtcnSmoothstep(haloDist, 0.0, math.Max(0, -depth)) * (1.0 - puddleMask)
	// General rain-dappled dampness across the sidewalk.
	rainDamp := twtcnPeriodicFBM(u, v, twtcnMaxInt(3, slabs), twtcnMaxInt(3, slabs), 3, seed^0xA606)
	dampFilm := twtcnClamp((rainDamp-0.38+0.30*wear)*1.4, 0.0, 1.0) * (0.35 + 0.45*wear)
	wetMask := twtcnClamp(math.Max(wetHalo, dampFilm*0.65), 0.0, 1.0)

	// Dark damp grit inside expansion joints.
	jointCol := twtcnRGB{0.17, 0.175, 0.18}
	jointCol = twtcnScaleRGB(jointCol, 0.84+0.28*detailNoise)

	baseCol := twtcnMixRGB(jointCol, concCol, slab.slabMask)
	// Darken hairline cracks.
	baseCol = twtcnScaleRGB(baseCol, 1.0-crackMask*0.42)

	// Porous concrete darkens noticeably when wet and drops roughness sharply.
	drySlabRough := twtcnClamp(0.74-0.10*wear+(detailNoise-0.5)*0.09+(microNoise-0.5)*0.05+spall*0.10, 0.48, 0.90)
	dryJointRough := twtcnClamp(0.80+(microNoise-0.5)*0.06, 0.62, 0.94)
	baseRough := twtcnLerp(dryJointRough, drySlabRough, slab.slabMask)

	// Wet darkening + damp sheen from capillary halo & rain film.
	baseCol = twtcnScaleRGB(baseCol, 1.0-0.38*wetHalo-0.18*dampFilm*(1.0-wetHalo))
	baseRough = twtcnLerp(baseRough, 0.16+0.06*detailNoise, wetHalo*0.86)
	baseRough = twtcnLerp(baseRough, 0.34+0.08*detailNoise, dampFilm*0.65*(1.0-wetHalo))

	// Inside puddles: light absorption darkens submerged concrete and adds subtle overcast sky tint.
	depthNorm := twtcnClamp(depth/0.20, 0.0, 1.0)
	submergedCol := twtcnScaleRGB(baseCol, 0.56-0.18*depthNorm)
	skyTint := twtcnRGB{0.10, 0.12, 0.15}
	puddleCol := twtcnMixRGB(submergedCol, skyTint, 0.22+0.36*depthNorm)

	finalCol := twtcnMixRGB(baseCol, puddleCol, puddleMask)
	puddleRough := 0.022 + 0.016*(1.0-depthNorm)
	finalRough := twtcnLerp(baseRough, puddleRough, puddleMask)

	// Heightfield clamps flat at waterLevel inside puddles with a subtle shoreline meniscus lip.
	meniscusLip := math.Exp(-math.Pow(depth/0.009, 2.0)) * 0.006 * slab.slabMask
	finalH := terrainH
	if depth > 0 {
		finalH = waterLevel
	} else {
		finalH = terrainH + meniscusLip
	}

	aoBias := (1.0-slab.slabMask)*0.42*(1.0-puddleMask*0.75) + crackMask*0.24 + spall*0.14

	return twtcnPixelEval{
		col:        twtcnClampRGB(finalCol),
		height:     twtcnClamp(finalH, 0.0, 1.0),
		roughness:  twtcnClamp(finalRough, 0.02, 0.96),
		slabMask:   slab.slabMask,
		puddleMask: puddleMask,
		wetMask:    twtcnClamp(math.Max(wetMask, puddleMask), 0.0, 1.0),
		aoBias:     twtcnClamp(aoBias, 0.0, 0.85),
	}
}

func twtcnEvalGarage(
	u, v float64,
	slab twtcnSlabSample,
	opts twtcnOptions,
	hasTint bool,
	tintCol twtcnRGB,
	seed uint64,
	slabs int,
	h1, h2, slabOffset, slabTilt, macroNoise, detailNoise, microNoise float64,
) twtcnPixelEval {
	wear := opts.Wear

	// Industrial power-troweled underground parking concrete: cool slate-gray with subtle cement sheen.
	baseA := twtcnRGB{0.39, 0.40, 0.42}
	baseB := twtcnRGB{0.30, 0.31, 0.33}
	trowelTint := twtcnRGB{0.35, 0.36, 0.37}
	if hasTint {
		baseA = twtcnMixRGB(baseA, twtcnScaleRGB(tintCol, 0.78), 0.70)
		baseB = twtcnMixRGB(baseB, twtcnScaleRGB(tintCol, 0.56), 0.70)
		trowelTint = twtcnMixRGB(trowelTint, twtcnScaleRGB(tintCol, 0.68), 0.55)
	}

	concCol := twtcnMixRGB(baseA, baseB, h1)
	// Circular power-trowel swirl marks (periodic via sinusoidal phase of periodic noise).
	swirlFreq := twtcnMaxInt(6, slabs*3)
	swirlN := twtcnPeriodicFBM(u, v, swirlFreq, swirlFreq, 2, seed^0xB101)
	swirlBand := 0.5 + 0.5*math.Sin((swirlN*6.0+u*float64(slabs)*2.0)*math.Pi)
	concCol = twtcnMixRGB(concCol, trowelTint, swirlBand*0.22)
	concCol = twtcnScaleRGB(concCol, 0.90+0.18*macroNoise+(detailNoise-0.5)*0.06)

	// Paired longitudinal wet tire tracks (strictly periodic in U and V).
	meander := (twtcnPeriodicFBM(u, v, 1, 2, 2, seed^0xB202) - 0.5) * 0.045
	tu := twtcnWrap01(u + meander)
	// Two wheel lanes centered around u=0.28 and u=0.72.
	dLeft := math.Min(math.Abs(tu-0.28), 1.0-math.Abs(tu-0.28))
	dRight := math.Min(math.Abs(tu-0.72), 1.0-math.Abs(tu-0.72))
	trackDist := math.Min(dLeft, dRight)
	trackWidth := 0.075 + 0.025*wear
	tireBand := 1.0 - twtcnSmoothstep(trackWidth*0.45, trackWidth, trackDist)

	// Fine longitudinal tire tread micro-grooves inside the wheel path.
	treadFreqU := twtcnMaxInt(32, slabs*12)
	treadFreqV := twtcnMaxInt(12, slabs*4)
	treadN := twtcnPeriodicValue(tu, v, treadFreqU, treadFreqV, seed^0xB303)
	treadStreak := twtcnPeriodicFBM(tu, v, twtcnMaxInt(8, slabs*4), 2, 2, seed^0xB404)
	tireMask := tireBand * (0.45 + 0.55*treadStreak) * (0.55 + 0.45*wear)

	// Subtle dark oil drip stains along center lane between wheel tracks.
	oilFreq := twtcnMaxInt(3, slabs)
	oilN := twtcnPeriodicFBM(u, v, oilFreq, oilFreq, 3, seed^0xB505)
	centerLane := 1.0 - twtcnSmoothstep(0.06, 0.18, math.Abs(tu-0.50))
	oilMask := centerLane * twtcnSmoothstep(0.62-0.16*wear, 0.84, oilN) * (0.4 + 0.6*wear)

	// Saw-cut control joints (crisp, narrow) + shallow wheel-rut depressions.
	basinFreq := twtcnMaxInt(2, (slabs+1)/2)
	basin := twtcnPeriodicFBM(u, v, basinFreq, basinFreq, 3, seed^0xB606)
	basinOffset := (basin-0.50)*(0.38+0.16*wear) - tireBand*0.10*(0.6+0.4*wear)

	jointH := 0.28 + (detailNoise-0.5)*0.02
	slabH := 0.62 + slabOffset*0.6 + slabTilt*0.5 + (macroNoise-0.5)*0.028 + (detailNoise-0.5)*0.014 + (treadN-0.5)*0.010*tireMask
	terrainH := twtcnLerp(jointH, slabH, slab.bevel) + basinOffset
	terrainH = twtcnClamp(terrainH, 0.04, 0.96)

	waterLevel := 0.46 + 0.16*wear
	depth := waterLevel - terrainH

	meniscusW := 0.012
	puddleMask := twtcnSmoothstep(-meniscusW*0.25, meniscusW*0.75, depth)
	wetHalo := twtcnSmoothstep(0.09+0.06*wear, 0.0, math.Max(0, -depth)) * (1.0 - puddleMask)
	// Tire spray leaves slick wet streaks even outside standing puddles.
	wetMask := twtcnClamp(math.Max(wetHalo, tireMask*0.85), 0.0, 1.0)

	jointCol := twtcnRGB{0.12, 0.125, 0.135}
	baseCol := twtcnMixRGB(jointCol, concCol, slab.slabMask)

	// Rubber & wet grime deposition in tire tracks.
	rubberCol := twtcnRGB{0.14, 0.145, 0.155}
	baseCol = twtcnMixRGB(baseCol, rubberCol, tireMask*0.62)

	// Subtle oily dark rainbow-tinted grime patch in center lane.
	oilCol := twtcnRGB{0.11, 0.12, 0.14}
	baseCol = twtcnMixRGB(baseCol, oilCol, oilMask*0.55)

	// Power-troweled concrete is smoother than broom-finished sidewalk.
	trowelRough := twtcnClamp(0.42-0.08*swirlBand+(detailNoise-0.5)*0.07+(microNoise-0.5)*0.03, 0.24, 0.56)
	jointRough := twtcnClamp(0.68+(microNoise-0.5)*0.06, 0.50, 0.82)
	baseRough := twtcnLerp(jointRough, trowelRough, slab.slabMask)

	// Wet tire tracks and capillary halo are noticeably slick and darkened.
	baseCol = twtcnScaleRGB(baseCol, 1.0-0.30*wetHalo-0.14*tireMask)
	baseRough = twtcnLerp(baseRough, 0.11+0.05*treadN, tireMask*0.72)
	baseRough = twtcnLerp(baseRough, 0.13+0.04*detailNoise, wetHalo*0.85)
	baseRough = twtcnLerp(baseRough, 0.14, oilMask*0.65)

	depthNorm := twtcnClamp(depth/0.18, 0.0, 1.0)
	submergedCol := twtcnScaleRGB(baseCol, 0.54-0.18*depthNorm)
	waterTint := twtcnRGB{0.08, 0.10, 0.12}
	puddleCol := twtcnMixRGB(submergedCol, waterTint, 0.24+0.36*depthNorm)

	finalCol := twtcnMixRGB(baseCol, puddleCol, puddleMask)
	puddleRough := 0.020 + 0.016*(1.0-depthNorm)
	finalRough := twtcnLerp(baseRough, puddleRough, puddleMask)

	meniscusLip := math.Exp(-math.Pow(depth/0.008, 2.0)) * 0.005 * slab.slabMask
	finalH := terrainH
	if depth > 0 {
		finalH = waterLevel
	} else {
		finalH = terrainH + meniscusLip
	}

	aoBias := (1.0-slab.slabMask)*0.36*(1.0-puddleMask*0.75) + tireMask*0.08

	return twtcnPixelEval{
		col:        twtcnClampRGB(finalCol),
		height:     twtcnClamp(finalH, 0.0, 1.0),
		roughness:  twtcnClamp(finalRough, 0.02, 0.96),
		slabMask:   slab.slabMask,
		puddleMask: puddleMask,
		wetMask:    twtcnClamp(math.Max(wetMask, puddleMask), 0.0, 1.0),
		aoBias:     twtcnClamp(aoBias, 0.0, 0.85),
	}
}

func twtcnEvalRooftop(
	u, v float64,
	slab twtcnSlabSample,
	opts twtcnOptions,
	hasTint bool,
	tintCol twtcnRGB,
	seed uint64,
	slabs int,
	h1, h2, slabOffset, slabTilt, macroNoise, detailNoise, microNoise float64,
) twtcnPixelEval {
	wear := opts.Wear

	// Storm-drenched brutalist rooftop concrete: dark weathered architectural charcoal-gray.
	baseA := twtcnRGB{0.34, 0.35, 0.36}
	baseB := twtcnRGB{0.23, 0.24, 0.26}
	siltAccent := twtcnRGB{0.26, 0.27, 0.24}
	if hasTint {
		baseA = twtcnMixRGB(baseA, twtcnScaleRGB(tintCol, 0.72), 0.70)
		baseB = twtcnMixRGB(baseB, twtcnScaleRGB(tintCol, 0.48), 0.70)
		siltAccent = twtcnMixRGB(siltAccent, twtcnScaleRGB(tintCol, 0.58), 0.55)
	}

	concCol := twtcnMixRGB(baseA, baseB, h1)
	if h2 > 0.52 {
		concCol = twtcnMixRGB(concCol, siltAccent, ((h2-0.52)/0.48)*0.45)
	}

	// Coarse weathered pitting / exposed aggregate cavities on brutalist concrete.
	pitFreq := twtcnMaxInt(24, slabs*12)
	pitN := twtcnPeriodicValue(u, v, pitFreq, pitFreq, seed^0xC101)
	pitMask := (1.0 - twtcnSmoothstep(0.06, 0.22+0.08*wear, pitN)) * (0.45 + 0.55*wear)

	// Storm drainage silt & dark weathering streaks flowing across panels.
	streakN := twtcnPeriodicFBM(u, v, twtcnMaxInt(4, slabs*2), twtcnMaxInt(2, slabs), 3, seed^0xC202)
	streakMask := twtcnSmoothstep(0.50-0.14*wear, 0.80, streakN) * (0.35 + 0.65*wear)

	concCol = twtcnScaleRGB(concCol, 0.86+0.24*macroNoise+(detailNoise-0.5)*0.10-pitMask*0.18)
	concCol = twtcnMixRGB(concCol, twtcnRGB{0.15, 0.16, 0.14}, streakMask*0.36)

	// Broad rooftop standing water basins (lower frequency so pools feel expansive).
	basinFreq := twtcnMaxInt(2, slabs/2)
	basin := twtcnPeriodicFBM(u, v, basinFreq, basinFreq, 3, seed^0xC303)
	basinOffset := (basin - 0.50) * (0.44 + 0.16*wear)

	// Formwork seams, recessed tie-cone dimples, and weathered rough concrete deck.
	jointH := 0.20 + (detailNoise-0.5)*0.035
	slabH := 0.64 + slabOffset + slabTilt + (macroNoise-0.5)*0.055 + (detailNoise-0.5)*0.032 + (microNoise-0.5)*0.015 - pitMask*0.09 - slab.tieHole*0.16
	terrainH := twtcnLerp(jointH, slabH, slab.bevel) + basinOffset
	terrainH = twtcnClamp(terrainH, 0.04, 0.96)

	// Storm-drenched rooftop holds larger standing water pools.
	waterLevel := 0.45 + 0.17*wear
	depth := waterLevel - terrainH

	meniscusW := 0.014
	puddleMask := twtcnSmoothstep(-meniscusW*0.25, meniscusW*0.75, depth)
	wetHalo := twtcnSmoothstep(0.11+0.07*wear, 0.0, math.Max(0, -depth)) * (1.0 - puddleMask)
	// Storm rain keeps even elevated brutalist concrete thoroughly damp.
	stormDamp := twtcnClamp(0.42+0.35*wear+(macroNoise-0.5)*0.24, 0.20, 0.92)
	wetMask := twtcnClamp(math.Max(wetHalo, stormDamp*0.80), 0.0, 1.0)

	jointCol := twtcnRGB{0.11, 0.115, 0.12}
	jointCol = twtcnScaleRGB(jointCol, 0.85+0.25*detailNoise)
	baseCol := twtcnMixRGB(jointCol, concCol, slab.slabMask)
	// Darken recessed formwork tie-cone holes.
	baseCol = twtcnScaleRGB(baseCol, 1.0-slab.tieHole*0.38)

	// High roughness on pitted weathered brutalist concrete vs slick storm film & mirror pools.
	drySlabRough := twtcnClamp(0.80+(detailNoise-0.5)*0.09+pitMask*0.10-0.08*wear, 0.54, 0.94)
	dryJointRough := twtcnClamp(0.84+(microNoise-0.5)*0.06, 0.66, 0.95)
	baseRough := twtcnLerp(dryJointRough, drySlabRough, slab.slabMask)

	baseCol = twtcnScaleRGB(baseCol, 1.0-0.36*wetHalo-0.20*stormDamp*(1.0-wetHalo))
	baseRough = twtcnLerp(baseRough, 0.18+0.06*detailNoise, wetHalo*0.88)
	baseRough = twtcnLerp(baseRough, 0.36+0.10*detailNoise, stormDamp*0.70*(1.0-wetHalo))

	// Silt ring along puddle shoreline.
	shoreSilt := math.Exp(-math.Pow(depth/0.025, 2.0)) * (0.25 + 0.45*wear)
	baseCol = twtcnMixRGB(baseCol, twtcnRGB{0.16, 0.17, 0.14}, shoreSilt*0.45)

	depthNorm := twtcnClamp(depth/0.22, 0.0, 1.0)
	submergedCol := twtcnScaleRGB(baseCol, 0.50-0.18*depthNorm)
	stormSkyTint := twtcnRGB{0.09, 0.11, 0.14}
	puddleCol := twtcnMixRGB(submergedCol, stormSkyTint, 0.28+0.38*depthNorm)

	finalCol := twtcnMixRGB(baseCol, puddleCol, puddleMask)
	puddleRough := 0.018 + 0.016*(1.0-depthNorm)
	finalRough := twtcnLerp(baseRough, puddleRough, puddleMask)

	meniscusLip := math.Exp(-math.Pow(depth/0.010, 2.0)) * 0.006 * slab.slabMask
	finalH := terrainH
	if depth > 0 {
		finalH = waterLevel
	} else {
		finalH = terrainH + meniscusLip
	}

	aoBias := (1.0-slab.slabMask)*0.48*(1.0-puddleMask*0.75) + slab.tieHole*0.36 + pitMask*0.16

	return twtcnPixelEval{
		col:        twtcnClampRGB(finalCol),
		height:     twtcnClamp(finalH, 0.0, 1.0),
		roughness:  twtcnClamp(finalRough, 0.02, 0.96),
		slabMask:   slab.slabMask,
		puddleMask: puddleMask,
		wetMask:    twtcnClamp(math.Max(wetMask, puddleMask), 0.0, 1.0),
		aoBias:     twtcnClamp(aoBias, 0.0, 0.85),
	}
}

// twtcnSampleSidewalkSlabs evaluates a strictly periodic grid of concrete sidewalk slabs with expansion joints.
func twtcnSampleSidewalkSlabs(u, v float64, slabs int, wear float64, seed uint64) twtcnSlabSample {
	xf := twtcnWrap01(u) * float64(slabs)
	yf := twtcnWrap01(v) * float64(slabs)
	col := twtcnMod(int(math.Floor(xf)), slabs)
	row := twtcnMod(int(math.Floor(yf)), slabs)
	fx := xf - math.Floor(xf)
	fy := yf - math.Floor(yf)

	dx := math.Min(fx, 1.0-fx)
	dy := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(dx, dy)

	jointHalf := 0.016 + 0.008*wear
	slabMask := twtcnSmoothstep(jointHalf*0.70, jointHalf*1.30, edgeDist)
	bevel := twtcnSmoothstep(jointHalf*0.65, jointHalf+0.032+0.010*wear, edgeDist)

	return twtcnSlabSample{
		slabMask: slabMask,
		bevel:    bevel,
		edgeDist: edgeDist,
		slabHash: twtcnHash2D(col, row, seed^0x517CC1B727220A95),
		localU:   fx,
		localV:   fy,
	}
}

// twtcnSampleGarageSlabs evaluates large troweled parking-deck concrete bays with crisp saw-cut control joints.
func twtcnSampleGarageSlabs(u, v float64, slabs int, wear float64, seed uint64) twtcnSlabSample {
	cols := twtcnMaxInt(1, (slabs+1)/2)
	rows := slabs
	xf := twtcnWrap01(u) * float64(cols)
	yf := twtcnWrap01(v) * float64(rows)
	col := twtcnMod(int(math.Floor(xf)), cols)
	row := twtcnMod(int(math.Floor(yf)), rows)
	fx := xf - math.Floor(xf)
	fy := yf - math.Floor(yf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(dx, dy)

	// Narrow saw-cut expansion joints.
	jointHalf := 0.010 + 0.004*wear
	slabMask := twtcnSmoothstep(jointHalf*0.65, jointHalf*1.25, edgeDist)
	bevel := twtcnSmoothstep(jointHalf*0.60, jointHalf+0.018, edgeDist)

	return twtcnSlabSample{
		slabMask: slabMask,
		bevel:    bevel,
		edgeDist: edgeDist,
		slabHash: twtcnHash2D(col, row, seed^0x628DD2C838331BA6),
		localU:   fx,
		localV:   fy,
	}
}

// twtcnSampleRooftopPanels evaluates brutalist poured concrete deck panels with recessed formwork tie-cone dimples.
func twtcnSampleRooftopPanels(u, v float64, slabs int, wear float64, seed uint64) twtcnSlabSample {
	rows := slabs
	cols := twtcnMaxInt(1, (slabs+1)/2)
	yf := twtcnWrap01(v) * float64(rows)
	row := twtcnMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	stagger := 0.5 * float64(row&1)
	xf := twtcnWrap01(u)*float64(cols) + stagger
	col := twtcnMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(dx, dy)

	jointHalf := 0.018 + 0.008*wear
	slabMask := twtcnSmoothstep(jointHalf*0.70, jointHalf*1.30, edgeDist)
	bevel := twtcnSmoothstep(jointHalf*0.65, jointHalf+0.028, edgeDist)

	// Symmetrical pair of recessed formwork tie-cone dimples inside each panel.
	tieD1 := math.Hypot((fx-0.25)*aspect, fy-0.50)
	tieD2 := math.Hypot((fx-0.75)*aspect, fy-0.50)
	tieD := math.Min(tieD1, tieD2)
	tieHole := (1.0 - twtcnSmoothstep(0.028, 0.052, tieD)) * slabMask

	return twtcnSlabSample{
		slabMask: slabMask,
		bevel:    bevel,
		edgeDist: edgeDist,
		slabHash: twtcnHash2D(col, row, seed^0x739EE3D949442CB7),
		localU:   fx,
		localV:   fy,
		tieHole:  tieHole,
	}
}

func twtcnComputeNormals(heightBuf, puddleBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[twtcnMod(y, h)*w+twtcnMod(x, w)]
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

			nx := -gx * scaleX
			ny := gy * scaleY // OpenGL +Y up convention
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Flatten normal to level (0, 0, 1) cleanly inside standing water pools.
			pm := puddleBuf[y*w+x]
			if pm > 0.001 {
				flat := twtcnSmoothstep(0.35, 0.85, pm)
				nx = twtcnLerp(nx, 0.0, flat)
				ny = twtcnLerp(ny, 0.0, flat)
				nz = twtcnLerp(nz, 1.0, flat)
				invLen2 := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen2
				ny *= invLen2
				nz *= invLen2
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: twtcnToByte(nx*0.5 + 0.5),
				G: twtcnToByte(ny*0.5 + 0.5),
				B: twtcnToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func twtcnComputeAO(heightBuf, slabMaskBuf, puddleBuf, aoBiasBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[twtcnMod(y, h)*w+twtcnMod(x, w)]
	}

	r1 := twtcnMaxInt(1, min(w, h)/128)
	r2 := twtcnMaxInt(2, min(w, h)/48)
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

			crevice := (1.0 - slabMaskBuf[idx]) * 0.16 * (1.0 - puddleBuf[idx]*0.75)
			aoVal := twtcnClamp(1.0-occ*2.4-aoBiasBuf[idx]*0.30-crevice, 0.16, 1.0)
			// Standing mirror water surface is open to the sky hemisphere.
			if pm := puddleBuf[idx]; pm > 0.001 {
				aoVal = twtcnLerp(aoVal, twtcnClamp(aoVal+0.12, 0.74, 1.0), pm)
			}

			sumAO += aoVal
			img.SetGray(x, y, color.Gray{Y: twtcnToByte(aoVal)})
		}
	}
	return img, sumAO / float64(w*h)
}

func twtcnComputeSeamDiff(img *image.NRGBA) float64 {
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

func twtcnPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, bestDX, bestDY float64) {
	ux := twtcnWrap01(u) * float64(px)
	vy := twtcnWrap01(v) * float64(py)
	ix := int(math.Floor(ux))
	iy := int(math.Floor(vy))
	fx := ux - float64(ix)
	fy := vy - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		cy := twtcnMod(iy+oy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := twtcnMod(ix+ox, px)
			h := twtcnHash2D(cx, cy, seed)
			jx := 0.5 + (twtcnHashUnit(h^0xA5A5A5A5)-0.5)*jitter
			jy := 0.5 + (twtcnHashUnit(h^0x5A5A5A5A)-0.5)*jitter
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

func twtcnPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * twtcnPeriodicValue(u, v, fx, fy, seed+uint64(i)*0x9E3779B97F4A7C15)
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

func twtcnPeriodicValue(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := twtcnWrap01(u) * float64(px)
	y := twtcnWrap01(v) * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := twtcnFade(x - float64(x0))
	ty := twtcnFade(y - float64(y0))

	ix0 := twtcnMod(x0, px)
	ix1 := twtcnMod(x0+1, px)
	iy0 := twtcnMod(y0, py)
	iy1 := twtcnMod(y0+1, py)

	v00 := twtcnHashUnit(twtcnHash2D(ix0, iy0, seed))
	v10 := twtcnHashUnit(twtcnHash2D(ix1, iy0, seed))
	v01 := twtcnHashUnit(twtcnHash2D(ix0, iy1, seed))
	v11 := twtcnHashUnit(twtcnHash2D(ix1, iy1, seed))

	return twtcnLerp(twtcnLerp(v00, v10, tx), twtcnLerp(v01, v11, tx), ty)
}

func twtcnHash2D(x, y int, seed uint64) uint64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9 ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func twtcnHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func twtcnFade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func twtcnWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1
	}
	return x
}

func twtcnMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twtcnMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func twtcnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func twtcnLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twtcnSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := twtcnClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func twtcnMixRGB(a, b twtcnRGB, t float64) twtcnRGB {
	return twtcnRGB{
		r: twtcnLerp(a.r, b.r, t),
		g: twtcnLerp(a.g, b.g, t),
		b: twtcnLerp(a.b, b.b, t),
	}
}

func twtcnScaleRGB(c twtcnRGB, s float64) twtcnRGB {
	return twtcnRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func twtcnClampRGB(c twtcnRGB) twtcnRGB {
	return twtcnRGB{
		r: twtcnClamp(c.r, 0, 1),
		g: twtcnClamp(c.g, 0, 1),
		b: twtcnClamp(c.b, 0, 1),
	}
}

func twtcnLuma(c twtcnRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func twtcnToByte(v float64) uint8 {
	v = twtcnClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func twtcnRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
