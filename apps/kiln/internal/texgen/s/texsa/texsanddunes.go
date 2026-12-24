package texsa

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tsndnsDefaultSize   = 512
	tsndnsMinSize       = 16
	tsndnsMaxSize       = 4096
	tsndnsDefaultStyle  = "sahara"
	tsndnsDefaultRepeat = 4
	tsndnsMinRepeat     = 1
	tsndnsMaxRepeat     = 32
	tsndnsDefaultWear   = 0.35
	tsndnsMinWear       = 0.0
	tsndnsMaxWear       = 1.0
	tsndnsDefaultSeed   = int64(42)
)

var tsndnsStyles = []string{"sahara", "shore", "mars"}

var TexsanddunesCommand = &clikit.Command{
	Name:    "texsanddunes",
	Summary: "Synthesize seamless procedural wind-rippled desert sand dunes, damp shoreline sand, and Martian regolith PBR textures",
	Define:  tsndnsDefine,
}

type tsndnsOptions struct {
	OutDir  string
	Style   string
	Width   int
	Height  int
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB tsndnsRGB
	Wear    float64
	Seed    int64
}

type tsndnsPaths struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tsndnsReport struct {
	OutDir           string      `json:"outDir"`
	Style            string      `json:"style"`
	Size             int         `json:"size,omitempty"`
	Resolution       [2]int      `json:"resolution"`
	Repeat           int         `json:"repeat"`
	Tint             string      `json:"tint,omitempty"`
	Wear             float64     `json:"wear"`
	Seed             int64       `json:"seed"`
	Maps             tsndnsPaths `json:"maps"`
	MeanLuminance    float64     `json:"meanLuminance"`
	ContrastStdDev   float64     `json:"contrastStdDev"`
	MeanHeight       float64     `json:"meanHeight"`
	MeanRoughness    float64     `json:"meanRoughness"`
	MeanAO           float64     `json:"meanAO"`
	SeamlessEdgeDiff float64     `json:"seamlessEdgeDiff"`
}

type tsndnsResult struct {
	clikit.Result
	tsndnsReport
}

type tsndnsRGB struct {
	r, g, b float64
}

type tsndnsMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tsndnsReport
}

func tsndnsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo, normal, roughness, ao, height), or their file prefix or directory with quartz-sahara, beach and pebbled-mars (required)")
	fs.StringVar(&styleStr, "style", tsndnsDefaultStyle, "sand dune `style` ("+strings.Join(tsndnsStyles, ", ")+"), or quartz-sahara (golden quartz-flecked desert ripples), beach (wet tide ripples with glossy troughs and shell specks) or pebbled-mars (red dunes with a dark basalt pebble lag)")
	size := clikit.SizeVar(fs, tsndnsDefaultSize, tsndnsMinSize, tsndnsMaxSize)
	fs.IntVar(&repeat, "repeat", tsndnsDefaultRepeat, fmt.Sprintf("primary wind or wave ripple `repeat` count per tile (%d..%d; %d..%d, %d by default, with quartz-sahara, beach and pebbled-mars)", tsndnsMinRepeat, tsndnsMaxRepeat, tsndnMinRepeat, tsndnMaxRepeat, tsndnDefaultRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base sand `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tsndnsDefaultWear, fmt.Sprintf("wind scour, trough sediment, shell, or gravel `intensity` (%g..%g; the style's own default with quartz-sahara, beach and pebbled-mars)", tsndnsMinWear, tsndnsMaxWear))
	fs.Int64Var(&seed, "seed", tsndnsDefaultSeed, "deterministic integer `seed` for ripples, grains, and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex sanddunes takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex sanddunes requires -o <directory>")
		}
		if key := strings.ToLower(strings.TrimSpace(styleStr)); tsndnsDuneStyles[key] != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tsndnRun(a, set, outDir, key, size, repeat, tintHex, wear, seed, asJSON)
		}

		style, err := tsndnsParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tsndnsMinRepeat || repeat > tsndnsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tsndnsMinRepeat, tsndnsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tsndnsMinWear || wear > tsndnsMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tsndnsMinWear, tsndnsMaxWear, wear)
		}

		opts := tsndnsOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Wear:   wear,
			Seed:   seed,
		}

		tintTrimmed := strings.TrimSpace(tintHex)
		if tintTrimmed != "" {
			rgb, normHex, err := tsndnsParseHexColor(tintTrimmed)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			opts.HasTint = true
			opts.TintRGB = rgb
			opts.TintHex = normHex
		}

		maps := tsndnsSynthesize(opts)

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		paths := tsndnsPaths{
			Albedo:    filepath.Join(outDir, "albedo.png"),
			Normal:    filepath.Join(outDir, "normal.png"),
			Roughness: filepath.Join(outDir, "roughness.png"),
			AO:        filepath.Join(outDir, "ao.png"),
			Height:    filepath.Join(outDir, "height.png"),
		}

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.Albedo, maps.albedo},
			{paths.Normal, maps.normal},
			{paths.Roughness, maps.roughness},
			{paths.AO, maps.ao},
			{paths.Height, maps.height},
		}
		for _, item := range toWrite {
			if err := tsndnsWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		rep := maps.report
		rep.OutDir = outDir
		rep.Maps = paths

		doc := tsndnsResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texsanddunes"},
			tsndnsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				outDir, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				rep.MeanLuminance, rep.MeanRoughness, rep.MeanAO, rep.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsndnsParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	for _, valid := range tsndnsStyles {
		if s == valid {
			return s, nil
		}
	}
	return "", fmt.Errorf("unknown style %q (want %s, %s)", raw, strings.Join(tsndnsStyles, ", "), strings.Join(tsndnsDuneNames, ", "))
}

func tsndnsParseHexColor(raw string) (tsndnsRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tsndnsRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tsndnsRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tsndnsRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tsndnsWritePNG(path string, img *image.NRGBA) error {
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

type tsndnsStyleParams struct {
	crestColor      tsndnsRGB
	midColor        tsndnsRGB
	troughColor     tsndnsRGB
	accentColor     tsndnsRGB // dark basalt streak / shell dark / mineral band
	speckColor      tsndnsRGB // bright quartz / pale shell / dusty highlight
	rippleSkew      float64   // asymmetry of windward vs leeward slope (0.5 = symmetric, >0.5 = sharp leeward)
	crestSharpness  float64   // power shaping on ripple crest
	warpStrength    float64   // lateral undulation of ripple lines
	secondaryWeight float64   // secondary harmonic ripple strength
	swellWeight     float64   // broad periodic dune undulation
	baseRoughCrest  float64
	baseRoughTrough float64
	normalStrength  float64
	aoStrength      float64
}

func tsndnsStyleConfig(style string) tsndnsStyleParams {
	switch style {
	case "shore":
		return tsndnsStyleParams{
			crestColor:      tsndnsRGB{0.73, 0.66, 0.55}, // drier damp beach crest
			midColor:        tsndnsRGB{0.55, 0.48, 0.38}, // moist mid slope
			troughColor:     tsndnsRGB{0.34, 0.29, 0.23}, // darkened wet tidal trough
			accentColor:     tsndnsRGB{0.20, 0.19, 0.18}, // dark shell & magnetite fragments
			speckColor:      tsndnsRGB{0.88, 0.84, 0.76}, // crushed pale shell flecks
			rippleSkew:      0.58,
			crestSharpness:  0.85, // broader wave-washed flattened crests
			warpStrength:    0.26,
			secondaryWeight: 0.14,
			swellWeight:     0.20,
			baseRoughCrest:  0.60,
			baseRoughTrough: 0.16, // glossy wet-sand low-roughness troughs
			normalStrength:  2.4,
			aoStrength:      0.28,
		}
	case "mars":
		return tsndnsStyleParams{
			crestColor:      tsndnsRGB{0.73, 0.36, 0.21}, // rusty iron-oxide dust crest
			midColor:        tsndnsRGB{0.58, 0.27, 0.16}, // ochre-red regolith slope
			troughColor:     tsndnsRGB{0.37, 0.18, 0.12}, // shadowed iron-oxide trough
			accentColor:     tsndnsRGB{0.23, 0.17, 0.15}, // dark basaltic dust & gravel
			speckColor:      tsndnsRGB{0.82, 0.48, 0.30}, // bright ochre dust highlights
			rippleSkew:      0.66,
			crestSharpness:  1.25,
			warpStrength:    0.34,
			secondaryWeight: 0.18,
			swellWeight:     0.22,
			baseRoughCrest:  0.94, // high dry dusty matte roughness
			baseRoughTrough: 0.85,
			normalStrength:  3.5,
			aoStrength:      0.42,
		}
	default: // "sahara"
		return tsndnsStyleParams{
			crestColor:      tsndnsRGB{0.87, 0.72, 0.47}, // sunlit golden quartz crest
			midColor:        tsndnsRGB{0.75, 0.56, 0.31}, // warm amber mid slope
			troughColor:     tsndnsRGB{0.56, 0.38, 0.19}, // warm terracotta-ochre trough
			accentColor:     tsndnsRGB{0.44, 0.29, 0.15}, // heavier wind-sorted mineral grains
			speckColor:      tsndnsRGB{0.97, 0.90, 0.72}, // sparkling quartz micro-grain glint
			rippleSkew:      0.72,                        // sharp leeward slip face
			crestSharpness:  1.45,
			warpStrength:    0.30,
			secondaryWeight: 0.16,
			swellWeight:     0.18,
			baseRoughCrest:  0.71,
			baseRoughTrough: 0.80,
			normalStrength:  3.2,
			aoStrength:      0.34,
		}
	}
}

func tsndnsSynthesize(opts tsndnsOptions) tsndnsMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	cfg := tsndnsStyleConfig(opts.Style)
	if opts.HasTint {
		cfg = tsndnsApplyTint(cfg, opts.TintRGB)
	}

	heights := make([]float64, total)
	roughnessVals := make([]float64, total)
	albedoRGB := make([]tsndnsRGB, total)
	extraAO := make([]float64, total)

	seed := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95
	rep := float64(opts.Repeat)
	wear := opts.Wear

	// Periodic grid frequencies scaled proportionally with repeat so patterns stay coherent and strictly seamless.
	grainGrid := tsndnsClampInt(opts.Repeat*14, 16, 128)
	pebbleGrid := tsndnsClampInt(opts.Repeat*6, 8, 64)
	shellGrid := tsndnsClampInt(opts.Repeat*10, 12, 96)

	var minH, maxH float64
	minH = math.MaxFloat64
	maxH = -math.MaxFloat64

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Broad dune undulation (strictly periodic).
			swell := tsndnsPeriodicFBM(u, v, 2, 2, 3, 2, 0.5, seed^0x1111)

			// Anisotropic wind-axis domain warp so ripple lines meander naturally and bifurcate.
			warpCoarse := tsndnsPeriodicFBM(u, v, 2, 2, 3, 2, 0.5, seed^0x2222) - 0.5
			warpFine := tsndnsPeriodicFBM(u, v, 4, 2, 2, 2, 0.5, seed^0x3333) - 0.5
			phaseWarp := cfg.warpStrength*(warpCoarse*1.4+warpFine*0.45) + 0.08*wear*warpFine

			// Primary wind-sculpted asymmetric ripple wave (offset so tile boundary sits on smooth windward slope).
			phaseA := rep*v + 0.35 + phaseWarp
			waveA := tsndnsAsymmetricWave(phaseA, cfg.rippleSkew, cfg.crestSharpness)

			// Secondary phase-shifted branch for natural aeolian ripple Y-junctions.
			branchMask := tsndnsSmoothstep(0.32, 0.68, tsndnsPeriodicFBM(u+0.17, v+0.31, 2, 2, 2, 2, 0.5, seed^0x4444))
			phaseB := rep*v + 0.85 + phaseWarp*0.85 + 0.14*(tsndnsPeriodicNoise(u, v, 3, 2, seed^0x5555)-0.5)
			waveB := tsndnsAsymmetricWave(phaseB, cfg.rippleSkew, cfg.crestSharpness)

			// Blend primary and bifurcated ripple with smooth transition.
			ripple := tsndnsLerp(waveA, waveB, branchMask*0.28)

			// Secondary harmonic micro-ripples riding on windward slopes.
			microPhase := rep*2.0*v + phaseWarp*1.7 + 0.25*(tsndnsPeriodicNoise(u, v, 6, 4, seed^0x6666)-0.5)
			microWave := tsndnsAsymmetricWave(microPhase, cfg.rippleSkew*0.92, 1.0)

			// Fine sand grain surface texture (periodic high-frequency noise).
			fineGrain := tsndnsPeriodicFBM(u, v, grainGrid/2, grainGrid/2, 2, 2, 0.5, seed^0x7777)

			// Wind-scour streaks stretched along wind direction (v) or cross-wind (u).
			scourStreak := tsndnsPeriodicFBM(u, v, 4, 12, 3, 2, 0.55, seed^0x8888)

			// Combine base height.
			h := (1.0-cfg.swellWeight)*ripple + cfg.swellWeight*swell
			h += cfg.secondaryWeight * (microWave - 0.5) * (0.45 + 0.55*ripple)
			h += 0.035 * (fineGrain - 0.5)
			h -= 0.06 * wear * (scourStreak - 0.5)

			// Style-specific micro-features, albedo, roughness, and cavity AO.
			troughMask := tsndnsClamp01(1.0 - tsndnsSmoothstep(0.12, 0.62, ripple))
			crestMask := tsndnsSmoothstep(0.55, 0.96, ripple)

			// Base three-stop dune shading (trough -> mid -> crest).
			var col tsndnsRGB
			if ripple < 0.5 {
				col = tsndnsLerpRGB(cfg.troughColor, cfg.midColor, ripple*2.0)
			} else {
				col = tsndnsLerpRGB(cfg.midColor, cfg.crestColor, (ripple-0.5)*2.0)
			}
			// Broad tonal variation from dune swell.
			col = tsndnsScaleRGB(col, 0.92+0.16*swell)

			rough := tsndnsLerp(cfg.baseRoughTrough, cfg.baseRoughCrest, tsndnsSmoothstep(0.15, 0.85, ripple))
			localAO := 1.0

			switch opts.Style {
			case "sahara":
				// Sparkling quartz micro-grains via periodic cellular hash.
				f1, _, cellID := tsndnsPeriodicCellular(u, v, grainGrid, grainGrid, seed^0x9999)
				grainVar := tsndnsHashFloat(cellID ^ 0xabc1)
				sparkle := 0.0
				if grainVar > 0.935 && f1 < 0.34 {
					sparkle = (grainVar - 0.935) / 0.065 * (1.0 - f1/0.34)
				}
				// Wind-sorted darker mineral bands accumulating in ripple troughs.
				mineralBand := troughMask * tsndnsSmoothstep(0.35, 0.85, scourStreak) * (0.28 + 0.52*wear)
				col = tsndnsLerpRGB(col, cfg.accentColor, mineralBand*0.55)
				// Subtle grain-to-grain color jitter and quartz sparkle highlights.
				col = tsndnsScaleRGB(col, 0.96+0.08*fineGrain)
				col = tsndnsLerpRGB(col, cfg.speckColor, sparkle*0.65)

				// Roughness: matte quartz sand with crisp micro-glint drops on aligned crystal facets.
				rough += 0.05*(fineGrain-0.5) + 0.04*wear*troughMask
				rough = tsndnsLerp(rough, 0.20, sparkle*0.85)
				// Slightly burnished windward crests.
				rough -= 0.04 * crestMask
				localAO = 1.0 - 0.16*troughMask*(0.6+0.4*wear)

			case "shore":
				// Wave-washed swash smoothing on crests and shallow tidal drainage rills.
				drainRill := tsndnsPeriodicFBM(u, v, 8, 3, 3, 2, 0.5, seed^0xa111)
				rillCut := troughMask * tsndnsSmoothstep(0.58, 0.88, drainRill) * (0.15 + 0.35*wear)
				h -= 0.06 * rillCut

				// Wetness mask: troughs retain glossy tidal water; crests drain drier.
				wetNoise := tsndnsPeriodicFBM(u, v, 3, 3, 2, 2, 0.5, seed^0xa222)
				wetness := tsndnsClamp01(troughMask*0.92 + (0.22+0.25*wear)*(1.0-wetNoise)*0.55 - 0.30*crestMask)
				wetness = tsndnsSmoothstep(0.18, 0.82, wetness)

				// Darkened wet sand albedo in water-saturated troughs.
				col = tsndnsLerpRGB(col, cfg.troughColor, wetness*0.62)

				// Fine dark shell fragments and crushed pale shell speckles.
				sf1, _, sID := tsndnsPeriodicCellular(u, v, shellGrid, shellGrid, seed^0xa333)
				sHash := tsndnsHashFloat(sID ^ 0xbeef)
				shellThreshold := 0.72 - 0.22*wear
				if sHash > shellThreshold && sf1 < 0.26 {
					speck := (1.0 - sf1/0.26)
					if tsndnsHashFloat(sID^0x1337) > 0.28 {
						// Dark shell / magnetite fragment.
						col = tsndnsLerpRGB(col, cfg.accentColor, speck*0.82)
						h += 0.014 * speck
					} else {
						// Pale crushed shell fleck.
						col = tsndnsLerpRGB(col, cfg.speckColor, speck*0.72)
						h += 0.018 * speck
					}
					rough = tsndnsLerp(rough, 0.36, speck*0.45)
				}
				col = tsndnsScaleRGB(col, 0.96+0.08*fineGrain)

				// Glossy wet-sand low roughness in troughs, damp matte on crests.
				rough = tsndnsLerp(cfg.baseRoughCrest+0.06*(fineGrain-0.5), cfg.baseRoughTrough, wetness)
				rough -= 0.04 * rillCut
				localAO = 1.0 - 0.12*troughMask - 0.08*rillCut

			case "mars":
				// Wind-blown dark basaltic dust streaks stretched along wind vector.
				basaltStreak := tsndnsPeriodicFBM(u, v, 3, 10, 3, 2, 0.52, seed^0xb111)
				streakMask := tsndnsSmoothstep(0.46-0.18*wear, 0.78-0.10*wear, basaltStreak) * (0.45 + 0.55*troughMask)
				col = tsndnsLerpRGB(col, cfg.accentColor, streakMask*0.68)

				// Fine basaltic gravel pockets settled in ripple troughs.
				pf1, _, pID := tsndnsPeriodicCellular(u, v, pebbleGrid, pebbleGrid, seed^0xb222)
				pHash := tsndnsHashFloat(pID ^ 0x4242)
				pebbleRadius := 0.26 + 0.14*tsndnsHashFloat(pID^0x7171)
				gravelChance := 0.58 - 0.30*wear
				pebbleMask := 0.0
				if pHash > gravelChance && pf1 < pebbleRadius && troughMask > 0.12 {
					pebbleMask = tsndnsSmoothstep(pebbleRadius, pebbleRadius*0.25, pf1) * tsndnsSmoothstep(0.12, 0.45, troughMask)
					h += 0.095 * pebbleMask
					pebbleTone := 0.75 + 0.45*tsndnsHashFloat(pID^0x9191)
					col = tsndnsLerpRGB(col, tsndnsScaleRGB(cfg.accentColor, pebbleTone), pebbleMask*0.85)
					// Basalt gravel is slightly less powdery than loose iron-oxide dust.
					rough = tsndnsLerp(rough, 0.78, pebbleMask*0.65)
					localAO -= 0.24 * pebbleMask * (1.0 - pebbleMask) * 3.0
				}

				// Dusty oxidized highlights on wind-swept crests.
				col = tsndnsLerpRGB(col, cfg.speckColor, crestMask*0.18*(0.5+0.5*fineGrain))
				col = tsndnsScaleRGB(col, 0.94+0.12*fineGrain)

				// High matte powdery roughness across regolith.
				rough += 0.04*(fineGrain-0.5) + 0.03*crestMask
				localAO = tsndnsClamp01(localAO - 0.20*troughMask*(0.65+0.35*wear))
			}

			heights[idx] = h
			if h < minH {
				minH = h
			}
			if h > maxH {
				maxH = h
			}
			roughnessVals[idx] = tsndnsClamp01(rough)
			albedoRGB[idx] = tsndnsClampRGB(col)
			extraAO[idx] = tsndnsClamp01(localAO)
		}
	}

	// Normalize heights to [0, 1] while preserving contrast.
	hRange := maxH - minH
	if hRange < 1e-6 {
		hRange = 1.0
	}
	for i := range heights {
		heights[i] = tsndnsClamp01((heights[i] - minH) / hRange)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	// Scale normal strength relative to resolution so slopes look consistent across sizes.
	// Each axis spans one tile, so the slope along it scales with that side.
	normScaleX := min(max(cfg.normalStrength*(float64(w)/128.0), 1.2), 10.0)
	normScaleY := min(max(cfg.normalStrength*(float64(h)/128.0), 1.2), 10.0)

	// AO sample radius scaled with resolution (at least 1 pixel); the ring is isotropic in pixels, so it follows the shorter side.
	aoR1 := tsndnsClampInt(min(w, h)/48, 1, 12)
	aoR2 := tsndnsClampInt(min(w, h)/18, 2, 28)

	var sumLuma, sumLumaSq, sumHeight, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Albedo.
			c := albedoRGB[idx]
			luma := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLuma += luma
			sumLumaSq += luma * luma
			tsndnsSetNRGBA(albedoImg, x, y, tsndnsByte(c.r), tsndnsByte(c.g), tsndnsByte(c.b))

			// Height.
			hVal := heights[idx]
			sumHeight += hVal
			hb := tsndnsByte(hVal)
			tsndnsSetNRGBA(heightImg, x, y, hb, hb, hb)

			// Roughness.
			rVal := roughnessVals[idx]
			sumRough += rVal
			rb := tsndnsByte(rVal)
			tsndnsSetNRGBA(roughImg, x, y, rb, rb, rb)

			// Periodic 3x3 Sobel normal map.
			tl := heights[ym*w+xm]
			tc := heights[ym*w+x]
			tr := heights[ym*w+xp]
			ml := heights[y*w+xm]
			mr := heights[y*w+xp]
			bl := heights[yp*w+xm]
			bc := heights[yp*w+x]
			br := heights[yp*w+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normScaleX
			ny := -dy * normScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen
			tsndnsSetNRGBA(normalImg, x, y,
				tsndnsByte(0.5+0.5*nx),
				tsndnsByte(0.5+0.5*ny),
				tsndnsByte(0.5+0.5*nz),
			)

			// Periodic multi-radius horizon AO combined with trough concavity.
			avgNeigh := tsndnsSampleRingAvg(heights, w, h, x, y, aoR1)*0.6 +
				tsndnsSampleRingAvg(heights, w, h, x, y, aoR2)*0.4
			concavity := math.Max(0.0, avgNeigh-hVal)
			aoVal := tsndnsClamp01(extraAO[idx] - concavity*cfg.aoStrength*2.2)
			if aoVal < 0.25 {
				aoVal = 0.25
			}
			sumAO += aoVal
			ab := tsndnsByte(aoVal)
			tsndnsSetNRGBA(aoImg, x, y, ab, ab, ab)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := sumLumaSq*invN - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := tsndnsReport{
		Style:            opts.Style,
		Resolution:       [2]int{opts.Width, opts.Height},
		Repeat:           opts.Repeat,
		Tint:             opts.TintHex,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tsndnsRound4(meanLuma),
		ContrastStdDev:   tsndnsRound4(math.Sqrt(variance)),
		MeanHeight:       tsndnsRound4(sumHeight * invN),
		MeanRoughness:    tsndnsRound4(sumRough * invN),
		MeanAO:           tsndnsRound4(sumAO * invN),
		SeamlessEdgeDiff: tsndnsRound4(tsndnsSeamlessEdgeDiff(albedoImg)),
	}

	if w == h {
		report.Size = w
	}

	return tsndnsMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    report,
	}
}

func tsndnsApplyTint(cfg tsndnsStyleParams, tint tsndnsRGB) tsndnsStyleParams {
	// Shift crest/mid/trough toward tint while keeping their relative shading ratios.
	midLuma := 0.2126*cfg.midColor.r + 0.7152*cfg.midColor.g + 0.0722*cfg.midColor.b
	if midLuma < 0.05 {
		midLuma = 0.05
	}
	crestRatio := (0.2126*cfg.crestColor.r + 0.7152*cfg.crestColor.g + 0.0722*cfg.crestColor.b) / midLuma
	troughRatio := (0.2126*cfg.troughColor.r + 0.7152*cfg.troughColor.g + 0.0722*cfg.troughColor.b) / midLuma

	targetCrest := tsndnsClampRGB(tsndnsScaleRGB(tint, crestRatio))
	targetMid := tsndnsClampRGB(tint)
	targetTrough := tsndnsClampRGB(tsndnsScaleRGB(tint, troughRatio))

	cfg.crestColor = tsndnsLerpRGB(cfg.crestColor, targetCrest, 0.80)
	cfg.midColor = tsndnsLerpRGB(cfg.midColor, targetMid, 0.82)
	cfg.troughColor = tsndnsLerpRGB(cfg.troughColor, targetTrough, 0.75)
	return cfg
}

// tsndnsAsymmetricWave evaluates a 1-periodic wind-sculpted ripple wave in [0, 1].
// skew in (0.5, 0.85) yields a gentle windward stoss slope and a steeper leeward slip face.
func tsndnsAsymmetricWave(phase, skew, sharpness float64) float64 {
	t := phase - math.Floor(phase)
	var w float64
	if t < skew {
		// Gentle convex windward slope rising from trough (0) to crest (1).
		u := t / skew
		w = 0.5 - 0.5*math.Cos(math.Pi*u)
	} else {
		// Steeper slightly concave leeward slip face dropping from crest (1) to trough (0).
		u := (t - skew) / (1.0 - skew)
		w = 0.5 + 0.5*math.Cos(math.Pi*math.Pow(u, 0.88))
	}
	if sharpness != 1.0 {
		// Sharpen or broaden the crest while keeping [0, 1] bounds.
		w = math.Pow(tsndnsClamp01(w), sharpness)
	}
	return w
}

func tsndnsSampleRingAvg(heights []float64, w, h, x, y, r int) float64 {
	xp := (x + r) % w
	xm := (x - r + w) % w
	yp := (y + r) % h
	ym := (y - r + h) % h
	sum := heights[y*w+xp] + heights[y*w+xm] +
		heights[yp*w+x] + heights[ym*w+x] +
		heights[yp*w+xp] + heights[yp*w+xm] +
		heights[ym*w+xp] + heights[ym*w+xm]
	return sum * 0.125
}

func tsndnsSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func tsndnsPeriodicFBM(u, v float64, basePx, basePy, octaves, lacunarity int, gain float64, seed uint64) float64 {
	if basePx < 1 {
		basePx = 1
	}
	if basePy < 1 {
		basePy = 1
	}
	var sum, norm float64
	amp := 1.0
	px, py := basePx, basePy
	for i := 0; i < octaves; i++ {
		sum += amp * tsndnsPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= gain
		px *= lacunarity
		py *= lacunarity
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tsndnsPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	v00 := tsndnsHashFloat(tsndnsHash2D(ix0, iy0, seed))
	v10 := tsndnsHashFloat(tsndnsHash2D(ix1, iy0, seed))
	v01 := tsndnsHashFloat(tsndnsHash2D(ix0, iy1, seed))
	v11 := tsndnsHashFloat(tsndnsHash2D(ix1, iy1, seed))

	a := tsndnsLerp(v00, v10, sx)
	b := tsndnsLerp(v01, v11, sx)
	return tsndnsLerp(a, b, sy)
}

func tsndnsPeriodicCellular(u, v float64, gx, gy int, seed uint64) (f1, f2 float64, cellID uint64) {
	fx := u * float64(gx)
	fy := v * float64(gy)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))
	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		ny := cy + dy
		wy := ((ny % gy) + gy) % gy
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			wx := ((nx % gx) + gx) % gx
			h := tsndnsHash2D(wx, wy, seed)
			px := float64(nx) + 0.12 + 0.76*tsndnsHashFloat(h)
			py := float64(ny) + 0.12 + 0.76*tsndnsHashFloat(h^0x5a5a5a5a5a5a5a5a)
			ddx := px - fx
			ddy := py - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellID = h
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellID
}

func tsndnsHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return h
}

func tsndnsHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsndnsSetNRGBA(img *image.NRGBA, x, y int, r, g, b uint8) {
	off := img.PixOffset(x, y)
	img.Pix[off] = r
	img.Pix[off+1] = g
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tsndnsByte(v float64) uint8 {
	c := tsndnsClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tsndnsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsndnsLerpRGB(a, b tsndnsRGB, t float64) tsndnsRGB {
	return tsndnsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tsndnsScaleRGB(c tsndnsRGB, s float64) tsndnsRGB {
	return tsndnsRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tsndnsClampRGB(c tsndnsRGB) tsndnsRGB {
	return tsndnsRGB{
		r: tsndnsClamp01(c.r),
		g: tsndnsClamp01(c.g),
		b: tsndnsClamp01(c.b),
	}
}

func tsndnsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsndnsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsndnsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsndnsClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsndnsRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
