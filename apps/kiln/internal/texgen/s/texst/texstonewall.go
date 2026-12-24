package texst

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

var TexstonewallCommand = &clikit.Command{
	Name:    "texstonewall",
	Summary: "Synthesize seamless procedural castle ashlar, dry-stone, mossy dungeon, sandstone, basalt, and ruin masonry PBR textures",
	Define:  txswDefine,
}

const (
	txswDefaultPreset     = "castle"
	txswDefaultSize       = 512
	txswMinSize           = 16
	txswMaxSize           = 2048
	txswDefaultRows       = 6
	txswMinRows           = 2
	txswMaxRows           = 32
	txswDefaultMortar     = 0.04
	txswMinMortar         = 0.005
	txswMaxMortar         = 0.25
	txswDefaultMoss       = 0.0
	txswDefaultWeathering = 0.25
	txswDefaultSeed       = int64(42)
)

var txswValidPresets = []string{"castle", "drystone", "dungeon", "sandstone", "basalt", "ruin"}

type txswRGB struct {
	r, g, b float64
}

type txswPresetSpec struct {
	name             string
	stoneA           txswRGB
	stoneB           txswRGB
	stoneAccent      txswRGB
	mortarColor      txswRGB
	mossColorA       txswRGB
	mossColorB       txswRGB
	defaultMoss      float64
	defaultWeather   float64
	baseRoughness    float64
	mortarRoughness  float64
	normalStrength   float64
	bevelWidth       float64
	warpAmp          float64
	dryStone         bool
	wetStreaks       bool
	sedimentary      bool
	volcanicFacets   bool
	ruinCracksLichen bool
}

type txswOptions struct {
	Preset     string
	Width      int
	Height     int
	Rows       int
	Mortar     float64
	Moss       float64
	Weathering float64
	Seed       int64
}

type txswOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	Height    string
	AO        string
}

type txswReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	Height           string  `json:"height"`
	AO               string  `json:"ao"`
	Preset           string  `json:"preset"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Rows             int     `json:"rows"`
	Mortar           float64 `json:"mortar"`
	Moss             float64 `json:"moss"`
	Weathering       float64 `json:"weathering"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type txswResult struct {
	clikit.Result
	txswReport
}

type txswMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	height    *image.Gray
	ao        *image.Gray
	meanLuma  float64
	meanRough float64
	meanAO    float64
	seamDiff  float64
}

type txswBlockSample struct {
	stoneMask  float64 // 0 in mortar/crevice, 1 on stone face
	bevel      float64 // 0..1 elevation profile across bevel
	edgeDist   float64 // distance from nearest joint/crevice
	cornerDist float64 // distance from nearest block corner
	blockHash  uint64  // deterministic per-stone hash
	localU     float64 // 0..1 local coordinate inside stone
	localV     float64 // 0..1 local coordinate inside stone
}

func txswDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		presetStr  string
		rows       int
		mortar     float64
		moss       float64
		weathering float64
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&out, "o", "", "output directory or primary albedo PNG `path` for PBR maps (required)")
	fs.StringVar(&presetStr, "preset", txswDefaultPreset, "stone wall material `preset` ("+strings.Join(txswValidPresets, ", ")+")")
	size := clikit.SizeVar(fs, txswDefaultSize, txswMinSize, txswMaxSize)
	fs.IntVar(&rows, "rows", txswDefaultRows, fmt.Sprintf("masonry `courses` per tile (%d..%d)", txswMinRows, txswMaxRows))
	fs.Float64Var(&mortar, "mortar", txswDefaultMortar, fmt.Sprintf("mortar joint `width` fraction (%g..%g)", txswMinMortar, txswMaxMortar))
	fs.Float64Var(&moss, "moss", txswDefaultMoss, "crevice `moss` growth factor (0..1; uses preset default when omitted)")
	fs.Float64Var(&weathering, "weathering", txswDefaultWeathering, "surface chipping and erosion `weathering` factor (0..1; uses preset default when omitted)")
	fs.Int64Var(&seed, "seed", txswDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex stonewall takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex stonewall requires -o <dir-or-file.png>")
		}

		spec, err := txswResolvePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := txswCheckIntRange("rows", rows, txswMinRows, txswMaxRows); err != nil {
			return err
		}
		if err := txswCheckFloatRange("mortar", mortar, txswMinMortar, txswMaxMortar); err != nil {
			return err
		}
		if err := txswCheckFloatRange("moss", moss, 0, 1); err != nil {
			return err
		}
		if err := txswCheckFloatRange("weathering", weathering, 0, 1); err != nil {
			return err
		}

		mossSet := false
		weatheringSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "moss":
				mossSet = true
			case "weathering":
				weatheringSet = true
			}
		})

		effectiveMoss := spec.defaultMoss
		if mossSet {
			effectiveMoss = moss
		}
		effectiveWeathering := spec.defaultWeather
		if weatheringSet {
			effectiveWeathering = weathering
		}

		opts := txswOptions{
			Preset:     spec.name,
			Width:      size.W,
			Height:     size.H,
			Rows:       rows,
			Mortar:     mortar,
			Moss:       effectiveMoss,
			Weathering: effectiveWeathering,
			Seed:       seed,
		}

		paths, err := txswResolvePaths(out)
		if err != nil {
			return err
		}

		maps := txswSynthesize(opts, spec)
		if err := txswWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := txswWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := txswWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := txswWritePNG(paths.Height, maps.height); err != nil {
			return err
		}
		if err := txswWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}

		report := txswReport{
			Output:           paths.Albedo,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			Height:           paths.Height,
			AO:               paths.AO,
			Preset:           opts.Preset,
			Resolution:       [2]int{opts.Width, opts.Height},
			Rows:             opts.Rows,
			Mortar:           opts.Mortar,
			Moss:             opts.Moss,
			Weathering:       opts.Weathering,
			Seed:             opts.Seed,
			MeanLuminance:    txswRound4(maps.meanLuma),
			MeanRoughness:    txswRound4(maps.meanRough),
			MeanAO:           txswRound4(maps.meanAO),
			SeamlessEdgeDiff: txswRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := txswResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texstonewall"},
			txswReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, rows=%d, mortar=%.3f, moss=%.2f, weathering=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Preset, report.Rows,
				report.Mortar, report.Moss, report.Weathering, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txswResolvePreset(raw string) (txswPresetSpec, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	switch p {
	case "castle":
		return txswPresetSpec{
			name:            "castle",
			stoneA:          txswRGB{0.56, 0.54, 0.49},
			stoneB:          txswRGB{0.44, 0.43, 0.40},
			stoneAccent:     txswRGB{0.63, 0.58, 0.49},
			mortarColor:     txswRGB{0.68, 0.65, 0.58},
			mossColorA:      txswRGB{0.20, 0.32, 0.14},
			mossColorB:      txswRGB{0.31, 0.42, 0.18},
			defaultMoss:     0.05,
			defaultWeather:  0.25,
			baseRoughness:   0.78,
			mortarRoughness: 0.92,
			normalStrength:  3.4,
			bevelWidth:      0.075,
			warpAmp:         0.0028,
		}, nil
	case "drystone":
		return txswPresetSpec{
			name:            "drystone",
			stoneA:          txswRGB{0.47, 0.45, 0.40},
			stoneB:          txswRGB{0.34, 0.32, 0.28},
			stoneAccent:     txswRGB{0.54, 0.46, 0.36},
			mortarColor:     txswRGB{0.07, 0.06, 0.05},
			mossColorA:      txswRGB{0.19, 0.31, 0.12},
			mossColorB:      txswRGB{0.32, 0.43, 0.17},
			defaultMoss:     0.18,
			defaultWeather:  0.45,
			baseRoughness:   0.83,
			mortarRoughness: 0.97,
			normalStrength:  4.2,
			bevelWidth:      0.11,
			warpAmp:         0.014,
			dryStone:        true,
		}, nil
	case "dungeon":
		return txswPresetSpec{
			name:            "dungeon",
			stoneA:          txswRGB{0.27, 0.28, 0.29},
			stoneB:          txswRGB{0.18, 0.19, 0.21},
			stoneAccent:     txswRGB{0.32, 0.33, 0.31},
			mortarColor:     txswRGB{0.12, 0.13, 0.11},
			mossColorA:      txswRGB{0.12, 0.25, 0.10},
			mossColorB:      txswRGB{0.22, 0.36, 0.14},
			defaultMoss:     0.45,
			defaultWeather:  0.35,
			baseRoughness:   0.76,
			mortarRoughness: 0.90,
			normalStrength:  3.8,
			bevelWidth:      0.085,
			warpAmp:         0.0042,
			wetStreaks:      true,
		}, nil
	case "sandstone":
		return txswPresetSpec{
			name:            "sandstone",
			stoneA:          txswRGB{0.76, 0.61, 0.42},
			stoneB:          txswRGB{0.64, 0.48, 0.31},
			stoneAccent:     txswRGB{0.82, 0.68, 0.48},
			mortarColor:     txswRGB{0.68, 0.56, 0.41},
			mossColorA:      txswRGB{0.30, 0.36, 0.18},
			mossColorB:      txswRGB{0.40, 0.44, 0.22},
			defaultMoss:     0.0,
			defaultWeather:  0.30,
			baseRoughness:   0.84,
			mortarRoughness: 0.94,
			normalStrength:  3.2,
			bevelWidth:      0.055,
			warpAmp:         0.0022,
			sedimentary:     true,
		}, nil
	case "basalt":
		return txswPresetSpec{
			name:            "basalt",
			stoneA:          txswRGB{0.16, 0.17, 0.19},
			stoneB:          txswRGB{0.09, 0.10, 0.12},
			stoneAccent:     txswRGB{0.22, 0.23, 0.27},
			mortarColor:     txswRGB{0.07, 0.07, 0.08},
			mossColorA:      txswRGB{0.14, 0.24, 0.12},
			mossColorB:      txswRGB{0.22, 0.32, 0.16},
			defaultMoss:     0.0,
			defaultWeather:  0.20,
			baseRoughness:   0.52,
			mortarRoughness: 0.88,
			normalStrength:  4.6,
			bevelWidth:      0.045,
			warpAmp:         0.0018,
			volcanicFacets:  true,
		}, nil
	case "ruin":
		return txswPresetSpec{
			name:             "ruin",
			stoneA:           txswRGB{0.52, 0.50, 0.45},
			stoneB:           txswRGB{0.37, 0.35, 0.31},
			stoneAccent:      txswRGB{0.58, 0.54, 0.44},
			mortarColor:      txswRGB{0.31, 0.29, 0.25},
			mossColorA:       txswRGB{0.20, 0.31, 0.14},
			mossColorB:       txswRGB{0.46, 0.52, 0.34},
			defaultMoss:      0.30,
			defaultWeather:   0.75,
			baseRoughness:    0.85,
			mortarRoughness:  0.96,
			normalStrength:   4.4,
			bevelWidth:       0.09,
			warpAmp:          0.0055,
			ruinCracksLichen: true,
		}, nil
	default:
		return txswPresetSpec{}, fmt.Errorf("unknown preset %q (want one of: %s)", raw, strings.Join(txswValidPresets, ", "))
	}
}

func txswResolvePaths(out string) (txswOutputPaths, error) {
	if strings.EqualFold(filepath.Ext(out), ".png") {
		dir := filepath.Dir(out)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return txswOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		return txswOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			Height:    stem + "_height.png",
			AO:        stem + "_ao.png",
		}, nil
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return txswOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return txswOutputPaths{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		Height:    filepath.Join(out, "height.png"),
		AO:        filepath.Join(out, "ao.png"),
	}, nil
}

func txswSynthesize(opts txswOptions, spec txswPresetSpec) txswMaps {
	width, height := opts.Width, opts.Height
	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewGray(image.Rect(0, 0, width, height))
	heightImg := image.NewGray(image.Rect(0, 0, width, height))

	heightBuf := make([]float64, width*height)
	stoneMaskBuf := make([]float64, width*height)

	var sumLuma, sumRough float64
	invW := 1.0 / float64(width)
	invH := 1.0 / float64(height)

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) * invW
			col, h, rough, stoneMask := txswEvaluatePixel(u, v, opts, spec)

			idx := y*width + x
			heightBuf[idx] = h
			stoneMaskBuf[idx] = stoneMask

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: txswToByte(col.r),
				G: txswToByte(col.g),
				B: txswToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: txswToByte(rough)})
			heightImg.SetGray(x, y, color.Gray{Y: txswToByte(h)})

			sumLuma += txswLuma(col)
			sumRough += rough
		}
	}

	normalImg := txswComputeNormals(heightBuf, width, height, spec.normalStrength)
	aoImg, meanAO := txswComputeAO(heightBuf, stoneMaskBuf, width, height, spec.dryStone)
	seamDiff := txswComputeSeamDiff(albedoImg)

	total := float64(width * height)
	return txswMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		height:    heightImg,
		ao:        aoImg,
		meanLuma:  sumLuma / total,
		meanRough: sumRough / total,
		meanAO:    meanAO,
		seamDiff:  seamDiff,
	}
}

