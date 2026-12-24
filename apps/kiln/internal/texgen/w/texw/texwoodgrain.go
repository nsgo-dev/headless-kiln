package texw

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

var TexwoodgrainCommand = &clikit.Command{
	Name:    "texwoodgrain",
	Summary: "Synthesize seamless procedural continuous timber woodgrain PBR textures with growth rings, knots, pores, medullary rays, and varnish",
	Define:  txwgDefine,
}

const (
	txwgDefaultSize    = 512
	txwgMinSize        = 32
	txwgMaxSize        = 2048
	txwgDefaultPreset  = "oak"
	txwgDefaultRings   = 12.0
	txwgMinRings       = 2.0
	txwgMaxRings       = 48.0
	txwgDefaultKnots   = 2
	txwgMinKnots       = 0
	txwgMaxKnots       = 6
	txwgDefaultVarnish = 0.35
	txwgMinVarnish     = 0.0
	txwgMaxVarnish     = 1.0
	txwgDefaultSeed    = int64(1)
)

type txwgRGB struct {
	r, g, b float64
}

type txwgPresetSpec struct {
	name            string
	earlywood       txwgRGB
	latewood        txwgRGB
	poreColor       txwgRGB
	rayColor        txwgRGB
	knotCore        txwgRGB
	knotHalo        txwgRGB
	accentColor     txwgRGB
	defaultRings    float64
	defaultKnots    int
	defaultVarnish  float64
	baseRoughness   float64
	ringSharpness   float64
	cathedralAmp    float64
	warpAmp         float64
	fiberStrength   float64
	poreStrength    float64
	rayStrength     float64
	reliefScale     float64
	normalStrength  float64
	aoStrength      float64
	fissureStrength float64
	charCrackScale  float64
}

var txwgPresetOrder = []string{"oak", "walnut", "pine", "mahogany", "driftwood", "charred"}

