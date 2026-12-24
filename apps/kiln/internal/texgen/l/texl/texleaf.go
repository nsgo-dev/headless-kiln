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
	"strings"
)

var TexleafCommand = &clikit.Command{
	Name:    "texleaf",
	Summary: "Synthesize seamless procedural fallen leaves, forest foliage, hedge canopy, tropical leaves, dead litter, and clover bed PBR textures",
	Define:  txlfDefine,
}

const (
	txlfDefaultPreset  = "autumn"
	txlfDefaultSize    = 512
	txlfMinSize        = 32
	txlfMaxSize        = 2048
	txlfDefaultDensity = 120
	txlfMinDensity     = 10
	txlfMaxDensity     = 1000
	txlfDefaultWet     = 0.25
	txlfDefaultVeins   = 0.70
	txlfDefaultSeed    = int64(42)
)

var txlfPresetList = []string{"autumn", "forest", "hedge", "tropical", "dead", "clover"}

type txlfResult struct {
	clikit.Result
	txlfReport
}

type txlfReport struct {
	Output           string  `json:"output"`
	OutAlbedo        string  `json:"outAlbedo"`
	OutNormal        string  `json:"outNormal"`
	OutRoughness     string  `json:"outRoughness"`
	OutHeight        string  `json:"outHeight"`
	OutAO            string  `json:"outAO"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Preset           string  `json:"preset"`
	Density          int     `json:"density"`
	Wet              float64 `json:"wet"`
	Veins            float64 `json:"veins"`
	Seed             int64   `json:"seed"`
	LeafCount        int     `json:"leafCount"`
	LeafCoverage     float64 `json:"leafCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type txlfOptions struct {
	Preset  string
	Width   int
	Height  int
	Density int
	Wet     float64
	Veins   float64
	Seed    int64
}

type txlfOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	Height    string
	AO        string
}

type txlfRGB struct {
	r, g, b float64
}

type txlfPresetSpec struct {
	name            string
	defaultWet      float64
	baseSoilA       txlfRGB
	baseSoilB       txlfRGB
	soilRoughness   float64
	leafRoughMin    float64
	leafRoughMax    float64
	sizeMin         float64
	sizeMax         float64
	aspectMin       float64
	aspectMax       float64
	palette         []txlfRGB
	veinTint        txlfRGB
	veinTintAmt     float64
	normalStrength  float64
	creviceDarken   float64
	curlAmount      float64
	twigCountFactor float64
	mossySubstrate  bool
	glossyRainSheen bool
	densityScale    float64
	shapeKind       int
	secondaryKind   int
	secondaryProb   float64
}

const (
	txlfKindMaple = iota
	txlfKindOak
	txlfKindOvate
	txlfKindSerrated
	txlfKindBoxwood
	txlfKindIvy
	txlfKindMonstera
	txlfKindPalm
	txlfKindCurledDead
	txlfKindClover
)

func txlfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out     string
		preset  string
		density int
		wet     float64
		veins   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&out, "o", "", "output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, height, ao) (required)")
	fs.StringVar(&preset, "preset", txlfDefaultPreset, "foliage surface `preset` ("+strings.Join(txlfPresetList, ", ")+")")
	size := clikit.SizeVar(fs, txlfDefaultSize, txlfMinSize, txlfMaxSize)
	fs.IntVar(&density, "density", txlfDefaultDensity, fmt.Sprintf("leaf scatter `density` per tile (%d..%d)", txlfMinDensity, txlfMaxDensity))
	fs.Float64Var(&wet, "wet", txlfDefaultWet, "surface `wetness` and roughness reduction (0..1; uses preset default when omitted)")
	fs.Float64Var(&veins, "veins", txlfDefaultVeins, "leaf midrib and lateral `veins` normal relief strength (0..1)")
	fs.Int64Var(&seed, "seed", txlfDefaultSeed, "deterministic integer `seed` for leaf placement and color variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex leaf takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex leaf requires -o <path>")
		}

		spec, err := txlfLookupPreset(preset)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := txlfCheckIntRange("density", density, txlfMinDensity, txlfMaxDensity); err != nil {
			return err
		}
		if err := txlfCheckFloatRange("wet", wet, 0, 1); err != nil {
			return err
		}
		if err := txlfCheckFloatRange("veins", veins, 0, 1); err != nil {
			return err
		}

		wetExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wet" {
				wetExplicit = true
			}
		})
		effectiveWet := wet
		if !wetExplicit {
			effectiveWet = spec.defaultWet
		}

		opts := txlfOptions{
			Preset:  spec.name,
			Width:   size.W,
			Height:  size.H,
			Density: density,
			Wet:     effectiveWet,
			Veins:   veins,
			Seed:    seed,
		}

		paths := txlfResolveOutputPaths(out)
		maps, report := txlfGenerate(opts, spec)
		report.Output = paths.Albedo
		report.OutAlbedo = paths.Albedo
		report.OutNormal = paths.Normal
		report.OutRoughness = paths.Roughness
		report.OutHeight = paths.Height
		report.OutAO = paths.AO

		if err := txlfWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := txlfWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := txlfWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := txlfWritePNG(paths.Height, maps.height); err != nil {
			return err
		}
		if err := txlfWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}

		doc := txlfResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texleaf"},
			txlfReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, density=%d, wet=%.2f, veins=%.2f, seed=%d, leaves=%d, coverage=%.3f, seam=%.4f)\n",
				report.Output, report.Resolution[0], report.Resolution[1], report.Preset, report.Density,
				report.Wet, report.Veins, report.Seed, report.LeafCount, report.LeafCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txlfCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txlfCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txlfLookupPreset(name string) (txlfPresetSpec, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	switch key {
	case "autumn":
		return txlfPresetSpec{
			name:          "autumn",
			defaultWet:    0.30,
			baseSoilA:     txlfRGB{0.15, 0.10, 0.07},
			baseSoilB:     txlfRGB{0.25, 0.17, 0.11},
			soilRoughness: 0.90,
			leafRoughMin:  0.52,
			leafRoughMax:  0.78,
			sizeMin:       0.085,
			sizeMax:       0.175,
			aspectMin:     0.78,
			aspectMax:     1.08,
			palette: []txlfRGB{
				{0.72, 0.17, 0.11}, // crimson maple
				{0.83, 0.36, 0.11}, // burnt orange
				{0.88, 0.55, 0.14}, // amber
				{0.85, 0.68, 0.17}, // golden yellow
				{0.55, 0.23, 0.10}, // deep russet
				{0.44, 0.26, 0.14}, // weathered bronze
			},
			veinTint:        txlfRGB{0.42, 0.18, 0.08},
			veinTintAmt:     0.32,
			normalStrength:  3.2,
			creviceDarken:   0.52,
			curlAmount:      0.22,
			twigCountFactor: 0.08,
			densityScale:    1.15,
			shapeKind:       txlfKindMaple,
			secondaryKind:   txlfKindOak,
			secondaryProb:   0.45,
		}, nil
	case "forest":
		return txlfPresetSpec{
			name:          "forest",
			defaultWet:    0.35,
			baseSoilA:     txlfRGB{0.13, 0.14, 0.09},
			baseSoilB:     txlfRGB{0.23, 0.20, 0.13},
			soilRoughness: 0.88,
			leafRoughMin:  0.44,
			leafRoughMax:  0.68,
			sizeMin:       0.070,
			sizeMax:       0.145,
			aspectMin:     0.52,
			aspectMax:     0.78,
			palette: []txlfRGB{
				{0.17, 0.35, 0.13}, // deep woodland green
				{0.24, 0.45, 0.16}, // fern green
				{0.33, 0.53, 0.19}, // sunlit leaf green
				{0.29, 0.42, 0.14}, // olive green
				{0.39, 0.44, 0.17}, // dappled chartreuse
			},
			veinTint:        txlfRGB{0.45, 0.58, 0.25},
			veinTintAmt:     0.28,
			normalStrength:  2.8,
			creviceDarken:   0.48,
			curlAmount:      0.16,
			twigCountFactor: 0.22,
			mossySubstrate:  true,
			densityScale:    1.10,
			shapeKind:       txlfKindOvate,
			secondaryKind:   txlfKindSerrated,
			secondaryProb:   0.45,
		}, nil
	case "hedge":
		return txlfPresetSpec{
			name:          "hedge",
			defaultWet:    0.15,
			baseSoilA:     txlfRGB{0.04, 0.09, 0.04},
			baseSoilB:     txlfRGB{0.08, 0.16, 0.07},
			soilRoughness: 0.92,
			leafRoughMin:  0.34,
			leafRoughMax:  0.56,
			sizeMin:       0.055,
			sizeMax:       0.115,
			aspectMin:     0.60,
			aspectMax:     0.85,
			palette: []txlfRGB{
				{0.11, 0.27, 0.10}, // shaded boxwood
				{0.15, 0.36, 0.12}, // rich ivy green
				{0.20, 0.45, 0.16}, // fresh hedge shoot
				{0.26, 0.52, 0.19}, // bright trim highlight
			},
			veinTint:        txlfRGB{0.34, 0.56, 0.24},
			veinTintAmt:     0.26,
			normalStrength:  3.4,
			creviceDarken:   0.68,
			curlAmount:      0.12,
			twigCountFactor: 0.04,
			densityScale:    1.65,
			shapeKind:       txlfKindBoxwood,
			secondaryKind:   txlfKindIvy,
			secondaryProb:   0.38,
		}, nil
	case "tropical":
		return txlfPresetSpec{
			name:          "tropical",
			defaultWet:    0.60,
			baseSoilA:     txlfRGB{0.06, 0.12, 0.07},
			baseSoilB:     txlfRGB{0.11, 0.19, 0.10},
			soilRoughness: 0.72,
			leafRoughMin:  0.18,
			leafRoughMax:  0.38,
			sizeMin:       0.145,
			sizeMax:       0.275,
			aspectMin:     0.68,
			aspectMax:     0.95,
			palette: []txlfRGB{
				{0.09, 0.30, 0.14}, // deep jungle canopy
				{0.13, 0.41, 0.18}, // monstera emerald
				{0.18, 0.50, 0.21}, // banana leaf green
				{0.24, 0.58, 0.25}, // sunlit waxy frond
			},
			veinTint:        txlfRGB{0.35, 0.64, 0.28},
			veinTintAmt:     0.34,
			normalStrength:  3.6,
			creviceDarken:   0.56,
			curlAmount:      0.18,
			twigCountFactor: 0.0,
			glossyRainSheen: true,
			densityScale:    0.65,
			shapeKind:       txlfKindMonstera,
			secondaryKind:   txlfKindPalm,
			secondaryProb:   0.40,
		}, nil
	case "dead":
		return txlfPresetSpec{
			name:          "dead",
			defaultWet:    0.05,
			baseSoilA:     txlfRGB{0.23, 0.18, 0.13},
			baseSoilB:     txlfRGB{0.33, 0.26, 0.18},
			soilRoughness: 0.95,
			leafRoughMin:  0.80,
			leafRoughMax:  0.96,
			sizeMin:       0.080,
			sizeMax:       0.165,
			aspectMin:     0.55,
			aspectMax:     0.88,
			palette: []txlfRGB{
				{0.42, 0.30, 0.20}, // dry oak brown
				{0.52, 0.39, 0.24}, // ochre litter
				{0.61, 0.48, 0.30}, // bleached tan
				{0.33, 0.24, 0.15}, // dark winter humus leaf
				{0.46, 0.36, 0.24}, // brittle umber
			},
			veinTint:        txlfRGB{0.28, 0.20, 0.13},
			veinTintAmt:     0.35,
			normalStrength:  3.8,
			creviceDarken:   0.46,
			curlAmount:      0.55,
			twigCountFactor: 0.18,
			densityScale:    1.15,
			shapeKind:       txlfKindCurledDead,
			secondaryKind:   txlfKindOak,
			secondaryProb:   0.30,
		}, nil
	case "clover":
		return txlfPresetSpec{
			name:          "clover",
			defaultWet:    0.25,
			baseSoilA:     txlfRGB{0.15, 0.28, 0.10},
			baseSoilB:     txlfRGB{0.27, 0.44, 0.16},
			soilRoughness: 0.86,
			leafRoughMin:  0.42,
			leafRoughMax:  0.64,
			sizeMin:       0.060,
			sizeMax:       0.120,
			aspectMin:     0.92,
			aspectMax:     1.08,
			palette: []txlfRGB{
				{0.18, 0.43, 0.14}, // deep clover
				{0.24, 0.52, 0.18}, // meadow clover
				{0.32, 0.61, 0.22}, // fresh spring clover
				{0.16, 0.36, 0.12}, // shaded moss clover
			},
			veinTint:        txlfRGB{0.62, 0.78, 0.48}, // pale clover chevron
			veinTintAmt:     0.30,
			normalStrength:  2.7,
			creviceDarken:   0.45,
			curlAmount:      0.14,
			twigCountFactor: 0.0,
			mossySubstrate:  true,
			densityScale:    1.35,
			shapeKind:       txlfKindClover,
			secondaryKind:   txlfKindClover,
			secondaryProb:   0.0,
		}, nil
	default:
		return txlfPresetSpec{}, fmt.Errorf("unknown preset %q (want one of: %s)", name, strings.Join(txlfPresetList, ", "))
	}
}

