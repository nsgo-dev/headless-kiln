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

const (
	tmsrkxDefaultStyle  = "forest"
	tmsrkxDefaultSize   = 512
	tmsrkxMinSize       = 16
	tmsrkxMaxSize       = 4096
	tmsrkxDefaultRepeat = 3
	tmsrkxMinRepeat     = 1
	tmsrkxMaxRepeat     = 16
	tmsrkxDefaultWear   = 0.45
	tmsrkxMinWear       = 0.0
	tmsrkxMaxWear       = 1.0
	tmsrkxDefaultSeed   = int64(42)
)

var tmsrkxValidStyles = []string{"forest", "lichen", "stream"}

var TexmossrockCommand = &clikit.Command{
	Name:    "texmossrock",
	Summary: "Synthesize seamless procedural mossy granite boulder, lichen-crusted cliff stone, and wet stream-bed rock PBR textures",
	Define:  tmsrkxDefine,
}

type tmsrkxRGB struct {
	r, g, b float64
}

type tmsrkxOptions struct {
	OutDir  string
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tmsrkxRGB
	Wear    float64
	Seed    int64
}

type tmsrkxStyleSpec struct {
	name           string
	rockLight      tmsrkxRGB
	rockMid        tmsrkxRGB
	rockDark       tmsrkxRGB
	creviceColor   tmsrkxRGB
	organicA       tmsrkxRGB
	organicB       tmsrkxRGB
	accentColor    tmsrkxRGB
	baseRoughness  float64
	normalStrength float64
}

type tmsrkxReport struct {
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
	MeanHeight       float64 `json:"meanHeight"`
	OrganicCoverage  float64 `json:"organicCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmsrkxResult struct {
	clikit.Result
	tmsrkxReport
}

type tmsrkxMaps struct {
	albedo          *image.NRGBA
	normal          *image.NRGBA
	roughness       *image.Gray
	ao              *image.Gray
	height          *image.Gray
	meanLuma        float64
	meanRough       float64
	meanAO          float64
	meanHeight      float64
	organicCoverage float64
	seamDiff        float64
}

type tmsrkxSample struct {
	albedo  tmsrkxRGB
	height  float64
	rough   float64
	crevice float64
	organic float64
}

func tmsrkxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&styleStr, "style", tmsrkxDefaultStyle, "mossy rock material `style` (forest, lichen, stream)")
	size := clikit.SizeVar(fs, tmsrkxDefaultSize, tmsrkxMinSize, tmsrkxMaxSize)
	fs.IntVar(&repeat, "repeat", tmsrkxDefaultRepeat, fmt.Sprintf("rock formation `repeat` cells per tile (%d..%d)", tmsrkxMinRepeat, tmsrkxMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional rock base `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", tmsrkxDefaultWear, fmt.Sprintf("moss, lichen, and weathering `intensity` (%g..%g)", tmsrkxMinWear, tmsrkxMaxWear))
	fs.Int64Var(&seed, "seed", tmsrkxDefaultSeed, "deterministic integer `seed` for rock fracture and organic growth")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex mossrock takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex mossrock requires -o <directory>")
		}

		spec, err := tmsrkxResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tmsrkxCheckIntRange("repeat", repeat, tmsrkxMinRepeat, tmsrkxMaxRepeat); err != nil {
			return err
		}
		if err := tmsrkxCheckFloatRange("wear", wear, tmsrkxMinWear, tmsrkxMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		var (
			hasTint bool
			tintRGB tmsrkxRGB
		)
		if tintHex != "" {
			parsed, normHex, err := tmsrkxParseHexColor(tintHex)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			tintHex = normHex
		}

		opts := tmsrkxOptions{
			OutDir:  outDir,
			Style:   spec.name,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tintHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tmsrkxGenerateFiles(opts, spec)
		if err != nil {
			return err
		}

		doc := tmsrkxResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texmossrock"},
			tmsrkxReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, organic=%.4f, seam=%.4f)\n",
				report.Output, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.OrganicCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmsrkxResolveStyle(raw string) (tmsrkxStyleSpec, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "forest":
		return tmsrkxStyleSpec{
			name:           "forest",
			rockLight:      tmsrkxRGB{0.52, 0.50, 0.46},
			rockMid:        tmsrkxRGB{0.37, 0.35, 0.32},
			rockDark:       tmsrkxRGB{0.21, 0.20, 0.18},
			creviceColor:   tmsrkxRGB{0.08, 0.08, 0.06},
			organicA:       tmsrkxRGB{0.14, 0.33, 0.11}, // deep velvety emerald moss
			organicB:       tmsrkxRGB{0.31, 0.44, 0.15}, // sunlit olive moss cushion
			accentColor:    tmsrkxRGB{0.44, 0.49, 0.20}, // bright yellow-green moss tips
			baseRoughness:  0.70,
			normalStrength: 4.4,
		}, nil
	case "lichen":
		return tmsrkxStyleSpec{
			name:           "lichen",
			rockLight:      tmsrkxRGB{0.54, 0.55, 0.56},
			rockMid:        tmsrkxRGB{0.38, 0.40, 0.42},
			rockDark:       tmsrkxRGB{0.22, 0.24, 0.26},
			creviceColor:   tmsrkxRGB{0.07, 0.08, 0.09},
			organicA:       tmsrkxRGB{0.56, 0.64, 0.52}, // pale sage-green crustose lichen
			organicB:       tmsrkxRGB{0.73, 0.58, 0.24}, // golden-ochre lichen rosettes
			accentColor:    tmsrkxRGB{0.74, 0.77, 0.67}, // dry chalky lichen rim
			baseRoughness:  0.79,
			normalStrength: 4.8,
		}, nil
	case "stream":
		return tmsrkxStyleSpec{
			name:           "stream",
			rockLight:      tmsrkxRGB{0.26, 0.28, 0.30},
			rockMid:        tmsrkxRGB{0.16, 0.18, 0.20},
			rockDark:       tmsrkxRGB{0.09, 0.10, 0.12},
			creviceColor:   tmsrkxRGB{0.05, 0.07, 0.08},
			organicA:       tmsrkxRGB{0.07, 0.21, 0.11}, // saturated dark aquatic moss
			organicB:       tmsrkxRGB{0.13, 0.31, 0.16}, // damp emerald stream tuft
			accentColor:    tmsrkxRGB{0.18, 0.25, 0.26}, // wet slate mineral sheen
			baseRoughness:  0.29,
			normalStrength: 3.8,
		}, nil
	default:
		return tmsrkxStyleSpec{}, fmt.Errorf("expected forest, lichen, or stream, got %q", raw)
	}
}