var txwgPresets = map[string]txwgPresetSpec{
	"oak": {
		name:            "oak",
		earlywood:       txwgRGB{0.77, 0.59, 0.36},
		latewood:        txwgRGB{0.47, 0.31, 0.15},
		poreColor:       txwgRGB{0.22, 0.14, 0.07},
		rayColor:        txwgRGB{0.89, 0.74, 0.50},
		knotCore:        txwgRGB{0.20, 0.12, 0.06},
		knotHalo:        txwgRGB{0.42, 0.27, 0.13},
		accentColor:     txwgRGB{0.65, 0.47, 0.25},
		defaultRings:    12.0,
		defaultKnots:    2,
		defaultVarnish:  0.35,
		baseRoughness:   0.62,
		ringSharpness:   0.58,
		cathedralAmp:    0.55,
		warpAmp:         0.28,
		fiberStrength:   0.38,
		poreStrength:    0.55,
		rayStrength:     0.42,
		reliefScale:     0.48,
		normalStrength:  2.4,
		aoStrength:      0.45,
		fissureStrength: 0.08,
		charCrackScale:  0.0,
	},
	"walnut": {
		name:            "walnut",
		earlywood:       txwgRGB{0.43, 0.29, 0.19},
		latewood:        txwgRGB{0.21, 0.12, 0.07},
		poreColor:       txwgRGB{0.12, 0.07, 0.04},
		rayColor:        txwgRGB{0.52, 0.37, 0.24},
		knotCore:        txwgRGB{0.10, 0.06, 0.04},
		knotHalo:        txwgRGB{0.26, 0.15, 0.09},
		accentColor:     txwgRGB{0.34, 0.21, 0.13},
		defaultRings:    10.0,
		defaultKnots:    1,
		defaultVarnish:  0.50,
		baseRoughness:   0.52,
		ringSharpness:   0.50,
		cathedralAmp:    0.95,
		warpAmp:         0.36,
		fiberStrength:   0.32,
		poreStrength:    0.34,
		rayStrength:     0.12,
		reliefScale:     0.36,
		normalStrength:  1.9,
		aoStrength:      0.38,
		fissureStrength: 0.04,
		charCrackScale:  0.0,
	},
	"pine": {
		name:            "pine",
		earlywood:       txwgRGB{0.89, 0.76, 0.52},
		latewood:        txwgRGB{0.71, 0.51, 0.26},
		poreColor:       txwgRGB{0.50, 0.34, 0.16},
		rayColor:        txwgRGB{0.94, 0.84, 0.62},
		knotCore:        txwgRGB{0.25, 0.13, 0.06},
		knotHalo:        txwgRGB{0.55, 0.32, 0.14},
		accentColor:     txwgRGB{0.82, 0.65, 0.39},
		defaultRings:    7.0,
		defaultKnots:    4,
		defaultVarnish:  0.25,
		baseRoughness:   0.66,
		ringSharpness:   0.70,
		cathedralAmp:    0.65,
		warpAmp:         0.24,
		fiberStrength:   0.26,
		poreStrength:    0.18,
		rayStrength:     0.08,
		reliefScale:     0.42,
		normalStrength:  2.0,
		aoStrength:      0.40,
		fissureStrength: 0.06,
		charCrackScale:  0.0,
	},
	"mahogany": {
		name:            "mahogany",
		earlywood:       txwgRGB{0.49, 0.19, 0.13},
		latewood:        txwgRGB{0.27, 0.08, 0.06},
		poreColor:       txwgRGB{0.16, 0.05, 0.03},
		rayColor:        txwgRGB{0.62, 0.28, 0.19},
		knotCore:        txwgRGB{0.15, 0.05, 0.03},
		knotHalo:        txwgRGB{0.34, 0.12, 0.08},
		accentColor:     txwgRGB{0.56, 0.23, 0.15},
		defaultRings:    18.0,
		defaultKnots:    0,
		defaultVarnish:  0.82,
		baseRoughness:   0.38,
		ringSharpness:   0.38,
		cathedralAmp:    0.20,
		warpAmp:         0.14,
		fiberStrength:   0.45,
		poreStrength:    0.28,
		rayStrength:     0.22,
		reliefScale:     0.24,
		normalStrength:  1.4,
		aoStrength:      0.28,
		fissureStrength: 0.02,
		charCrackScale:  0.0,
	},
	"driftwood": {
		name:            "driftwood",
		earlywood:       txwgRGB{0.67, 0.66, 0.62},
		latewood:        txwgRGB{0.44, 0.43, 0.40},
		poreColor:       txwgRGB{0.24, 0.23, 0.21},
		rayColor:        txwgRGB{0.76, 0.75, 0.71},
		knotCore:        txwgRGB{0.26, 0.24, 0.22},
		knotHalo:        txwgRGB{0.38, 0.37, 0.34},
		accentColor:     txwgRGB{0.56, 0.54, 0.49},
		defaultRings:    11.0,
		defaultKnots:    2,
		defaultVarnish:  0.05,
		baseRoughness:   0.88,
		ringSharpness:   0.64,
		cathedralAmp:    0.60,
		warpAmp:         0.42,
		fiberStrength:   0.58,
		poreStrength:    0.48,
		rayStrength:     0.06,
		reliefScale:     0.85,
		normalStrength:  4.2,
		aoStrength:      0.72,
		fissureStrength: 0.65,
		charCrackScale:  0.0,
	},
	"charred": {
		name:            "charred",
		earlywood:       txwgRGB{0.15, 0.14, 0.13},
		latewood:        txwgRGB{0.08, 0.07, 0.07},
		poreColor:       txwgRGB{0.04, 0.04, 0.04},
		rayColor:        txwgRGB{0.22, 0.20, 0.19},
		knotCore:        txwgRGB{0.05, 0.04, 0.04},
		knotHalo:        txwgRGB{0.12, 0.09, 0.07},
		accentColor:     txwgRGB{0.30, 0.15, 0.07},
		defaultRings:    10.0,
		defaultKnots:    1,
		defaultVarnish:  0.30,
		baseRoughness:   0.68,
		ringSharpness:   0.56,
		cathedralAmp:    0.45,
		warpAmp:         0.30,
		fiberStrength:   0.42,
		poreStrength:    0.30,
		rayStrength:     0.05,
		reliefScale:     0.92,
		normalStrength:  4.6,
		aoStrength:      0.78,
		fissureStrength: 0.35,
		charCrackScale:  1.0,
	},
}