func txlfResolveOutputPaths(out string) txlfOutputPaths {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return txlfOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			Height:    stem + "_height.png",
			AO:        stem + "_ao.png",
		}
	}
	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, "\\") {
		return txlfOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			Height:    filepath.Join(out, "height.png"),
			AO:        filepath.Join(out, "ao.png"),
		}
	}
	if st, err := os.Stat(out); err == nil && st.IsDir() {
		return txlfOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			Height:    filepath.Join(out, "height.png"),
			AO:        filepath.Join(out, "ao.png"),
		}
	}
	return txlfOutputPaths{
		Albedo:    out + "_albedo.png",
		Normal:    out + "_normal.png",
		Roughness: out + "_roughness.png",
		Height:    out + "_height.png",
		AO:        out + "_ao.png",
	}
}

type txlfMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	height    *image.Gray
	ao        *image.Gray
}

// txlfRNG is a deterministic splitmix64-seeded xorshift64* PRNG.
type txlfRNG struct {
	state uint64
}

func txlfNewRNG(seed int64) *txlfRNG {
	s := uint64(seed) + 0x9e3779b97f4a7c15
	s = (s ^ (s >> 30)) * 0xbf58476d1ce4e5b9
	s = (s ^ (s >> 27)) * 0x94d049bb133111eb
	s ^= s >> 31
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &txlfRNG{state: s}
}

