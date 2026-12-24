package texsc

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	txsfDefaultPreset = "hull"
	txsfDefaultSize   = 512
	txsfMinSize       = 32
	txsfMaxSize       = 4096
	txsfDefaultPanels = 4
	txsfMinPanels     = 1
	txsfMaxPanels     = 32
	txsfDefaultBevel  = 0.035
	txsfMinBevel      = 0.002
	txsfMaxBevel      = 0.25
	txsfDefaultWear   = 0.25
	txsfMinWear       = 0.0
	txsfMaxWear       = 1.0
	txsfDefaultSeed   = int64(1)
)

var txsfPresetNames = []string{
	"hull",
	"corridor",
	"bulkhead",
	"deck",
	"cyber",
	"weathered",
}

var TexscifiCommand = &clikit.Command{
	Name:    "texscifi",
	Summary: "Synthesize seamless procedural sci-fi hull paneling, bulkhead plating, deck grating, cyberpunk conduits, and weathered starship PBR textures",
	Define:  txsfDefine,
}

type txsfConfig struct {
	Preset   string
	Width    int
	Height   int
	Panels   int
	Bevel    float64
	Wear     float64
	WearSet  bool
	Emissive bool
	Seed     int64
}

type txsfOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	Metallic  string `json:"metallic"`
	Height    string `json:"height"`
	AO        string `json:"ao"`
	Emissive  string `json:"emissive,omitempty"`
}

type txsfReport struct {
	Out              string      `json:"out"`
	Preset           string      `json:"preset"`
	Size             int         `json:"size,omitempty"`
	Resolution       [2]int      `json:"resolution"`
	Panels           int         `json:"panels"`
	Bevel            float64     `json:"bevel"`
	Wear             float64     `json:"wear"`
	Emissive         bool        `json:"emissive"`
	Seed             int64       `json:"seed"`
	Maps             txsfOutputs `json:"maps"`
	MeanLuminance    float64     `json:"meanLuminance"`
	MeanRoughness    float64     `json:"meanRoughness"`
	MeanMetallic     float64     `json:"meanMetallic"`
	EmissiveFraction float64     `json:"emissiveFraction"`
	SeamlessEdgeDiff float64     `json:"seamlessEdgeDiff"`
}

type txsfResult struct {
	clikit.Result
	txsfReport
}

type txsfRGB struct {
	r, g, b float64
}

type txsfPresetSpec struct {
	name             string
	baseColorA       txsfRGB
	baseColorB       txsfRGB
	seamColor        txsfRGB
	edgeMetalColor   txsfRGB
	grimeColor       txsfRGB
	oxideColor       txsfRGB
	emissiveColorA   txsfRGB
	emissiveColorB   txsfRGB
	baseRoughness    float64
	baseMetallic     float64
	defaultWear      float64
	oxideAmount      float64
	scorchAmount     float64
	rowStagger       float64
	subdivChance     float64
	chamferChance    float64
	rivetChance      float64
	hatchChance      float64
	louverChance     float64
	ribChance        float64
	hazardChance     float64
	emissiveChance   float64
	normalStrength   float64
	isDeck           bool
	isCyber          bool
	isCorridor       bool
	panelToneSpread  float64
	panelHeightRange float64
}

type txsfPanel struct {
	x0, y0, x1, y1 float64
	id             uint64
	tone           float64
	heightOffset   float64
	roughOffset    float64
	chamfer        bool
	hasRivets      bool
	hasHatch       bool
	hasLouvers     bool
	louverHoriz    bool
	hasRibs        bool
	hasHazard      bool
	hazardEdge     int
	hasEmissive    bool
	emissiveStyle  int
	emissiveEdge   int
	emissiveAlt    bool
	brushHoriz     bool
}

type txsfMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	metallic  *image.Gray
	height    *image.Gray
	ao        *image.Gray
	emissive  *image.NRGBA
	report    txsfReport
}

func txsfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		preset   string
		panels   int
		bevel    float64
		wear     float64
		emissive bool
		seed     int64
		tint     string
		mode     string
		width    int
		height   int
		asJSON   bool
	)

	fs.StringVar(&out, "o", "", "output `directory` (writes albedo/normal/roughness/metallic/height/ao/emissive PNGs) or .png file prefix (required)")
	fs.StringVar(&preset, "preset", txsfDefaultPreset, "sci-fi paneling material `preset` ("+strings.Join(txsfPresetNames, ", ")+"), or one that writes one -mode map to the -o PNG, coloured by -tint: armor-plates (subdivided armour plates), ribbed-bulkhead (ribbed corridor wall bays), greeble (dense mechanical detail) or trim (horizontal trim-sheet bands)")
	fs.IntVar(&panels, "panels", txsfDefaultPanels, fmt.Sprintf("base panel grid subdivision `density` (%d..%d; %d..%d with the single-map presets)", txsfMinPanels, txsfMaxPanels, mediatexpixelscale.MinTexPanelGrid, mediatexpixelscale.MaxTexPanelGrid))
	fs.Float64Var(&bevel, "bevel", txsfDefaultBevel, fmt.Sprintf("panel seam bevel `width` (%g..%g; %g by default and %g..%g with the single-map presets)", txsfMinBevel, txsfMaxBevel, mediatexpixelscale.DefaultTexPanelBevel, mediatexpixelscale.MinTexPanelBevel, mediatexpixelscale.MaxTexPanelBevel))
	fs.Float64Var(&wear, "wear", txsfDefaultWear, fmt.Sprintf("edge wear, scratches, and grime `intensity` (%g..%g; uses preset default when omitted, %g with the single-map presets)", txsfMinWear, txsfMaxWear, mediatexpixelscale.DefaultTexPanelWear))
	fs.BoolVar(&emissive, "emissive", true, "generate emissive status strips, conduits, and indicator accents")
	fs.StringVar(&tint, "tint", string(mediatexpixelscale.DefaultTexPanelPreset), "with the single-map presets, armour colour `palette` ("+strings.Join(mediatexpixelscale.ListTexPanelPresets(), ", ")+")")
	fs.StringVar(&mode, "mode", "albedo", "with the single-map presets, the `map` to write: albedo, height (grayscale height) or emissive (the glowing lights on black)")
	fs.IntVar(&width, "width", txsfDefaultSize, fmt.Sprintf("with the single-map presets, output `width` in pixels (%d..%d)", mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim))
	fs.IntVar(&height, "height", txsfDefaultSize, fmt.Sprintf("with the single-map presets, output `height` in pixels (%d..%d)", mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, txsfMinSize, txsfMaxSize)
	fs.Int64Var(&seed, "seed", txsfDefaultSeed, "deterministic integer `seed` for panel layout, greebles, and surface wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex scifi takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex scifi requires -o <dir-or-prefix.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if key := strings.ToLower(strings.TrimSpace(preset)); txsfPanelPresets[key] != "" {
			return tpnlRun(a, set, txsfPanelArgs{
				preset: key, out: out, tint: tint, mode: strings.ToLower(strings.TrimSpace(mode)),
				width: width, height: height, panels: panels,
				bevel: bevel, wear: wear, emissive: emissive, seed: seed, asJSON: asJSON,
			})
		}
		for _, name := range txsfPanelOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset %s only", name, strings.Join(txsfPanelNames, ", "))
			}
		}
		spec, err := txsfLookupPreset(preset)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := txsfCheckIntRange("size", width, txsfMinSize, txsfMaxSize); err != nil {
			return err
		}
		if err := txsfCheckIntRange("size", height, txsfMinSize, txsfMaxSize); err != nil {
			return err
		}
		if err := txsfCheckIntRange("panels", panels, txsfMinPanels, txsfMaxPanels); err != nil {
			return err
		}
		if err := txsfCheckFloatRange("bevel", bevel, txsfMinBevel, txsfMaxBevel); err != nil {
			return err
		}
		if err := txsfCheckFloatRange("wear", wear, txsfMinWear, txsfMaxWear); err != nil {
			return err
		}

		wearSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearSet = true
			}
		})

		cfg := txsfConfig{
			Preset:   spec.name,
			Width:    width,
			Height:   height,
			Panels:   panels,
			Bevel:    bevel,
			Wear:     wear,
			WearSet:  wearSet,
			Emissive: emissive,
			Seed:     seed,
		}

		report, err := txsfGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := txsfResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texscifi"},
			txsfReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, panels=%d, bevel=%.3f, wear=%.2f, emissive=%t, seed=%d, luma=%.4f, seam=%.4f)\n",
				report.Out, report.Resolution[0], report.Resolution[1], report.Preset, report.Panels,
				report.Bevel, report.Wear, report.Emissive, report.Seed,
				report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txsfCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txsfCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txsfLookupPreset(name string) (txsfPresetSpec, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	switch key {
	case "hull":
		return txsfPresetSpec{
			name:             "hull",
			baseColorA:       txsfRGB{0.44, 0.48, 0.53},
			baseColorB:       txsfRGB{0.56, 0.60, 0.65},
			seamColor:        txsfRGB{0.11, 0.13, 0.16},
			edgeMetalColor:   txsfRGB{0.78, 0.82, 0.86},
			grimeColor:       txsfRGB{0.15, 0.16, 0.17},
			oxideColor:       txsfRGB{0.42, 0.25, 0.15},
			emissiveColorA:   txsfRGB{0.25, 0.85, 1.00},
			emissiveColorB:   txsfRGB{1.00, 0.66, 0.18},
			baseRoughness:    0.38,
			baseMetallic:     0.86,
			defaultWear:      0.25,
			oxideAmount:      0.06,
			scorchAmount:     0.12,
			rowStagger:       0.5,
			subdivChance:     0.72,
			chamferChance:    0.55,
			rivetChance:      0.65,
			hatchChance:      0.26,
			louverChance:     0.18,
			ribChance:        0.10,
			hazardChance:     0.06,
			emissiveChance:   0.22,
			normalStrength:   2.6,
			panelToneSpread:  0.14,
			panelHeightRange: 0.14,
		}, nil
	case "corridor":
		return txsfPresetSpec{
			name:             "corridor",
			baseColorA:       txsfRGB{0.76, 0.79, 0.83},
			baseColorB:       txsfRGB{0.87, 0.89, 0.92},
			seamColor:        txsfRGB{0.18, 0.21, 0.25},
			edgeMetalColor:   txsfRGB{0.66, 0.70, 0.75},
			grimeColor:       txsfRGB{0.34, 0.37, 0.40},
			oxideColor:       txsfRGB{0.45, 0.34, 0.24},
			emissiveColorA:   txsfRGB{0.10, 0.92, 1.00},
			emissiveColorB:   txsfRGB{0.55, 0.96, 1.00},
			baseRoughness:    0.32,
			baseMetallic:     0.22,
			defaultWear:      0.10,
			oxideAmount:      0.02,
			scorchAmount:     0.05,
			rowStagger:       0.0,
			subdivChance:     0.58,
			chamferChance:    0.65,
			rivetChance:      0.18,
			hatchChance:      0.24,
			louverChance:     0.22,
			ribChance:        0.48,
			hazardChance:     0.00,
			emissiveChance:   0.46,
			normalStrength:   2.4,
			isCorridor:       true,
			panelToneSpread:  0.08,
			panelHeightRange: 0.12,
		}, nil
	case "bulkhead":
		return txsfPresetSpec{
			name:             "bulkhead",
			baseColorA:       txsfRGB{0.23, 0.26, 0.30},
			baseColorB:       txsfRGB{0.33, 0.37, 0.42},
			seamColor:        txsfRGB{0.07, 0.08, 0.10},
			edgeMetalColor:   txsfRGB{0.68, 0.72, 0.76},
			grimeColor:       txsfRGB{0.11, 0.11, 0.10},
			oxideColor:       txsfRGB{0.46, 0.24, 0.11},
			emissiveColorA:   txsfRGB{1.00, 0.64, 0.10},
			emissiveColorB:   txsfRGB{1.00, 0.24, 0.12},
			baseRoughness:    0.46,
			baseMetallic:     0.88,
			defaultWear:      0.38,
			oxideAmount:      0.18,
			scorchAmount:     0.22,
			rowStagger:       0.5,
			subdivChance:     0.64,
			chamferChance:    0.72,
			rivetChance:      0.86,
			hatchChance:      0.28,
			louverChance:     0.36,
			ribChance:        0.34,
			hazardChance:     0.42,
			emissiveChance:   0.26,
			normalStrength:   3.2,
			panelToneSpread:  0.12,
			panelHeightRange: 0.18,
		}, nil
	case "deck":
		return txsfPresetSpec{
			name:             "deck",
			baseColorA:       txsfRGB{0.21, 0.23, 0.27},
			baseColorB:       txsfRGB{0.29, 0.32, 0.36},
			seamColor:        txsfRGB{0.06, 0.07, 0.09},
			edgeMetalColor:   txsfRGB{0.66, 0.70, 0.74},
			grimeColor:       txsfRGB{0.10, 0.10, 0.11},
			oxideColor:       txsfRGB{0.40, 0.22, 0.12},
			emissiveColorA:   txsfRGB{0.18, 0.88, 0.96},
			emissiveColorB:   txsfRGB{1.00, 0.72, 0.12},
			baseRoughness:    0.50,
			baseMetallic:     0.84,
			defaultWear:      0.32,
			oxideAmount:      0.10,
			scorchAmount:     0.18,
			rowStagger:       0.0,
			subdivChance:     0.45,
			chamferChance:    0.30,
			rivetChance:      0.55,
			hatchChance:      0.18,
			louverChance:     0.16,
			ribChance:        0.15,
			hazardChance:     0.48,
			emissiveChance:   0.30,
			normalStrength:   3.0,
			isDeck:           true,
			panelToneSpread:  0.10,
			panelHeightRange: 0.10,
		}, nil
	case "cyber":
		return txsfPresetSpec{
			name:             "cyber",
			baseColorA:       txsfRGB{0.09, 0.11, 0.15},
			baseColorB:       txsfRGB{0.15, 0.18, 0.24},
			seamColor:        txsfRGB{0.03, 0.04, 0.07},
			edgeMetalColor:   txsfRGB{0.44, 0.50, 0.62},
			grimeColor:       txsfRGB{0.05, 0.06, 0.09},
			oxideColor:       txsfRGB{0.22, 0.12, 0.26},
			emissiveColorA:   txsfRGB{0.04, 0.94, 1.00},
			emissiveColorB:   txsfRGB{1.00, 0.14, 0.64},
			baseRoughness:    0.30,
			baseMetallic:     0.78,
			defaultWear:      0.18,
			oxideAmount:      0.03,
			scorchAmount:     0.08,
			rowStagger:       0.0,
			subdivChance:     0.78,
			chamferChance:    0.70,
			rivetChance:      0.24,
			hatchChance:      0.20,
			louverChance:     0.16,
			ribChance:        0.18,
			hazardChance:     0.05,
			emissiveChance:   0.68,
			normalStrength:   2.5,
			isCyber:          true,
			panelToneSpread:  0.10,
			panelHeightRange: 0.14,
		}, nil
	case "weathered":
		return txsfPresetSpec{
			name:             "weathered",
			baseColorA:       txsfRGB{0.34, 0.37, 0.39},
			baseColorB:       txsfRGB{0.47, 0.49, 0.48},
			seamColor:        txsfRGB{0.08, 0.08, 0.08},
			edgeMetalColor:   txsfRGB{0.74, 0.76, 0.78},
			grimeColor:       txsfRGB{0.12, 0.11, 0.10},
			oxideColor:       txsfRGB{0.48, 0.25, 0.12},
			emissiveColorA:   txsfRGB{1.00, 0.42, 0.12},
			emissiveColorB:   txsfRGB{0.92, 0.68, 0.22},
			baseRoughness:    0.58,
			baseMetallic:     0.76,
			defaultWear:      0.68,
			oxideAmount:      0.56,
			scorchAmount:     0.48,
			rowStagger:       0.5,
			subdivChance:     0.70,
			chamferChance:    0.52,
			rivetChance:      0.74,
			hatchChance:      0.30,
			louverChance:     0.24,
			ribChance:        0.16,
			hazardChance:     0.16,
			emissiveChance:   0.18,
			normalStrength:   2.9,
			panelToneSpread:  0.22,
			panelHeightRange: 0.16,
		}, nil
	default:
		return txsfPresetSpec{}, fmt.Errorf("unknown preset %q (expected one of: %s)", name, strings.Join(append(append([]string{}, txsfPresetNames...), txsfPanelNames...), ", "))
	}
}