func tmsrkxGenerateFiles(opts tmsrkxOptions, spec tmsrkxStyleSpec) (tmsrkxReport, error) {
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tmsrkxReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	maps := tmsrkxSynthesize(opts, spec)

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	if err := tmsrkxWritePNG(albedoPath, maps.albedo); err != nil {
		return tmsrkxReport{}, err
	}
	if err := tmsrkxWritePNG(normalPath, maps.normal); err != nil {
		return tmsrkxReport{}, err
	}
	if err := tmsrkxWritePNG(roughPath, maps.roughness); err != nil {
		return tmsrkxReport{}, err
	}
	if err := tmsrkxWritePNG(aoPath, maps.ao); err != nil {
		return tmsrkxReport{}, err
	}
	if err := tmsrkxWritePNG(heightPath, maps.height); err != nil {
		return tmsrkxReport{}, err
	}

	report := tmsrkxReport{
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
		MeanLuminance:    tmsrkxRound4(maps.meanLuma),
		MeanRoughness:    tmsrkxRound4(maps.meanRough),
		MeanAO:           tmsrkxRound4(maps.meanAO),
		MeanHeight:       tmsrkxRound4(maps.meanHeight),
		OrganicCoverage:  tmsrkxRound4(maps.organicCoverage),
		SeamlessEdgeDiff: tmsrkxRound4(maps.seamDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tmsrkxSynthesize(opts tmsrkxOptions, spec tmsrkxStyleSpec) tmsrkxMaps {
	w, h := opts.Width, opts.Height
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, w*h)
	creviceBuf := make([]float64, w*h)

	var sumLuma, sumRough, sumHeight, sumOrganic float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tmsrkxEvaluatePixel(u, v, opts, spec)

			idx := y*w + x
			heightBuf[idx] = s.height
			creviceBuf[idx] = s.crevice

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmsrkxToByte(s.albedo.r),
				G: tmsrkxToByte(s.albedo.g),
				B: tmsrkxToByte(s.albedo.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tmsrkxToByte(s.rough)})
			heightImg.SetGray(x, y, color.Gray{Y: tmsrkxToByte(s.height)})

			sumLuma += tmsrkxLuma(s.albedo)
			sumRough += s.rough
			sumHeight += s.height
			sumOrganic += s.organic
		}
	}

	normalImg := tmsrkxComputeNormals(heightBuf, w, h, spec.normalStrength)
	aoImg, meanAO := tmsrkxComputeAO(heightBuf, creviceBuf, w, h)
	seamDiff := tmsrkxComputeSeamDiff(heightBuf, w, h)

	total := float64(w * h)
	return tmsrkxMaps{
		albedo:          albedoImg,
		normal:          normalImg,
		roughness:       roughImg,
		ao:              aoImg,
		height:          heightImg,
		meanLuma:        sumLuma / total,
		meanRough:       sumRough / total,
		meanAO:          meanAO,
		meanHeight:      sumHeight / total,
		organicCoverage: sumOrganic / total,
		seamDiff:        seamDiff,
	}
}