type txwgOptions struct {
	Width   int
	Height  int
	Preset  string
	Rings   float64
	Knots   int
	Varnish float64
	Seed    int64
}

type txwgMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	Height           *image.Gray
	AO               *image.Gray
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type txwgReport struct {
	Output           string  `json:"output"`
	OutNormal        string  `json:"outNormal"`
	OutRoughness     string  `json:"outRoughness"`
	OutHeight        string  `json:"outHeight"`
	OutAO            string  `json:"outAO"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Preset           string  `json:"preset"`
	Rings            float64 `json:"rings"`
	Knots            int     `json:"knots"`
	Varnish          float64 `json:"varnish"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type txwgResult struct {
	clikit.Result
	txwgReport
}

type txwgKnot struct {
	u, v     float64
	rx, ry   float64
	strength float64
	spin     float64
}

func txwgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		presetStr string
		rings     float64
		knots     int
		varnish   float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&out, "o", "", "output albedo PNG `file` or path prefix for PBR maps (required)")
	fs.StringVar(&presetStr, "preset", txwgDefaultPreset, "timber species `preset` ("+strings.Join(txwgPresetOrder, ", ")+")")
	size := clikit.SizeVar(fs, txwgDefaultSize, txwgMinSize, txwgMaxSize)
	fs.Float64Var(&rings, "rings", txwgDefaultRings, fmt.Sprintf("growth ring `frequency` per tile (%g..%g; uses preset default when omitted)", txwgMinRings, txwgMaxRings))
	fs.IntVar(&knots, "knots", txwgDefaultKnots, fmt.Sprintf("number of organic warped wood `knots` (%d..%d; uses preset default when omitted)", txwgMinKnots, txwgMaxKnots))
	fs.Float64Var(&varnish, "varnish", txwgDefaultVarnish, fmt.Sprintf("clearcoat gloss `smoothness` (%g..%g; uses preset default when omitted)", txwgMinVarnish, txwgMaxVarnish))
	fs.Int64Var(&seed, "seed", txwgDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex woodgrain takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex woodgrain requires -o <output.png>")
		}

		presetKey := strings.ToLower(strings.TrimSpace(presetStr))
		spec, ok := txwgPresets[presetKey]
		if !ok {
			return clikit.Usagef("-preset: unknown woodgrain preset %q (want one of %s)", presetStr, strings.Join(txwgPresetOrder, ", "))
		}

		if err := size.Check(); err != nil {
			return err
		}

		explicit := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			explicit[f.Name] = true
		})

		effRings := spec.defaultRings
		if explicit["rings"] {
			if err := txwgCheckFloatRange("rings", rings, txwgMinRings, txwgMaxRings); err != nil {
				return err
			}
			effRings = rings
		}

		effKnots := spec.defaultKnots
		if explicit["knots"] {
			if err := txwgCheckIntRange("knots", knots, txwgMinKnots, txwgMaxKnots); err != nil {
				return err
			}
			effKnots = knots
		}

		effVarnish := spec.defaultVarnish
		if explicit["varnish"] {
			if err := txwgCheckFloatRange("varnish", varnish, txwgMinVarnish, txwgMaxVarnish); err != nil {
				return err
			}
			effVarnish = varnish
		}

		opts := txwgOptions{
			Width:   size.W,
			Height:  size.H,
			Preset:  spec.name,
			Rings:   effRings,
			Knots:   effKnots,
			Varnish: effVarnish,
			Seed:    seed,
		}

		maps := txwgSynthesize(opts, spec)
		albedoPath, normalPath, roughPath, heightPath, aoPath := txwgResolvePaths(out)

		if err := txwgWritePNG(albedoPath, maps.Albedo); err != nil {
			return err
		}
		if err := txwgWritePNG(normalPath, maps.Normal); err != nil {
			return err
		}
		if err := txwgWritePNG(roughPath, maps.Roughness); err != nil {
			return err
		}
		if err := txwgWritePNG(heightPath, maps.Height); err != nil {
			return err
		}
		if err := txwgWritePNG(aoPath, maps.AO); err != nil {
			return err
		}

		report := txwgReport{
			Output:           albedoPath,
			OutNormal:        normalPath,
			OutRoughness:     roughPath,
			OutHeight:        heightPath,
			OutAO:            aoPath,
			Resolution:       [2]int{size.W, size.H},
			Preset:           spec.name,
			Rings:            effRings,
			Knots:            effKnots,
			Varnish:          effVarnish,
			Seed:             seed,
			MeanLuminance:    txwgRound4(maps.MeanLuminance),
			MeanRoughness:    txwgRound4(maps.MeanRoughness),
			SeamlessEdgeDiff: txwgRound4(maps.SeamlessEdgeDiff),
		}
		if size.W == size.H {
			report.Size = size.W
		}

		doc := txwgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texwoodgrain"},
			txwgReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, rings=%g, knots=%d, varnish=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				report.Output, size.W, size.H, report.Preset,
				report.Rings, report.Knots, report.Varnish, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txwgResolvePaths(out string) (albedo, normal, rough, height, ao string) {
	ext := filepath.Ext(out)
	if strings.EqualFold(ext, ".png") {
		albedo = out
		stem := strings.TrimSuffix(out, ext)
		if strings.HasSuffix(strings.ToLower(stem), "_albedo") {
			stem = stem[:len(stem)-len("_albedo")]
		}
		return albedo, stem + "_normal.png", stem + "_roughness.png", stem + "_height.png", stem + "_ao.png"
	}
	return out + "_albedo.png", out + "_normal.png", out + "_roughness.png", out + "_height.png", out + "_ao.png"
}

func txwgWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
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

func txwgSynthesize(opts txwgOptions, spec txwgPresetSpec) txwgMaps {
	nw, nh := opts.Width, opts.Height
	rect := image.Rect(0, 0, nw, nh)
	albedo := image.NewNRGBA(rect)
	normal := image.NewNRGBA(rect)
	roughImg := image.NewGray(rect)
	heightImg := image.NewGray(rect)
	aoImg := image.NewGray(rect)

	heightField := make([]float64, nw*nh)
	knots := txwgGenerateKnots(opts.Knots, opts.Seed)

	// Integer ring frequency across U guarantees exact periodic wrap at u=0 and u=1.
	ringFreq := math.Max(2.0, math.Round(opts.Rings))
	archPhaseU := txwgHashUnit(opts.Seed, 11, 17) * 2 * math.Pi
	archPhaseV := txwgHashUnit(opts.Seed, 23, 31) * 2 * math.Pi
	archShift := 1.0 + math.Floor(txwgHashUnit(opts.Seed, 37, 43)*2.0)

	var lumaSum, roughSum float64
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)

	for y := 0; y < nh; y++ {
		v := float64(y) * invH
		for x := 0; x < nw; x++ {
			u := float64(x) * invW

			// Multi-scale periodic domain warp for organic timber growth.
			warpLow := txwgFBMPeriodic(u, v, 2, 1, 3, opts.Seed+101) - 0.5
			warpMed := txwgFBMPeriodic(u, v, 5, 2, 3, opts.Seed+211) - 0.5
			warpFine := txwgFBMPeriodic(u, v, 14, 4, 2, opts.Seed+307) - 0.5

			// Periodic cathedral arch undulation typical of tangential-cut lumber.
			cathedral := spec.cathedralAmp *
				(0.5 - 0.5*math.Cos(2*math.Pi*u+archPhaseU)) *
				(0.5 + 0.5*math.Cos(2*math.Pi*archShift*v+archPhaseV))

			// Accumulate organic wood knot deflection, concentric knot rings, and core mask.
			knotDeflect := 0.0
			knotMask := 0.0
			knotHalo := 0.0
			knotRimCrack := 0.0
			knotRingPulse := 0.0

			for _, k := range knots {
				du := txwgWrapDelta(u - k.u)
				dv := txwgWrapDelta(v - k.v)
				nx := du / k.rx
				ny := dv / k.ry
				dist := math.Hypot(nx, ny)
				if dist >= 3.0 {
					continue
				}
				// Smooth quintic falloff reaches zero well before the toroidal half-period.
				falloff := txwgSmoothFalloff(dist, 0.0, 3.0)
				// Fibers part around the branch stub and bunch up tightly inside.
				knotDeflect += k.strength * falloff * (1.85*math.Exp(-dist*dist*1.35) + 0.45*nx*math.Exp(-dist*dist*0.9)*k.spin)

				if dist < 1.55 {
					haloW := txwgSmoothFalloff(dist, 0.55, 1.55)
					if haloW > knotHalo {
						knotHalo = haloW
					}
				}
				if dist < 1.05 {
					coreW := txwgSmoothFalloff(dist, 0.15, 1.05)
					if coreW > knotMask {
						knotMask = coreW
					}
					// Concentric dark rings inside the knot core.
					knotRingPulse = math.Max(knotRingPulse, coreW*(0.5+0.5*math.Sin(dist*18.0)))
					// Subtle shrinkage check around knot perimeter.
					rimDist := math.Abs(dist - 0.88)
					if rimDist < 0.14 {
						crack := (1.0 - rimDist/0.14) * 0.85
						if crack > knotRimCrack {
							knotRimCrack = crack
						}
					}
				}
			}

			// Evaluate asymmetric annual growth ring phase.
			ringCoord := ringFreq*u +
				cathedral +
				spec.warpAmp*(warpLow*1.8+warpMed*0.65+warpFine*0.18) +
				knotDeflect
			ringVal := txwgRingProfile(ringCoord, spec.ringSharpness)

			// Fine longitudinal wood fibers stretched along V.
			fiber := txwgFBMPeriodic(u, v, 40, 5, 3, opts.Seed+409)
			microFiber := txwgFBMPeriodic(u, v, 84, 10, 2, opts.Seed+503)

			// Vessel pores: short dark vertical streaks concentrated in earlywood transitions.
			poreNoise := txwgValueNoisePeriodic(u*56.0+warpMed*1.4, v*10.0, 56, 10, opts.Seed+607)
			poreBand := 0.35 + 0.65*(1.0-ringVal)
			pore := txwgSmoothstep(0.73, 0.90, poreNoise) * spec.poreStrength * poreBand

			// Medullary ray flecks: horizontal shimmering bands perpendicular to the grain.
			rayNoise := txwgValueNoisePeriodic(u*8.0, v*44.0+warpLow*1.2, 8, 44, opts.Seed+709)
			rayMod := txwgValueNoisePeriodic(u*20.0, v*14.0, 20, 14, opts.Seed+811)
			ray := txwgSmoothstep(0.68, 0.88, rayNoise) * txwgSmoothstep(0.42, 0.78, rayMod) * spec.rayStrength

			// Deep grain fissures for weathered driftwood and charred cedar.
			fissure := 0.0
			if spec.fissureStrength > 0 {
				fNoise := txwgFBMPeriodic(u, v, 24, 3, 3, opts.Seed+907)
				fissure = txwgSmoothstep(0.60, 0.84, fNoise) * (0.4 + 0.6*(1.0-ringVal)) * spec.fissureStrength
			}

			// Alligator-crack cellular char pattern for Japanese shou-sugi-ban cedar.
			charCrack := 0.0
			charScaleHighlight := 0.0
			if spec.charCrackScale > 0 {
				edgeDist, cellVal := txwgWorleyPeriodic(u, v, 10, 18, opts.Seed+1013)
				charCrack = (1.0 - txwgSmoothstep(0.03, 0.17, edgeDist)) * spec.charCrackScale
				charScaleHighlight = (0.35 + 0.65*cellVal) * (1.0 - charCrack)
			}

			// Broad tonal blotchiness for natural lumber heartwood/sapwood variation.
			tonalShift := txwgFBMPeriodic(u, v, 3, 2, 2, opts.Seed+1109) - 0.5

			// Compose albedo color.
			col := txwgLerpRGB(spec.earlywood, spec.latewood, ringVal)
			col = txwgLerpRGB(col, spec.accentColor, txwgClamp01(0.18+tonalShift*0.45)*0.32)

			// Apply longitudinal fiber modulation.
			fiberDelta := (fiber - 0.5) * spec.fiberStrength * 0.28
			fiberDelta += (microFiber - 0.5) * spec.fiberStrength * 0.12
			col = txwgScaleRGB(col, 1.0+fiberDelta)

			// Apply medullary ray shimmer.
			if ray > 0 {
				col = txwgLerpRGB(col, spec.rayColor, ray*0.58)
			}

			// Apply knot halo and dark resinous knot core.
			if knotHalo > 0 {
				col = txwgLerpRGB(col, spec.knotHalo, knotHalo*0.55)
			}
			if knotMask > 0 {
				knotCol := txwgLerpRGB(spec.knotCore, spec.knotHalo, knotRingPulse*0.45)
				col = txwgLerpRGB(col, knotCol, knotMask*0.88)
			}

			// Apply vessel pores, fissures, and knot rim cracks.
			crevice := txwgClamp01(pore*0.85 + fissure*0.80 + knotRimCrack*0.90)
			if crevice > 0 {
				col = txwgLerpRGB(col, spec.poreColor, crevice*0.82)
			}

			// Apply charred cedar alligator-crack darkening and subtle ember-warm crevice tint.
			if spec.charCrackScale > 0 {
				emberHint := txwgSmoothstep(0.55, 0.95, charCrack) * (0.35 + 0.65*txwgValueNoisePeriodic(u*16, v*16, 16, 16, opts.Seed+1213))
				col = txwgScaleRGB(col, 0.72+0.42*charScaleHighlight)
				col = txwgLerpRGB(col, spec.poreColor, charCrack*0.85)
				col = txwgLerpRGB(col, spec.accentColor, emberHint*0.26)
			}

			// Varnish/oil slightly deepens and saturates wood albedo (wet-coat darkening).
			if opts.Varnish > 0 {
				darken := 1.0 - opts.Varnish*0.16
				col = txwgScaleRGB(col, darken)
				col = txwgBoostSaturation(col, 1.0+opts.Varnish*0.14)
			}

			col = txwgClampRGB(col)
			albedo.SetNRGBA(x, y, color.NRGBA{
				R: txwgToByte(col.r),
				G: txwgToByte(col.g),
				B: txwgToByte(col.b),
				A: 255,
			})
			lumaSum += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b

			// Compose height field (latewood sits prouder; pores, fissures, and char cracks recess).
			h := 0.50 +
				(ringVal-0.5)*0.26*spec.reliefScale +
				(fiber-0.5)*0.14*spec.reliefScale +
				(microFiber-0.5)*0.06*spec.reliefScale +
				ray*0.04*spec.reliefScale -
				pore*0.24*spec.reliefScale -
				fissure*0.38*spec.reliefScale -
				knotRimCrack*0.34 -
				knotMask*0.08
			if spec.charCrackScale > 0 {
				h += charScaleHighlight*0.14 - charCrack*0.42
			}
			// Clearcoat varnish levels micro-height relief smoothly.
			h = txwgLerp(h, 0.50+(h-0.50)*0.45, opts.Varnish*0.65)
			h = txwgClamp01(h)
			heightField[y*nw+x] = h
			heightImg.SetGray(x, y, color.Gray{Y: txwgToByte(h)})

			// Compose roughness map.
			rough := spec.baseRoughness +
				(0.5-ringVal)*0.12 +
				(0.5-fiber)*0.08 +
				pore*0.20 +
				fissure*0.18 +
				knotRimCrack*0.22 -
				ray*0.14 -
				knotMask*0.06
			if spec.charCrackScale > 0 {
				// Raised carbonized scales have a subtle satin sheen; deep char cracks are matte soot.
				rough = rough - charScaleHighlight*0.16 + charCrack*0.28
			}
			// Varnish smoothly drives surface roughness down toward glossy clearcoat.
			varnishTarget := 0.07 + crevice*0.18 + charCrack*0.22
			rough = txwgLerp(rough, varnishTarget, opts.Varnish*0.86)
			rough = txwgClamp(rough, 0.05, 0.98)
			roughImg.SetGray(x, y, color.Gray{Y: txwgToByte(rough)})
			roughSum += rough
		}
	}

	// Compute seamless tangent-space normal map and multi-radius toroidal AO from heightField.
	txwgComputeNormalAndAO(heightField, nw, nh, spec.normalStrength*(1.0-opts.Varnish*0.40), spec.aoStrength, normal, aoImg)

	totalPixels := float64(nw * nh)
	return txwgMaps{
		Albedo:           albedo,
		Normal:           normal,
		Roughness:        roughImg,
		Height:           heightImg,
		AO:               aoImg,
		MeanLuminance:    lumaSum / totalPixels,
		MeanRoughness:    roughSum / totalPixels,
		SeamlessEdgeDiff: txwgSeamlessEdgeDiff(albedo),
	}
}