func txsfResolveOutputs(out string, emissive bool) txsfOutputs {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		res := txsfOutputs{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			Metallic:  stem + "_metallic.png",
			Height:    stem + "_height.png",
			AO:        stem + "_ao.png",
		}
		if emissive {
			res.Emissive = stem + "_emissive.png"
		}
		return res
	}
	res := txsfOutputs{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		Metallic:  filepath.Join(out, "metallic.png"),
		Height:    filepath.Join(out, "height.png"),
		AO:        filepath.Join(out, "ao.png"),
	}
	if emissive {
		res.Emissive = filepath.Join(out, "emissive.png")
	}
	return res
}

func txsfGenerateFiles(out string, cfg txsfConfig) (txsfReport, error) {
	maps, err := txsfSynthesize(cfg)
	if err != nil {
		return txsfReport{}, err
	}
	paths := txsfResolveOutputs(out, cfg.Emissive)
	if err := txsfWritePNG(paths.Albedo, maps.albedo); err != nil {
		return txsfReport{}, err
	}
	if err := txsfWritePNG(paths.Normal, maps.normal); err != nil {
		return txsfReport{}, err
	}
	if err := txsfWritePNG(paths.Roughness, maps.roughness); err != nil {
		return txsfReport{}, err
	}
	if err := txsfWritePNG(paths.Metallic, maps.metallic); err != nil {
		return txsfReport{}, err
	}
	if err := txsfWritePNG(paths.Height, maps.height); err != nil {
		return txsfReport{}, err
	}
	if err := txsfWritePNG(paths.AO, maps.ao); err != nil {
		return txsfReport{}, err
	}
	if cfg.Emissive && maps.emissive != nil {
		if err := txsfWritePNG(paths.Emissive, maps.emissive); err != nil {
			return txsfReport{}, err
		}
	}
	maps.report.Out = out
	maps.report.Maps = paths
	return maps.report, nil
}

