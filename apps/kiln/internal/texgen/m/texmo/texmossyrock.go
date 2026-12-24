package texmo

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

var TexmossyrockCommand = &clikit.Command{
	Name:    "texmossyrock",
	Summary: "Synthesize seamless procedural mossy woodland boulders, wet creek river stones, and overgrown ruin cliff rock PBR textures",
	Define:  tmsrkDefine,
}

const (
	tmsrkDefaultStyle  = "forest"
	tmsrkDefaultSize   = 512
	tmsrkMinSize       = 16
	tmsrkMaxSize       = 2048
	tmsrkDefaultRepeat = 4
	tmsrkMinRepeat     = 1
	tmsrkMaxRepeat     = 16
	tmsrkDefaultWear   = 0.35
	tmsrkDefaultSeed   = int64(42)
)

var tmsrkValidStyles = []string{"forest", "creek", "ruin"}

type tmsrkRGB struct {
	r, g, b float64
}

type tmsrkStyleSpec struct {
	name           string
	rockA          tmsrkRGB
	rockB          tmsrkRGB
	rockAccent     tmsrkRGB
	creviceColor   tmsrkRGB
	mossDeep       tmsrkRGB
	mossMid        tmsrkRGB
	mossTip        tmsrkRGB
	lichenColor    tmsrkRGB
	defaultWear    float64
	rockRoughBase  float64
	mossRoughBase  float64
	creviceRough   float64
	normalStrength float64
	warpAmp        float64
}

type tmsrkOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB tmsrkRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tmsrkOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tmsrkReport struct {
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
	MossCoverage     float64 `json:"mossCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmsrkResult struct {
	clikit.Result
	tmsrkReport
}

type tmsrkMaps struct {
	albedo       *image.NRGBA
	normal       *image.NRGBA
	roughness    *image.Gray
	ao           *image.Gray
	height       *image.Gray
	mossCoverage float64
	meanLuma     float64
	meanRough    float64
	meanAO       float64
	seamDiff     float64
}

type tmsrkPixel struct {
	col      tmsrkRGB
	height   float64
	rough    float64
	cavity   float64
	mossMask float64
}

type tmsrkStoneSample struct {
	stoneMask  float64
	dome       float64
	edgeDist   float64
	cornerDist float64
	cellHash   uint64
	localU     float64
	localV     float64
}

func tmsrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		styleStr string
		repeat   int
		tint     string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&out, "o", "", "output directory or primary albedo PNG `path` for PBR maps, the directory with mossy-granite, lichen and stream (required)")
	fs.StringVar(&styleStr, "style", tmsrkDefaultStyle, "mossy rock surface `style` ("+strings.Join(tmsrkValidStyles, ", ")+"), or mossy-granite (moss-capped granite boulders), lichen (lichen-crusted cliff stone) or stream (wet stream-bed rock)")
	size := clikit.SizeVar(fs, tmsrkDefaultSize, tmsrkMinSize, tmsrkMaxSize)
	fs.IntVar(&repeat, "repeat", tmsrkDefaultRepeat, fmt.Sprintf("macro boulder or masonry `repeats` per tile (%d..%d; rock formation cells, %d..%d and %d by default, with mossy-granite, lichen and stream)", tmsrkMinRepeat, tmsrkMaxRepeat, tmsrkxMinRepeat, tmsrkxMaxRepeat, tmsrkxDefaultRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RGB` or #RRGGBB hex color tint blended onto albedo (only #RRGGBB with mossy-granite, lichen and stream)")
	fs.Float64Var(&wear, "wear", tmsrkDefaultWear, fmt.Sprintf("weathering, moss spread, and erosion `wear` factor (0..1; uses style default when omitted, %g with mossy-granite, lichen and stream)", tmsrkxDefaultWear))
	fs.Int64Var(&seed, "seed", tmsrkDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex mossyrock takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex mossyrock requires -o <dir-or-file.png>")
		}
		if key := strings.ToLower(strings.TrimSpace(styleStr)); tmsrkRockStyles[key] != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tmsrkxRun(a, set, out, key, size, repeat, tint, wear, seed, asJSON)
		}

		spec, err := tmsrkResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tmsrkCheckIntRange("repeat", repeat, tmsrkMinRepeat, tmsrkMaxRepeat); err != nil {
			return err
		}
		if err := tmsrkCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		tint = strings.TrimSpace(tint)
		var tintRGB tmsrkRGB
		hasTint := false
		if tint != "" {
			parsed, normHex, err := tmsrkParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			tint = normHex
			hasTint = true
		}

		wearSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearSet = true
			}
		})
		effectiveWear := spec.defaultWear
		if wearSet {
			effectiveWear = wear
		}

		opts := tmsrkOptions{
			Style:   spec.name,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tint,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    effectiveWear,
			Seed:    seed,
		}

		paths, err := tmsrkResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tmsrkSynthesize(opts, spec)
		if err := tmsrkWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tmsrkWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tmsrkWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tmsrkWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tmsrkWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tmsrkReport{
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
			Wear:             tmsrkRound4(opts.Wear),
			Seed:             opts.Seed,
			MossCoverage:     tmsrkRound4(maps.mossCoverage),
			MeanLuminance:    tmsrkRound4(maps.meanLuma),
			MeanRoughness:    tmsrkRound4(maps.meanRough),
			MeanAO:           tmsrkRound4(maps.meanAO),
			SeamlessEdgeDiff: tmsrkRound4(maps.seamDiff),
		}

		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tmsrkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texmossyrock"},
			tmsrkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, moss=%.3f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat,
				report.Wear, report.Seed, report.MossCoverage,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmsrkResolveStyle(raw string) (tmsrkStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "forest":
		return tmsrkStyleSpec{
			name:           "forest",
			rockA:          tmsrkRGB{0.44, 0.43, 0.40},
			rockB:          tmsrkRGB{0.31, 0.31, 0.29},
			rockAccent:     tmsrkRGB{0.53, 0.49, 0.43},
			creviceColor:   tmsrkRGB{0.09, 0.08, 0.06},
			mossDeep:       tmsrkRGB{0.10, 0.23, 0.07},
			mossMid:        tmsrkRGB{0.21, 0.39, 0.11},
			mossTip:        tmsrkRGB{0.36, 0.52, 0.15},
			lichenColor:    tmsrkRGB{0.55, 0.58, 0.45},
			defaultWear:    0.35,
			rockRoughBase:  0.66,
			mossRoughBase:  0.93,
			creviceRough:   0.92,
			normalStrength: 4.0,
			warpAmp:        0.018,
		}, nil
	case "creek":
		return tmsrkStyleSpec{
			name:           "creek",
			rockA:          tmsrkRGB{0.24, 0.27, 0.30},
			rockB:          tmsrkRGB{0.15, 0.17, 0.20},
			rockAccent:     tmsrkRGB{0.32, 0.34, 0.35},
			creviceColor:   tmsrkRGB{0.06, 0.07, 0.07},
			mossDeep:       tmsrkRGB{0.08, 0.26, 0.09},
			mossMid:        tmsrkRGB{0.17, 0.44, 0.13},
			mossTip:        tmsrkRGB{0.30, 0.58, 0.16},
			lichenColor:    tmsrkRGB{0.35, 0.42, 0.36},
			defaultWear:    0.35,
			rockRoughBase:  0.24,
			mossRoughBase:  0.78,
			creviceRough:   0.48,
			normalStrength: 3.4,
			warpAmp:        0.014,
		}, nil
	case "ruin":
		return tmsrkStyleSpec{
			name:           "ruin",
			rockA:          tmsrkRGB{0.48, 0.46, 0.41},
			rockB:          tmsrkRGB{0.34, 0.33, 0.29},
			rockAccent:     tmsrkRGB{0.56, 0.51, 0.42},
			creviceColor:   tmsrkRGB{0.08, 0.08, 0.07},
			mossDeep:       tmsrkRGB{0.11, 0.22, 0.08},
			mossMid:        tmsrkRGB{0.22, 0.36, 0.12},
			mossTip:        tmsrkRGB{0.35, 0.46, 0.17},
			lichenColor:    tmsrkRGB{0.62, 0.65, 0.48},
			defaultWear:    0.45,
			rockRoughBase:  0.80,
			mossRoughBase:  0.94,
			creviceRough:   0.95,
			normalStrength: 4.5,
			warpAmp:        0.008,
		}, nil
	default:
		return tmsrkStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s, %s)", raw, strings.Join(tmsrkValidStyles, ", "), strings.Join(tmsrkRockNames, ", "))
	}
}

