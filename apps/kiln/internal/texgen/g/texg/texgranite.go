package texg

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
	"strings"
)

var TexgraniteCommand = &clikit.Command{
	Name:    "texgranite",
	Summary: "Synthesize seamless procedural polished countertop, bush-hammered monument, and split-face ashlar granite PBR textures",
	Define:  tgrntDefine,
}

const (
	tgrntDefaultStyle  = "polished"
	tgrntDefaultTint   = "gray"
	tgrntDefaultSize   = 512
	tgrntMinSize       = 16
	tgrntMaxSize       = 2048
	tgrntDefaultRepeat = 4
	tgrntMinRepeat     = 1
	tgrntMaxRepeat     = 32
	tgrntDefaultWear   = 0.25
	tgrntDefaultSeed   = int64(42)
)

var (
	tgrntValidStyles = []string{"polished", "hammered", "ashlar"}
	tgrntValidTints  = []string{"gray", "rose", "charcoal", "ivory", "emerald"}
)

type tgrntRGB struct {
	r, g, b float64
}

type tgrntTintSpec struct {
	name      string
	feldsparA tgrntRGB
	feldsparB tgrntRGB
	quartzA   tgrntRGB
	quartzB   tgrntRGB
	micaDark  tgrntRGB
	micaGlint tgrntRGB
	veinColor tgrntRGB
	mortarCol tgrntRGB
	grimeCol  tgrntRGB
}

type tgrntStyleSpec struct {
	name            string
	baseRoughness   float64
	mortarRoughness float64
	normalStrength  float64
	creviceAOBias   float64
	isPolished      bool
	isHammered      bool
	isAshlar        bool
}

type tgrntOptions struct {
	Style  string
	Tint   string
	Width  int
	Height int
	Repeat int
	Wear   float64
	Seed   int64
}

type tgrntOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tgrntReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Tint             string  `json:"tint"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tgrntResult struct {
	clikit.Result
	tgrntReport
}

type tgrntMaps struct {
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

type tgrntMineralSample struct {
	albedo     tgrntRGB
	height     float64
	roughDelta float64
	glint      float64
	boundary   float64
}

type tgrntAshlarSample struct {
	stoneMask  float64
	bevel      float64
	boss       float64
	edgeDist   float64
	cornerDist float64
	blockHash  uint64
	localU     float64
	localV     float64
}

func tgrntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		styleStr string
		tintStr  string
		repeat   int
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&out, "o", "", "output directory or primary albedo PNG `path` for PBR maps (required)")
	fs.StringVar(&styleStr, "style", tgrntDefaultStyle, "granite surface `style` ("+strings.Join(tgrntValidStyles, ", ")+")")
	fs.StringVar(&tintStr, "tint", tgrntDefaultTint, "mineral palette `tint` ("+strings.Join(tgrntValidTints, ", ")+")")
	size := clikit.SizeVar(fs, tgrntDefaultSize, tgrntMinSize, tgrntMaxSize)
	fs.IntVar(&repeat, "repeat", tgrntDefaultRepeat, fmt.Sprintf("tileable pattern `repeats` per tile (%d..%d)", tgrntMinRepeat, tgrntMaxRepeat))
	fs.Float64Var(&wear, "wear", tgrntDefaultWear, "surface micro-pitting, grime, and edge chipping `wear` factor (0..1)")
	fs.Int64Var(&seed, "seed", tgrntDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex granite takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex granite requires -o <dir-or-file.png>")
		}

		styleSpec, err := tgrntResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		tintSpec, err := tgrntResolveTint(tintStr)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tgrntCheckIntRange("repeat", repeat, tgrntMinRepeat, tgrntMaxRepeat); err != nil {
			return err
		}
		if err := tgrntCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		opts := tgrntOptions{
			Style:  styleSpec.name,
			Tint:   tintSpec.name,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Wear:   wear,
			Seed:   seed,
		}

		paths, err := tgrntResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tgrntSynthesize(opts, styleSpec, tintSpec)
		if err := tgrntWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tgrntWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tgrntWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tgrntWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tgrntWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tgrntReport{
			Output:           paths.Albedo,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Tint:             opts.Tint,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tgrntRound4(maps.meanLuma),
			MeanRoughness:    tgrntRound4(maps.meanRough),
			MeanAO:           tgrntRound4(maps.meanAO),
			SeamlessEdgeDiff: tgrntRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tgrntResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texgranite"},
			tgrntReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, tint=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Tint,
				report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrntResolveStyle(raw string) (tgrntStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "polished":
		return tgrntStyleSpec{
			name:            "polished",
			baseRoughness:   0.11,
			mortarRoughness: 0.25,
			normalStrength:  0.85,
			creviceAOBias:   0.04,
			isPolished:      true,
		}, nil
	case "hammered":
		return tgrntStyleSpec{
			name:            "hammered",
			baseRoughness:   0.79,
			mortarRoughness: 0.90,
			normalStrength:  3.1,
			creviceAOBias:   0.20,
			isHammered:      true,
		}, nil
	case "ashlar":
		return tgrntStyleSpec{
			name:            "ashlar",
			baseRoughness:   0.74,
			mortarRoughness: 0.93,
			normalStrength:  4.2,
			creviceAOBias:   0.46,
			isAshlar:        true,
		}, nil
	default:
		return tgrntStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(tgrntValidStyles, ", "))
	}
}

func tgrntResolveTint(raw string) (tgrntTintSpec, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	switch t {
	case "gray":
		return tgrntTintSpec{
			name:      "gray",
			feldsparA: tgrntRGB{0.64, 0.63, 0.61},
			feldsparB: tgrntRGB{0.52, 0.51, 0.49},
			quartzA:   tgrntRGB{0.79, 0.80, 0.81},
			quartzB:   tgrntRGB{0.44, 0.46, 0.49},
			micaDark:  tgrntRGB{0.11, 0.11, 0.12},
			micaGlint: tgrntRGB{0.84, 0.85, 0.87},
			veinColor: tgrntRGB{0.74, 0.72, 0.68},
			mortarCol: tgrntRGB{0.42, 0.41, 0.39},
			grimeCol:  tgrntRGB{0.20, 0.19, 0.17},
		}, nil
	case "rose":
		return tgrntTintSpec{
			name:      "rose",
			feldsparA: tgrntRGB{0.73, 0.53, 0.47},
			feldsparB: tgrntRGB{0.60, 0.41, 0.37},
			quartzA:   tgrntRGB{0.80, 0.76, 0.74},
			quartzB:   tgrntRGB{0.49, 0.44, 0.45},
			micaDark:  tgrntRGB{0.12, 0.11, 0.12},
			micaGlint: tgrntRGB{0.88, 0.82, 0.78},
			veinColor: tgrntRGB{0.82, 0.66, 0.58},
			mortarCol: tgrntRGB{0.46, 0.42, 0.39},
			grimeCol:  tgrntRGB{0.22, 0.18, 0.16},
		}, nil
	case "charcoal":
		return tgrntTintSpec{
			name:      "charcoal",
			feldsparA: tgrntRGB{0.25, 0.26, 0.28},
			feldsparB: tgrntRGB{0.17, 0.18, 0.20},
			quartzA:   tgrntRGB{0.42, 0.44, 0.47},
			quartzB:   tgrntRGB{0.22, 0.23, 0.26},
			micaDark:  tgrntRGB{0.06, 0.06, 0.07},
			micaGlint: tgrntRGB{0.64, 0.67, 0.72},
			veinColor: tgrntRGB{0.36, 0.37, 0.40},
			mortarCol: tgrntRGB{0.20, 0.20, 0.21},
			grimeCol:  tgrntRGB{0.09, 0.09, 0.10},
		}, nil
	case "ivory":
		return tgrntTintSpec{
			name:      "ivory",
			feldsparA: tgrntRGB{0.84, 0.80, 0.73},
			feldsparB: tgrntRGB{0.73, 0.68, 0.61},
			quartzA:   tgrntRGB{0.90, 0.89, 0.86},
			quartzB:   tgrntRGB{0.64, 0.62, 0.59},
			micaDark:  tgrntRGB{0.18, 0.17, 0.16},
			micaGlint: tgrntRGB{0.94, 0.92, 0.88},
			veinColor: tgrntRGB{0.86, 0.79, 0.69},
			mortarCol: tgrntRGB{0.58, 0.55, 0.50},
			grimeCol:  tgrntRGB{0.31, 0.28, 0.24},
		}, nil
	case "emerald":
		return tgrntTintSpec{
			name:      "emerald",
			feldsparA: tgrntRGB{0.24, 0.34, 0.28},
			feldsparB: tgrntRGB{0.16, 0.24, 0.20},
			quartzA:   tgrntRGB{0.48, 0.56, 0.50},
			quartzB:   tgrntRGB{0.26, 0.33, 0.29},
			micaDark:  tgrntRGB{0.07, 0.09, 0.08},
			micaGlint: tgrntRGB{0.76, 0.80, 0.62},
			veinColor: tgrntRGB{0.38, 0.46, 0.37},
			mortarCol: tgrntRGB{0.25, 0.27, 0.24},
			grimeCol:  tgrntRGB{0.12, 0.15, 0.11},
		}, nil
	default:
		return tgrntTintSpec{}, fmt.Errorf("unknown tint %q (want one of: %s)", raw, strings.Join(tgrntValidTints, ", "))
	}
}

func tgrntResolvePaths(out string) (tgrntOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tgrntOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return tgrntOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tgrntOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tgrntOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tgrntSynthesize(opts tgrntOptions, style tgrntStyleSpec, tint tgrntTintSpec) tgrntMaps {
	w, hgt := opts.Width, opts.Height
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, hgt))
	roughImg := image.NewGray(image.Rect(0, 0, w, hgt))
	heightImg := image.NewGray(image.Rect(0, 0, w, hgt))

	heightBuf := make([]float64, w*hgt)
	creviceBuf := make([]float64, w*hgt)

	var sumLuma, sumRough float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(hgt)

	for y := 0; y < hgt; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			col, h, rough, crevice := tgrntEvaluatePixel(u, v, opts, style, tint)

			idx := y*w + x
			heightBuf[idx] = h
			creviceBuf[idx] = crevice

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tgrntToByte(col.r),
				G: tgrntToByte(col.g),
				B: tgrntToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tgrntToByte(rough)})
			heightImg.SetGray(x, y, color.Gray{Y: tgrntToByte(h)})

			sumLuma += tgrntLuma(col)
			sumRough += rough
		}
	}

	normalImg := tgrntComputeNormals(heightBuf, w, hgt, style.normalStrength)
	aoImg, meanAO := tgrntComputeAO(heightBuf, creviceBuf, w, hgt, style)
	seamDiff := tgrntComputeSeamDiff(albedoImg)

	total := float64(w * hgt)
	return tgrntMaps{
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

func tgrntEvaluatePixel(u, v float64, opts tgrntOptions, style tgrntStyleSpec, tint tgrntTintSpec) (tgrntRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Periodic plutonic magma flow domain warp so mineral clusters feel organic.
	flowFreq := tgrntMaxInt(2, rep)
	wx := tgrntPeriodicFBM(u, v, flowFreq, flowFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := tgrntPeriodicFBM(u, v, flowFreq, flowFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	su := tgrntWrap01(u + wx*0.024)
	sv := tgrntWrap01(v + wy*0.024)

	// Interlocking multi-scale granite mineral crystals (feldspar, quartz, biotite mica).
	minSample := tgrntSampleGraniteMinerals(su, sv, rep, seed, tint)

	// Macro mineral clouding and faint pegmatite veining.
	cloud := tgrntPeriodicFBM(su, sv, tgrntMaxInt(2, rep), tgrntMaxInt(2, rep), 3, seed^0x243f6a8885a308d3)
	veinNoise := tgrntPeriodicFBM(su, sv, tgrntMaxInt(3, rep*2), tgrntMaxInt(2, rep), 4, seed^0x13198a2e03707344)
	veinRidge := 1.0 - math.Abs(2.0*veinNoise-1.0)
	veinMask := math.Pow(tgrntClamp(veinRidge, 0, 1), 10.0) * 0.45

	stoneCol := tgrntScaleRGB(minSample.albedo, 0.92+0.16*cloud)
	stoneCol = tgrntMixRGB(stoneCol, tint.veinColor, veinMask)

	switch {
	case style.isPolished:
		return tgrntEvalPolished(u, v, opts, style, tint, stoneCol, minSample, cloud)
	case style.isHammered:
		return tgrntEvalHammered(u, v, opts, style, tint, stoneCol, minSample, cloud)
	default:
		return tgrntEvalAshlar(u, v, opts, style, tint, stoneCol, minSample, cloud)
	}
}

func tgrntSampleGraniteMinerals(u, v float64, rep int, seed uint64, tint tgrntTintSpec) tgrntMineralSample {
	coarseFreq := tgrntMaxInt(6, rep*5)
	medFreq := tgrntMaxInt(12, rep*10)
	fineFreq := tgrntMaxInt(24, rep*20)

	f1c, f2c, hC, dxC, dyC := tgrntPeriodicVoronoi(u, v, coarseFreq, coarseFreq, 0.90, seed^0x6a09e667f3bcc908)
	f1m, f2m, hM, dxM, dyM := tgrntPeriodicVoronoi(u, v, medFreq, medFreq, 0.92, seed^0xbb67ae8584caa73b)
	f1f, f2f, hF, _, _ := tgrntPeriodicVoronoi(u, v, fineFreq, fineFreq, 0.88, seed^0x3c6ef372fe94f82b)

	// Blend three crystal grain scales by selecting the sharpest interlocking cell.
	cCol, cH, cRough, cGlint := tgrntClassifyCrystal(hC, dxC, dyC, tint)
	mCol, mH, mRough, mGlint := tgrntClassifyCrystal(hM, dxM, dyM, tint)
	fCol, fH, fRough, fGlint := tgrntClassifyCrystal(hF, 0, 0, tint)

	// Phenocrysts dominate when near their core; medium and fine grains fill the matrix.
	wCoarse := tgrntSmoothstep(0.55, 0.14, f1c)
	wFine := tgrntSmoothstep(0.42, 0.10, f1f) * 0.55

	col := tgrntMixRGB(mCol, cCol, wCoarse*0.72)
	col = tgrntMixRGB(col, fCol, wFine*0.58)

	h := tgrntLerp(mH, cH, wCoarse*0.72)
	h = tgrntLerp(h, fH, wFine*0.58)

	roughDelta := tgrntLerp(mRough, cRough, wCoarse*0.72)
	roughDelta = tgrntLerp(roughDelta, fRough, wFine*0.58)

	glint := math.Max(math.Max(cGlint*wCoarse, mGlint*0.85), fGlint*wFine)

	// Inter-grain boundary micro-crevice from Voronoi F2 - F1.
	edgeC := 1.0 - tgrntSmoothstep(0.0, 0.10, f2c-f1c)
	edgeM := 1.0 - tgrntSmoothstep(0.0, 0.12, f2m-f1m)
	edgeF := 1.0 - tgrntSmoothstep(0.0, 0.14, f2f-f1f)
	boundary := tgrntClamp(edgeC*0.45+edgeM*0.40+edgeF*0.25, 0, 1)

	col = tgrntScaleRGB(col, 1.0-0.08*boundary)
	h -= boundary * 0.05

	return tgrntMineralSample{
		albedo:     col,
		height:     h,
		roughDelta: roughDelta,
		glint:      glint,
		boundary:   boundary,
	}
}

func tgrntClassifyCrystal(cellHash uint64, dx, dy float64, tint tgrntTintSpec) (tgrntRGB, float64, float64, float64) {
	species := tgrntHashUnit(cellHash ^ 0x1111111111111111)
	tone := tgrntHashUnit(cellHash ^ 0x2222222222222222)
	angle := tgrntHashUnit(cellHash^0x3333333333333333) * 2.0 * math.Pi
	sparkle := tgrntHashUnit(cellHash ^ 0x4444444444444444)

	// Subtle internal cleavage striations oriented along the crystal's axis.
	cleaveCoord := dx*math.Cos(angle) + dy*math.Sin(angle)
	cleaveBand := 0.5 + 0.5*math.Sin(cleaveCoord*14.0+tone*6.28318530718)

	switch {
	case species < 0.46:
		// Feldspar: warm/pink/ivory dominant crystal with gentle cleavage sheen.
		col := tgrntMixRGB(tint.feldsparA, tint.feldsparB, tone)
		col = tgrntScaleRGB(col, 0.94+0.12*cleaveBand)
		return col, 0.54 + (tone-0.5)*0.08, 0.01, sparkle * 0.25
	case species < 0.78:
		// Quartz: glassy translucent-looking cool grain, harder & slightly smoother.
		col := tgrntMixRGB(tint.quartzA, tint.quartzB, tone)
		col = tgrntScaleRGB(col, 0.95+0.10*cleaveBand)
		return col, 0.58 + (tone-0.5)*0.06, -0.03, sparkle * 0.45
	case species < 0.96:
		// Biotite / hornblende mica: dark angular flakes with sharp specular glints.
		glint := tgrntSmoothstep(0.68, 0.98, sparkle)
		col := tgrntMixRGB(tint.micaDark, tint.micaGlint, glint*0.35)
		return col, 0.44 + (tone-0.5)*0.06, -0.05 + (1.0-glint)*0.08, glint
	default:
		// Muscovite / pale accessory fleck: bright sparkling micro-crystal.
		col := tgrntMixRGB(tint.quartzA, tint.micaGlint, 0.65)
		return col, 0.60, -0.04, 0.75 + 0.25*sparkle
	}
}

func tgrntEvalPolished(u, v float64, opts tgrntOptions, style tgrntStyleSpec, tint tgrntTintSpec, stoneCol tgrntRGB, minSample tgrntMineralSample, cloud float64) (tgrntRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Mirror-lapped height: almost flat with faint crystal hardness relief and inter-grain micro-pores.
	h := 0.78 + (minSample.height-0.5)*0.06 - minSample.boundary*0.025 + (cloud-0.5)*0.015

	// Low mirror-smooth roughness with subtle crystal facet sparkles.
	rough := style.baseRoughness + minSample.roughDelta*0.45 + minSample.boundary*0.06 - minSample.glint*0.045

	// Subtle specular crystal facet highlight in albedo.
	col := tgrntMixRGB(stoneCol, tint.micaGlint, minSample.glint*0.14)

	crevice := minSample.boundary * 0.12

	// Wear introduces fine surface micro-scratches, traffic dulling, and tiny plucked mica pits.
	if opts.Wear > 0.001 {
		scratchFreqX := tgrntMaxInt(4, rep*3)
		scratchFreqY := tgrntMaxInt(12, rep*10)
		s1 := tgrntPeriodicFBM(u, v, scratchFreqX, scratchFreqY, 2, seed^0x510e527fade682d1)
		s2 := tgrntPeriodicFBM(u, v, scratchFreqY, scratchFreqX, 2, seed^0x9b05688c2b3e6c1f)
		scratch := math.Max(
			math.Pow(tgrntClamp(1.0-math.Abs(2.0*s1-1.0), 0, 1), 16.0),
			math.Pow(tgrntClamp(1.0-math.Abs(2.0*s2-1.0), 0, 1), 16.0),
		) * opts.Wear

		dull := tgrntPeriodicFBM(u, v, tgrntMaxInt(4, rep*2), tgrntMaxInt(4, rep*2), 3, seed^0x1f83d9abfb41bd6b)
		dullMask := tgrntSmoothstep(0.45, 0.85, dull) * opts.Wear

		pitNoise := tgrntPeriodicNoise(u, v, tgrntMaxInt(16, rep*12), tgrntMaxInt(16, rep*12), seed^0x5be0cd19137e2179)
		pit := tgrntSmoothstep(0.84-0.14*opts.Wear, 0.96, pitNoise) * opts.Wear

		h -= scratch*0.03 + pit*0.09
		rough += scratch*0.26 + dullMask*0.14 + pit*0.35
		col = tgrntMixRGB(col, tint.grimeCol, pit*0.38+dullMask*0.08)
		col = tgrntMixRGB(col, tint.quartzA, scratch*0.18)
		crevice = tgrntClamp(crevice+pit*0.55, 0, 1)
	}

	return tgrntClampRGB(col), tgrntClamp(h, 0, 1), tgrntClamp(rough, 0.04, 0.98), crevice
}

func tgrntEvalHammered(u, v float64, opts tgrntOptions, style tgrntStyleSpec, tint tgrntTintSpec, stoneCol tgrntRGB, minSample tgrntMineralSample, cloud float64) (tgrntRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Dense bush-hammered chisel stipple dimples (two interlocking periodic Voronoi pit layers).
	dimpleFreq1 := tgrntMaxInt(14, rep*9)
	dimpleFreq2 := tgrntMaxInt(24, rep*15)
	d1, d1Second, dh1, _, _ := tgrntPeriodicVoronoi(u, v, dimpleFreq1, dimpleFreq1, 0.72, seed^0xa54ff53a5f1d36f1)
	d2, _, dh2, _, _ := tgrntPeriodicVoronoi(u, v, dimpleFreq2, dimpleFreq2, 0.80, seed^0x517cc1b727220a95)

	pitDepth1 := (1.0 - tgrntSmoothstep(0.0, 0.58, d1)) * (0.65 + 0.35*tgrntHashUnit(dh1^0xaaaa))
	pitDepth2 := (1.0 - tgrntSmoothstep(0.0, 0.52, d2)) * (0.55 + 0.45*tgrntHashUnit(dh2^0x5555))
	ridge := 1.0 - tgrntSmoothstep(0.0, 0.16, d1Second-d1)

	crag := tgrntPeriodicFBM(u, v, tgrntMaxInt(8, rep*6), tgrntMaxInt(8, rep*6), 4, seed^0x7f4a7c159e3779b9)

	h := 0.62 - pitDepth1*0.24 - pitDepth2*0.13 + ridge*0.07 + (crag-0.5)*0.12 + (minSample.height-0.5)*0.08

	// Bush-hammering crushes surface quartz into paler matte micro-bruises on ridges while leaving sparkling mica flecks.
	col := tgrntMixRGB(stoneCol, tint.quartzA, ridge*0.22+crag*0.08)
	col = tgrntScaleRGB(col, 0.90+0.18*cloud)

	// Matte bruised stone, punctuated by freshly exposed sparkling mica cleavage flecks.
	sparkle := minSample.glint * (0.45 + 0.55*ridge)
	rough := style.baseRoughness + pitDepth1*0.10 + (crag-0.5)*0.08 - sparkle*0.42
	col = tgrntMixRGB(col, tint.micaGlint, sparkle*0.26)

	// Micro-pit cavity factor for AO and grime accumulation.
	pitMask := tgrntClamp(pitDepth1*0.72+pitDepth2*0.45, 0, 1)
	crevice := pitMask * 0.75

	// Weathering settles dark civic grime/silt into bush-hammered micro-pits.
	if opts.Wear > 0.001 {
		grimeField := tgrntPeriodicFBM(u, v, tgrntMaxInt(4, rep*2), tgrntMaxInt(4, rep*2), 3, seed^0xdeadbeef01234567)
		grime := pitMask * tgrntSmoothstep(0.28-0.15*opts.Wear, 0.78, grimeField) * opts.Wear
		col = tgrntMixRGB(col, tint.grimeCol, grime*0.78)
		rough += grime * 0.12
		h -= grime * 0.03
		crevice = tgrntClamp(crevice+grime*0.35, 0, 1)
	}

	return tgrntClampRGB(col), tgrntClamp(h, 0, 1), tgrntClamp(rough, 0.18, 0.98), crevice
}

func tgrntEvalAshlar(u, v float64, opts tgrntOptions, style tgrntStyleSpec, tint tgrntTintSpec, stoneCol tgrntRGB, minSample tgrntMineralSample, cloud float64) (tgrntRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rows := tgrntMaxInt(2, opts.Repeat)
	mortarWidth := 0.048
	bevelWidth := 0.09

	// Slight organic edge warp so split blocks feel hand-dressed rather than laser-cut.
	warpFreq := tgrntMaxInt(4, rows*2)
	ewx := tgrntPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x3141592653589793) - 0.5
	ewy := tgrntPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x2718281828459045) - 0.5
	warpAmp := 0.004 * (1.0 + 0.9*opts.Wear)
	au := tgrntWrap01(u + ewx*warpAmp)
	av := tgrntWrap01(v + ewy*warpAmp)

	as := tgrntSampleAshlarBlocks(au, av, rows, mortarWidth, bevelWidth, seed)

	bh1 := tgrntHashUnit(as.blockHash ^ 0x123456789abcdef0)
	bh2 := tgrntHashUnit(as.blockHash ^ 0xfedcba9876543210)
	bh3 := tgrntHashUnit(as.blockHash ^ 0x0f0f0f0f0f0f0f0f)
	bh4 := tgrntHashUnit(as.blockHash ^ 0xf0f0f0f0f0f0f0f0)

	// Per-block subtle mineral shade and planar tilt.
	blockCol := tgrntScaleRGB(stoneCol, 0.88+0.24*bh1)
	blockCol = tgrntMixRGB(blockCol, tint.feldsparA, (bh2-0.5)*0.12)

	// Angular rock-faced split-granite cleavage facets on the protruding central boss.
	splitFreq := tgrntMaxInt(6, rows*3)
	sf1, sf2, sHash, sdx, sdy := tgrntPeriodicVoronoi(u, v, splitFreq, splitFreq, 0.82, seed^0x85ebca6b)
	facetEdge := tgrntClamp((sf2-sf1)*2.8, 0, 1)
	sh1 := tgrntHashUnit(sHash ^ 0x5555aaaa)
	sh2 := tgrntHashUnit(sHash ^ 0xaaaa5555)
	facetPlane := (sh1-0.5)*sdx*0.50 + (sh2-0.5)*sdy*0.50

	// Drafted chiseled margin around block perimeter transitioning to rough split boss.
	chisel := tgrntPeriodicNoise(u, v, tgrntMaxInt(12, rows*6), tgrntMaxInt(6, rows*3), seed^0xc2b2ae35)
	marginH := 0.56 + (chisel-0.5)*0.03
	bossH := 0.72 + (bh3-0.5)*0.08 + (bh4-0.5)*0.05*(as.localU-0.5) + facetPlane*0.18 + (facetEdge-0.5)*0.07 - sf1*0.04 + (minSample.height-0.5)*0.08
	stoneH := tgrntLerp(marginH, bossH, as.boss)

	// Mortar bed recessed deeply between split granite blocks.
	mortarNoise := tgrntPeriodicFBM(u, v, tgrntMaxInt(12, rows*6), tgrntMaxInt(12, rows*6), 3, seed^0x7777aaaa1111)
	mortarH := 0.14 + (mortarNoise-0.5)*0.05
	mortarCol := tgrntScaleRGB(tint.mortarCol, 0.85+0.30*mortarNoise)
	mortarCol = tgrntScaleRGB(mortarCol, 0.82+0.18*as.bevel)

	// Freshly split granite facets sparkle slightly; drafted margins are rougher.
	stoneRough := style.baseRoughness + (1.0-as.boss)*0.06 - minSample.glint*0.26 + (1.0-facetEdge)*0.06

	// Weathering: edge spalling, joint grime, and mortar erosion.
	if opts.Wear > 0.001 {
		chipNoise := tgrntPeriodicFBM(u, v, tgrntMaxInt(10, rows*5), tgrntMaxInt(10, rows*5), 3, seed^0xabcdef0123456789)
		nearEdge := 1.0 - tgrntSmoothstep(0.0, bevelWidth*1.7, as.edgeDist)
		chip := nearEdge * tgrntSmoothstep(0.54-0.18*opts.Wear, 0.80, chipNoise) * opts.Wear
		cornerZone := 1.0 - tgrntSmoothstep(0.05, 0.24, as.cornerDist)
		spall := cornerZone * tgrntSmoothstep(0.45-0.15*opts.Wear, 0.75, chipNoise) * opts.Wear

		stoneH -= (chip*0.14 + spall*0.18)
		mortarH -= tgrntSmoothstep(0.42, 0.82, cloud) * opts.Wear * 0.06
		blockCol = tgrntMixRGB(blockCol, tint.grimeCol, (nearEdge*0.42+spall*0.35)*opts.Wear)
		stoneRough += (chip + spall) * 0.12
	}

	finalH := tgrntLerp(mortarH, stoneH, as.bevel)
	finalCol := tgrntMixRGB(mortarCol, blockCol, as.stoneMask)
	finalRough := tgrntLerp(style.mortarRoughness, stoneRough, as.stoneMask)

	// Crevice factor is 1.0 in recessed mortar joints and fades across drafted bevel.
	crevice := tgrntClamp((1.0-as.stoneMask)*0.95+(1.0-as.bevel)*0.25, 0, 1)

	return tgrntClampRGB(finalCol), tgrntClamp(finalH, 0, 1), tgrntClamp(finalRough, 0.15, 0.99), crevice
}

func tgrntSampleAshlarBlocks(u, v float64, rows int, mortar, bevelWidth float64, seed uint64) tgrntAshlarSample {
	yf := v * float64(rows)
	row := tgrntMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tgrntHash2D(0, row, seed^0x6c62272e07bb0142)
	baseCols := tgrntMaxInt(2, (rows+1)/2)
	cols := baseCols
	if (rowHash & 3) == 0 {
		cols = baseCols + 1
	}

	stagger := 0.5*float64(row&1) + (tgrntHashUnit(rowHash^0x9e3779b9)-0.5)*0.18
	xf := u*float64(cols) + stagger
	col := tgrntMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	dyJoint := math.Min(fy, 1.0-fy)
	aspect := float64(rows) / float64(cols)
	dxJoint := math.Min(fx, 1.0-fx) * aspect

	edgeDist := math.Min(dxJoint, dyJoint)
	cornerDist := math.Hypot(dxJoint, dyJoint)

	halfMortar := mortar * 0.5
	stoneMask := tgrntSmoothstep(halfMortar*0.82, halfMortar*1.20, edgeDist)
	bevel := tgrntSmoothstep(halfMortar*0.78, halfMortar+bevelWidth, edgeDist)
	// Protruding split-face boss rises smoothly inside the drafted margin.
	boss := tgrntSmoothstep(halfMortar+bevelWidth*0.75, halfMortar+bevelWidth*2.1, edgeDist)

	blockHash := tgrntHash2D(col, row, seed^0x517cc1b727220a95)
	return tgrntAshlarSample{
		stoneMask:  stoneMask,
		bevel:      bevel,
		boss:       boss,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		blockHash:  blockHash,
		localU:     fx,
		localV:     fy,
	}
}

func tgrntComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tgrntMod(y, h)*w+tgrntMod(x, w)]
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

			nx := -gx * scaleX
			ny := gy * scaleY // OpenGL +Y up convention
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tgrntToByte(nx*0.5 + 0.5),
				G: tgrntToByte(ny*0.5 + 0.5),
				B: tgrntToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tgrntComputeAO(heightBuf, creviceBuf []float64, w, h int, style tgrntStyleSpec) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tgrntMod(y, h)*w+tgrntMod(x, w)]
	}

	n := min(w, h)
	r1 := tgrntMaxInt(1, n/128)
	r2 := tgrntMaxInt(2, n/48)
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
					occ += dh1
				}
				dh2 := sample(x+off[0]*r2, y+off[1]*r2) - hc
				if dh2 > 0 {
					occ += dh2 * 0.7
				}
			}
			occ /= float64(len(offsets))

			ao := tgrntClamp(1.0-occ*2.4-creviceBuf[idx]*style.creviceAOBias, 0.08, 1.0)
			img.SetGray(x, y, color.Gray{Y: tgrntToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tgrntComputeSeamDiff(img *image.NRGBA) float64 {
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

func tgrntWritePNG(path string, img image.Image) error {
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

func tgrntPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	xf := u * float64(px)
	yf := v * float64(py)
	x0 := tgrntMod(int(math.Floor(xf)), px)
	y0 := tgrntMod(int(math.Floor(yf)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	tx := xf - math.Floor(xf)
	ty := yf - math.Floor(yf)
	sx := tx * tx * tx * (tx*(tx*6-15) + 10)
	sy := ty * ty * ty * (ty*(ty*6-15) + 10)

	n00 := tgrntHashUnit(tgrntHash2D(x0, y0, seed))
	n10 := tgrntHashUnit(tgrntHash2D(x1, y0, seed))
	n01 := tgrntHashUnit(tgrntHash2D(x0, y1, seed))
	n11 := tgrntHashUnit(tgrntHash2D(x1, y1, seed))

	nx0 := tgrntLerp(n00, n10, sx)
	nx1 := tgrntLerp(n01, n11, sx)
	return tgrntLerp(nx0, nx1, sy)
}

func tgrntPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tgrntPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b97f4a7c15)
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

func tgrntPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (float64, float64, uint64, float64, float64) {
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

	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := tgrntMod(ix+ox, px)
			cy := tgrntMod(iy+oy, py)
			h := tgrntHash2D(cx, cy, seed)
			rx := 0.5 + (tgrntHashUnit(h^0x123456789abcdef0)-0.5)*jitter
			ry := 0.5 + (tgrntHashUnit(h^0xfedcba9876543210)-0.5)*jitter

			dx := float64(ox) + rx - fx
			dy := float64(oy) + ry - fy
			d := math.Hypot(dx, dy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestHash = h
				bestDX = dx
				bestDY = dy
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestHash, bestDX, bestDY
}

func tgrntHash2D(x, y int, seed uint64) uint64 {
	z := seed ^ (uint64(uint32(x)) * 0x9e3779b97f4a7c15) ^ (uint64(uint32(y)) * 0xbf58476d1ce4e5b9)
	return tgrntSplitMix64(z)
}

func tgrntSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tgrntHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tgrntCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgrntCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tgrntMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tgrntWrap01(x float64) float64 {
	r := x - math.Floor(x)
	if r >= 1.0 {
		return 0.0
	}
	return r
}

func tgrntMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tgrntClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tgrntLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgrntSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := tgrntClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func tgrntMixRGB(a, b tgrntRGB, t float64) tgrntRGB {
	return tgrntRGB{
		r: tgrntLerp(a.r, b.r, t),
		g: tgrntLerp(a.g, b.g, t),
		b: tgrntLerp(a.b, b.b, t),
	}
}

func tgrntScaleRGB(c tgrntRGB, s float64) tgrntRGB {
	return tgrntRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tgrntClampRGB(c tgrntRGB) tgrntRGB {
	return tgrntRGB{
		r: tgrntClamp(c.r, 0, 1),
		g: tgrntClamp(c.g, 0, 1),
		b: tgrntClamp(c.b, 0, 1),
	}
}

func tgrntLuma(c tgrntRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tgrntToByte(v float64) uint8 {
	clamped := tgrntClamp(v, 0, 1)
	return uint8(math.Round(clamped * 255.0))
}

func tgrntRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