func tmsrkxEvaluatePixel(u, v float64, opts tmsrkxOptions, spec tmsrkxStyleSpec) tmsrkxSample {
	u = tmsrkxWrap01(u)
	v = tmsrkxWrap01(v)

	seed := uint64(opts.Seed) ^ 0x51a7c93d2f8b4e61
	rep := opts.Repeat
	wear := opts.Wear

	switch spec.name {
	case "lichen":
		return tmsrkxEvalLichen(u, v, rep, wear, seed, opts, spec)
	case "stream":
		return tmsrkxEvalStream(u, v, rep, wear, seed, opts, spec)
	default:
		return tmsrkxEvalForest(u, v, rep, wear, seed, opts, spec)
	}
}

func tmsrkxEvalForest(u, v float64, rep int, wear float64, seed uint64, opts tmsrkxOptions, spec tmsrkxStyleSpec) tmsrkxSample {
	// Domain warp for natural fractured granite outlines.
	wx := (tmsrkxFBM(u, v, rep*2, rep*2, 4, seed+101) - 0.5) * 0.065
	wy := (tmsrkxFBM(u, v, rep*2, rep*2, 4, seed+211) - 0.5) * 0.065
	wu := tmsrkxWrap01(u + wx)
	wv := tmsrkxWrap01(v + wy)

	// Primary granite boulders / fractured rock plates via periodic Voronoi.
	f1, f2, cellHash, _, dy := tmsrkxVoronoi(wu, wv, rep, rep, seed+307)
	edgeDist := f2 - f1
	cellRand := tmsrkxHashUnit(cellHash)
	cellSlope := tmsrkxHashUnit(tmsrkxSplitMix64(cellHash ^ 0x9e3779b9))

	// Secondary fractures splitting larger granite blocks.
	sf1, sf2, _, _, _ := tmsrkxVoronoi(wu, wv, rep*2, rep*2, seed+419)
	subEdge := sf2 - sf1
	fineCrack := 1.0 - tmsrkxSmoothstep(0.012, 0.055+0.03*wear, subEdge)

	// Primary crevice valley between boulders.
	crevice := 1.0 - tmsrkxSmoothstep(0.02, 0.16, edgeDist)
	crevice = tmsrkxClamp(crevice+fineCrack*(0.38+0.30*wear), 0, 1)

	// Angular granite facet profile + ridged rock relief + micro-grain.
	dome := tmsrkxSmoothstep(0.0, 0.42, edgeDist)
	ridge := tmsrkxRidgedFBM(u, v, rep*2, rep*2, 4, seed+521)
	graniteGrain := tmsrkxFBM(u, v, rep*8, rep*8, 3, seed+631)
	speckle := tmsrkxValueNoise(u, v, rep*16, rep*16, seed+743)

	rockH := 0.22 + 0.36*dome + 0.16*ridge + 0.08*(cellRand-0.5) + 0.05*(graniteGrain-0.5)
	rockH -= 0.28*crevice + 0.07*fineCrack
	rockH = tmsrkxClamp(rockH, 0.02, 0.92)

	// Granite mineral albedo (grey-brown stone with quartz & biotite flecks).
	rockBase := tmsrkxMixRGB(spec.rockDark, spec.rockMid, tmsrkxClamp(0.35+0.5*cellRand+0.25*ridge, 0, 1))
	rockBase = tmsrkxMixRGB(rockBase, spec.rockLight, tmsrkxSmoothstep(0.55, 0.88, graniteGrain)*0.45)
	if speckle > 0.72 {
		// Pale quartz flecks
		rockBase = tmsrkxMixRGB(rockBase, spec.rockLight, 0.32)
	} else if speckle < 0.24 {
		// Dark biotite mica grains
		rockBase = tmsrkxMixRGB(rockBase, spec.rockDark, 0.36)
	}
	if opts.HasTint {
		rockBase = tmsrkxApplyTint(rockBase, opts.TintRGB, 0.55)
	}
	rockBase = tmsrkxMixRGB(rockBase, spec.creviceColor, crevice*0.72)

	// Velvety emerald-and-olive moss cushions accumulating on upper facets and crevices.
	mossMacro := tmsrkxFBM(u, v, rep*2, rep*2, 4, seed+857)
	mossTuft := tmsrkxFBM(u, v, rep*6, rep*6, 3, seed+971)
	mossMicro := tmsrkxValueNoise(u, v, rep*14, rep*14, seed+1087)

	// Upward-facing facet bias (upper half of each boulder cell + sheltered crevices).
	upperFacet := tmsrkxSmoothstep(0.32, -0.35, dy) * (0.55 + 0.45*cellSlope)
	mossSignal := 0.42*mossMacro + 0.28*upperFacet + 0.30*crevice + 0.18*(mossTuft-0.5)
	threshold := tmsrkxLerp(0.76, 0.34, wear)
	mossMask := tmsrkxSmoothstep(threshold-0.14, threshold+0.12, mossSignal)
	if wear <= 0.001 {
		mossMask = 0
	}

	// Cushion elevation and velvety micro-bump on moss patches.
	mossCushion := mossMask * (0.11 + 0.07*mossTuft + 0.03*mossMicro)
	finalH := tmsrkxClamp(rockH+mossCushion, 0.01, 0.99)

	// Lush moss color variation: deep emerald shadows, olive body, bright mossy tips.
	mossCol := tmsrkxMixRGB(spec.organicA, spec.organicB, tmsrkxClamp(0.25+0.65*mossTuft+0.2*upperFacet, 0, 1))
	mossCol = tmsrkxMixRGB(mossCol, spec.accentColor, tmsrkxSmoothstep(0.60, 0.92, mossTuft*0.7+mossMicro*0.3)*0.45)
	// Slightly darker velvety rim where moss meets bare rock.
	mossEdge := mossMask * (1.0 - mossMask) * 4.0
	mossCol = tmsrkxScaleRGB(mossCol, 1.0-0.16*mossEdge)

	albedo := tmsrkxMixRGB(rockBase, mossCol, mossMask)

	// High matte roughness on velvety moss (0.88..0.96) vs mid-rough mineral granite (0.60..0.78).
	rockRough := spec.baseRoughness + 0.08*(graniteGrain-0.5) + 0.12*crevice - 0.06*tmsrkxSmoothstep(0.65, 0.95, ridge)
	mossRough := 0.90 + 0.05*mossMicro - 0.03*mossTuft
	rough := tmsrkxLerp(rockRough, mossRough, mossMask)

	return tmsrkxSample{
		albedo:  tmsrkxClampRGB(albedo),
		height:  finalH,
		rough:   tmsrkxClamp(rough, 0.04, 0.98),
		crevice: tmsrkxClamp(crevice*(1.0-0.35*mossMask), 0, 1),
		organic: mossMask,
	}
}