func txsfWritePNG(path string, img image.Image) error {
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

func txsfSynthesize(cfg txsfConfig) (txsfMaps, error) {
	spec, err := txsfLookupPreset(cfg.Preset)
	if err != nil {
		return txsfMaps{}, err
	}
	if cfg.Width < txsfMinSize || cfg.Width > txsfMaxSize || cfg.Height < txsfMinSize || cfg.Height > txsfMaxSize {
		return txsfMaps{}, fmt.Errorf("size %dx%d out of range [%d..%d]", cfg.Width, cfg.Height, txsfMinSize, txsfMaxSize)
	}
	if cfg.Panels < txsfMinPanels || cfg.Panels > txsfMaxPanels {
		return txsfMaps{}, fmt.Errorf("panels %d out of range [%d..%d]", cfg.Panels, txsfMinPanels, txsfMaxPanels)
	}
	if cfg.Bevel < txsfMinBevel || cfg.Bevel > txsfMaxBevel {
		return txsfMaps{}, fmt.Errorf("bevel %g out of range [%g..%g]", cfg.Bevel, txsfMinBevel, txsfMaxBevel)
	}

	wear := spec.defaultWear
	if cfg.WearSet {
		wear = cfg.Wear
	}
	wear = txsfClamp(wear, 0, 1)

	w, h := cfg.Width, cfg.Height
	n := w * h
	seed := uint64(cfg.Seed) ^ 0x9E3779B97F4A7C15

	cellPanels := txsfBuildCellPanels(cfg.Panels, spec, seed)

	heightBuf := make([]float64, n)
	aoBuf := make([]float64, n)
	roughBuf := make([]float64, n)
	metalBuf := make([]float64, n)
	albedoR := make([]float64, n)
	albedoG := make([]float64, n)
	albedoB := make([]float64, n)
	emissR := make([]float64, n)
	emissG := make([]float64, n)
	emissB := make([]float64, n)

	cellSize := 1.0 / float64(cfg.Panels)
	seamHalf := cfg.Bevel * 0.36 * cellSize
	bevelW := cfg.Bevel * cellSize
	noisePeriod := max(cfg.Panels*2, 4)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := int(math.Floor(v * float64(cfg.Panels)))
		if gy >= cfg.Panels {
			gy = cfg.Panels - 1
		}
		rowShift := 0.0
		if spec.rowStagger > 0 && gy%2 == 1 {
			rowShift = spec.rowStagger * cellSize
		}

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			us := txsfWrap01(u + rowShift)

			gx := int(math.Floor(us * float64(cfg.Panels)))
			if gx >= cfg.Panels {
				gx = cfg.Panels - 1
			}
			cx := us*float64(cfg.Panels) - float64(gx)
			cy := v*float64(cfg.Panels) - float64(gy)

			panel := txsfFindPanel(cellPanels[gy*cfg.Panels+gx], cx, cy)
			pw := (panel.x1 - panel.x0) * cellSize
			ph := (panel.y1 - panel.y0) * cellSize
			lu := txsfClamp((cx-panel.x0)/(panel.x1-panel.x0), 0, 1)
			lv := txsfClamp((cy-panel.y0)/(panel.y1-panel.y0), 0, 1)

			// Periodic world-space noise fields for seamless wear, grime, and micro-grain.
			nCoarse := txsfPeriodicFBM(u, v, noisePeriod, 4, seed+101)
			nFine := txsfPeriodicFBM(u, v, noisePeriod*4, 3, seed+202)
			nScratch := txsfPeriodicFBM(u, v, noisePeriod*6, 3, seed+303)
			var nBrush float64
			if panel.brushHoriz {
				nBrush = txsfPeriodicValueNoise(u*float64(noisePeriod*2), v*float64(noisePeriod*14), noisePeriod*2, noisePeriod*14, seed+404)
			} else {
				nBrush = txsfPeriodicValueNoise(u*float64(noisePeriod*14), v*float64(noisePeriod*2), noisePeriod*14, noisePeriod*2, seed+404)
			}

			// Distance from panel boundary in world UV units.
			dx := math.Min(lu, 1-lu) * pw
			dy := math.Min(lv, 1-lv) * ph
			edgeDist := math.Min(dx, dy)
			if panel.chamfer {
				chamferDist := (dx+dy)*0.70710678 - bevelW*1.15
				if chamferDist < edgeDist {
					edgeDist = chamferDist
				}
			}

			// Base panel height and bevel ramp.
			baseH := 0.56 + panel.heightOffset
			h := baseH
			creviceAO := 1.0
			seamMask := 0.0
			bevelEdgeMask := 0.0

			if edgeDist <= seamHalf {
				seamMask = 1.0
				h = 0.08 + 0.04*nFine
				creviceAO = 0.22
			} else if edgeDist < seamHalf+bevelW {
				t := (edgeDist - seamHalf) / bevelW
				s := txsfSmoothstep(0, 1, t)
				h = txsfLerp(0.12, baseH, s)
				creviceAO = txsfLerp(0.42, 1.0, s)
				// Edge wear peaks right near the bevel shoulder.
				crest := 1.0 - math.Abs(t-0.78)/0.38
				if crest > 0 {
					bevelEdgeMask = crest * crest
				}
			}

			// Start with panel base material properties.
			toneMix := txsfClamp(0.5+panel.tone, 0, 1)
			col := txsfLerpRGB(spec.baseColorA, spec.baseColorB, toneMix)
			rough := txsfClamp(spec.baseRoughness+panel.roughOffset, 0.08, 0.96)
			metal := spec.baseMetallic
			em := txsfRGB{}

			// Brushed metal micro-grain.
			brushDelta := (nBrush - 0.5) * 0.055
			h += brushDelta * 0.18 * (1.0 - seamMask)
			col = txsfScaleRGB(col, 1.0+brushDelta*0.65)
			rough = txsfClamp(rough-brushDelta*0.45, 0.08, 0.96)

			// Apply preset and per-panel architectural greebles inside the panel plateau.
			innerMargin := seamHalf + bevelW*1.35
			if edgeDist > innerMargin {
				// 1. Deck diamond anti-slip tread and recessed cable channels.
				if spec.isDeck {
					h, col, rough, metal, creviceAO = txsfApplyDeckTread(u, v, lu, lv, pw, ph, cfg.Panels, h, col, rough, metal, creviceAO, spec)
				}

				// 2. Cyberpunk circuit traces and IC pads.
				if spec.isCyber {
					h, col, rough, metal, em, creviceAO = txsfApplyCyberCircuits(lu, lv, pw, ph, panel.id, cfg.Emissive, h, col, rough, metal, em, creviceAO, spec)
				}

				// 3. Corridor recessed structural ribs.
				if panel.hasRibs {
					h, col, rough, creviceAO = txsfApplyRibs(lu, lv, pw, ph, h, col, rough, creviceAO)
				}

				// 4. Recessed access hatch.
				if panel.hasHatch {
					h, col, rough, creviceAO = txsfApplyHatch(lu, lv, pw, ph, bevelW, h, col, rough, creviceAO)
				}

				// 5. Ventilation louvers.
				if panel.hasLouvers {
					h, col, rough, metal, creviceAO = txsfApplyLouvers(lu, lv, pw, ph, panel.louverHoriz, h, col, rough, metal, creviceAO)
				}

				// 6. Corner bolts / dome rivets.
				if panel.hasRivets {
					h, col, rough, metal, creviceAO = txsfApplyRivets(lu, lv, pw, ph, innerMargin, h, col, rough, metal, creviceAO, spec.edgeMetalColor)
				}

				// 7. Diagonal hazard / caution stripes along one panel border.
				if panel.hasHazard {
					col, rough, metal = txsfApplyHazardTrim(u, v, lu, lv, pw, ph, innerMargin, panel.hazardEdge, cfg.Panels, col, rough, metal)
				}

				// 8. Emissive status strips and indicator pips.
				if cfg.Emissive && panel.hasEmissive {
					h, col, rough, metal, em, creviceAO = txsfApplyEmissiveStrip(lu, lv, pw, ph, innerMargin, panel, h, col, rough, metal, em, creviceAO, spec)
				}
			}

			// Seam channel darkening and recessed grime.
			if seamMask > 0.0 {
				col = txsfLerpRGB(col, spec.seamColor, 0.88)
				rough = txsfLerp(rough, 0.86, 0.85)
				metal = txsfLerp(metal, 0.18, 0.85)
			} else if edgeDist < seamHalf+bevelW*2.2 {
				seamGrime := (1.0 - txsfSmoothstep(seamHalf, seamHalf+bevelW*2.2, edgeDist)) * (0.25 + 0.65*wear) * (0.5 + 0.5*nCoarse)
				col = txsfLerpRGB(col, spec.grimeColor, seamGrime*0.55)
				rough = txsfClamp(rough+seamGrime*0.28, 0.08, 0.98)
				metal = txsfClamp(metal-seamGrime*0.30, 0.0, 1.0)
			}

			// Edge wear and micro-scratches exposing bare bright metal.
			scratchMask := txsfSmoothstep(0.68-wear*0.22, 0.86-wear*0.14, nScratch) * wear * (1.0 - seamMask)
			edgeWearMask := bevelEdgeMask * txsfClamp(wear*(0.55+0.90*nFine), 0, 1)
			totalWear := txsfClamp(edgeWearMask+scratchMask*0.55, 0, 1)
			if totalWear > 0.001 {
				col = txsfLerpRGB(col, spec.edgeMetalColor, totalWear*0.72)
				rough = txsfLerp(rough, 0.20, totalWear*0.70)
				metal = txsfLerp(metal, 0.95, totalWear*0.78)
				h += totalWear * 0.015
			}

			// Surface grime, scorch streaks, and rust oxidation.
			if wear > 0.01 {
				grimeField := txsfSmoothstep(0.56-wear*0.26, 0.86, nCoarse*0.68+nFine*0.32) * wear * (0.35 + spec.scorchAmount)
				if grimeField > 0.001 {
					col = txsfLerpRGB(col, spec.grimeColor, txsfClamp(grimeField*0.65, 0, 0.78))
					rough = txsfClamp(rough+grimeField*0.34, 0.08, 0.98)
					metal = txsfClamp(metal-grimeField*0.42, 0.0, 1.0)
				}
				if spec.oxideAmount > 0.01 {
					nOxide := txsfPeriodicFBM(u+0.37, v+0.19, noisePeriod*2, 4, seed+505)
					oxideMask := txsfSmoothstep(0.64-wear*0.24, 0.88-wear*0.10, nOxide) * wear * spec.oxideAmount
					if oxideMask > 0.001 {
						col = txsfLerpRGB(col, spec.oxideColor, txsfClamp(oxideMask*0.85, 0, 0.88))
						rough = txsfClamp(rough+oxideMask*0.42, 0.08, 0.98)
						metal = txsfClamp(metal-oxideMask*0.75, 0.0, 1.0)
						h -= oxideMask * 0.025
					}
				}
			}

			idx := y*w + x
			heightBuf[idx] = txsfClamp(h, 0, 1)
			aoBuf[idx] = txsfClamp(creviceAO, 0.12, 1.0)
			roughBuf[idx] = txsfClamp(rough, 0.05, 0.98)
			metalBuf[idx] = txsfClamp(metal, 0.0, 1.0)
			albedoR[idx] = txsfClamp(col.r, 0, 1)
			albedoG[idx] = txsfClamp(col.g, 0, 1)
			albedoB[idx] = txsfClamp(col.b, 0, 1)
			emissR[idx] = txsfClamp(em.r, 0, 1)
			emissG[idx] = txsfClamp(em.g, 0, 1)
			emissB[idx] = txsfClamp(em.b, 0, 1)
		}
	}

	// Periodic local horizon AO refinement wrapped modulo size.
	txsfRefinePeriodicAO(heightBuf, aoBuf, w, h)

	// Periodic soft emissive bloom halo when emissive accents are enabled.
	if cfg.Emissive {
		txsfAddPeriodicEmissiveBloom(emissR, emissG, emissB, w, h)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	metalImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	var emissiveImg *image.NRGBA
	if cfg.Emissive {
		emissiveImg = image.NewNRGBA(image.Rect(0, 0, w, h))
	}

	// Scale normal strength gently with resolution so bevels keep consistent slope appearance.
	// Each axis spans one tile, so the slope along it scales with that side.
	slopeScaleX := min(max(spec.normalStrength*(float64(w)/256.0), spec.normalStrength*0.75), spec.normalStrength*3.0)
	slopeScaleY := min(max(spec.normalStrength*(float64(h)/256.0), spec.normalStrength*0.75), spec.normalStrength*3.0)

	var sumLuma, sumRough, sumMetal float64
	emissivePixels := 0

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic 3x3 Sobel normal derivation (+Y up tangent space).
			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[y*w+xm]
			hR := heightBuf[y*w+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			dx := (hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)
			dy := (hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)

			nx := -dx * slopeScaleX
			ny := dy * slopeScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: txsfToByte(nx*0.5 + 0.5),
				G: txsfToByte(ny*0.5 + 0.5),
				B: txsfToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Bake subtle AO into albedo seams while preserving full separate AO map.
			aoVal := aoBuf[idx]
			aoTint := txsfLerp(0.72, 1.0, aoVal)
			ar := txsfClamp(albedoR[idx]*aoTint, 0, 1)
			ag := txsfClamp(albedoG[idx]*aoTint, 0, 1)
			ab := txsfClamp(albedoB[idx]*aoTint, 0, 1)

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: txsfToByte(ar),
				G: txsfToByte(ag),
				B: txsfToByte(ab),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: txsfToByte(roughBuf[idx])})
			metalImg.SetGray(x, y, color.Gray{Y: txsfToByte(metalBuf[idx])})
			heightImg.SetGray(x, y, color.Gray{Y: txsfToByte(heightBuf[idx])})
			aoImg.SetGray(x, y, color.Gray{Y: txsfToByte(aoVal)})

			if emissiveImg != nil {
				er, eg, eb := emissR[idx], emissG[idx], emissB[idx]
				if er > 0.04 || eg > 0.04 || eb > 0.04 {
					emissivePixels++
				}
				emissiveImg.SetNRGBA(x, y, color.NRGBA{
					R: txsfToByte(er),
					G: txsfToByte(eg),
					B: txsfToByte(eb),
					A: 255,
				})
			}

			sumLuma += 0.2126*ar + 0.7152*ag + 0.0722*ab
			sumRough += roughBuf[idx]
			sumMetal += metalBuf[idx]
		}
	}

	seamDiff := txsfComputeSeamDiff(albedoImg)

	rep := txsfReport{
		Preset:           spec.name,
		Resolution:       [2]int{w, h},
		Panels:           cfg.Panels,
		Bevel:            cfg.Bevel,
		Wear:             wear,
		Emissive:         cfg.Emissive,
		Seed:             cfg.Seed,
		MeanLuminance:    math.Round((sumLuma/float64(n))*10000) / 10000,
		MeanRoughness:    math.Round((sumRough/float64(n))*10000) / 10000,
		MeanMetallic:     math.Round((sumMetal/float64(n))*10000) / 10000,
		EmissiveFraction: math.Round((float64(emissivePixels)/float64(n))*10000) / 10000,
		SeamlessEdgeDiff: math.Round(seamDiff*10000) / 10000,
	}
	if w == h {
		rep.Size = w
	}

	return txsfMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		metallic:  metalImg,
		height:    heightImg,
		ao:        aoImg,
		emissive:  emissiveImg,
		report:    rep,
	}, nil
}