func tmsrkResolvePaths(out string) (tmsrkOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tmsrkOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return tmsrkOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tmsrkOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tmsrkOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tmsrkSynthesize(opts tmsrkOptions, spec tmsrkStyleSpec) tmsrkMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	var sumLuma, sumRough float64
	mossCount := 0
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			px := tmsrkEvaluatePixel(u, v, opts, spec)

			idx := y*w + x
			heightBuf[idx] = px.height
			cavityBuf[idx] = px.cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmsrkToByte(px.col.r),
				G: tmsrkToByte(px.col.g),
				B: tmsrkToByte(px.col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tmsrkToByte(px.rough)})
			heightImg.SetGray(x, y, color.Gray{Y: tmsrkToByte(px.height)})

			sumLuma += tmsrkLuma(px.col)
			sumRough += px.rough
			if px.mossMask > 0.25 {
				mossCount++
			}
		}
	}

	normalImg := tmsrkComputeNormals(heightBuf, w, h, spec.normalStrength)
	aoImg, meanAO := tmsrkComputeAO(heightBuf, cavityBuf, w, h)
	seamDiff := tmsrkComputeSeamDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return tmsrkMaps{
		albedo:       albedoImg,
		normal:       normalImg,
		roughness:    roughImg,
		ao:           aoImg,
		height:       heightImg,
		mossCoverage: float64(mossCount) * invTotal,
		meanLuma:     sumLuma * invTotal,
		meanRough:    sumRough * invTotal,
		meanAO:       meanAO,
		seamDiff:     seamDiff,
	}
}

