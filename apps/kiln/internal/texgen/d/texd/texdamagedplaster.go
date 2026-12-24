package texd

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

var TexdamagedplasterCommand = &clikit.Command{
	Name:    "texdamagedplaster",
	Summary: "Synthesize seamless procedural peeling stucco, cracked lime plaster over wood lath, and weathered terracotta plaster PBR textures",
	Define:  tdmplDefine,
}

const (
	tdmplDefaultStyle  = "brick"
	tdmplDefaultSize   = 512
	tdmplMinSize       = 16
	tdmplMaxSize       = 2048
	tdmplDefaultRepeat = 4
	tdmplMinRepeat     = 1
	tdmplMaxRepeat     = 32
	tdmplDefaultTint   = "natural"
	tdmplDefaultWear   = 0.38
	tdmplMinWear       = 0.0
	tdmplMaxWear       = 1.0
	tdmplDefaultSeed   = int64(42)
)

var (
	tdmplValidStyles = []string{"brick", "lath", "stucco"}
	tdmplValidTints  = []string{"natural", "ochre", "terracotta", "chalk", "sage", "slate"}
)

type tdmplRGB struct {
	r, g, b float64
}

type tdmplTintSpec struct {
	name   string
	custom bool
	color  tdmplRGB
}

type tdmplStyleSpec struct {
	name           string
	plasterA       tdmplRGB
	plasterB       tdmplRGB
	undercoat      tdmplRGB
	subA           tdmplRGB
	subB           tdmplRGB
	cavityColor    tdmplRGB
	stainColor     tdmplRGB
	plasterRough   float64
	underRough     float64
	subRough       float64
	cavityRough    float64
	normalStrength float64
}

type tdmplOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   tdmplTintSpec
	Wear   float64
	Seed   int64
}

type tdmplOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tdmplReport struct {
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

type tdmplResult struct {
	clikit.Result
	tdmplReport
}

type tdmplMaps struct {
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

type tdmplPixelSample struct {
	albedo    tdmplRGB
	height    float64
	roughness float64
	cavity    float64 // 0 on intact plaster, 1 in deep mortar/lath gaps/cracks
}

type tdmplBrickCell struct {
	brickMask float64
	bevel     float64
	edgeDist  float64
	blockHash uint64
	localU    float64
	localV    float64
}

type tdmplSpallField struct {
	intactMask    float64 // 1 = intact top plaster, 0 = spalled away
	undercoatMask float64 // 1 in exposed sandy brown-coat collar around spall rim
	rimMask       float64 // 1 along the crisp slightly-lifted peel edge
	dampHalo      float64 // 1 in moisture-darkened zone bordering spalled cavities
	crackMask     float64 // 1 inside hairline/branching plaster cracks
}

func tdmplDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", tdmplDefaultStyle, "damaged plaster material `style` ("+strings.Join(tdmplValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tdmplDefaultSize, tdmplMinSize, tdmplMaxSize)
	fs.IntVar(&repeat, "repeat", tdmplDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", tdmplMinRepeat, tdmplMaxRepeat))
	fs.StringVar(&tintStr, "tint", tdmplDefaultTint, "plaster color `tint` ("+strings.Join(tdmplValidTints, ", ")+", or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tdmplDefaultWear, fmt.Sprintf("plaster spalling and peeling `wear` factor (%g..%g)", tdmplMinWear, tdmplMaxWear))
	fs.Int64Var(&seed, "seed", tdmplDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex damagedplaster takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex damagedplaster requires -o <dir-or-file.png>")
		}

		spec, err := tdmplResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		tint, err := tdmplResolveTint(tintStr)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tdmplCheckIntRange("repeat", repeat, tdmplMinRepeat, tdmplMaxRepeat); err != nil {
			return err
		}
		if err := tdmplCheckFloatRange("wear", wear, tdmplMinWear, tdmplMaxWear); err != nil {
			return err
		}

		opts := tdmplOptions{
			Style:  spec.name,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		paths, err := tdmplResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tdmplSynthesize(opts, spec)
		if err := tdmplWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tdmplWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tdmplWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tdmplWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tdmplWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tdmplReport{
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
			MeanLuminance:    tdmplRound4(maps.meanLuma),
			MeanRoughness:    tdmplRound4(maps.meanRough),
			MeanAO:           tdmplRound4(maps.meanAO),
			SeamlessEdgeDiff: tdmplRound4(maps.seamDiff),
		}

		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tdmplResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texdamagedplaster"},
			tdmplReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat,
				report.Tint, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdmplResolveStyle(raw string) (tdmplStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "brick":
		// Aged European warm cream-ochre stucco peeling over weathered red clay brick patches.
		return tdmplStyleSpec{
			name:           "brick",
			plasterA:       tdmplRGB{0.84, 0.78, 0.67},
			plasterB:       tdmplRGB{0.73, 0.66, 0.55},
			undercoat:      tdmplRGB{0.62, 0.57, 0.49},
			subA:           tdmplRGB{0.58, 0.25, 0.17},
			subB:           tdmplRGB{0.43, 0.18, 0.12},
			cavityColor:    tdmplRGB{0.48, 0.44, 0.38},
			stainColor:     tdmplRGB{0.46, 0.42, 0.34},
			plasterRough:   0.78,
			underRough:     0.91,
			subRough:       0.80,
			cavityRough:    0.94,
			normalStrength: 3.6,
		}, nil
	case "lath":
		// Abandoned interior cracked pale lime plaster over exposed horizontal wood lath strips.
		return tdmplStyleSpec{
			name:           "lath",
			plasterA:       tdmplRGB{0.81, 0.80, 0.75},
			plasterB:       tdmplRGB{0.68, 0.67, 0.62},
			undercoat:      tdmplRGB{0.56, 0.53, 0.47},
			subA:           tdmplRGB{0.44, 0.33, 0.22},
			subB:           tdmplRGB{0.31, 0.23, 0.15},
			cavityColor:    tdmplRGB{0.14, 0.12, 0.10},
			stainColor:     tdmplRGB{0.42, 0.43, 0.36},
			plasterRough:   0.85,
			underRough:     0.93,
			subRough:       0.87,
			cavityRough:    0.97,
			normalStrength: 4.1,
		}, nil
	case "stucco":
		// Mediterranean sun-baked weathered terracotta lime plaster with chalky flaked underlayers.
		return tdmplStyleSpec{
			name:           "stucco",
			plasterA:       tdmplRGB{0.79, 0.49, 0.34},
			plasterB:       tdmplRGB{0.70, 0.40, 0.26},
			undercoat:      tdmplRGB{0.84, 0.75, 0.59},
			subA:           tdmplRGB{0.75, 0.65, 0.50},
			subB:           tdmplRGB{0.62, 0.53, 0.40},
			cavityColor:    tdmplRGB{0.44, 0.35, 0.26},
			stainColor:     tdmplRGB{0.89, 0.86, 0.79},
			plasterRough:   0.69,
			underRough:     0.85,
			subRough:       0.89,
			cavityRough:    0.93,
			normalStrength: 2.8,
		}, nil
	default:
		return tdmplStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(tdmplValidStyles, ", "))
	}
}

func tdmplResolveTint(raw string) (tdmplTintSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "natural":
		return tdmplTintSpec{name: "natural", custom: false}, nil
	case "ochre":
		return tdmplTintSpec{name: "ochre", custom: true, color: tdmplRGB{0.85, 0.65, 0.36}}, nil
	case "terracotta":
		return tdmplTintSpec{name: "terracotta", custom: true, color: tdmplRGB{0.79, 0.43, 0.29}}, nil
	case "chalk":
		return tdmplTintSpec{name: "chalk", custom: true, color: tdmplRGB{0.91, 0.89, 0.84}}, nil
	case "sage":
		return tdmplTintSpec{name: "sage", custom: true, color: tdmplRGB{0.60, 0.66, 0.59}}, nil
	case "slate":
		return tdmplTintSpec{name: "slate", custom: true, color: tdmplRGB{0.49, 0.52, 0.55}}, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return tdmplTintSpec{}, fmt.Errorf("invalid hex tint %q", raw)
		}
		return tdmplTintSpec{
			name:   s,
			custom: true,
			color: tdmplRGB{
				r: float64((v>>16)&0xff) / 255.0,
				g: float64((v>>8)&0xff) / 255.0,
				b: float64(v&0xff) / 255.0,
			},
		}, nil
	}
	return tdmplTintSpec{}, fmt.Errorf("unknown tint %q (want one of: %s, or #RRGGBB)", raw, strings.Join(tdmplValidTints, ", "))
}

func tdmplResolvePaths(out string) (tdmplOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return tdmplOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := out[:len(out)-len(filepath.Ext(out))]
		return tdmplOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return tdmplOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tdmplOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tdmplSynthesize(opts tdmplOptions, spec tdmplStyleSpec) tdmplMaps {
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
			sample := tdmplEvaluatePixel(u, v, opts, spec)

			idx := y*w + x
			heightBuf[idx] = sample.height
			cavityBuf[idx] = sample.cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tdmplToByte(sample.albedo.r),
				G: tdmplToByte(sample.albedo.g),
				B: tdmplToByte(sample.albedo.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tdmplToByte(sample.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tdmplToByte(sample.height)})

			sumLuma += tdmplLuma(sample.albedo)
			sumRough += sample.roughness
		}
	}

	normalImg := tdmplComputeNormals(heightBuf, w, h, spec.normalStrength)
	aoImg, meanAO := tdmplComputeAO(heightBuf, cavityBuf, w, h)
	seamDiff := tdmplComputeSeamDiff(albedoImg)

	total := float64(w * h)
	return tdmplMaps{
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

func tdmplEvaluatePixel(u, v float64, opts tdmplOptions, spec tdmplStyleSpec) tdmplPixelSample {
	var sample tdmplPixelSample
	switch spec.name {
	case "lath":
		sample = tdmplEvaluateLath(u, v, opts, spec)
	case "stucco":
		sample = tdmplEvaluateStucco(u, v, opts, spec)
	default:
		sample = tdmplEvaluateBrick(u, v, opts, spec)
	}

	if opts.Tint.custom {
		sample.albedo = tdmplApplyTint(sample.albedo, opts.Tint.color)
	}
	sample.albedo = tdmplClampRGB(sample.albedo)
	sample.height = tdmplClamp(sample.height, 0.0, 1.0)
	sample.roughness = tdmplClamp(sample.roughness, 0.08, 1.0)
	sample.cavity = tdmplClamp(sample.cavity, 0.0, 1.0)
	return sample
}

// tdmplEvaluateSpallField computes a strictly periodic, ragged multi-scale spalling mask,
// brown-coat collar, lifted peel rim, damp staining halo, and hairline shrinkage cracks.
func tdmplEvaluateSpallField(u, v float64, repeat int, wear float64, seed uint64) tdmplSpallField {
	baseFreq := tdmplMaxInt(2, repeat/2)
	detailFreq := tdmplMaxInt(6, repeat*2)

	// Domain-warped FBM drives organic irregular spall patches.
	wx := (tdmplPeriodicFBM(u, v, baseFreq*2, baseFreq*2, 3, seed^0x9e3779b97f4a7c15) - 0.5) * 0.14
	wy := (tdmplPeriodicFBM(u, v, baseFreq*2, baseFreq*2, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5) * 0.14
	wu := tdmplWrap01(u + wx)
	wv := tdmplWrap01(v + wy)

	macroPatch := tdmplPeriodicFBM(wu, wv, baseFreq, baseFreq, 4, seed^0x1337beef)
	midRagged := tdmplPeriodicFBM(u, v, detailFreq, detailFreq, 3, seed^0x517cc1b7)
	fineRagged := tdmplPeriodicFBM(u, v, detailFreq*3, detailFreq*3, 2, seed^0x6a09e667)

	// Voronoi fracture plates make peeling borders follow natural plaster cleavage lines.
	vF1, vF2, _, _, _ := tdmplPeriodicVoronoi(wu, wv, tdmplMaxInt(3, repeat), tdmplMaxInt(3, repeat), 0.85, seed^0xbb67ae85)
	edgeDist := vF2 - vF1

	// Combined spall potential in [0, 1]; higher values peel away first as wear increases.
	spallPotential := macroPatch*0.64 + midRagged*0.24 + fineRagged*0.12
	// Slightly bias peeling along fracture borders.
	spallPotential += (1.0 - tdmplSmoothstep(0.0, 0.18, edgeDist)) * 0.09

	// Map wear in [0, 1] to threshold: at wear=0 almost fully intact, at wear=1 mostly spalled.
	threshold := 0.86 - wear*0.64
	if wear <= 0.001 {
		threshold = 1.2
	}

	// Signed distance from spall boundary: positive = intact plaster, negative = spalled cavity.
	sd := threshold - spallPotential

	// Crisp plaster peel edge.
	intactMask := tdmplSmoothstep(-0.012, 0.014, sd)
	// Exposed sandy brown-coat collar just inside the spalled boundary.
	undercoatBand := (1.0 - intactMask) * tdmplSmoothstep(-0.085-0.02*wear, -0.010, sd)
	// Narrow slightly-lifted curl/rim on the intact plaster lip right beside the peel drop-off.
	rimMask := intactMask * (1.0 - tdmplSmoothstep(0.005, 0.045, sd))
	// Moisture/efflorescence halo extending slightly into the intact plaster around spalls.
	dampHalo := intactMask * (1.0 - tdmplSmoothstep(0.01, 0.12+0.06*wear, sd))

	// Hairline and branching shrinkage cracks across intact plaster (Voronoi cell edges + ridged modulation).
	crackWidth := 0.014 + 0.016*wear
	primaryCrack := 1.0 - tdmplSmoothstep(crackWidth*0.35, crackWidth, edgeDist)
	c2F1, c2F2, _, _, _ := tdmplPeriodicVoronoi(u, v, tdmplMaxInt(5, repeat*2), tdmplMaxInt(5, repeat*2), 0.88, seed^0x3c6ef372)
	secondaryCrack := (1.0 - tdmplSmoothstep(crackWidth*0.25, crackWidth*0.75, c2F2-c2F1)) * 0.65
	crackGate := tdmplSmoothstep(0.32-0.16*wear, 0.72, midRagged)
	crackMask := tdmplClamp((primaryCrack+secondaryCrack)*crackGate, 0.0, 1.0) * intactMask

	return tdmplSpallField{
		intactMask:    intactMask,
		undercoatMask: undercoatBand,
		rimMask:       rimMask,
		dampHalo:      dampHalo,
		crackMask:     crackMask,
	}
}

// tdmplEvaluateBrick synthesizes aged European warm cream-ochre stucco peeling away in
// irregular ragged patches to reveal sandy brown-coat plaster and weathered red clay brick.
func tdmplEvaluateBrick(u, v float64, opts tdmplOptions, spec tdmplStyleSpec) tdmplPixelSample {
	seed := uint64(opts.Seed)
	rep := tdmplMaxInt(1, opts.Repeat)

	spall := tdmplEvaluateSpallField(u, v, rep, opts.Wear, seed)

	// --- Layer 1: Top European lime stucco ---
	macroFreq := tdmplMaxInt(3, rep)
	microFreq := tdmplMaxInt(16, rep*6)
	macroStucco := tdmplPeriodicFBM(u, v, macroFreq, macroFreq, 3, seed^0xa54ff53a)
	microSand := tdmplPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0x510e527f)

	// Subtle hand-trowel arc sweeps across plaster surface.
	trowelWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*float64(rep)+v*float64(rep)*0.5)+(macroStucco-0.5)*3.2)
	trowelSweep := (trowelWave - 0.5) * (0.4 + 0.6*macroStucco)

	plasterCol := tdmplMixRGB(spec.plasterB, spec.plasterA, macroStucco)
	plasterCol = tdmplScaleRGB(plasterCol, 0.94+0.12*microSand+trowelSweep*0.04)

	// Vertical rainwater dirt streaks on aged exterior European stucco.
	rainX := tdmplMaxInt(6, rep*4)
	rainY := tdmplMaxInt(1, rep/2)
	rainNoise := tdmplPeriodicFBM(u, v, rainX, rainY, 3, seed^0x1f83d9ab)
	rainStreak := tdmplSmoothstep(0.56-0.14*opts.Wear, 0.86, rainNoise) * (0.25 + 0.75*opts.Wear)
	plasterCol = tdmplMixRGB(plasterCol, spec.stainColor, rainStreak*0.36+spall.dampHalo*0.30)

	plasterH := 0.80 + (macroStucco-0.5)*0.045 + (microSand-0.5)*0.025 + trowelSweep*0.02 + spall.rimMask*0.038
	plasterRough := spec.plasterRough + (microSand-0.5)*0.07 + rainStreak*0.06 + spall.dampHalo*0.07

	// Apply hairline shrinkage cracks on intact plaster.
	plasterH -= spall.crackMask * 0.14
	plasterCol = tdmplMixRGB(plasterCol, spec.cavityColor, spall.crackMask*0.70)
	plasterRough = tdmplLerp(plasterRough, spec.cavityRough, spall.crackMask*0.65)

	// --- Layer 2: Sandy lime brown-coat collar ---
	gritNoise := tdmplPeriodicFBM(u, v, microFreq*2, microFreq*2, 2, seed^0x7777aaaa)
	underCol := tdmplScaleRGB(spec.undercoat, 0.86+0.26*gritNoise)
	underH := 0.54 + (macroStucco-0.5)*0.05 + (gritNoise-0.5)*0.055
	underRough := spec.underRough + (gritNoise-0.5)*0.06

	// --- Layer 3: Exposed running-bond red clay bricks + lime mortar ---
	brickRows := tdmplMaxInt(4, rep*4) // always even for exact vertical running-bond wrap
	brickCols := tdmplMaxInt(2, rep*2)
	bwx := (tdmplPeriodicFBM(u, v, brickCols*2, brickRows, 2, seed^0x33339999) - 0.5) * 0.004
	bwy := (tdmplPeriodicFBM(u, v, brickCols*2, brickRows, 2, seed^0x44448888) - 0.5) * 0.004
	cell := tdmplSampleBrickGrid(tdmplWrap01(u+bwx), tdmplWrap01(v+bwy), brickRows, brickCols, 0.085, 0.075, seed^0xdeadbeef)

	bh1 := tdmplHashUnit(cell.blockHash ^ 0x1111111111111111)
	bh2 := tdmplHashUnit(cell.blockHash ^ 0x2222222222222222)
	bh3 := tdmplHashUnit(cell.blockHash ^ 0x3333333333333333)

	// Kiln-fired clay color variation with occasional dark clinker bricks.
	brickCol := tdmplMixRGB(spec.subA, spec.subB, bh1)
	if bh2 > 0.78 {
		brickCol = tdmplScaleRGB(brickCol, 0.72)
	}
	// Porous clay surface micro-pitting and residual lime dust on exposed bricks.
	clayGrain := tdmplPeriodicFBM(u, v, microFreq*2, microFreq*2, 3, seed^0x88882222)
	limeDust := tdmplSmoothstep(0.45, 0.85, macroStucco) * (0.22 + 0.35*spall.undercoatMask)
	brickCol = tdmplScaleRGB(brickCol, 0.86+0.26*clayGrain)
	brickCol = tdmplMixRGB(brickCol, spec.undercoat, limeDust*0.42)

	brickH := 0.34 + (bh3-0.5)*0.055 + (clayGrain-0.5)*0.045
	brickRough := spec.subRough + (bh2-0.5)*0.08 + (clayGrain-0.5)*0.07

	mortarH := 0.16 + (gritNoise-0.5)*0.035
	mortarCol := tdmplScaleRGB(spec.cavityColor, 0.88+0.22*gritNoise)
	subH := tdmplLerp(mortarH, brickH, cell.bevel)
	subCol := tdmplMixRGB(mortarCol, brickCol, cell.brickMask)
	subRough := tdmplLerp(spec.cavityRough, brickRough, cell.brickMask)
	subCavity := (1.0 - cell.brickMask) * 0.88

	// Composite layers: substrate -> brown-coat collar -> intact stucco.
	exposedH := tdmplLerp(subH, underH, spall.undercoatMask)
	exposedCol := tdmplMixRGB(subCol, underCol, spall.undercoatMask)
	exposedRough := tdmplLerp(subRough, underRough, spall.undercoatMask)
	exposedCavity := tdmplLerp(subCavity, 0.25, spall.undercoatMask)

	finalH := tdmplLerp(exposedH, plasterH, spall.intactMask)
	finalCol := tdmplMixRGB(exposedCol, plasterCol, spall.intactMask)
	finalRough := tdmplLerp(exposedRough, plasterRough, spall.intactMask)

	// Deep ambient occlusion along spall drop-off, cracks, and brick mortar joints.
	peelShadow := (1.0 - spall.intactMask) * (0.30 + 0.55*spall.undercoatMask)
	cavity := tdmplClamp(math.Max(tdmplLerp(exposedCavity, spall.crackMask*0.85, spall.intactMask), peelShadow), 0.0, 1.0)

	return tdmplPixelSample{
		albedo:    finalCol,
		height:    finalH,
		roughness: finalRough,
		cavity:    cavity,
	}
}

// tdmplEvaluateLath synthesizes abandoned interior cracked pale lime plaster spalling away
// to reveal horizontal wooden lath strips, fibrous wood grain, dark inter-lath gaps, and plaster keys.
func tdmplEvaluateLath(u, v float64, opts tdmplOptions, spec tdmplStyleSpec) tdmplPixelSample {
	seed := uint64(opts.Seed)
	rep := tdmplMaxInt(1, opts.Repeat)

	spall := tdmplEvaluateSpallField(u, v, rep, opts.Wear, seed^0x243f6a88)

	// --- Layer 1: Aged interior lime plaster ---
	macroFreq := tdmplMaxInt(3, rep)
	microFreq := tdmplMaxInt(16, rep*6)
	macroPlaster := tdmplPeriodicFBM(u, v, macroFreq, macroFreq, 4, seed^0x1337beef)
	finePlaster := tdmplPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0x517cc1b7)

	// Damp interior water blotches and faint mildew staining.
	stainNoise := tdmplPeriodicFBM(u, v, tdmplMaxInt(2, rep), tdmplMaxInt(2, rep), 3, seed^0x6a09e667)
	dampStain := tdmplSmoothstep(0.52-0.14*opts.Wear, 0.84, stainNoise) * (0.30 + 0.70*opts.Wear)

	plasterCol := tdmplMixRGB(spec.plasterB, spec.plasterA, macroPlaster)
	plasterCol = tdmplScaleRGB(plasterCol, 0.93+0.13*finePlaster)
	plasterCol = tdmplMixRGB(plasterCol, spec.stainColor, dampStain*0.42+spall.dampHalo*0.32)

	plasterH := 0.82 + (macroPlaster-0.5)*0.04 + (finePlaster-0.5)*0.022 + spall.rimMask*0.035
	plasterRough := spec.plasterRough + (finePlaster-0.5)*0.06 + dampStain*0.05

	// Pronounced interior lime-plaster cracks.
	plasterH -= spall.crackMask * 0.16
	plasterCol = tdmplMixRGB(plasterCol, spec.cavityColor, spall.crackMask*0.75)
	plasterRough = tdmplLerp(plasterRough, spec.cavityRough, spall.crackMask*0.70)

	// --- Layer 2: Crumbly horsehair brown-coat collar ---
	gritNoise := tdmplPeriodicFBM(u, v, microFreq*2, microFreq*2, 2, seed^0xbb67ae85)
	underCol := tdmplScaleRGB(spec.undercoat, 0.84+0.28*gritNoise)
	underH := 0.56 + (gritNoise-0.5)*0.06
	underRough := spec.underRough + (gritNoise-0.5)*0.05

	// --- Layer 3: Horizontal wooden lath strips + dark inter-lath gaps ---
	lathStrips := tdmplMaxInt(6, rep*5)
	stripWarp := (tdmplPeriodicFBM(u, v, tdmplMaxInt(4, rep*2), lathStrips, 2, seed^0x3c6ef372) - 0.5) * 0.004
	wv := tdmplWrap01(v + stripWarp)

	yf := wv * float64(lathStrips)
	stripIdx := tdmplMod(int(math.Floor(yf)), lathStrips)
	fy := yf - math.Floor(yf) // 0..1 across one lath strip + gap

	stripHash := tdmplHash2D(0, stripIdx, seed^0xa54ff53a)
	sh1 := tdmplHashUnit(stripHash ^ 0x1111111111111111)
	sh2 := tdmplHashUnit(stripHash ^ 0x2222222222222222)
	sh3 := tdmplHashUnit(stripHash ^ 0x3333333333333333)

	// ~22% gap between horizontal lath strips where plaster keys grip.
	gapDist := math.Min(fy, 1.0-fy)
	gapHalf := 0.11
	lathMask := tdmplSmoothstep(gapHalf*0.80, gapHalf*1.25, gapDist)
	lathBevel := tdmplSmoothstep(gapHalf*0.75, gapHalf+0.09, gapDist)

	// Anisotropic horizontal wood grain along each lath strip.
	grainFreqX := tdmplMaxInt(4, rep*2)
	grainFreqY := tdmplMaxInt(24, lathStrips*6)
	woodGrain := tdmplPeriodicFBM(u, v, grainFreqX, grainFreqY, 3, seed^0x510e527f^uint64(stripIdx*131))
	woodWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*float64(lathStrips*5)+(woodGrain-0.5)*1.6)+sh1*6.2831853)
	woodFiber := woodGrain*0.65 + woodWave*0.35

	woodCol := tdmplMixRGB(spec.subB, spec.subA, sh2*0.6+woodFiber*0.4)
	// Dusty plaster residue clinging to exposed wood lath.
	woodCol = tdmplMixRGB(woodCol, spec.undercoat, tdmplSmoothstep(0.55, 0.90, macroPlaster)*0.24)
	woodH := 0.36 + (sh3-0.5)*0.045 + (woodFiber-0.5)*0.04
	woodRough := spec.subRough + (woodFiber-0.5)*0.07

	// Deep shadow cavity in inter-lath gaps, with occasional hardened gray plaster key blobs.
	keyNoise := tdmplPeriodicFBM(u, v, tdmplMaxInt(8, rep*4), lathStrips, 2, seed^0x1f83d9ab)
	keyMask := tdmplSmoothstep(0.62, 0.82, keyNoise) * (1.0 - lathMask)
	gapCol := tdmplMixRGB(spec.cavityColor, spec.undercoat, keyMask*0.52)
	gapH := 0.09 + keyMask*0.14

	subH := tdmplLerp(gapH, woodH, lathBevel)
	subCol := tdmplMixRGB(gapCol, woodCol, lathMask)
	subRough := tdmplLerp(spec.cavityRough, woodRough, lathMask)
	subCavity := (1.0 - lathMask) * (1.0 - 0.35*keyMask)

	// Composite substrate -> undercoat collar -> intact lime plaster.
	exposedH := tdmplLerp(subH, underH, spall.undercoatMask)
	exposedCol := tdmplMixRGB(subCol, underCol, spall.undercoatMask)
	exposedRough := tdmplLerp(subRough, underRough, spall.undercoatMask)
	exposedCavity := tdmplLerp(subCavity, 0.28, spall.undercoatMask)

	finalH := tdmplLerp(exposedH, plasterH, spall.intactMask)
	finalCol := tdmplMixRGB(exposedCol, plasterCol, spall.intactMask)
	finalRough := tdmplLerp(exposedRough, plasterRough, spall.intactMask)

	peelShadow := (1.0 - spall.intactMask) * (0.35 + 0.50*spall.undercoatMask)
	cavity := tdmplClamp(math.Max(tdmplLerp(exposedCavity, spall.crackMask*0.88, spall.intactMask), peelShadow), 0.0, 1.0)

	return tdmplPixelSample{
		albedo:    finalCol,
		height:    finalH,
		roughness: finalRough,
		cavity:    cavity,
	}
}