func txsfBuildCellPanels(panels int, spec txsfPresetSpec, seed uint64) [][]txsfPanel {
	cells := make([][]txsfPanel, panels*panels)
	for gy := 0; gy < panels; gy++ {
		for gx := 0; gx < panels; gx++ {
			cellHash := txsfHash2D(gx, gy, seed+17)
			var list []txsfPanel
			txsfSubdivideCell(0, 0, 1, 1, 0, cellHash, spec, &list)
			cells[gy*panels+gx] = list
		}
	}
	return cells
}

func txsfSubdivideCell(x0, y0, x1, y1 float64, depth int, h uint64, spec txsfPresetSpec, out *[]txsfPanel) {
	maxDepth := 2
	if spec.isDeck {
		maxDepth = 1
	}
	w := x1 - x0
	hi := y1 - y0
	if depth < maxDepth && txsfHashFloat(h^0xA511E9B3) < spec.subdivChance*math.Pow(0.75, float64(depth)) {
		splitVert := w > hi*1.15 || (hi <= w*1.15 && txsfHashFloat(h^0x63D83595) < 0.5)
		ratio := 0.35 + 0.30*txsfHashFloat(h^0xB5297A4D)
		if splitVert && w >= 0.42 {
			xm := x0 + w*ratio
			txsfSubdivideCell(x0, y0, xm, y1, depth+1, txsfMix64(h+1), spec, out)
			txsfSubdivideCell(xm, y0, x1, y1, depth+1, txsfMix64(h+2), spec, out)
			return
		}
		if !splitVert && hi >= 0.42 {
			ym := y0 + hi*ratio
			txsfSubdivideCell(x0, y0, x1, ym, depth+1, txsfMix64(h+3), spec, out)
			txsfSubdivideCell(x0, ym, x1, y1, depth+1, txsfMix64(h+4), spec, out)
			return
		}
	}

	p := txsfPanel{
		x0:           x0,
		y0:           y0,
		x1:           x1,
		y1:           y1,
		id:           h,
		tone:         (txsfHashFloat(h^0x11) - 0.5) * 2.0 * spec.panelToneSpread,
		heightOffset: (txsfHashFloat(h^0x22) - 0.5) * spec.panelHeightRange,
		roughOffset:  (txsfHashFloat(h^0x33) - 0.5) * 0.14,
		chamfer:      txsfHashFloat(h^0x44) < spec.chamferChance,
		hasRivets:    txsfHashFloat(h^0x55) < spec.rivetChance,
		brushHoriz:   txsfHashFloat(h^0x66) < 0.5,
	}

	// Assign mutually complementary interior greeble features.
	featRoll := txsfHashFloat(h ^ 0x77)
	if featRoll < spec.louverChance {
		p.hasLouvers = true
		p.louverHoriz = (x1 - x0) >= (y1 - y0)
	} else if featRoll < spec.louverChance+spec.hatchChance {
		p.hasHatch = true
	} else if featRoll < spec.louverChance+spec.hatchChance+spec.ribChance {
		p.hasRibs = true
	}

	if txsfHashFloat(h^0x88) < spec.hazardChance {
		p.hasHazard = true
		p.hazardEdge = int(txsfMix64(h^0x89) % 4)
	}
	if txsfHashFloat(h^0x99) < spec.emissiveChance {
		p.hasEmissive = true
		p.emissiveStyle = int(txsfMix64(h^0x9A) % 3)
		p.emissiveEdge = int(txsfMix64(h^0x9B) % 4)
		p.emissiveAlt = txsfHashFloat(h^0x9C) < 0.35
	}

	*out = append(*out, p)
}