func tmsrkEvaluatePixel(u, v float64, opts tmsrkOptions, spec tmsrkStyleSpec) tmsrkPixel {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Periodic domain warp for organic stone outlines.
	warpFreq := tmsrkMaxInt(3, rep*2)
	wx := tmsrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := tmsrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpScale := spec.warpAmp * (1.0 + 0.65*opts.Wear)
	wu := tmsrkWrap01(u + wx*warpScale)
	wv := tmsrkWrap01(v + wy*warpScale)

	// Shared multi-scale periodic noise fields.
	macroFreq := tmsrkMaxInt(4, rep*2)
	detailFreq := tmsrkMaxInt(8, rep*5)
	microFreq := tmsrkMaxInt(16, rep*10)

	macroNoise := tmsrkPeriodicFBM(u, v, macroFreq, macroFreq, 3, seed^0x1337beef)
	detailNoise := tmsrkPeriodicFBM(u, v, detailFreq, detailFreq, 3, seed^0x517cc1b7)
	microNoise := tmsrkPeriodicFBM(u, v, microFreq, microFreq, 2, seed^0x243f6a88)

	var st tmsrkStoneSample
	switch spec.name {
	case "creek":
		st = tmsrkSampleRiverStones(wu, wv, rep, seed)
	case "ruin":
		st = tmsrkSampleRuinAshlar(wu, wv, rep, opts.Wear, seed)
	default:
		st = tmsrkSampleForestBoulders(wu, wv, rep, seed)
	}

	h1 := tmsrkHashUnit(st.cellHash ^ 0x1111111111111111)
	h2 := tmsrkHashUnit(st.cellHash ^ 0x2222222222222222)
	h3 := tmsrkHashUnit(st.cellHash ^ 0x3333333333333333)
	h4 := tmsrkHashUnit(st.cellHash ^ 0x4444444444444444)

	// Per-boulder base mineral tone.
	rockCol := tmsrkMixRGB(spec.rockA, spec.rockB, h1)
	if h2 > 0.58 {
		rockCol = tmsrkMixRGB(rockCol, spec.rockAccent, (h2-0.58)/0.42*0.50)
	}
	rockCol = tmsrkScaleRGB(rockCol, 0.88+0.24*macroNoise+(detailNoise-0.5)*0.12)

	stoneHeightOffset := (h3 - 0.5) * 0.12
	tilt := (h4-0.5)*0.06*(st.localU-0.5) + (h2-0.5)*0.06*(st.localV-0.5)

	var rockH, rockRough, creviceH, mossMask, mossClump float64
	cavity := (1.0 - st.dome) * 0.78

	switch spec.name {
	case "forest":
		// Speckled granite mineral flecks (quartz/biotite).
		fleck := tmsrkPeriodicNoise(u, v, microFreq*2, microFreq*2, seed^0x6a09e667)
		rockCol = tmsrkScaleRGB(rockCol, 0.88+0.24*fleck)
		rockH = 0.64 + stoneHeightOffset + tilt + (macroNoise-0.5)*0.12 + (detailNoise-0.5)*0.06 + (fleck-0.5)*0.025
		creviceH = 0.08 + (detailNoise-0.5)*0.05

		// Subtle damp mineral sheen on exposed granite faces vs fuzzy moss.
		dampPatch := tmsrkSmoothstep(0.42, 0.78, macroNoise)
		rockRough = spec.rockRoughBase + (h2-0.5)*0.10 - dampPatch*0.14 + (microNoise-0.5)*0.08

		// Weathered rock pitting.
		if opts.Wear > 0.01 {
			pit := tmsrkSmoothstep(0.74-0.14*opts.Wear, 0.94, detailNoise) * opts.Wear
			rockH -= pit * 0.10
			rockCol = tmsrkScaleRGB(rockCol, 1.0-0.22*pit)
			rockRough += 0.08 * pit
		}

		// Lush velvety cushion moss blankets settling along crevices and upper ledges.
		mossField := tmsrkPeriodicFBM(u, v, macroFreq, macroFreq, 4, seed^0x5be0cd19)
		mossClump = tmsrkPeriodicFBM(u, v, detailFreq, detailFreq, 3, seed^0x8b43c129)
		creviceBias := 1.0 - tmsrkSmoothstep(0.02, 0.24+0.18*opts.Wear, st.edgeDist)
		ledgeBias := tmsrkSmoothstep(0.25, 0.82, 1.0-st.localV) * 0.42
		mossSignal := creviceBias*0.58 + ledgeBias + mossField*0.60 + (mossClump-0.5)*0.22
		threshold := 0.86 - opts.Wear*0.36
		mossMask = tmsrkSmoothstep(threshold, threshold+0.20, mossSignal)

	case "creek":
		// Water-smoothed river-bed slate cobbles with wet specular sheen.
		slateGrain := tmsrkPeriodicFBM(u, v, detailFreq, detailFreq*2, 2, seed^0xbb67ae85)
		rockCol = tmsrkScaleRGB(rockCol, 0.90+0.18*slateGrain)
		rockH = 0.62 + stoneHeightOffset*0.8 + (macroNoise-0.5)*0.05 + (detailNoise-0.5)*0.025
		creviceH = 0.12 + (microNoise-0.5)*0.04

		// Wetness gradient: cobble crowns gleam with thin water film, margins stay wet.
		wetSheen := tmsrkSmoothstep(0.30, 0.85, st.dome)
		wetBand := tmsrkPeriodicFBM(u, v, macroFreq, macroFreq, 2, seed^0x3c6ef372)
		rockRough = spec.rockRoughBase + (1.0-wetSheen)*0.12 + (wetBand-0.5)*0.08 + (h1-0.5)*0.06
		// Darken wet slate slightly where water pools.
		rockCol = tmsrkScaleRGB(rockCol, 0.86+0.18*wetSheen)

		// Bright green creek algae & moss tufts tucked tightly into joints.
		algaeField := tmsrkPeriodicFBM(u, v, macroFreq+2, macroFreq+2, 3, seed^0x5be0cd19)
		mossClump = tmsrkPeriodicFBM(u, v, detailFreq, detailFreq, 3, seed^0x71374491)
		jointBias := 1.0 - tmsrkSmoothstep(0.0, 0.15+0.14*opts.Wear, st.edgeDist)
		algaeSignal := jointBias*0.82 + algaeField*0.44 + (mossClump-0.5)*0.20
		threshold := 0.88 - opts.Wear*0.30
		mossMask = tmsrkSmoothstep(threshold, threshold+0.18, algaeSignal)

	default: // "ruin"
		// Ancient fractured cliff rock & weathered ashlar blocks.
		strata := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*float64(rep*4)+h3*6.2831853+(macroNoise-0.5)*1.4)
		rockCol = tmsrkScaleRGB(rockCol, 0.90+0.18*strata)
		rockH = 0.68 + stoneHeightOffset + tilt + (macroNoise-0.5)*0.09 + (detailNoise-0.5)*0.05 + (strata-0.5)*0.03
		creviceH = 0.06 + (detailNoise-0.5)*0.04

		// Deep shadowed structural fissures via ridged multifractal noise.
		fissureNoise := tmsrkPeriodicFBM(u, v, macroFreq, macroFreq, 4, seed^0x3c6ef372)
		ridge := 1.0 - math.Abs(2.0*fissureNoise-1.0)
		fissure := math.Pow(tmsrkClamp01(ridge), 10.0-3.0*opts.Wear)
		fissureMask := tmsrkClamp01(fissure * (0.65 + 0.85*opts.Wear))
		rockH -= fissureMask * 0.24
		rockCol = tmsrkScaleRGB(rockCol, 1.0-0.50*fissureMask)
		cavity = math.Max(cavity, fissureMask*0.85)

		// Corner spalling on ancient ruin blocks.
		spallZone := 1.0 - tmsrkSmoothstep(0.05, 0.24, st.cornerDist)
		spall := spallZone * tmsrkSmoothstep(0.45-0.18*opts.Wear, 0.74, detailNoise) * (0.4 + 0.6*opts.Wear)
		rockH -= spall * 0.22
		rockCol = tmsrkScaleRGB(rockCol, 1.0-0.28*spall)

		rockRough = spec.rockRoughBase + (h2-0.5)*0.08 + (microNoise-0.5)*0.08 + fissureMask*0.10

		// Pale crustose lichen spots on exposed stone faces.
		lichenNoise := tmsrkPeriodicFBM(u, v, macroFreq+2, macroFreq+2, 3, seed^0x510e527f)
		lichenFine := tmsrkPeriodicFBM(u, v, detailFreq, detailFreq, 2, seed^0xa54ff53a)
		lichenMask := tmsrkSmoothstep(0.66-0.12*opts.Wear, 0.82, lichenNoise+0.12*(lichenFine-0.5)) * st.stoneMask
		if lichenMask > 0.001 {
			rockCol = tmsrkMixRGB(rockCol, spec.lichenColor, lichenMask*0.72)
			rockH += lichenMask * 0.018
			rockRough = tmsrkLerp(rockRough, 0.91, lichenMask*0.65)
		}

		// Creeping moss carpets colonizing joints, fissures, and weathered edges.
		mossField := tmsrkPeriodicFBM(u, v, macroFreq, macroFreq, 4, seed^0x5be0cd19)
		mossClump = tmsrkPeriodicFBM(u, v, detailFreq, detailFreq, 3, seed^0x9b05688c)
		creviceBias := 1.0 - tmsrkSmoothstep(0.0, 0.18+0.16*opts.Wear, st.edgeDist)
		mossSignal := math.Max(creviceBias*0.70, fissureMask*0.55) + mossField*0.56 + (mossClump-0.5)*0.22
		threshold := 0.85 - opts.Wear*0.34
		mossMask = tmsrkSmoothstep(threshold, threshold+0.20, mossSignal)
	}

	// Blend crevice soil/silt bed and raised stone faces.
	creviceCol := tmsrkScaleRGB(spec.creviceColor, 0.85+0.30*detailNoise)
	finalH := tmsrkLerp(creviceH, rockH, st.dome)
	finalCol := tmsrkMixRGB(creviceCol, rockCol, st.stoneMask)
	finalRough := tmsrkLerp(spec.creviceRough, rockRough, st.stoneMask)

	// Layer velvety cushion moss/algae blanket with micro-tuft bump and high roughness contrast.
	if mossMask > 0.001 {
		tuft := 0.55*mossClump + 0.45*microNoise
		mossCol := tmsrkMixRGB(spec.mossDeep, spec.mossMid, tmsrkSmoothstep(0.20, 0.65, tuft))
		mossCol = tmsrkMixRGB(mossCol, spec.mossTip, tmsrkSmoothstep(0.58, 0.92, tuft)*0.85)
		// Slightly darken moss deep in crevices for grounded ambient contact.
		mossCol = tmsrkScaleRGB(mossCol, 0.72+0.28*st.dome)

		finalCol = tmsrkMixRGB(finalCol, mossCol, mossMask*0.95)
		mossBump := 0.055 + 0.045*tuft
		if spec.name == "creek" {
			mossBump = 0.032 + 0.025*tuft
		}
		finalH += mossMask * mossBump
		finalRough = tmsrkLerp(finalRough, spec.mossRoughBase+(microNoise-0.5)*0.05, mossMask*0.92)
		cavity = tmsrkLerp(cavity, cavity*0.65+(1.0-tuft)*0.25, mossMask*0.5)
	}

	// Optional hex tint blended softly onto final albedo.
	if opts.HasTint {
		tinted := tmsrkRGB{
			r: finalCol.r * opts.TintRGB.r * 1.35,
			g: finalCol.g * opts.TintRGB.g * 1.35,
			b: finalCol.b * opts.TintRGB.b * 1.35,
		}
		finalCol = tmsrkMixRGB(finalCol, tmsrkClampRGB(tinted), 0.45)
	}

	return tmsrkPixel{
		col:      tmsrkClampRGB(finalCol),
		height:   tmsrkClamp01(finalH),
		rough:    tmsrkClamp(finalRough, 0.06, 1.0),
		cavity:   tmsrkClamp01(cavity),
		mossMask: tmsrkClamp01(mossMask),
	}
}