// tdmplEvaluateStucco synthesizes Mediterranean sun-baked weathered terracotta lime plaster
// with artisanal trowel sweeps, sun-bleached efflorescence, and flaking ochre-sandstone underlayers.
func tdmplEvaluateStucco(u, v float64, opts tdmplOptions, spec tdmplStyleSpec) tdmplPixelSample {
	seed := uint64(opts.Seed)
	rep := tdmplMaxInt(1, opts.Repeat)

	spall := tdmplEvaluateSpallField(u, v, rep, opts.Wear, seed^0x85a308d3)

	// --- Layer 1: Sun-baked Mediterranean terracotta limewash plaster ---
	macroFreq := tdmplMaxInt(2, rep)
	microFreq := tdmplMaxInt(14, rep*6)
	macroCloud := tdmplPeriodicFBM(u, v, macroFreq, macroFreq, 4, seed^0x1337beef)
	fineSand := tdmplPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0x517cc1b7)

	// Broad artisanal Mediterranean hand-trowel arcs with slight burnished sheen on ridges.
	arcWarp := (macroCloud - 0.5) * 2.8
	trowelWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*float64(rep)*1.0-v*float64(rep)*1.0)+arcWarp)
	trowelRidge := tdmplSmoothstep(0.25, 0.85, trowelWave)

	plasterCol := tdmplMixRGB(spec.plasterB, spec.plasterA, macroCloud*0.7+trowelRidge*0.3)
	plasterCol = tdmplScaleRGB(plasterCol, 0.94+0.12*fineSand)

	// Sun-bleached chalky salt efflorescence bloom on weathered Mediterranean facades.
	efflorNoise := tdmplPeriodicFBM(u, v, tdmplMaxInt(4, rep*2), tdmplMaxInt(4, rep*2), 3, seed^0x6a09e667)
	efflorMask := tdmplSmoothstep(0.60-0.14*opts.Wear, 0.88, efflorNoise) * (0.20 + 0.70*opts.Wear)
	plasterCol = tdmplMixRGB(plasterCol, spec.stainColor, efflorMask*0.48+spall.dampHalo*0.24)

	plasterH := 0.78 + (macroCloud-0.5)*0.06 + (trowelRidge-0.5)*0.045 + (fineSand-0.5)*0.025 + spall.rimMask*0.030
	// Trowel-burnished areas have lower satin-matte roughness; efflorescence is chalky.
	plasterRough := spec.plasterRough - trowelRidge*0.06 + (fineSand-0.5)*0.07 + efflorMask*0.14

	// Fine sun-baked desiccation cracks.
	plasterH -= spall.crackMask * 0.12
	plasterCol = tdmplMixRGB(plasterCol, spec.cavityColor, spall.crackMask*0.62)
	plasterRough = tdmplLerp(plasterRough, spec.cavityRough, spall.crackMask*0.60)

	// --- Layer 2: Older pale ochre-cream lime render collar ---
	underNoise := tdmplPeriodicFBM(u, v, microFreq, microFreq, 3, seed^0xbb67ae85)
	underCol := tdmplScaleRGB(spec.undercoat, 0.90+0.20*underNoise)
	underH := 0.58 + (underNoise-0.5)*0.055
	underRough := spec.underRough + (underNoise-0.5)*0.06

	// --- Layer 3: Deep weathered sandy render & coarse rubble stone pockets ---
	stoneF1, stoneF2, stoneHash, _, _ := tdmplPeriodicVoronoi(u, v, tdmplMaxInt(4, rep*2), tdmplMaxInt(4, rep*2), 0.88, seed^0x3c6ef372)
	stoneEdge := tdmplSmoothstep(0.03, 0.14, stoneF2-stoneF1)
	sh1 := tdmplHashUnit(stoneHash ^ 0x11111111)
	subGrain := tdmplPeriodicFBM(u, v, microFreq*2, microFreq*2, 2, seed^0xa54ff53a)

	subCol := tdmplMixRGB(spec.subB, spec.subA, sh1*0.65+subGrain*0.35)
	subCol = tdmplMixRGB(spec.cavityColor, subCol, 0.35+0.65*stoneEdge)
	subH := 0.34 + stoneEdge*0.11 + (1.0-tdmplSmoothstep(0.0, 0.55, stoneF1))*0.05 + (subGrain-0.5)*0.05
	subRough := tdmplLerp(spec.cavityRough, spec.subRough+(subGrain-0.5)*0.06, stoneEdge)
	subCavity := (1.0 - stoneEdge) * 0.72

	// Composite deep substrate -> pale lime underlayer -> terracotta plaster.
	exposedH := tdmplLerp(subH, underH, spall.undercoatMask)
	exposedCol := tdmplMixRGB(subCol, underCol, spall.undercoatMask)
	exposedRough := tdmplLerp(subRough, underRough, spall.undercoatMask)
	exposedCavity := tdmplLerp(subCavity, 0.18, spall.undercoatMask)

	finalH := tdmplLerp(exposedH, plasterH, spall.intactMask)
	finalCol := tdmplMixRGB(exposedCol, plasterCol, spall.intactMask)
	finalRough := tdmplLerp(exposedRough, plasterRough, spall.intactMask)

	peelShadow := (1.0 - spall.intactMask) * (0.22 + 0.40*spall.undercoatMask)
	cavity := tdmplClamp(math.Max(tdmplLerp(exposedCavity, spall.crackMask*0.78, spall.intactMask), peelShadow), 0.0, 1.0)

	return tdmplPixelSample{
		albedo:    finalCol,
		height:    finalH,
		roughness: finalRough,
		cavity:    cavity,
	}
}