func txsfFindPanel(panels []txsfPanel, cx, cy float64) txsfPanel {
	for i := range panels {
		p := panels[i]
		if cx >= p.x0 && cx <= p.x1 && cy >= p.y0 && cy <= p.y1 {
			return p
		}
	}
	return panels[len(panels)-1]
}

func txsfApplyDeckTread(u, v, lu, lv, pw, ph float64, panels int, h float64, col txsfRGB, rough, metal, ao float64, spec txsfPresetSpec) (float64, txsfRGB, float64, float64, float64) {
	// Recessed cable channel along center of wider deck panels.
	if math.Abs(lv-0.5) < 0.085 && lu > 0.08 && lu < 0.92 {
		channelT := math.Abs(lv-0.5) / 0.085
		if channelT < 0.72 {
			h = math.Min(h, 0.24)
			ao = math.Min(ao, 0.45)
			col = txsfScaleRGB(col, 0.68)
			// Subtle parallel conduit cables inside the recessed trough.
			cableWave := 0.5 + 0.5*math.Sin((lv-0.5)*2.0*math.Pi*26.0)
			h += 0.06 * cableWave
			col = txsfLerpRGB(col, spec.edgeMetalColor, 0.14*cableWave)
			return h, col, txsfClamp(rough+0.12, 0.1, 0.95), metal * 0.85, ao
		}
		h -= 0.08 * (1.0 - channelT)
		ao = math.Min(ao, 0.72)
		return h, col, rough, metal, ao
	}

	// Periodic 45-degree raised anti-slip diamond tread bumps.
	freq := float64(panels * 8)
	tu := u * freq
	tv := v * freq
	ru := txsfWrap01(tu + tv)
	rv := txsfWrap01(tu - tv)
	cellID := int(math.Floor(tu+tv)) + int(math.Floor(tu-tv))
	dx := math.Abs(ru - 0.5)
	dy := math.Abs(rv - 0.5)
	if cellID%2 == 0 {
		dx *= 2.4
		dy *= 0.9
	} else {
		dx *= 0.9
		dy *= 2.4
	}
	diamond := 1.0 - (dx + dy)
	if diamond > 0.35 {
		bump := txsfSmoothstep(0.35, 0.75, diamond)
		h += 0.14 * bump
		col = txsfLerpRGB(col, spec.edgeMetalColor, 0.18*bump)
		rough = txsfClamp(rough-0.10*bump, 0.14, 0.95)
		metal = txsfClamp(metal+0.06*bump, 0, 1)
	}
	return h, col, rough, metal, ao
}

func txsfApplyCyberCircuits(lu, lv, pw, ph float64, panelID uint64, emissive bool, h float64, col txsfRGB, rough, metal float64, em txsfRGB, ao float64, spec txsfPresetSpec) (float64, txsfRGB, float64, float64, txsfRGB, float64) {
	// Orthogonal micro-circuit traces and circular via pads inside cyber panels.
	grid := 8.0
	gu := lu * grid
	gv := lv * grid
	ix := int(math.Floor(gu))
	iy := int(math.Floor(gv))
	fx := gu - float64(ix)
	fy := gv - float64(iy)

	ch := txsfHash2D(ix, iy, panelID^0xC1B3)
	mode := ch % 6
	trace := 0.0
	if mode == 0 || mode == 1 {
		// Horizontal trace.
		d := math.Abs(fy - 0.5)
		trace = 1.0 - txsfSmoothstep(0.06, 0.13, d)
	} else if mode == 2 || mode == 3 {
		// Vertical trace.
		d := math.Abs(fx - 0.5)
		trace = 1.0 - txsfSmoothstep(0.06, 0.13, d)
	} else if mode == 4 {
		// L-bend trace with circular via pad.
		d1 := math.Abs(fx - 0.5)
		d2 := math.Abs(fy - 0.5)
		if fx < 0.5 {
			d2 = 1.0
		}
		if fy < 0.5 {
			d1 = 1.0
		}
		d := math.Min(d1, d2)
		pad := math.Hypot(fx-0.5, fy-0.5)
		trace = math.Max(1.0-txsfSmoothstep(0.06, 0.13, d), 1.0-txsfSmoothstep(0.16, 0.24, pad))
	}

	if trace > 0.01 && lu > 0.10 && lu < 0.90 && lv > 0.10 && lv < 0.90 {
		h -= 0.06 * trace
		ao = math.Min(ao, txsfLerp(1.0, 0.58, trace))
		if emissive && (ch%5 == 0) {
			glowCol := spec.emissiveColorA
			if (ch/5)%2 == 1 {
				glowCol = spec.emissiveColorB
			}
			em = txsfMaxRGB(em, txsfScaleRGB(glowCol, trace*0.88))
			col = txsfLerpRGB(col, glowCol, trace*0.45)
			rough = txsfLerp(rough, 0.15, trace)
			metal = txsfLerp(metal, 0.20, trace)
		} else {
			col = txsfLerpRGB(col, spec.edgeMetalColor, trace*0.35)
			rough = txsfLerp(rough, 0.22, trace)
			metal = txsfLerp(metal, 0.94, trace)
		}
	}
	return h, col, rough, metal, em, ao
}