func txswEvaluatePixel(u, v float64, opts txswOptions, spec txswPresetSpec) (txswRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rows := opts.Rows

	// Periodic domain warp for organic edge variation.
	warpFreq := txswMaxInt(4, rows)
	wx := txswPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := txswPeriodicFBM(u, v, warpFreq, warpFreq, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	warpScale := spec.warpAmp * (1.0 + 0.8*opts.Weathering)
	wu := txswWrap01(u + wx*warpScale)
	wv := txswWrap01(v + wy*warpScale)

	var bs txswBlockSample
	if spec.dryStone {
		bs = txswSampleDryStone(wu, wv, rows, opts.Mortar, spec.bevelWidth, seed)
	} else {
		bs = txswSampleMasonry(wu, wv, rows, opts.Mortar, spec.bevelWidth, seed)
	}

	// Deterministic per-stone attributes derived from blockHash.
	h1 := txswHashUnit(bs.blockHash ^ 0x1111111111111111)
	h2 := txswHashUnit(bs.blockHash ^ 0x2222222222222222)
	h3 := txswHashUnit(bs.blockHash ^ 0x3333333333333333)
	h4 := txswHashUnit(bs.blockHash ^ 0x4444444444444444)
	h5 := txswHashUnit(bs.blockHash ^ 0x5555555555555555)

	// Per-stone mineral base color.
	stoneCol := txswMixRGB(spec.stoneA, spec.stoneB, h1)
	if h2 > 0.62 {
		stoneCol = txswMixRGB(stoneCol, spec.stoneAccent, (h2-0.62)/0.38*0.55)
	}

	// Multi-scale periodic surface grain (strictly periodic on [0, 1)).
	coarseFreq := txswMaxInt(4, rows*2)
	fineFreq := txswMaxInt(8, rows*6)
	macroNoise := txswPeriodicFBM(u, v, coarseFreq, coarseFreq, 3, seed^0x1337beef)
	microNoise := txswPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x517cc1b7)

	// Per-stone height offset and subtle planar tilt.
	stoneHeightOffset := (h3 - 0.5) * 0.10
	tilt := (h4-0.5)*0.07*(bs.localU-0.5) + (h5-0.5)*0.07*(bs.localV-0.5)

	// Base elevation: mortar bed vs raised stone block with beveled edges.
	mortarBaseH := 0.18
	if spec.dryStone {
		mortarBaseH = 0.05
	}
	mortarNoise := txswPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x7777aaaa)
	mortarH := mortarBaseH + (mortarNoise-0.5)*0.05
	if opts.Weathering > 0 && !spec.dryStone {
		// Crumbling mortar recesses deeper in weathered walls.
		crumble := txswSmoothstep(0.45, 0.85, macroNoise) * opts.Weathering
		mortarH -= crumble * 0.08
	}

	stoneH := 0.66 + stoneHeightOffset + tilt + (macroNoise-0.5)*0.09 + (microNoise-0.5)*0.05
	stoneRough := spec.baseRoughness + (h2-0.5)*0.08 + (microNoise-0.5)*0.08

	// Apply subtle mineral tint mottling across stone surface.
	stoneCol = txswScaleRGB(stoneCol, 0.90+0.20*macroNoise+(microNoise-0.5)*0.08)

	// Preset-specific geological and weathering features.
	switch {
	case spec.sedimentary:
		// Horizontal sedimentary strata with per-stone vertical phase shift.
		strataPhase := h3 * 2.0 * math.Pi
		strataFreq := float64(rows * 3)
		strataWarp := (macroNoise - 0.5) * 0.65
		strata := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*strataFreq+strataPhase+strataWarp*2.0)
		strataFine := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*strataFreq*2.0+strataPhase*1.7-strataWarp)
		band := 0.65*strata + 0.35*strataFine
		stoneCol = txswMixRGB(txswScaleRGB(stoneCol, 0.86), txswScaleRGB(stoneCol, 1.12), band)
		stoneH += (band - 0.5) * 0.045

		// Wind-eroded alveolar pits concentrated on softer strata and edges.
		pitNoise := txswPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0xdeadbeef1234)
		pitThreshold := 0.76 - 0.14*opts.Weathering
		if pitNoise > pitThreshold {
			pit := txswSmoothstep(pitThreshold, 0.96, pitNoise)
			stoneH -= pit * 0.14
			stoneCol = txswScaleRGB(stoneCol, 1.0-0.28*pit)
			stoneRough += 0.10 * pit
		}

	case spec.volcanicFacets:
		// Crisp fractured volcanic cleavage facets using periodic Voronoi.
		fFreq := txswMaxInt(6, rows*2)
		f1, f2, fHash, fdx, fdy := txswPeriodicVoronoi(u, v, fFreq, fFreq, 0.85, seed^0xba5a1701)
		facetEdge := txswClamp((f2-f1)*3.0, 0, 1)
		fh1 := txswHashUnit(fHash ^ 0xaa55aa55)
		fh2 := txswHashUnit(fHash ^ 0x55aa55aa)
		// Planar facet tilt gives crisp angular normals.
		facetPlane := (fh1-0.5)*fdx*0.55 + (fh2-0.5)*fdy*0.55
		stoneH += facetPlane + (facetEdge-0.5)*0.07 - f1*0.04
		// Subtle obsidian sheen on freshly cleaved fracture planes.
		sheen := txswSmoothstep(0.35, 0.85, fh1) * facetEdge
		stoneRough = stoneRough - sheen*0.18 + (1.0-facetEdge)*0.12
		stoneCol = txswScaleRGB(stoneCol, 0.88+0.24*facetEdge+0.12*sheen)

	case spec.wetStreaks:
		// Coarse granite crystalline speckle.
		speckle := txswPeriodicNoise(u, v, txswMaxInt(16, rows*10), txswMaxInt(16, rows*10), seed^0x6a09e667)
		stoneCol = txswScaleRGB(stoneCol, 0.88+0.24*speckle)
		stoneH += (speckle - 0.5) * 0.03

		// Periodic vertical water seepage streaks (stretched along Y).
		streakX := txswMaxInt(6, rows*2)
		streakY := txswMaxInt(1, rows/3)
		streak := txswPeriodicFBM(u, v, streakX, streakY, 3, seed^0xbb67ae85)
		wetMask := txswSmoothstep(0.56-0.10*opts.Weathering, 0.82, streak)
		stoneCol = txswScaleRGB(stoneCol, 1.0-0.26*wetMask)
		stoneRough = txswLerp(stoneRough, 0.24, wetMask*0.85)

	case spec.ruinCracksLichen:
		// Diagonal/branching fracture cracks across weathered blocks.
		crackFreq := txswMaxInt(6, rows*2)
		cNoise := txswPeriodicFBM(u, v, crackFreq, crackFreq, 4, seed^0x3c6ef372)
		ridge := 1.0 - math.Abs(2.0*cNoise-1.0)
		crack := math.Pow(txswClamp(ridge, 0, 1), 11.0-3.0*opts.Weathering)
		crackMask := txswClamp(crack*(0.55+0.9*opts.Weathering), 0, 1)
		stoneH -= crackMask * 0.22
		stoneCol = txswScaleRGB(stoneCol, 1.0-0.45*crackMask)
		stoneRough += 0.10 * crackMask

		// Spalled corners on ancient stones.
		spallNoise := txswPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0xa54ff53a)
		cornerZone := 1.0 - txswSmoothstep(0.06, 0.26, bs.cornerDist)
		spall := cornerZone * txswSmoothstep(0.42-0.18*opts.Weathering, 0.72, spallNoise) * opts.Weathering
		stoneH -= spall * 0.26
		stoneCol = txswScaleRGB(stoneCol, 1.0-0.30*spall)
		stoneRough += 0.12 * spall

		// Pale sage-ochre crustose lichen patches on stone faces.
		lichenFreq := txswMaxInt(6, rows*2)
		lichenNoise := txswPeriodicFBM(u, v, lichenFreq, lichenFreq, 3, seed^0x510e527f)
		lichenMask := txswSmoothstep(0.68-0.12*opts.Weathering, 0.84, lichenNoise) * bs.stoneMask
		if lichenMask > 0.001 {
			lichenCol := txswRGB{0.58, 0.60, 0.44}
			stoneCol = txswMixRGB(stoneCol, lichenCol, lichenMask*0.65)
			stoneH += lichenMask * 0.015
			stoneRough = txswLerp(stoneRough, 0.90, lichenMask*0.6)
		}

	default:
		// Castle ashlar: subtle chiseled tool marks and dressed limestone texture.
		chisel := txswPeriodicNoise(u, v, txswMaxInt(12, rows*6), txswMaxInt(6, rows*2), seed^0x9b05688c)
		stoneH += (chisel - 0.5) * 0.025
	}

	// Edge chipping controlled by weathering across all presets.
	if opts.Weathering > 0 {
		chipNoise := txswPeriodicFBM(u, v, fineFreq, fineFreq, 3, seed^0x1f83d9ab)
		nearEdge := 1.0 - txswSmoothstep(0.0, spec.bevelWidth*1.6, bs.edgeDist)
		chip := nearEdge * txswSmoothstep(0.58-0.18*opts.Weathering, 0.82, chipNoise) * opts.Weathering
		stoneH -= chip * 0.16
		stoneCol = txswScaleRGB(stoneCol, 1.0-0.18*chip)
		stoneRough += 0.08 * chip
	}

	// Combine mortar and beveled stone elevation.
	finalH := txswLerp(mortarH, stoneH, bs.bevel)

	// Mortar albedo with subtle sand grit.
	mortarCol := txswScaleRGB(spec.mortarColor, 0.88+0.24*mortarNoise)
	// Slightly darken mortar near stone edges for contact depth.
	mortarCol = txswScaleRGB(mortarCol, 0.86+0.14*bs.bevel)

	// Blend stone and mortar color & roughness.
	finalCol := txswMixRGB(mortarCol, stoneCol, bs.stoneMask)
	finalRough := txswLerp(spec.mortarRoughness, stoneRough, bs.stoneMask)

	// Crevice moss growth tucked into mortar joints and creeping onto adjacent stone edges.
	if opts.Moss > 0.001 {
		mossFreq := txswMaxInt(6, rows*2)
		mossField := txswPeriodicFBM(u, v, mossFreq, mossFreq, 3, seed^0x5be0cd19)
		mossFine := txswPeriodicFBM(u, v, fineFreq, fineFreq, 2, seed^0x243f6a88)

		// Moss concentrates inside joints/crevices and creeps further onto stones as opts.Moss increases.
		reach := opts.Mortar*1.6 + opts.Moss*0.18
		creviceBias := 1.0 - txswSmoothstep(0.0, reach, bs.edgeDist)
		mossSignal := creviceBias*0.72 + mossField*0.48 + (mossFine-0.5)*0.18
		threshold := 0.92 - opts.Moss*0.62
		mossMask := txswSmoothstep(threshold, threshold+0.22, mossSignal) * txswClamp(opts.Moss*1.4, 0, 1)

		if mossMask > 0.001 {
			mossCol := txswMixRGB(spec.mossColorA, spec.mossColorB, mossFine)
			finalCol = txswMixRGB(finalCol, mossCol, mossMask*0.92)
			finalH += mossMask * (0.045 + 0.025*mossFine)
			finalRough = txswLerp(finalRough, 0.93, mossMask*0.9)
		}
	}

	return txswClampRGB(finalCol), txswClamp(finalH, 0.0, 1.0), txswClamp(finalRough, 0.05, 1.0), bs.stoneMask
}