func txwgGenerateKnots(count int, seed int64) []txwgKnot {
	if count <= 0 {
		return nil
	}
	knots := make([]txwgKnot, 0, count)
	for i := 0; i < count; i++ {
		// Stratified grid placement with deterministic jitter avoids overlapping knots.
		u := math.Mod((float64(i)+0.5)/float64(count)+(txwgHashUnit(seed, int64(i*7+1), 19)-0.5)*0.22+1.0, 1.0)
		v := txwgHashUnit(seed, int64(i*13+5), 41)
		rx := 0.032 + txwgHashUnit(seed, int64(i*17+3), 59)*0.032
		ry := rx * (1.75 + txwgHashUnit(seed, int64(i*23+7), 73)*1.10)
		strength := 0.55 + txwgHashUnit(seed, int64(i*29+11), 89)*0.55
		spin := 1.0
		if txwgHashUnit(seed, int64(i*31+13), 97) < 0.5 {
			spin = -1.0
		}
		knots = append(knots, txwgKnot{
			u:        u,
			v:        v,
			rx:       rx,
			ry:       ry,
			strength: strength,
			spin:     spin,
		})
	}
	return knots
}

func txwgComputeNormalAndAO(height []float64, w, h int, normalStrength, aoStrength float64, normalOut *image.NRGBA, aoOut *image.Gray) {
	sample := func(x, y int) float64 {
		wx := ((x % w) + w) % w
		wy := ((y % h) + h) % h
		return height[wy*w+wx]
	}

	aoRadii := [3]int{1, 2, 4}
	aoWeights := [3]float64{0.50, 0.32, 0.18}
	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Toroidal 3x3 Sobel filter for seamless tangent-space normals.
			tl := sample(x-1, y-1)
			t := sample(x, y-1)
			tr := sample(x+1, y-1)
			l := sample(x-1, y)
			c := sample(x, y)
			r := sample(x+1, y)
			bl := sample(x-1, y+1)
			b := sample(x, y+1)
			br := sample(x+1, y+1)

			dx := (tr + 2*r + br) - (tl + 2*l + bl)
			dy := (bl + 2*b + br) - (tl + 2*t + tr)

			nx := -dx * normalStrength
			ny := dy * normalStrength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalOut.SetNRGBA(x, y, color.NRGBA{
				R: txwgToByte(nx*0.5 + 0.5),
				G: txwgToByte(ny*0.5 + 0.5),
				B: txwgToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-radius toroidal horizon occlusion for seamless AO.
			occ := 0.0
			for ri, rad := range aoRadii {
				ringOcc := 0.0
				for _, d := range dirs {
					diff := sample(x+d[0]*rad, y+d[1]*rad) - c
					if diff > 0 {
						ringOcc += diff
					}
				}
				occ += (ringOcc / 8.0) * aoWeights[ri]
			}
			ao := txwgClamp01(1.0 - occ*5.2*aoStrength)
			aoOut.SetGray(x, y, color.Gray{Y: txwgToByte(ao)})
		}
	}
}

func txwgSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		count += 3.0 * 255.0
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3.0 * 255.0
	}
	return sum / count
}

// txwgRingProfile maps a continuous ring coordinate to an asymmetric earlywood/latewood profile in [0, 1].
func txwgRingProfile(coord, sharpness float64) float64 {
	f := coord - math.Floor(coord)
	// Gradual earlywood rise followed by a denser latewood band and clean annual boundary.
	riseEnd := 0.72
	peakEnd := 0.90
	var v float64
	switch {
	case f < riseEnd:
		t := f / riseEnd
		v = math.Pow(t, 1.35+sharpness*1.2) * 0.82
	case f < peakEnd:
		t := (f - riseEnd) / (peakEnd - riseEnd)
		v = 0.82 + 0.18*math.Sin(t*math.Pi*0.5)
	default:
		t := (f - peakEnd) / (1.0 - peakEnd)
		v = 1.0 - txwgSmoothstep(0.0, 1.0, t)
	}
	return txwgClamp01(v)
}

func txwgFBMPeriodic(u, v float64, basePX, basePY, octaves int, seed int64) float64 {
	amp := 0.5
	total := 0.0
	norm := 0.0
	px, py := basePX, basePY
	for i := 0; i < octaves; i++ {
		total += amp * txwgValueNoisePeriodic(u*float64(px), v*float64(py), px, py, seed+int64(i*97))
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func txwgValueNoisePeriodic(x, y float64, px, py int, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	x0 := ((ix % px) + px) % px
	x1 := (x0 + 1) % px
	y0 := ((iy % py) + py) % py
	y1 := (y0 + 1) % py

	n00 := txwgHashUnit(seed, int64(x0), int64(y0))
	n10 := txwgHashUnit(seed, int64(x1), int64(y0))
	n01 := txwgHashUnit(seed, int64(x0), int64(y1))
	n11 := txwgHashUnit(seed, int64(x1), int64(y1))

	nx0 := txwgLerp(n00, n10, ux)
	nx1 := txwgLerp(n01, n11, ux)
	return txwgLerp(nx0, nx1, uy)
}

// txwgWorleyPeriodic evaluates periodic 2D cellular F2-F1 edge distance and cell value on a torus.
func txwgWorleyPeriodic(u, v float64, px, py int, seed int64) (edgeDist, cellVal float64) {
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	f1 := 1e9
	f2 := 1e9
	bestVal := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := ((cx % px) + px) % px
			wy := ((cy % py) + py) % py

			jx := 0.15 + 0.70*txwgHashUnit(seed, int64(wx), int64(wy))
			jy := 0.15 + 0.70*txwgHashUnit(seed+37, int64(wx), int64(wy))

			ddx := (float64(cx) + jx) - gx
			ddy := (float64(cy) + jy) - gy
			d := math.Hypot(ddx, ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestVal = txwgHashUnit(seed+71, int64(wx), int64(wy))
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f2 - f1, bestVal
}

func txwgHashUnit(seed, x, y int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(x)*0xbf58476d1ce4e5b9 ^ uint64(y)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func txwgWrapDelta(d float64) float64 {
	d -= math.Round(d)
	return d
}

func txwgSmoothFalloff(x, edge0, edge1 float64) float64 {
	t := txwgClamp01((x - edge0) / (edge1 - edge0))
	inv := 1.0 - t
	return inv * inv * inv * (inv*(inv*6.0-15.0) + 10.0)
}

func txwgSmoothstep(edge0, edge1, x float64) float64 {
	t := txwgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func txwgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txwgLerpRGB(a, b txwgRGB, t float64) txwgRGB {
	return txwgRGB{
		r: txwgLerp(a.r, b.r, t),
		g: txwgLerp(a.g, b.g, t),
		b: txwgLerp(a.b, b.b, t),
	}
}

func txwgScaleRGB(c txwgRGB, s float64) txwgRGB {
	return txwgRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func txwgBoostSaturation(c txwgRGB, sat float64) txwgRGB {
	luma := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
	return txwgRGB{
		r: luma + (c.r-luma)*sat,
		g: luma + (c.g-luma)*sat,
		b: luma + (c.b-luma)*sat,
	}
}

func txwgClampRGB(c txwgRGB) txwgRGB {
	return txwgRGB{
		r: txwgClamp01(c.r),
		g: txwgClamp01(c.g),
		b: txwgClamp01(c.b),
	}
}

func txwgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txwgClamp01(v float64) float64 {
	return txwgClamp(v, 0.0, 1.0)
}

func txwgToByte(v float64) uint8 {
	return uint8(math.Round(txwgClamp01(v) * 255.0))
}

func txwgRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func txwgCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txwgCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