func txsfApplyRibs(lu, lv, pw, ph float64, h float64, col txsfRGB, rough, ao float64) (float64, txsfRGB, float64, float64) {
	if lu < 0.14 || lu > 0.86 || lv < 0.16 || lv > 0.84 {
		return h, col, rough, ao
	}
	ribCoord := lv * 6.0
	if ph > pw*1.2 {
		ribCoord = lu * 6.0
	}
	f := ribCoord - math.Floor(ribCoord)
	d := math.Abs(f - 0.5)
	if d < 0.18 {
		t := 1.0 - txsfSmoothstep(0.08, 0.18, d)
		h += 0.075 * t
		col = txsfScaleRGB(col, 1.0+0.06*t)
		rough = txsfClamp(rough-0.04*t, 0.1, 0.95)
	} else if d < 0.26 {
		ao = math.Min(ao, 0.78)
	}
	return h, col, rough, ao
}

func txsfApplyHatch(lu, lv, pw, ph, bevelW float64, h float64, col txsfRGB, rough, ao float64) (float64, txsfRGB, float64, float64) {
	// Inset rectangular access hatch with inner seam and latch recess.
	hx := math.Min(lu-0.22, 0.78-lu) * pw
	hy := math.Min(lv-0.22, 0.78-lv) * ph
	hd := math.Min(hx, hy)
	groove := bevelW * 0.45
	if math.Abs(hd) < groove {
		t := 1.0 - math.Abs(hd)/groove
		h -= 0.18 * t
		ao = math.Min(ao, txsfLerp(1.0, 0.34, t))
		col = txsfScaleRGB(col, txsfLerp(1.0, 0.45, t))
		rough = txsfClamp(rough+0.25*t, 0.1, 0.96)
	} else if hd > groove {
		h -= 0.03
		col = txsfScaleRGB(col, 0.95)
		// Small recessed latch bar near bottom of hatch.
		if lu > 0.42 && lu < 0.58 && lv > 0.64 && lv < 0.72 {
			h -= 0.10
			ao = math.Min(ao, 0.42)
			col = txsfScaleRGB(col, 0.58)
		}
	}
	return h, col, rough, ao
}

func txsfApplyLouvers(lu, lv, pw, ph float64, horiz bool, h float64, col txsfRGB, rough, metal, ao float64) (float64, txsfRGB, float64, float64, float64) {
	if lu < 0.18 || lu > 0.82 || lv < 0.22 || lv > 0.78 {
		return h, col, rough, metal, ao
	}
	// Recessed vent frame border.
	border := math.Min(math.Min(lu-0.18, 0.82-lu), math.Min(lv-0.22, 0.78-lv))
	if border < 0.035 {
		h -= 0.10
		ao = math.Min(ao, 0.48)
		col = txsfScaleRGB(col, 0.68)
		return h, col, txsfClamp(rough+0.15, 0.1, 0.96), metal, ao
	}

	slatCoord := lv * 18.0
	if !horiz {
		slatCoord = lu * 18.0
	}
	s := slatCoord - math.Floor(slatCoord)
	if s < 0.28 {
		// Deep shadowed gap between louver slats.
		h = 0.12
		ao = 0.18
		col = txsfScaleRGB(col, 0.24)
		rough = 0.85
		metal *= 0.35
	} else {
		// Angled metal louver blade.
		blade := (s - 0.28) / 0.72
		h = 0.28 + 0.22*blade
		ao = txsfLerp(0.45, 0.92, blade)
		col = txsfScaleRGB(col, txsfLerp(0.62, 1.04, blade))
	}
	return h, col, rough, metal, ao
}

func txsfApplyRivets(lu, lv, pw, ph, innerMargin float64, h float64, col txsfRGB, rough, metal, ao float64, metalHighlight txsfRGB) (float64, txsfRGB, float64, float64, float64) {
	inset := innerMargin + math.Min(pw, ph)*0.075
	if inset*2.4 >= math.Min(pw, ph) {
		return h, col, rough, metal, ao
	}
	px := lu * pw
	py := lv * ph
	radius := math.Min(pw, ph) * 0.026
	if radius < 0.0025 {
		radius = 0.0025
	}
	if radius > 0.009 {
		radius = 0.009
	}

	corners := [4][2]float64{
		{inset, inset},
		{pw - inset, inset},
		{inset, ph - inset},
		{pw - inset, ph - inset},
	}
	for _, c := range corners {
		d := math.Hypot(px-c[0], py-c[1])
		if d < radius*1.45 {
			if d < radius {
				// Raised dome rivet cap.
				dome := math.Sqrt(math.Max(0, 1.0-(d/radius)*(d/radius)))
				h += 0.10 * dome
				col = txsfLerpRGB(col, metalHighlight, 0.35*dome)
				rough = txsfClamp(rough-0.12*dome, 0.12, 0.95)
				metal = txsfClamp(metal+0.12*dome, 0, 1)
			} else {
				// Recessed socket ring around rivet.
				ring := 1.0 - (d-radius)/(radius*0.45)
				h -= 0.06 * ring
				ao = math.Min(ao, txsfLerp(1.0, 0.45, ring))
			}
			break
		}
	}
	return h, col, rough, metal, ao
}

func txsfApplyHazardTrim(u, v, lu, lv, pw, ph, innerMargin float64, edge int, panels int, col txsfRGB, rough, metal float64) (txsfRGB, float64, float64) {
	band := innerMargin + math.Min(pw, ph)*0.11
	px := lu * pw
	py := lv * ph
	inBand := false
	switch edge {
	case 0:
		inBand = py >= innerMargin && py <= band && px >= innerMargin && px <= pw-innerMargin
	case 1:
		inBand = py >= ph-band && py <= ph-innerMargin && px >= innerMargin && px <= pw-innerMargin
	case 2:
		inBand = px >= innerMargin && px <= band && py >= innerMargin && py <= ph-innerMargin
	default:
		inBand = px >= pw-band && px <= pw-innerMargin && py >= innerMargin && py <= ph-innerMargin
	}
	if !inBand {
		return col, rough, metal
	}
	stripeCoord := txsfWrap01((u + v) * float64(panels*6))
	if stripeCoord < 0.5 {
		return txsfRGB{0.86, 0.64, 0.10}, 0.44, 0.12
	}
	return txsfRGB{0.10, 0.11, 0.12}, 0.52, 0.14
}