func tmsrkSampleForestBoulders(u, v float64, rep int, seed uint64) tmsrkStoneSample {
	px := tmsrkMaxInt(2, rep)
	py := tmsrkMaxInt(2, rep)
	f1, f2, cellHash, dx, dy := tmsrkPeriodicVoronoi(u, v, px, py, 0.80, seed^0xd475704e)
	edgeDist := math.Max(0, f2-f1)

	creviceW := 0.055
	stoneMask := tmsrkSmoothstep(creviceW*0.65, creviceW*1.35, edgeDist)
	dome := tmsrkSmoothstep(creviceW*0.60, creviceW+0.22, edgeDist)
	dome = math.Pow(dome, 0.72)

	return tmsrkStoneSample{
		stoneMask:  stoneMask,
		dome:       dome,
		edgeDist:   edgeDist,
		cornerDist: edgeDist,
		cellHash:   cellHash,
		localU:     tmsrkClamp01(dx + 0.5),
		localV:     tmsrkClamp01(dy + 0.5),
	}
}

func tmsrkSampleRiverStones(u, v float64, rep int, seed uint64) tmsrkStoneSample {
	px := tmsrkMaxInt(2, rep+1)
	py := tmsrkMaxInt(2, rep+1)
	f1, f2, cellHash, dx, dy := tmsrkPeriodicVoronoi(u, v, px, py, 0.72, seed^0x4a7f2b91)
	edgeDist := math.Max(0, f2-f1)

	creviceW := 0.065
	stoneMask := tmsrkSmoothstep(creviceW*0.70, creviceW*1.40, edgeDist)
	// Smooth water-worn pillowed cobble profile.
	dome := tmsrkSmoothstep(creviceW*0.65, creviceW+0.26, edgeDist)
	dome = math.Pow(dome, 0.62)

	return tmsrkStoneSample{
		stoneMask:  stoneMask,
		dome:       dome,
		edgeDist:   edgeDist,
		cornerDist: edgeDist,
		cellHash:   cellHash,
		localU:     tmsrkClamp01(dx + 0.5),
		localV:     tmsrkClamp01(dy + 0.5),
	}
}