// tdmplSampleBrickGrid evaluates a strictly periodic running-bond brick wall grid on [0, 1) x [0, 1).
func tdmplSampleBrickGrid(u, v float64, rows, cols int, mortar, bevelWidth float64, seed uint64) tdmplBrickCell {
	yf := v * float64(rows)
	row := tdmplMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf)

	rowHash := tdmplHash2D(0, row, seed^0x6c62272e07bb0142)
	stagger := 0.5*float64(row&1) + (tdmplHashUnit(rowHash^0x9e3779b9)-0.5)*0.08
	xf := u*float64(cols) + stagger
	col := tdmplMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf)

	dyJoint := math.Min(fy, 1.0-fy)
	aspect := float64(rows) / float64(cols)
	dxJoint := math.Min(fx, 1.0-fx) * aspect

	edgeDist := math.Min(dxJoint, dyJoint)
	halfMortar := mortar * 0.5
	brickMask := tdmplSmoothstep(halfMortar*0.75, halfMortar*1.25, edgeDist)
	bevel := tdmplSmoothstep(halfMortar*0.70, halfMortar+bevelWidth, edgeDist)

	blockHash := tdmplHash2D(col, row, seed^0x517cc1b727220a95)
	return tdmplBrickCell{
		brickMask: brickMask,
		bevel:     bevel,
		edgeDist:  edgeDist,
		blockHash: blockHash,
		localU:    fx,
		localV:    fy,
	}
}