func txsfApplyEmissiveStrip(lu, lv, pw, ph, innerMargin float64, panel txsfPanel, h float64, col txsfRGB, rough, metal float64, em txsfRGB, ao float64, spec txsfPresetSpec) (float64, txsfRGB, float64, float64, txsfRGB, float64) {
	glowCol := spec.emissiveColorA
	if panel.emissiveAlt {
		glowCol = spec.emissiveColorB
	}

	px := lu * pw
	py := lv * ph
	offset := innerMargin + math.Min(pw, ph)*0.055
	halfThick := math.Min(pw, ph) * 0.018
	if halfThick < 0.002 {
		halfThick = 0.002
	}
	if halfThick > 0.007 {
		halfThick = 0.007
	}

	inStrip := false
	along := 0.0
	if panel.emissiveEdge%2 == 0 {
		targetY := offset
		if panel.emissiveEdge == 2 {
			targetY = ph - offset
		}
		if math.Abs(py-targetY) <= halfThick && lu > 0.18 && lu < 0.82 {
			inStrip = true
			along = (lu - 0.18) / 0.64
		}
	} else {
		targetX := offset
		if panel.emissiveEdge == 3 {
			targetX = pw - offset
		}
		if math.Abs(px-targetX) <= halfThick && lv > 0.18 && lv < 0.82 {
			inStrip = true
			along = (lv - 0.18) / 0.64
		}
	}

	if !inStrip {
		return h, col, rough, metal, em, ao
	}

	// Style 0: solid light bar; Style 1: segmented indicator dashes; Style 2: short status pips.
	lit := true
	if panel.emissiveStyle == 1 {
		seg := along * 5.0
		lit = (seg - math.Floor(seg)) < 0.68
	} else if panel.emissiveStyle == 2 {
		lit = along < 0.28 && (along*12.0-math.Floor(along*12.0)) < 0.60
	}

	h -= 0.08
	ao = math.Min(ao, 0.55)
	if lit {
		em = txsfMaxRGB(em, glowCol)
		col = txsfLerpRGB(col, glowCol, 0.82)
		rough = 0.12
		metal = 0.05
	} else {
		col = txsfRGB{0.08, 0.10, 0.13}
		rough = 0.25
		metal = 0.15
	}
	return h, col, rough, metal, em, ao
}

func txsfRefinePeriodicAO(heightBuf, aoBuf []float64, w, h int) {
	offsets := [8][2]int{
		{-2, 0}, {2, 0}, {0, -2}, {0, 2},
		{-4, -4}, {4, -4}, {-4, 4}, {4, 4},
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := heightBuf[idx]
			var occ float64
			for _, off := range offsets {
				sx := (x + off[0] + w) % w
				sy := (y + off[1] + h) % h
				diff := heightBuf[sy*w+sx] - h0
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := txsfClamp(1.0-occ*0.42, 0.30, 1.0)
			aoBuf[idx] = txsfClamp(aoBuf[idx]*0.72+horizonAO*0.28, 0.12, 1.0)
		}
	}
}

func txsfAddPeriodicEmissiveBloom(er, eg, eb []float64, width, height int) {
	n := width * height
	tmpR := make([]float64, n)
	tmpG := make([]float64, n)
	tmpB := make([]float64, n)
	radius := 2
	// The blur kernel is isotropic in pixels, so its radius follows the shorter side.
	if min(width, height) >= 256 {
		radius = 3
	}
	weights := make([]float64, radius*2+1)
	var wSum float64
	for i := -radius; i <= radius; i++ {
		w := math.Exp(-float64(i*i) / (2.0 * float64(radius) * 0.8))
		weights[i+radius] = w
		wSum += w
	}
	for i := range weights {
		weights[i] /= wSum
	}

	// Horizontal periodic pass.
	for y := 0; y < height; y++ {
		row := y * width
		for x := 0; x < width; x++ {
			var r, g, b float64
			for k := -radius; k <= radius; k++ {
				sx := (x + k + width) % width
				w := weights[k+radius]
				r += er[row+sx] * w
				g += eg[row+sx] * w
				b += eb[row+sx] * w
			}
			tmpR[row+x] = r
			tmpG[row+x] = g
			tmpB[row+x] = b
		}
	}

	// Vertical periodic pass blended additively onto sharp emissive cores.
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var r, g, b float64
			for k := -radius; k <= radius; k++ {
				sy := (y + k + height) % height
				w := weights[k+radius]
				idx := sy*width + x
				r += tmpR[idx] * w
				g += tmpG[idx] * w
				b += tmpB[idx] * w
			}
			idx := y*width + x
			er[idx] = txsfClamp(math.Max(er[idx], r*0.65)+r*0.22, 0, 1)
			eg[idx] = txsfClamp(math.Max(eg[idx], g*0.65)+g*0.22, 0, 1)
			eb[idx] = txsfClamp(math.Max(eb[idx], b*0.65)+b*0.22, 0, 1)
		}
	}
}

func txsfComputeSeamDiff(img *image.NRGBA) float64 {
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
	return sum / (float64(count) * 255.0)
}

func txsfPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * txsfPeriodicValueNoise(u*float64(period), v*float64(period), period, period, seed+uint64(i)*1013)
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	if ampSum == 0 {
		return 0
	}
	return sum / ampSum
}

func txsfPeriodicValueNoise(x, y float64, px, py int, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	n00 := txsfHashFloat(txsfHash2D(ix0, iy0, seed))
	n10 := txsfHashFloat(txsfHash2D(ix1, iy0, seed))
	n01 := txsfHashFloat(txsfHash2D(ix0, iy1, seed))
	n11 := txsfHashFloat(txsfHash2D(ix1, iy1, seed))

	nx0 := txsfLerp(n00, n10, sx)
	nx1 := txsfLerp(n01, n11, sx)
	return txsfLerp(nx0, nx1, sy)
}

func txsfHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(x) * 0x9E3779B185EBCA87) ^ (uint64(y) * 0xC2B2AE3D27D4EB4F)
	return txsfMix64(h)
}

func txsfMix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func txsfHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func txsfWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1
	}
	return v
}

func txsfClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txsfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txsfSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := txsfClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func txsfLerpRGB(a, b txsfRGB, t float64) txsfRGB {
	return txsfRGB{
		r: txsfLerp(a.r, b.r, t),
		g: txsfLerp(a.g, b.g, t),
		b: txsfLerp(a.b, b.b, t),
	}
}

func txsfScaleRGB(c txsfRGB, s float64) txsfRGB {
	return txsfRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func txsfMaxRGB(a, b txsfRGB) txsfRGB {
	return txsfRGB{
		r: math.Max(a.r, b.r),
		g: math.Max(a.g, b.g),
		b: math.Max(a.b, b.b),
	}
}

func txsfToByte(v float64) uint8 {
	v = txsfClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}