func tmsrkSampleRuinAshlar(u, v float64, rep int, wear float64, seed uint64) tmsrkStoneSample {
	rows := tmsrkMaxInt(2, rep+1)
	yf := v * float64(rows)
	row := tmsrkMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tmsrkHash2D(0, row, seed^0x6c62272e07bb0142)
	baseCols := tmsrkMaxInt(2, (rows+1)/2)
	cols := baseCols
	if (rowHash & 1) == 0 {
		cols = baseCols + 1
	}

	stagger := 0.5*float64(row&1) + (tmsrkHashUnit(rowHash^0x9e3779b9)-0.5)*0.24
	xf := u*float64(cols) + stagger
	col := tmsrkMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	dyJoint := math.Min(fy, 1.0-fy)
	aspect := float64(rows) / float64(cols)
	dxJoint := math.Min(fx, 1.0-fx) * aspect

	edgeDist := math.Min(dxJoint, dyJoint)
	cornerDist := math.Hypot(dxJoint, dyJoint)

	jointW := 0.032 + 0.014*wear
	stoneMask := tmsrkSmoothstep(jointW*0.75, jointW*1.30, edgeDist)
	dome := tmsrkSmoothstep(jointW*0.70, jointW+0.10, edgeDist)

	blockHash := tmsrkHash2D(col, row, seed^0x517cc1b727220a95)
	return tmsrkStoneSample{
		stoneMask:  stoneMask,
		dome:       dome,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		cellHash:   blockHash,
		localU:     fx,
		localV:     fy,
	}
}

func tmsrkComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tmsrkMod(y, h)*w+tmsrkMod(x, w)]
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
				R: tmsrkToByte(nx*0.5 + 0.5),
				G: tmsrkToByte(ny*0.5 + 0.5),
				B: tmsrkToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tmsrkComputeAO(heightBuf, cavityBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tmsrkMod(y, h)*w+tmsrkMod(x, w)]
	}

	// The occlusion radii are isotropic in pixels, so they follow the shorter side.
	r1 := tmsrkMaxInt(1, min(w, h)/128)
	r2 := tmsrkMaxInt(2, min(w, h)/48)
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
					occ += dh1 * 1.4
				}
				dh2 := sample(x+off[0]*r2, y+off[1]*r2) - hc
				if dh2 > 0 {
					occ += dh2 * 0.9
				}
			}
			occ = tmsrkClamp01(occ / 8.0 * 2.2)
			ao := tmsrkClamp01(1.0 - occ*0.62 - cavityBuf[idx]*0.38)
			img.SetGray(x, y, color.Gray{Y: tmsrkToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tmsrkComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))) / (3.0 * 255.0)
	}
	return sum / float64(w+h)
}

func tmsrkPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, bestDX, bestDY float64) {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			cy := iy + oy
			wx := tmsrkMod(cx, px)
			wy := tmsrkMod(cy, py)
			h := tmsrkHash2D(wx, wy, seed)
			jx := 0.5 + (tmsrkHashUnit(h^0x123456789abcdef0)-0.5)*jitter
			jy := 0.5 + (tmsrkHashUnit(h^0xfedcba9876543210)-0.5)*jitter
			dx := (float64(cx) + jx) - fx
			dy := (float64(cy) + jy) - fy
			d := math.Hypot(dx, dy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
				bestDX = -dx
				bestDY = -dy
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash, bestDX, bestDY
}

func tmsrkPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tmsrkPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b97f4a7c15)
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

func tmsrkPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := x - float64(x0)
	ty := y - float64(y0)
	sx := tx * tx * (3 - 2*tx)
	sy := ty * ty * (3 - 2*ty)

	ix0 := tmsrkMod(x0, px)
	ix1 := tmsrkMod(x0+1, px)
	iy0 := tmsrkMod(y0, py)
	iy1 := tmsrkMod(y0+1, py)

	n00 := tmsrkHashUnit(tmsrkHash2D(ix0, iy0, seed))
	n10 := tmsrkHashUnit(tmsrkHash2D(ix1, iy0, seed))
	n01 := tmsrkHashUnit(tmsrkHash2D(ix0, iy1, seed))
	n11 := tmsrkHashUnit(tmsrkHash2D(ix1, iy1, seed))

	nx0 := tmsrkLerp(n00, n10, sx)
	nx1 := tmsrkLerp(n01, n11, sx)
	return tmsrkLerp(nx0, nx1, sy)
}

func tmsrkHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(x) * 0x9e3779b185ebca87) ^ (uint64(y) * 0xc2b2ae3d27d4eb4f)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tmsrkHashUnit(h uint64) float64 {
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tmsrkParseHexColor(raw string) (tmsrkRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return tmsrkRGB{}, "", fmt.Errorf("invalid hex color %q (want #RGB or #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tmsrkRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tmsrkRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tmsrkWritePNG(path string, img image.Image) error {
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

func tmsrkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmsrkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tmsrkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmsrkWrap01(v float64) float64 {
	return v - math.Floor(v)
}

func tmsrkMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tmsrkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmsrkClamp01(v float64) float64 {
	return tmsrkClamp(v, 0, 1)
}

func tmsrkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmsrkSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmsrkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tmsrkMixRGB(a, b tmsrkRGB, t float64) tmsrkRGB {
	return tmsrkRGB{
		r: tmsrkLerp(a.r, b.r, t),
		g: tmsrkLerp(a.g, b.g, t),
		b: tmsrkLerp(a.b, b.b, t),
	}
}

func tmsrkScaleRGB(c tmsrkRGB, s float64) tmsrkRGB {
	return tmsrkRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tmsrkClampRGB(c tmsrkRGB) tmsrkRGB {
	return tmsrkRGB{
		r: tmsrkClamp01(c.r),
		g: tmsrkClamp01(c.g),
		b: tmsrkClamp01(c.b),
	}
}

func tmsrkLuma(c tmsrkRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tmsrkToByte(v float64) uint8 {
	return uint8(math.Round(tmsrkClamp01(v) * 255.0))
}

func tmsrkRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