func (r *txlfRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *txlfRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *txlfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *txlfRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

type txlfLeaf struct {
	cx, cy      float64
	rx, ry      float64
	cosA, sinA  float64
	color       txlfRGB
	roughness   float64
	layerZ      float64
	kind        int
	veinFreq    float64
	seedPhase   float64
	curl        float64
	tipTint     float64
	speckleSeed uint64
}

type txlfTwig struct {
	cx, cy     float64
	halfLen    float64
	radius     float64
	cosA, sinA float64
	bend       float64
	color      txlfRGB
	layerZ     float64
}

func txlfGenerate(opts txlfOptions, spec txlfPresetSpec) (txlfMaps, txlfReport) {
	w, h := opts.Width, opts.Height
	total := w * h
	rng := txlfNewRNG(opts.Seed)

	albR := make([]float64, total)
	albG := make([]float64, total)
	albB := make([]float64, total)
	hBuf := make([]float64, total)
	rBuf := make([]float64, total)
	aoBuf := make([]float64, total)
	covBuf := make([]float64, total)
	veinBuf := make([]float64, total)

	noiseSeed := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0xa0761d6478bd642f
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	// Step 1: Tileable procedural substrate (loam, mossy humus, or dark hedge interior).
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			f1 := txlfPeriodicFBM(u, v, 6, 4, noiseSeed)
			f2 := txlfPeriodicFBM(u, v, 18, 3, noiseSeed^0x3c6ef372fe94f82b)

			c := txlfMixRGB(spec.baseSoilA, spec.baseSoilB, txlfClamp01(0.2+0.8*f1))
			grain := (f2 - 0.5) * 0.14
			if spec.mossySubstrate {
				mossTuft := txlfSmoothstep(0.42, 0.78, f2)
				c = txlfMixRGB(c, txlfRGB{0.24, 0.45, 0.15}, mossTuft*0.45)
			}
			c.r = txlfClamp01(c.r + grain)
			c.g = txlfClamp01(c.g + grain)
			c.b = txlfClamp01(c.b + grain)

			// Wet soil darkening.
			wetDark := 1.0 - opts.Wet*0.36
			idx := row + x
			albR[idx] = c.r * wetDark
			albG[idx] = c.g * wetDark
			albB[idx] = c.b * wetDark
			hBuf[idx] = 0.04 + 0.12*f1 + 0.04*f2
			rBuf[idx] = txlfClamp(spec.soilRoughness*(1.0-opts.Wet*0.58), 0.12, 0.98)
			aoBuf[idx] = 0.42 + 0.25*f1
		}
	}

	// Step 2: Build deterministic leaf & twig lists sorted bottom-to-top.
	leafCount := int(math.Round(float64(opts.Density) * spec.densityScale))
	if leafCount < 10 {
		leafCount = 10
	}

	twigCount := int(math.Round(float64(leafCount) * spec.twigCountFactor))
	twigs := make([]txlfTwig, twigCount)
	for i := 0; i < twigCount; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		tone := rng.rangeF(0.75, 1.15)
		twigs[i] = txlfTwig{
			cx:      rng.float64(),
			cy:      rng.float64(),
			halfLen: rng.rangeF(0.06, 0.16),
			radius:  rng.rangeF(0.0045, 0.0095),
			cosA:    math.Cos(ang),
			sinA:    math.Sin(ang),
			bend:    rng.rangeF(-0.18, 0.18),
			color:   txlfRGB{0.28 * tone, 0.20 * tone, 0.13 * tone},
			layerZ:  0.16 + 0.35*(float64(i)/math.Max(1, float64(twigCount))),
		}
	}

	leaves := make([]txlfLeaf, leafCount)
	for i := 0; i < leafCount; i++ {
		frac := float64(i) / math.Max(1, float64(leafCount-1))
		rx := rng.rangeF(spec.sizeMin, spec.sizeMax)
		ry := rx * rng.rangeF(spec.aspectMin, spec.aspectMax)
		ang := rng.rangeF(0, 2*math.Pi)

		baseCol := spec.palette[rng.intn(len(spec.palette))]
		// Slight per-leaf hue/value jitter; deeper layers are slightly darker.
		valJitter := rng.rangeF(0.84, 1.14) * (0.72 + 0.28*frac)
		hueShift := rng.rangeF(-0.04, 0.04)
		col := txlfRGB{
			r: txlfClamp01(baseCol.r*valJitter + hueShift),
			g: txlfClamp01(baseCol.g*valJitter - hueShift*0.5),
			b: txlfClamp01(baseCol.b * valJitter),
		}

		kind := spec.shapeKind
		if spec.secondaryProb > 0 && rng.float64() < spec.secondaryProb {
			kind = spec.secondaryKind
		}

		leaves[i] = txlfLeaf{
			cx:          rng.float64(),
			cy:          rng.float64(),
			rx:          rx,
			ry:          ry,
			cosA:        math.Cos(ang),
			sinA:        math.Sin(ang),
			color:       col,
			roughness:   rng.rangeF(spec.leafRoughMin, spec.leafRoughMax),
			layerZ:      0.20 + 0.72*frac,
			kind:        kind,
			veinFreq:    rng.rangeF(5.5, 9.5),
			seedPhase:   rng.rangeF(0, 2*math.Pi),
			curl:        spec.curlAmount * rng.rangeF(0.65, 1.35),
			tipTint:     rng.rangeF(-0.08, 0.12),
			speckleSeed: rng.nextUint64(),
		}
	}

	// Step 3: Rasterize twigs (lower litter layer) with periodic wrapping.
	for i := range twigs {
		txlfStampTwig(&twigs[i], w, h, opts.Wet, albR, albG, albB, hBuf, rBuf, aoBuf)
	}

	// Step 4: Rasterize leaves bottom-to-top with periodic wrapping, contact AO, curvature, and veins.
	for i := range leaves {
		txlfStampLeaf(&leaves[i], spec, opts, w, h, albR, albG, albB, hBuf, rBuf, aoBuf, covBuf, veinBuf)
	}

	// Step 5: Subtle rain-sheen / dampness micro-puddle pass on top when wet > 0.
	if opts.Wet > 0 {
		for y := 0; y < h; y++ {
			v := (float64(y) + 0.5) * invH
			row := y * w
			for x := 0; x < w; x++ {
				u := (float64(x) + 0.5) * invW
				idx := row + x
				sheenNoise := txlfPeriodicFBM(u, v, 10, 3, noiseSeed^0x94d049bb133111eb)
				wetFactor := opts.Wet * (0.65 + 0.35*sheenNoise)
				if spec.glossyRainSheen {
					// Tropical waxy sheen: sharper specular drops.
					droplet := txlfSmoothstep(0.62, 0.82, txlfPeriodicFBM(u, v, 24, 2, noiseSeed^0xbf58476d1ce4e5b9))
					rBuf[idx] = txlfClamp(rBuf[idx]*(1.0-wetFactor*0.55)-droplet*0.14*opts.Wet, 0.06, 0.98)
				} else {
					rBuf[idx] = txlfClamp(rBuf[idx]*(1.0-wetFactor*0.58), 0.10, 0.98)
				}
				darken := 1.0 - opts.Wet*0.22*(1.0-0.35*covBuf[idx])
				albR[idx] *= darken
				albG[idx] *= darken
				albB[idx] *= darken
			}
		}
	}

	// Step 6: Normalize height into [0, 1] and compute cavity-enhanced AO + periodic tangent-space normals.
	minH, maxH := hBuf[0], hBuf[0]
	for _, hv := range hBuf {
		if hv < minH {
			minH = hv
		}
		if hv > maxH {
			maxH = hv
		}
	}
	hSpan := maxH - minH
	if hSpan < 1e-6 {
		hSpan = 1
	}
	for i := range hBuf {
		hBuf[i] = txlfClamp01((hBuf[i] - minH) / hSpan)
	}
	// Combine normalized macro height with dedicated vein micro-relief so -veins adds crisp
	// normal detail without compressing inter-leaf height range.
	normH := make([]float64, total)
	for i := range hBuf {
		normH[i] = hBuf[i] + veinBuf[i]*opts.Veins*0.16
	}

	// Build output images.
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))

	// Normal strength scales with resolution so 256/512/1024 have consistent relief.
	// Each axis spans one tile, so the slope along it scales with that side.
	normScaleX := max(spec.normalStrength*(float64(w)/256.0), 1.5)
	normScaleY := max(spec.normalStrength*(float64(h)/256.0), 1.5)

	var sumLuma, sumRough, sumCov float64
	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w
			idx := row + x

			// Periodic 3x3 Sobel gradient for smooth, seamless tangent-space normals.
			tl := normH[ym1*w+xm1]
			tc := normH[ym1*w+x]
			tr := normH[ym1*w+xp1]
			ml := normH[row+xm1]
			mr := normH[row+xp1]
			bl := normH[yp1*w+xm1]
			bc := normH[yp1*w+x]
			br := normH[yp1*w+xp1]

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * normScaleX * 0.25
			ny := -dy * normScaleY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Local height-cavity AO combined with painter contact shadow AO.
			avgNbr := (hBuf[ym1*w+x] + hBuf[yp1*w+x] + hBuf[row+xm1] + hBuf[row+xp1] + hBuf[ym2*w+x] + hBuf[yp2*w+x] + hBuf[row+xm2] + hBuf[row+xp2]) * 0.125
			cavity := txlfClamp01(1.0 - math.Max(0, avgNbr-hBuf[idx])*3.2)
			finalAO := txlfClamp01(aoBuf[idx] * (0.65 + 0.35*cavity))

			// Subtle crevice darkening on albedo for depth perception.
			aoAlbedo := 1.0 - (1.0-finalAO)*spec.creviceDarken*0.35
			r := txlfClamp01(albR[idx] * aoAlbedo)
			g := txlfClamp01(albG[idx] * aoAlbedo)
			b := txlfClamp01(albB[idx] * aoAlbedo)

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: txlfFloatToByte(r),
				G: txlfFloatToByte(g),
				B: txlfFloatToByte(b),
				A: 255,
			})
			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: txlfFloatToByte(nx*0.5 + 0.5),
				G: txlfFloatToByte(ny*0.5 + 0.5),
				B: txlfFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})
			roughVal := txlfClamp01(rBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: txlfFloatToByte(roughVal)})
			heightImg.SetGray(x, y, color.Gray{Y: txlfFloatToByte(txlfClamp01(hBuf[idx]*0.90 + veinBuf[idx]*opts.Veins*0.10))})
			aoImg.SetGray(x, y, color.Gray{Y: txlfFloatToByte(finalAO)})

			sumLuma += 0.2126*r + 0.7152*g + 0.0722*b
			sumRough += roughVal
			if covBuf[idx] > 0.5 {
				sumCov++
			}
		}
	}

	invTotal := 1.0 / float64(total)
	report := txlfReport{
		Resolution:       [2]int{w, h},
		Preset:           opts.Preset,
		Density:          opts.Density,
		Wet:              opts.Wet,
		Veins:            opts.Veins,
		Seed:             opts.Seed,
		LeafCount:        leafCount,
		LeafCoverage:     sumCov * invTotal,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: txlfSeamDiff(albedoImg),
	}
	if w == h {
		report.Size = w
	}

	return txlfMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		height:    heightImg,
		ao:        aoImg,
	}, report
}