// txswSampleMasonry evaluates a strictly periodic running-bond coursed masonry grid on [0, 1) x [0, 1).
func txswSampleMasonry(u, v float64, rows int, mortar, bevelWidth float64, seed uint64) txswBlockSample {
	yf := v * float64(rows)
	row := txswMod(int(math.Floor(yf)), rows)
	fy := yf - math.Floor(yf) // 0..1 within course

	// Per-row integer column count and deterministic stagger offset.
	rowHash := txswHash2D(0, row, seed^0x6c62272e07bb0142)
	baseCols := txswMaxInt(2, (rows+1)/2)
	cols := baseCols
	if (rowHash & 3) == 0 {
		cols = baseCols + 1
	}

	// Alternate half-block stagger plus slight deterministic per-row shift.
	stagger := 0.5*float64(row&1) + (txswHashUnit(rowHash^0x9e3779b9)-0.5)*0.22
	xf := u*float64(cols) + stagger
	col := txswMod(int(math.Floor(xf)), cols)
	fx := xf - math.Floor(xf) // 0..1 within block

	// Distance to horizontal and vertical joints in course-height units so joint widths match visually.
	dyJoint := math.Min(fy, 1.0-fy)
	aspect := float64(rows) / float64(cols)
	dxJoint := math.Min(fx, 1.0-fx) * aspect

	edgeDist := math.Min(dxJoint, dyJoint)
	cornerDist := math.Hypot(dxJoint, dyJoint)

	halfMortar := mortar * 0.5
	stoneMask := txswSmoothstep(halfMortar*0.85, halfMortar*1.18, edgeDist)
	bevel := txswSmoothstep(halfMortar*0.8, halfMortar+bevelWidth, edgeDist)

	blockHash := txswHash2D(col, row, seed^0x517cc1b727220a95)
	return txswBlockSample{
		stoneMask:  stoneMask,
		bevel:      bevel,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		blockHash:  blockHash,
		localU:     fx,
		localV:     fy,
	}
}