func tmsrkxEvalLichen(u, v float64, rep int, wear float64, seed uint64, opts tmsrkxOptions, spec tmsrkxStyleSpec) tmsrkxSample {
	// Layered highland slate cleavage: anisotropic horizontal strata warped by FBM.
	strataWarp := (tmsrkxFBM(u, v, rep*2, rep*2, 4, seed+113) - 0.5) * 0.14
	layers := rep * 2
	layerPhase := tmsrkxWrap01(v+strataWarp)*float64(layers) + 0.5
	layerIdx := tmsrkxMod(int(math.Floor(layerPhase)), layers)
	layerFrac := layerPhase - math.Floor(layerPhase)

	// Continuous stepped shelf cleavage profile tapering cleanly into each horizontal fissure.
	shelf := tmsrkxSmoothstep(0.0, 0.20, layerFrac) * (1.0 - tmsrkxSmoothstep(0.82, 1.0, layerFrac))
	strataFissure := 1.0 - tmsrkxSmoothstep(0.0, 0.09, math.Min(layerFrac, 1.0-layerFrac))
	layerRand := tmsrkxHashUnit(tmsrkxHash2D(layerIdx, 17, seed+227))

	// Angular vertical/diagonal cliff fractures via warped Voronoi.
	wx := (tmsrkxFBM(u, v, rep*2, rep*2, 3, seed+331) - 0.5) * 0.05
	wy := (tmsrkxFBM(u, v, rep*2, rep*2, 3, seed+443) - 0.5) * 0.04
	f1, f2, cellHash, _, _ := tmsrkxVoronoi(tmsrkxWrap01(u+wx), tmsrkxWrap01(v+wy), rep, rep*2, seed+557)
	edgeDist := f2 - f1
	cellRand := tmsrkxHashUnit(cellHash)

	fractureLine := 1.0 - tmsrkxSmoothstep(0.01, 0.065+0.025*wear, edgeDist)
	crevice := tmsrkxClamp(math.Max(fractureLine, strataFissure*0.85), 0, 1)

	slateGrain := tmsrkxFBM(u, v, rep*4, rep*8, 4, seed+661)
	microRough := tmsrkxValueNoise(u, v, rep*14, rep*14, seed+773)

	rockH := 0.28 + 0.24*shelf + 0.16*tmsrkxSmoothstep(0.02, 0.35, edgeDist) + 0.10*shelf*(layerRand-0.5) + 0.08*(slateGrain-0.5)
	rockH -= 0.30*fractureLine + 0.16*strataFissure
	rockH = tmsrkxClamp(rockH, 0.02, 0.94)

	// Highland slate cliff albedo with cool grey mineral layering.
	rockBase := tmsrkxMixRGB(spec.rockDark, spec.rockMid, tmsrkxClamp(0.25+0.55*layerRand+0.25*cellRand, 0, 1))
	rockBase = tmsrkxMixRGB(rockBase, spec.rockLight, tmsrkxSmoothstep(0.45, 0.85, shelf*0.6+slateGrain*0.4)*0.48)
	if opts.HasTint {
		rockBase = tmsrkxApplyTint(rockBase, opts.TintRGB, 0.55)
	}
	rockBase = tmsrkxMixRGB(rockBase, spec.creviceColor, crevice*0.82)

	// Crustose lichen rosettes: radial cellular colonies warped by fine noise.
	lwx := (tmsrkxFBM(u, v, rep*5, rep*5, 3, seed+881) - 0.5) * 0.04
	lwy := (tmsrkxFBM(u, v, rep*5, rep*5, 3, seed+991) - 0.5) * 0.04
	lu := tmsrkxWrap01(u + lwx)
	lv := tmsrkxWrap01(v + lwy)

	// Pale sage-green crustose lichen colonies.
	sageF1, _, sageHash, _, _ := tmsrkxVoronoi(lu, lv, rep*3, rep*3, seed+1103)
	sagePresence := tmsrkxHashUnit(sageHash)
	sageRadius := (0.14 + 0.24*wear) * (0.55 + 0.65*sagePresence)
	sagePatch := 0.0
	if sagePresence > tmsrkxLerp(0.85, 0.22, wear) && wear > 0.001 {
		sagePatch = (1.0 - tmsrkxSmoothstep(sageRadius*0.58, sageRadius, sageF1)) * (1.0 - crevice*0.85)
	}
	sageRim := tmsrkxSmoothstep(sageRadius*0.45, sageRadius*0.82, sageF1) * sagePatch

	// Golden-ochre lichen rosettes (slightly smaller, concentrated on exposed shelves).
	ochreF1, _, ochreHash, _, _ := tmsrkxVoronoi(lu, lv, rep*4, rep*4, seed+1217)
	ochrePresence := tmsrkxHashUnit(ochreHash)
	ochreRadius := (0.11 + 0.21*wear) * (0.50 + 0.65*ochrePresence)
	ochrePatch := 0.0
	if ochrePresence > tmsrkxLerp(0.88, 0.34, wear) && wear > 0.001 {
		ochrePatch = (1.0 - tmsrkxSmoothstep(ochreRadius*0.55, ochreRadius, ochreF1)) * (1.0 - crevice*0.90)
	}

	// Blend lichen rosettes onto the rock.
	sageCol := tmsrkxMixRGB(spec.organicA, spec.accentColor, 0.35*sageRim+0.20*microRough)
	ochreCol := tmsrkxMixRGB(spec.organicB, spec.accentColor, 0.25*(1.0-ochreF1/math.Max(ochreRadius, 0.01))+0.15*microRough)

	albedo := tmsrkxMixRGB(rockBase, sageCol, sagePatch)
	albedo = tmsrkxMixRGB(albedo, ochreCol, ochrePatch*0.92)

	lichenMask := tmsrkxClamp(math.Max(sagePatch, ochrePatch), 0, 1)
	// Crustose lichen sits as a thin crusty layer on top of cliff stone.
	finalH := tmsrkxClamp(rockH+lichenMask*(0.03+0.025*microRough), 0.01, 0.99)

	// Dry slate roughness with slightly chalkier crustose lichen and rougher fractures.
	rockRough := spec.baseRoughness + 0.07*(slateGrain-0.5) + 0.10*crevice
	lichenRough := 0.87 + 0.06*microRough
	rough := tmsrkxLerp(rockRough, lichenRough, lichenMask)

	return tmsrkxSample{
		albedo:  tmsrkxClampRGB(albedo),
		height:  finalH,
		rough:   tmsrkxClamp(rough, 0.04, 0.98),
		crevice: crevice,
		organic: lichenMask,
	}
}