func txlfStampTwig(tw *txlfTwig, w, h int, wet float64, albR, albG, albB, hBuf, rBuf, aoBuf []float64) {
	pad := tw.halfLen + tw.radius*3.0 + math.Abs(tw.bend)*tw.halfLen
	radPxX := max(int(math.Ceil(pad*float64(w))), 2)
	radPxY := max(int(math.Ceil(pad*float64(h))), 2)
	cxPx := int(math.Floor(tw.cx * float64(w)))
	cyPx := int(math.Floor(tw.cy * float64(h)))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	// The twig is rotated, so its antialiasing band uses the shorter side, whose pixels are the widest in tile units.
	aa := 1.4 * (1.0 / float64(min(w, h)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((cyPx+dy)%h + h) % h
		row := py * w
		v := (float64(cyPx+dy) + 0.5) * invH
		dv := v - tw.cy
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((cxPx+dx)%w + w) % w
			u := (float64(cxPx+dx) + 0.5) * invW
			du := u - tw.cx

			lx := du*tw.cosA + dv*tw.sinA
			ly := -du*tw.sinA + dv*tw.cosA

			if math.Abs(lx) > tw.halfLen+tw.radius*2.0 {
				continue
			}
			t := lx / tw.halfLen
			curveY := tw.bend * tw.halfLen * (t*t - 0.5)
			distY := math.Abs(ly - curveY)
			taper := 1.0 - 0.35*math.Abs(t)
			rad := tw.radius * taper
			distX := math.Max(0, math.Abs(lx)-tw.halfLen)
			d := math.Hypot(distX, math.Max(0, distY-rad))
			if distY < rad && distX == 0 {
				d = distY - rad
			}
			if d > aa {
				continue
			}

			idx := row + px
			mask := 1.0 - txlfSmoothstep(-aa, aa, d)
			if mask <= 0.001 {
				continue
			}
			cyl := math.Sqrt(txlfClamp01(1.0 - (distY/math.Max(rad, 1e-5))*(distY/math.Max(rad, 1e-5))))
			barkGrain := 0.88 + 0.24*txlfHash01(uint64(math.Floor(lx*180)), uint64(math.Floor(ly*400)), 0x12345)
			r := tw.color.r * barkGrain * (0.75 + 0.25*cyl)
			g := tw.color.g * barkGrain * (0.75 + 0.25*cyl)
			b := tw.color.b * barkGrain * (0.75 + 0.25*cyl)

			albR[idx] = txlfLerp(albR[idx], r, mask)
			albG[idx] = txlfLerp(albG[idx], g, mask)
			albB[idx] = txlfLerp(albB[idx], b, mask)
			hBuf[idx] = txlfLerp(hBuf[idx], tw.layerZ+0.06*cyl, mask)
			rBuf[idx] = txlfLerp(rBuf[idx], txlfClamp(0.88*(1.0-wet*0.4), 0.2, 0.96), mask)
			aoBuf[idx] = txlfLerp(aoBuf[idx], 0.65+0.25*cyl, mask)
		}
	}
}