// txswSampleDryStone evaluates a strictly periodic irregular hand-fitted fieldstone wall using stretched periodic Voronoi cells.
func txswSampleDryStone(u, v float64, rows int, mortar, bevelWidth float64, seed uint64) txswBlockSample {
	px := txswMaxInt(2, (rows*3+2)/4)
	py := rows
	_, f2, cellHash, dx, dy := txswPeriodicVoronoi(u, v, px, py, 0.76, seed^0xd475704e)
	f1 := math.Hypot(dx, dy)
	edgeDist := math.Max(0, f2-f1)

	creviceW := mortar * 1.15
	stoneMask := txswSmoothstep(creviceW*0.75, creviceW*1.25, edgeDist)
	// Rounded pillowed crown for rustic dry-stacked fieldstones.
	bevel := txswSmoothstep(creviceW*0.7, creviceW+bevelWidth*1.4, edgeDist)
	bevel = math.Pow(bevel, 0.78)

	return txswBlockSample{
		stoneMask:  stoneMask,
		bevel:      bevel,
		edgeDist:   edgeDist,
		cornerDist: edgeDist,
		blockHash:  cellHash,
		localU:     txswClamp(dx+0.5, 0, 1),
		localV:     txswClamp(dy+0.5, 0, 1),
	}
}