func tdmplApplyTint(base, tint tdmplRGB) tdmplRGB {
	baseLuma := tdmplLuma(base)
	tintLuma := math.Max(0.08, tdmplLuma(tint))
	scale := baseLuma / tintLuma
	recolored := tdmplRGB{
		r: tint.r * scale,
		g: tint.g * scale,
		b: tint.b * scale,
	}
	return tdmplMixRGB(base, recolored, 0.72)
}

func tdmplComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tdmplMod(y, h)*w+tdmplMod(x, w)]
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
				R: tdmplToByte(nx*0.5 + 0.5),
				G: tdmplToByte(ny*0.5 + 0.5),
				B: tdmplToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tdmplComputeAO(heightBuf, cavityBuf []float64, w, h int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tdmplMod(y, h)*w+tdmplMod(x, w)]
	}

	n := min(w, h)
	r1 := tdmplMaxInt(1, n/128)
	r2 := tdmplMaxInt(2, n/48)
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
					occ += dh1 * 1.15
				}
				dh2 := sample(x+off[0]*r2, y+off[1]*r2) - hc
				if dh2 > 0 {
					occ += dh2 * 0.65
				}
			}
			occ /= 8.0
			ao := 1.0 - tdmplClamp(occ*2.5+cavityBuf[idx]*0.34, 0.0, 0.85)
			img.SetGray(x, y, color.Gray{Y: tdmplToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tdmplComputeSeamDiff(img *image.NRGBA) float64 {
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
		sum += tdmplColorDist(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += tdmplColorDist(c0, c1)
		count++
	}
	return sum / float64(count)
}

func tdmplColorDist(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

// tdmplPeriodicNoise returns smooth 2D value noise strictly periodic with integer periods px, py.
func tdmplPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	xf := u * float64(px)
	yf := v * float64(py)
	x0 := tdmplMod(int(math.Floor(xf)), px)
	y0 := tdmplMod(int(math.Floor(yf)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := xf - math.Floor(xf)
	fy := yf - math.Floor(yf)
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := tdmplHashUnit(tdmplHash2D(x0, y0, seed))
	n10 := tdmplHashUnit(tdmplHash2D(x1, y0, seed))
	n01 := tdmplHashUnit(tdmplHash2D(x0, y1, seed))
	n11 := tdmplHashUnit(tdmplHash2D(x1, y1, seed))

	nx0 := tdmplLerp(n00, n10, sx)
	nx1 := tdmplLerp(n01, n11, sx)
	return tdmplLerp(nx0, nx1, sy)
}

func tdmplPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if octaves < 1 {
		octaves = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tdmplPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	return sum / ampSum
}

// tdmplPeriodicVoronoi returns F1, F2 distances, nearest cell hash, and local displacement (dx, dy).
func tdmplPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (float64, float64, uint64, float64, float64) {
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
		cy := tdmplMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tdmplMod(ix+dx, px)
			h := tdmplHash2D(cx, cy, seed)
			jx := 0.5 + (tdmplHashUnit(h^0x12345678)-0.5)*jitter
			jy := 0.5 + (tdmplHashUnit(h^0x87654321)-0.5)*jitter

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

func tdmplHash64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tdmplHash2D(ix, iy int, seed uint64) uint64 {
	ux := uint64(uint32(ix))
	uy := uint64(uint32(iy))
	return tdmplHash64((ux << 32) ^ uy ^ seed)
}

func tdmplHashUnit(h uint64) float64 {
	return float64(tdmplHash64(h)>>11) * (1.0 / float64(uint64(1)<<53))
}

func tdmplWritePNG(path string, img image.Image) error {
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

func tdmplCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdmplCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tdmplMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tdmplWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tdmplClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tdmplLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tdmplSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tdmplClamp((x-edge0)/(edge1-edge0), 0.0, 1.0)
	return t * t * (3.0 - 2.0*t)
}

func tdmplMixRGB(a, b tdmplRGB, t float64) tdmplRGB {
	return tdmplRGB{
		r: tdmplLerp(a.r, b.r, t),
		g: tdmplLerp(a.g, b.g, t),
		b: tdmplLerp(a.b, b.b, t),
	}
}

func tdmplScaleRGB(c tdmplRGB, s float64) tdmplRGB {
	return tdmplRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tdmplClampRGB(c tdmplRGB) tdmplRGB {
	return tdmplRGB{
		r: tdmplClamp(c.r, 0.0, 1.0),
		g: tdmplClamp(c.g, 0.0, 1.0),
		b: tdmplClamp(c.b, 0.0, 1.0),
	}
}

func tdmplLuma(c tdmplRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tdmplToByte(v float64) uint8 {
	return uint8(math.Round(tdmplClamp(v, 0.0, 1.0) * 255.0))
}

func tdmplMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tdmplRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