func txlfStampLeaf(lf *txlfLeaf, spec txlfPresetSpec, opts txlfOptions, w, h int, albR, albG, albB, hBuf, rBuf, aoBuf, covBuf, veinBuf []float64) {
	maxR := math.Max(lf.rx, lf.ry) * 1.28
	radPxX := max(int(math.Ceil(maxR*float64(w))), 2)
	radPxY := max(int(math.Ceil(maxR*float64(h))), 2)
	cxPx := int(math.Floor(lf.cx * float64(w)))
	cyPx := int(math.Floor(lf.cy * float64(h)))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	invRx := 1.0 / math.Max(lf.rx, 1e-5)
	invRy := 1.0 / math.Max(lf.ry, 1e-5)
	aa := 1.6 / math.Max(2.0, math.Min(lf.rx, lf.ry)*float64(min(w, h)))

	for dy := -radPxY; dy <= radPxY; dy++ {
		py := ((cyPx+dy)%h + h) % h
		row := py * w
		v := (float64(cyPx+dy) + 0.5) * invH
		dv := v - lf.cy
		for dx := -radPxX; dx <= radPxX; dx++ {
			px := ((cxPx+dx)%w + w) % w
			u := (float64(cxPx+dx) + 0.5) * invW
			du := u - lf.cx

			// Local normalized leaf coordinates: lx along midrib [-1, 1], ly across blade [-1, 1].
			lx := (du*lf.cosA + dv*lf.sinA) * invRx
			ly := (-du*lf.sinA + dv*lf.cosA) * invRy
			if lx < -1.25 || lx > 1.25 || ly < -1.25 || ly > 1.25 {
				continue
			}

			sdf, veinMask := txlfEvalLeafShape(lf.kind, lx, ly, lf.veinFreq, lf.seedPhase)
			if sdf > 0.22 {
				continue
			}

			idx := row + px

			// Soft contact shadow halo outside the leaf silhouette.
			if sdf > -aa {
				shadowT := 1.0 - txlfSmoothstep(-aa, 0.22, sdf)
				shadowAmt := shadowT * 0.34 * spec.creviceDarken
				aoBuf[idx] *= 1.0 - shadowAmt
				albR[idx] *= 1.0 - shadowAmt*0.45
				albG[idx] *= 1.0 - shadowAmt*0.45
				albB[idx] *= 1.0 - shadowAmt*0.45
			}

			if sdf > aa {
				continue
			}

			mask := 1.0 - txlfSmoothstep(-aa, aa, sdf)
			if mask <= 0.001 {
				continue
			}

			// Interior normalized distance from edge (0 at edge, 1 deep inside).
			edgeDepth := txlfClamp01(-sdf * 2.2)

			// 3D leaf profile: gentle dome + longitudinal arch + optional dry edge curl.
			arch := math.Cos(txlfClamp(lx*1.35, -1.5, 1.5)) * 0.055
			cup := (1.0 - ly*ly) * 0.045
			curlLift := lf.curl * (1.0 - edgeDepth) * (1.0 - edgeDepth) * 0.09
			leafH := lf.layerZ + arch + cup + curlLift

			// Albedo variation: base-to-tip gradient, subtle vein tint, fine organic speckle.
			tipGrad := txlfClamp01((lx + 1.0) * 0.5)
			sp := txlfLeafSpeckle(lx, ly, lf.speckleSeed)
			col := lf.color
			col.r = txlfClamp01(col.r + lf.tipTint*tipGrad + (sp-0.5)*0.07)
			col.g = txlfClamp01(col.g + lf.tipTint*0.65*tipGrad + (sp-0.5)*0.07)
			col.b = txlfClamp01(col.b + lf.tipTint*0.25*tipGrad + (sp-0.5)*0.05)

			// Edge browning / crispness for autumn and dead leaves.
			if spec.name == "dead" || spec.name == "autumn" {
				edgeWear := (1.0 - edgeDepth) * (1.0 - edgeDepth)
				col = txlfMixRGB(col, txlfRGB{0.26, 0.16, 0.09}, edgeWear*0.28)
			}

			// Vein tinting.
			if veinMask > 0 {
				col = txlfMixRGB(col, spec.veinTint, veinMask*spec.veinTintAmt*(0.35+0.65*opts.Veins))
			}

			// Leaf roughness varies slightly along veins and margins.
			leafRough := txlfClamp(lf.roughness+veinMask*0.08*opts.Veins+(sp-0.5)*0.06, 0.08, 0.98)

			// Per-leaf AO: deeper layers are more occluded; leaf crown is brighter.
			leafAO := txlfClamp01(0.55 + 0.42*lf.layerZ + 0.06*edgeDepth - 0.06*(1.0-veinMask))

			albR[idx] = txlfLerp(albR[idx], col.r, mask)
			albG[idx] = txlfLerp(albG[idx], col.g, mask)
			albB[idx] = txlfLerp(albB[idx], col.b, mask)
			hBuf[idx] = txlfLerp(hBuf[idx], leafH, mask)
			rBuf[idx] = txlfLerp(rBuf[idx], leafRough, mask)
			aoBuf[idx] = txlfLerp(aoBuf[idx], leafAO, mask)
			covBuf[idx] = math.Max(covBuf[idx], mask)
			veinBuf[idx] = txlfLerp(veinBuf[idx], veinMask, mask)
		}
	}
}

// txlfEvalLeafShape returns (signedDistance, veinRelief in [0, 1]) in local leaf coords (lx, ly).
// Negative signedDistance is inside the leaf silhouette.
func txlfEvalLeafShape(kind int, lx, ly, veinFreq, phase float64) (float64, float64) {
	switch kind {
	case txlfKindMaple:
		return txlfShapeMaple(lx, ly, veinFreq)
	case txlfKindOak:
		return txlfShapeOak(lx, ly, veinFreq, phase)
	case txlfKindSerrated:
		return txlfShapeSerrated(lx, ly, veinFreq)
	case txlfKindBoxwood:
		return txlfShapeBoxwood(lx, ly, veinFreq)
	case txlfKindIvy:
		return txlfShapeIvy(lx, ly, veinFreq)
	case txlfKindMonstera:
		return txlfShapeMonstera(lx, ly, veinFreq, phase)
	case txlfKindPalm:
		return txlfShapePalm(lx, ly, veinFreq)
	case txlfKindCurledDead:
		return txlfShapeCurledDead(lx, ly, veinFreq, phase)
	case txlfKindClover:
		return txlfShapeClover(lx, ly)
	default:
		return txlfShapeOvate(lx, ly, veinFreq)
	}
}