func txswComputeNormals(heightBuf []float64, width, height int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	sample := func(x, y int) float64 {
		wx := txswMod(x, width)
		wy := txswMod(y, height)
		return heightBuf[wy*width+wx]
	}

	// Scale Sobel gradient proportionally to resolution so perceived slope stays consistent across sizes; each axis spans one tile, so each scales with its own side.
	scaleX := max(strength*(float64(width)/512.0), strength*0.5)
	scaleY := max(strength*(float64(height)/512.0), strength*0.5)

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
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
				R: txswToByte(nx*0.5 + 0.5),
				G: txswToByte(ny*0.5 + 0.5),
				B: txswToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func txswComputeAO(heightBuf, stoneMaskBuf []float64, width, height int, dryStone bool) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, width, height))
	sample := func(x, y int) float64 {
		return heightBuf[txswMod(y, height)*width+txswMod(x, width)]
	}

	// The AO reach on each axis scales with that axis's side, as the height field does.
	r1x, r1y := txswMaxInt(1, width/128), txswMaxInt(1, height/128)
	r2x, r2y := txswMaxInt(2, width/48), txswMaxInt(2, height/48)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := y*width + x
			h := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1x, y+off[1]*r1y) - h
				if dh1 > 0 {
					occ += dh1
				}
				dh2 := sample(x+off[0]*r2x, y+off[1]*r2y) - h
				if dh2 > 0 {
					occ += dh2 * 0.7
				}
			}
			occ /= float64(len(offsets))

			// Combine cavity occlusion with mortar/crevice shadow.
			crevicePenalty := (1.0 - stoneMaskBuf[idx]) * 0.35
			if dryStone {
				crevicePenalty = (1.0 - stoneMaskBuf[idx]) * 0.65
			}
			ao := txswClamp(1.0-occ*2.6-crevicePenalty, 0.08, 1.0)
			img.SetGray(x, y, color.Gray{Y: txswToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(width*height)
}

func txswComputeSeamDiff(img *image.NRGBA) float64 {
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

func txswWritePNG(path string, img image.Image) error {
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

// txswPeriodicNoise evaluates strictly periodic 2D value noise with integer periods (px, py) on [0, 1) x [0, 1).
func txswPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	xf := u * float64(px)
	yf := v * float64(py)
	x0 := txswMod(int(math.Floor(xf)), px)
	y0 := txswMod(int(math.Floor(yf)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	tx := xf - math.Floor(xf)
	ty := yf - math.Floor(yf)
	sx := tx * tx * tx * (tx*(tx*6-15) + 10)
	sy := ty * ty * ty * (ty*(ty*6-15) + 10)

	n00 := txswHashUnit(txswHash2D(x0, y0, seed))
	n10 := txswHashUnit(txswHash2D(x1, y0, seed))
	n01 := txswHashUnit(txswHash2D(x0, y1, seed))
	n11 := txswHashUnit(txswHash2D(x1, y1, seed))

	nx0 := txswLerp(n00, n10, sx)
	nx1 := txswLerp(n01, n11, sx)
	return txswLerp(nx0, nx1, sy)
}

func txswPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * txswPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b97f4a7c15)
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

// txswPeriodicVoronoi evaluates strictly periodic 2D Voronoi cells on [0, 1) x [0, 1).
// Returns (f1, f2, nearestCellHash, dxToNearest, dyToNearest).
func txswPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (float64, float64, uint64, float64, float64) {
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
			cx := txswMod(ix+ox, px)
			cy := txswMod(iy+oy, py)
			h := txswHash2D(cx, cy, seed)
			rx := 0.5 + (txswHashUnit(h^0x123456789abcdef0)-0.5)*jitter
			ry := 0.5 + (txswHashUnit(h^0xfedcba9876543210)-0.5)*jitter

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

func txswHash2D(x, y int, seed uint64) uint64 {
	z := seed ^ (uint64(uint32(x)) * 0x9e3779b97f4a7c15) ^ (uint64(uint32(y)) * 0xbf58476d1ce4e5b9)
	return txswSplitMix64(z)
}

func txswSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func txswHashUnit(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func txswCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txswCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txswMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func txswWrap01(x float64) float64 {
	r := x - math.Floor(x)
	if r >= 1.0 {
		return 0.0
	}
	return r
}

func txswMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func txswClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txswLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txswSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := txswClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func txswMixRGB(a, b txswRGB, t float64) txswRGB {
	return txswRGB{
		r: txswLerp(a.r, b.r, t),
		g: txswLerp(a.g, b.g, t),
		b: txswLerp(a.b, b.b, t),
	}
}

func txswScaleRGB(c txswRGB, s float64) txswRGB {
	return txswRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func txswClampRGB(c txswRGB) txswRGB {
	return txswRGB{
		r: txswClamp(c.r, 0, 1),
		g: txswClamp(c.g, 0, 1),
		b: txswClamp(c.b, 0, 1),
	}
}

func txswLuma(c txswRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func txswToByte(v float64) uint8 {
	clamped := txswClamp(v, 0, 1)
	return uint8(math.Round(clamped * 255.0))
}

func txswRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