func tmsrkxEvalStream(u, v float64, rep int, wear float64, seed uint64, opts tmsrkxOptions, spec tmsrkxStyleSpec) tmsrkxSample {
	// Gentle organic domain warp for water-worn river boulders.
	wx := (tmsrkxFBM(u, v, rep*2, rep*2, 3, seed+137) - 0.5) * 0.055
	wy := (tmsrkxFBM(u, v, rep*2, rep*2, 3, seed+251) - 0.5) * 0.055
	wu := tmsrkxWrap01(u + wx)
	wv := tmsrkxWrap01(v + wy)

	f1, f2, cellHash, _, dy := tmsrkxVoronoi(wu, wv, rep, rep, seed+367)
	edgeDist := f2 - f1
	cellRand := tmsrkxHashUnit(cellHash)
	cellTone := tmsrkxHashUnit(tmsrkxSplitMix64(cellHash ^ 0xa5a5a5a5))

	// Rounded river-smoothed pillow profile.
	pillow := math.Pow(tmsrkxSmoothstep(0.01, 0.44, edgeDist), 0.72)
	waterCrevice := 1.0 - tmsrkxSmoothstep(0.015, 0.17, edgeDist)

	// Smooth water-eroded undulations and fine wet mineral grain.
	eroded := tmsrkxFBM(u, v, rep*3, rep*3, 3, seed+479)
	mineralGrain := tmsrkxFBM(u, v, rep*10, rep*10, 3, seed+593)
	pebbleBed := tmsrkxFBM(u, v, rep*8, rep*8, 3, seed+709)

	rockH := 0.14 + 0.58*pillow + 0.09*(cellRand-0.5) + 0.06*(eroded-0.5) + 0.02*(mineralGrain-0.5)
	// Crevices pool down to a flat glossy water-sheen bed with subtle submerged pebbles.
	waterLevel := 0.16 + 0.03*pebbleBed
	rockH = tmsrkxLerp(rockH, waterLevel, waterCrevice*0.85)
	rockH = tmsrkxClamp(rockH, 0.03, 0.95)

	// Dark wet river-stone albedo (physically darkened by moisture).
	rockBase := tmsrkxMixRGB(spec.rockDark, spec.rockMid, tmsrkxClamp(0.25+0.55*cellTone+0.20*eroded, 0, 1))
	rockBase = tmsrkxMixRGB(rockBase, spec.rockLight, tmsrkxSmoothstep(0.55, 0.90, pillow*0.7+mineralGrain*0.3)*0.45)
	rockBase = tmsrkxMixRGB(rockBase, spec.accentColor, tmsrkxSmoothstep(0.65, 0.92, eroded)*0.22)
	if opts.HasTint {
		rockBase = tmsrkxApplyTint(rockBase, opts.TintRGB, 0.50)
	}
	rockBase = tmsrkxMixRGB(rockBase, spec.creviceColor, waterCrevice*0.70)

	// Saturated dark-green aquatic moss tufts clinging to boulder shoulders and damp crevices.
	aquaticNoise := tmsrkxFBM(u, v, rep*3, rep*3, 4, seed+823)
	tuftDetail := tmsrkxFBM(u, v, rep*9, rep*9, 3, seed+941)
	shoulder := tmsrkxSmoothstep(0.03, 0.14, edgeDist) * (1.0 - tmsrkxSmoothstep(0.18, 0.36, edgeDist))
	downstreamBias := tmsrkxSmoothstep(-0.35, 0.35, dy)
	mossSignal := 0.40*aquaticNoise + 0.36*shoulder + 0.24*waterCrevice + 0.14*downstreamBias + 0.14*(tuftDetail-0.5)
	threshold := tmsrkxLerp(0.80, 0.42, wear)
	mossMask := tmsrkxSmoothstep(threshold-0.12, threshold+0.10, mossSignal)
	if wear <= 0.001 {
		mossMask = 0
	}

	mossCol := tmsrkxMixRGB(spec.organicA, spec.organicB, tmsrkxClamp(0.25+0.65*tuftDetail+0.20*shoulder, 0, 1))
	albedo := tmsrkxMixRGB(rockBase, mossCol, mossMask)

	finalH := tmsrkxClamp(rockH+mossMask*(0.045+0.03*tuftDetail), 0.02, 0.98)

	// Low roughness on wet smoothed boulders (~0.22..0.38), glossy water sheen in crevices (~0.07..0.15),
	// damp mid-low roughness on saturated aquatic moss (~0.36..0.52).
	wetRockRough := spec.baseRoughness + 0.07*(mineralGrain-0.5) - 0.05*pillow
	waterSheenRough := 0.08 + 0.04*pebbleBed
	rockRough := tmsrkxLerp(wetRockRough, waterSheenRough, waterCrevice)
	aquaticMossRough := 0.42 + 0.08*tuftDetail - 0.06*waterCrevice
	rough := tmsrkxLerp(rockRough, aquaticMossRough, mossMask)

	return tmsrkxSample{
		albedo:  tmsrkxClampRGB(albedo),
		height:  finalH,
		rough:   tmsrkxClamp(rough, 0.04, 0.98),
		crevice: tmsrkxClamp(waterCrevice*0.85, 0, 1),
		organic: mossMask,
	}
}

func tmsrkxComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := max(strength*float64(w)/512.0, 0.8)
	scaleY := max(strength*float64(h)/512.0, 0.8)

	for y := 0; y < h; y++ {
		ym1 := tmsrkxMod(y-1, h)
		yp1 := tmsrkxMod(y+1, h)
		for x := 0; x < w; x++ {
			xm1 := tmsrkxMod(x-1, w)
			xp1 := tmsrkxMod(x+1, w)

			tl := heightBuf[ym1*w+xm1]
			tc := heightBuf[ym1*w+x]
			tr := heightBuf[ym1*w+xp1]
			ml := heightBuf[y*w+xm1]
			mr := heightBuf[y*w+xp1]
			bl := heightBuf[yp1*w+xm1]
			bc := heightBuf[yp1*w+x]
			br := heightBuf[yp1*w+xp1]

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * scaleX
			ny := -dy * scaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tmsrkxToByte(nx*0.5 + 0.5),
				G: tmsrkxToByte(ny*0.5 + 0.5),
				B: tmsrkxToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tmsrkxComputeAO(heightBuf, creviceBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	// The occlusion radii are isotropic in pixels, so they follow the shorter side.
	m := min(w, h)
	r1 := tmsrkxMaxInt(1, m/128)
	r2 := tmsrkxMaxInt(2, m/48)
	r3 := tmsrkxMaxInt(3, m/24)
	radii := [3]int{r1, r2, r3}
	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := heightBuf[idx]
			var occ float64
			for _, rad := range radii {
				var ringOcc float64
				for _, d := range dirs {
					sx := tmsrkxMod(x+d[0]*rad, w)
					sy := tmsrkxMod(y+d[1]*rad, h)
					dh := heightBuf[sy*w+sx] - h0
					if dh > 0 {
						ringOcc += tmsrkxClamp(dh*2.6, 0, 1)
					}
				}
				occ += ringOcc / float64(len(dirs))
			}
			occ /= float64(len(radii))

			ao := 1.0 - 0.55*occ - 0.34*creviceBuf[idx]
			ao = tmsrkxClamp(ao, 0.08, 1.0)
			img.SetGray(x, y, color.Gray{Y: tmsrkxToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tmsrkxComputeSeamDiff(heightBuf []float64, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		sum += math.Abs(heightBuf[y*w] - heightBuf[y*w+(w-1)])
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(heightBuf[x] - heightBuf[(h-1)*w+x])
	}
	return sum / float64(w+h)
}

func tmsrkxFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tmsrkxValueNoise(u, v, fx, fy, seed+uint64(i)*1009)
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

func tmsrkxRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		n := tmsrkxValueNoise(u, v, fx, fy, seed+uint64(i)*1301)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += amp * ridge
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

func tmsrkxValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tmsrkxWrap01(u) * float64(px)
	y := tmsrkxWrap01(v) * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tmsrkxMod(x0, px)
	ix1 := tmsrkxMod(x0+1, px)
	iy0 := tmsrkxMod(y0, py)
	iy1 := tmsrkxMod(y0+1, py)

	v00 := tmsrkxHashUnit(tmsrkxHash2D(ix0, iy0, seed))
	v10 := tmsrkxHashUnit(tmsrkxHash2D(ix1, iy0, seed))
	v01 := tmsrkxHashUnit(tmsrkxHash2D(ix0, iy1, seed))
	v11 := tmsrkxHashUnit(tmsrkxHash2D(ix1, iy1, seed))

	nx0 := tmsrkxLerp(v00, v10, sx)
	nx1 := tmsrkxLerp(v01, v11, sx)
	return tmsrkxLerp(nx0, nx1, sy)
}

func tmsrkxVoronoi(u, v float64, px, py int, seed uint64) (float64, float64, uint64, float64, float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tmsrkxWrap01(u) * float64(px)
	y := tmsrkxWrap01(v) * float64(py)
	cx := int(math.Floor(x))
	cy := int(math.Floor(y))

	f1 := 1e9
	f2 := 1e9
	var bestHash uint64
	var bestDX, bestDY float64

	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			nx := cx + ox
			ny := cy + oy
			wx := tmsrkxMod(nx, px)
			wy := tmsrkxMod(ny, py)
			h := tmsrkxHash2D(wx, wy, seed)
			jx := 0.14 + 0.72*tmsrkxHashUnit(h)
			jy := 0.14 + 0.72*tmsrkxHashUnit(tmsrkxSplitMix64(h^0x6c62272e07bb0142))
			dx := float64(nx) + jx - x
			dy := float64(ny) + jy - y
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

func tmsrkxApplyTint(base, tint tmsrkxRGB, strength float64) tmsrkxRGB {
	luma := tmsrkxLuma(base)
	tintLuma := math.Max(tmsrkxLuma(tint), 0.08)
	scale := tmsrkxClamp(luma/tintLuma, 0.35, 1.85)
	tinted := tmsrkxClampRGB(tmsrkxScaleRGB(tint, scale))
	return tmsrkxMixRGB(base, tinted, strength)
}

func tmsrkxParseHexColor(raw string) (tmsrkxRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tmsrkxRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tmsrkxRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tmsrkxRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tmsrkxWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tmsrkxHash2D(x, y int, seed uint64) uint64 {
	z := seed ^ (uint64(uint32(x)) * 0x9e3779b97f4a7c15) ^ (uint64(uint32(y)) * 0xbf58476d1ce4e5b9)
	return tmsrkxSplitMix64(z)
}

func tmsrkxSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tmsrkxHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tmsrkxCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmsrkxCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tmsrkxMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmsrkxWrap01(x float64) float64 {
	r := x - math.Floor(x)
	if r >= 1.0 {
		return 0.0
	}
	return r
}

func tmsrkxMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tmsrkxClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmsrkxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmsrkxSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := tmsrkxClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tmsrkxMixRGB(a, b tmsrkxRGB, t float64) tmsrkxRGB {
	return tmsrkxRGB{
		r: tmsrkxLerp(a.r, b.r, t),
		g: tmsrkxLerp(a.g, b.g, t),
		b: tmsrkxLerp(a.b, b.b, t),
	}
}

func tmsrkxScaleRGB(c tmsrkxRGB, s float64) tmsrkxRGB {
	return tmsrkxRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tmsrkxClampRGB(c tmsrkxRGB) tmsrkxRGB {
	return tmsrkxRGB{
		r: tmsrkxClamp(c.r, 0, 1),
		g: tmsrkxClamp(c.g, 0, 1),
		b: tmsrkxClamp(c.b, 0, 1),
	}
}

func tmsrkxLuma(c tmsrkxRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.722e-1*c.b
}

func tmsrkxToByte(v float64) uint8 {
	return uint8(math.Round(tmsrkxClamp(v, 0, 1) * 255.0))
}

func tmsrkxRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