func txlfCommonVeins(lx, ly, veinFreq, widthAtX float64) float64 {
	// Tapered central midrib.
	midWidth := 0.042 * (1.0 - 0.55*txlfClamp01((lx+1.0)*0.5))
	midrib := 1.0 - txlfSmoothstep(midWidth*0.4, midWidth*1.4, math.Abs(ly))
	if lx < -0.95 || lx > 0.92 {
		midrib *= 0.3
	}
	// Chevron lateral veins angled forward along lx.
	latCoord := (lx - 0.72*math.Abs(ly)) * veinFreq * math.Pi
	latWave := math.Pow(txlfClamp01(0.5+0.5*math.Cos(latCoord)), 8.0)
	latFade := txlfSmoothstep(0.02, 0.14, math.Abs(ly)) * (1.0 - txlfSmoothstep(widthAtX*0.65, widthAtX*0.98, math.Abs(ly)))
	return txlfClamp01(math.Max(midrib, latWave*latFade*0.78))
}

func txlfShapeMaple(lx, ly, veinFreq float64) (float64, float64) {
	// 5-lobed palmate maple silhouette in polar coordinates centered slightly behind origin.
	px := lx + 0.22
	py := ly
	r := math.Hypot(px, py)
	ang := math.Atan2(py, px) // 0 is tip (+lx)

	// Five radiating lobes at 0, +-52 deg, +-108 deg.
	lobe := 0.50 +
		0.34*math.Pow(math.Max(0, math.Cos(ang*2.5)), 1.6) +
		0.14*math.Cos(ang*5.0)
	// Cut back behind stem base.
	if math.Abs(ang) > 2.25 {
		lobe *= txlfClamp01(1.0 - (math.Abs(ang)-2.25)*0.95)
	}
	sdf := r - lobe

	// Palmate radiating primary veins along the 5 lobes.
	rayAngles := [5]float64{0, 0.90, -0.90, 1.82, -1.82}
	vein := 0.0
	for _, ra := range rayAngles {
		da := math.Abs(txlfWrapAngle(ang - ra))
		perp := r * math.Sin(math.Min(da, math.Pi*0.5))
		if da < 0.75 && r < lobe*0.95 {
			v := 1.0 - txlfSmoothstep(0.012, 0.036, perp)
			if v > vein {
				vein = v
			}
		}
	}
	// Subtle secondary cross-veins.
	sec := math.Pow(txlfClamp01(0.5+0.5*math.Cos(r*veinFreq*math.Pi)), 7.0) * 0.45
	vein = txlfClamp01(math.Max(vein, sec*txlfSmoothstep(-0.35, -0.05, sdf)))
	return sdf, vein
}

func txlfShapeOak(lx, ly, veinFreq, phase float64) (float64, float64) {
	if lx < -1.0 || lx > 1.0 {
		return math.Hypot(math.Max(0, math.Abs(lx)-1.0), ly), 0
	}
	t := (lx + 1.0) * 0.5 // 0 base -> 1 tip
	env := math.Sin(t*math.Pi) * (0.62 + 0.35*math.Sin(t*math.Pi*0.85))
	lobes := 0.74 + 0.26*math.Sin(t*math.Pi*7.0+phase*0.25)
	halfW := env * lobes
	sdf := math.Abs(ly) - halfW
	return sdf, txlfCommonVeins(lx, ly, veinFreq, halfW)
}

func txlfShapeOvate(lx, ly, veinFreq float64) (float64, float64) {
	if lx < -1.0 || lx > 1.0 {
		return math.Hypot(math.Max(0, math.Abs(lx)-1.0), ly), 0
	}
	t := (lx + 1.0) * 0.5
	halfW := math.Pow(math.Sin(t*math.Pi), 0.78) * (0.95 - 0.18*t)
	sdf := math.Abs(ly) - halfW
	return sdf, txlfCommonVeins(lx, ly, veinFreq, halfW)
}

func txlfShapeSerrated(lx, ly, veinFreq float64) (float64, float64) {
	if lx < -1.0 || lx > 1.0 {
		return math.Hypot(math.Max(0, math.Abs(lx)-1.0), ly), 0
	}
	t := (lx + 1.0) * 0.5
	env := math.Pow(math.Sin(t*math.Pi), 0.82) * (0.92 - 0.15*t)
	teeth := 0.93 + 0.07*math.Sin(t*math.Pi*18.0)
	halfW := env * teeth
	sdf := math.Abs(ly) - halfW
	return sdf, txlfCommonVeins(lx, ly, veinFreq*1.15, halfW)
}

func txlfShapeBoxwood(lx, ly, veinFreq float64) (float64, float64) {
	// Plump elliptical ornamental boxwood leaf.
	d := math.Hypot(lx, ly/0.88) - 0.92
	halfW := 0.88 * math.Sqrt(math.Max(0, 0.92*0.92-lx*lx))
	return d, txlfCommonVeins(lx, ly, veinFreq*0.85, math.Max(halfW, 0.1))
}

func txlfShapeIvy(lx, ly, veinFreq float64) (float64, float64) {
	// 3-lobed heart-base ivy leaf.
	px := lx + 0.18
	py := ly
	r := math.Hypot(px, py)
	ang := math.Atan2(py, px)
	lobe := 0.58 + 0.30*math.Pow(math.Max(0, math.Cos(ang*1.5)), 1.4) + 0.10*math.Cos(ang*3.0)
	if math.Abs(ang) > 2.35 {
		lobe *= txlfClamp01(1.0 - (math.Abs(ang)-2.35)*0.85)
	}
	sdf := r - lobe
	vein := txlfCommonVeins(lx, ly, veinFreq*0.9, math.Max(0.25, lobe))
	return sdf, vein
}

func txlfShapeMonstera(lx, ly, veinFreq, phase float64) (float64, float64) {
	// Broad heart-shaped jungle leaf with characteristic fenestration slits.
	if lx < -1.0 || lx > 1.0 {
		return math.Hypot(math.Max(0, math.Abs(lx)-1.0), ly), 0
	}
	t := (lx + 1.0) * 0.5
	halfW := math.Pow(math.Sin(t*math.Pi), 0.62) * (1.05 - 0.22*t)
	// Subtle heart notch at base.
	baseNotch := 0.0
	if lx < -0.55 {
		baseNotch = (-0.55 - lx) * 0.35 * (1.0 - txlfSmoothstep(0.0, 0.35, math.Abs(ly)))
	}
	sdf := math.Abs(ly) - halfW + baseNotch

	// Fenestration slits angled along lateral veins on outer blade.
	if math.Abs(ly) > 0.26 && lx > -0.62 && lx < 0.72 {
		slitCoord := (lx-0.58*math.Abs(ly))*4.5*math.Pi + phase*0.35
		slitVal := math.Cos(slitCoord)
		if slitVal > 0.80 {
			slitSDF := (slitVal - 0.80) * 0.85
			if slitSDF > sdf {
				sdf = slitSDF
			}
		}
	}
	return sdf, txlfCommonVeins(lx, ly, veinFreq*0.72, math.Max(0.15, halfW))
}

func txlfShapePalm(lx, ly, veinFreq float64) (float64, float64) {
	// Elongated waxy banana/palm blade with strong parallel ribbing.
	if lx < -1.0 || lx > 1.0 {
		return math.Hypot(math.Max(0, math.Abs(lx)-1.0), ly), 0
	}
	t := (lx + 1.0) * 0.5
	halfW := math.Pow(math.Sin(t*math.Pi), 0.52) * 0.62
	sdf := math.Abs(ly) - halfW
	return sdf, txlfCommonVeins(lx, ly, veinFreq*1.35, math.Max(0.1, halfW))
}

func txlfShapeCurledDead(lx, ly, veinFreq, phase float64) (float64, float64) {
	// Slightly warped, notched late-winter oak/ovate leaf.
	if lx < -1.0 || lx > 1.0 {
		return math.Hypot(math.Max(0, math.Abs(lx)-1.0), ly), 0
	}
	warpY := ly + 0.14*math.Sin(lx*3.2+phase)
	t := (lx + 1.0) * 0.5
	env := math.Pow(math.Sin(t*math.Pi), 0.78) * (0.90 - 0.12*t)
	rag := 0.82 + 0.18*math.Sin(t*math.Pi*8.0+phase)
	halfW := env * rag
	sdf := math.Abs(warpY) - halfW
	return sdf, txlfCommonVeins(lx, warpY, veinFreq*1.05, math.Max(0.1, halfW))
}

func txlfShapeClover(lx, ly float64) (float64, float64) {
	// Three heart-shaped leaflets arranged at 120-degree intervals around (0, 0).
	minSDF := 1e9
	chevron := 0.0
	for k := 0; k < 3; k++ {
		ang := float64(k) * (2.0 * math.Pi / 3.0)
		ca := math.Cos(ang)
		sa := math.Sin(ang)
		rx := lx*ca + ly*sa - 0.44
		ry := -lx*sa + ly*ca

		// Heart-shaped leaflet facing outward (+rx).
		// Slight distal notch at rx > 0.25, |ry| small.
		d := math.Hypot(rx/0.46, ry/0.40) - 1.0
		if rx > 0.18 {
			notch := math.Exp(-ry*ry*36.0) * 0.22 * txlfSmoothstep(0.18, 0.46, rx)
			d += notch
		}
		if d < minSDF {
			minSDF = d
			// Pale V-shaped clover leaf chevron marking.
			rDist := math.Hypot(rx+0.12, ry*0.9)
			band := math.Exp(-math.Pow((rDist-0.24)/0.055, 2.0))
			mid := 1.0 - txlfSmoothstep(0.015, 0.045, math.Abs(ry))
			chevron = txlfClamp01(math.Max(band*0.85, mid*0.55))
		}
	}
	return minSDF * 0.45, chevron
}

func txlfLeafSpeckle(lx, ly float64, seed uint64) float64 {
	ix := int64(math.Floor((lx + 2.0) * 14.0))
	iy := int64(math.Floor((ly + 2.0) * 14.0))
	fx := (lx+2.0)*14.0 - float64(ix)
	fy := (ly+2.0)*14.0 - float64(iy)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	v00 := txlfHash01(uint64(ix), uint64(iy), seed)
	v10 := txlfHash01(uint64(ix+1), uint64(iy), seed)
	v01 := txlfHash01(uint64(ix), uint64(iy+1), seed)
	v11 := txlfHash01(uint64(ix+1), uint64(iy+1), seed)
	return txlfLerp(txlfLerp(v00, v10, sx), txlfLerp(v01, v11, sx), sy)
}

// txlfPeriodicFBM evaluates seamless periodic fBm noise on [0, 1)^2 with integer base period.
func txlfPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * txlfPeriodicValueNoise(u, v, period, seed+uint64(o)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func txlfPeriodicValueNoise(u, v float64, period int, seed uint64) float64 {
	x := u * float64(period)
	y := v * float64(period)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	ix0 := ((x0 % period) + period) % period
	iy0 := ((y0 % period) + period) % period
	ix1 := (ix0 + 1) % period
	iy1 := (iy0 + 1) % period

	v00 := txlfHash01(uint64(ix0), uint64(iy0), seed)
	v10 := txlfHash01(uint64(ix1), uint64(iy0), seed)
	v01 := txlfHash01(uint64(ix0), uint64(iy1), seed)
	v11 := txlfHash01(uint64(ix1), uint64(iy1), seed)

	return txlfLerp(txlfLerp(v00, v10, sx), txlfLerp(v01, v11, sx), sy)
}

func txlfHash01(x, y, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ y*0xbf58476d1ce4e5b9 ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

// txlfSeamDiff measures normalized mean absolute RGB difference across left/right and top/bottom seams.
func txlfSeamDiff(img *image.NRGBA) float64 {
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
	return sum / (count * 255.0)
}

func txlfWritePNG(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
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
		return fmt.Errorf("encode PNG %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func txlfMixRGB(a, b txlfRGB, t float64) txlfRGB {
	return txlfRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func txlfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txlfClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func txlfClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txlfSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := txlfClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func txlfWrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func txlfFloatToByte(v float64) uint8 {
	v = txlfClamp01(v)
	return uint8(math.Round(v * 255.0))
}
