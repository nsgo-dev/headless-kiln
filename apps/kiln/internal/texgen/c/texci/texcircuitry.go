package texci

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcircuitryCommand = &clikit.Command{
	Name:    "texcircuitry",
	Summary: "Synthesize seamless procedural circuit boards: a sci-fi PCB, cyberpunk glowing traces, gold, blueprint or alien circuitry or a 45-degree palette board as one PNG, or a gold-trace emerald PCB, server board, neon wafer, motherboard, cyber board or vintage board as five PBR maps",
	Define:  tcrcyDefine,
	Out:     clikit.OutByStyle,
}

type tcrcyResult struct {
	clikit.Result
	*mediaexr.TexCircuitryReport
	// Circuit is the report of a -board circuit board, which takes the place of the circuitry's.
	Circuit *mediaexr.TexCircuitReport `json:"circuit,omitempty"`
}

func tcrcyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		outEmissive string
		outHeight   string
		outMetallic string
		width       int
		height      int
		styleStr    string
		modeStr     string
		grid        int
		density     float64
		chips       int
		bgColor     string
		traceColor  string
		padColor    string
		seed        int64
		asJSON      bool
		presetStr   string
		traceWidth  float64
		glow        float64
	)

	fs.StringVar(&out, "o", "", "output circuitry texture PNG `file`; with -style "+strings.Join(clikit.VariantValues(nil, tcrglVariant), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.IntVar(&width, "width", mediaexr.DefaultTexCircuitryWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCircuitryDim, mediaexr.MaxTexCircuitryDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCircuitryHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCircuitryDim, mediaexr.MaxTexCircuitryDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCircuitryDim, mediaexr.MaxTexCircuitryDim)
	fs.StringVar(&styleStr, "style", string(mediaexr.DefaultTexCircuitryStyle), "circuitry visual `style` ("+strings.Join(mediaexr.ListTexCircuitryStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexCircuitryMode), "primary output PBR `mode` ("+strings.Join(mediaexr.ListTexCircuitryModes(), ", ")+")")
	fs.IntVar(&grid, "grid", mediaexr.DefaultTexCircuitryGrid, fmt.Sprintf("routing grid cell `count` (%d..%d)", mediaexr.MinTexCircuitryGrid, mediaexr.MaxTexCircuitryGrid))
	fs.Float64Var(&density, "density", mediaexr.DefaultTexCircuitryDensity, fmt.Sprintf("trace fill `density` (%g..%g)", mediaexr.MinTexCircuitryDensity, mediaexr.MaxTexCircuitryDensity))
	fs.IntVar(&chips, "chips", mediaexr.DefaultTexCircuitryChips, fmt.Sprintf("number of IC chip `packages` (%d..%d)", mediaexr.MinTexCircuitryChips, mediaexr.MaxTexCircuitryChips))
	fs.StringVar(&bgColor, "bg-color", "", "optional substrate `#RRGGBB` hex color override")
	fs.StringVar(&traceColor, "trace-color", "", "optional conductive trace `#RRGGBB` hex color override")
	fs.StringVar(&padColor, "pad-color", "", "optional via pad `#RRGGBB` hex color override")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCircuitrySeed, "deterministic routing and chip layout `seed`")
	fs.StringVar(&outEmissive, "out-emissive", "", "optional companion emissive mask PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion heightmap PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional companion metallic mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&presetStr, "board", "", "draw a 45-degree circuit board with microchips in this `palette` ("+strings.Join(mediaexr.ListTexCircuitPresets(), ", ")+") instead of a -style: -width and -height are 16..4096, -grid 8..128, -density 0.1..1, -chips 0..32, -seed defaults to 1, -mode is albedo or height (grayscale height and emissive mask), and -trace-width and -glow apply")
	fs.Float64Var(&traceWidth, "trace-width", mediaexr.DefaultTexCircuitTraceWidth, fmt.Sprintf("with -board, trace line width in `pixels` (%g..%g)", mediaexr.MinTexCircuitTraceWidth, mediaexr.MaxTexCircuitTraceWidth))
	fs.Float64Var(&glow, "glow", mediaexr.DefaultTexCircuitGlow, fmt.Sprintf("with -board, outer emissive glow `radius` in pixels around traces and vias (%g..%g)", mediaexr.MinTexCircuitGlow, mediaexr.MaxTexCircuitGlow))
	runVariant := clikit.TakeVariants(a, fs, "style", tcrglVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex circuitry takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex circuitry requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if presetStr != "" {
			if !set["seed"] {
				seed = mediaexr.DefaultTexCircuitSeed
			}
			return tcrcyPreset(a, set, out, presetStr, modeStr, width, height, grid, density, traceWidth, chips, glow, bgColor, traceColor, padColor, seed, asJSON)
		}
		for _, name := range []string{"trace-width", "glow"} {
			if set[name] {
				return clikit.Usagef("-%s applies to a -board circuit board", name)
			}
		}
		if width < mediaexr.MinTexCircuitryDim || width > mediaexr.MaxTexCircuitryDim {
			return clikit.Usagef("-width must be between %d and %d, got %d", mediaexr.MinTexCircuitryDim, mediaexr.MaxTexCircuitryDim, width)
		}
		if height < mediaexr.MinTexCircuitryDim || height > mediaexr.MaxTexCircuitryDim {
			return clikit.Usagef("-height must be between %d and %d, got %d", mediaexr.MinTexCircuitryDim, mediaexr.MaxTexCircuitryDim, height)
		}
		style, err := mediaexr.ParseTexCircuitryStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediaexr.ListTexCircuitryStyles(), tcrglVariant), ", "), styleStr)
		}
		mode, err := mediaexr.ParseTexCircuitryMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if grid < mediaexr.MinTexCircuitryGrid || grid > mediaexr.MaxTexCircuitryGrid {
			return clikit.Usagef("-grid must be between %d and %d, got %d", mediaexr.MinTexCircuitryGrid, mediaexr.MaxTexCircuitryGrid, grid)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density < mediaexr.MinTexCircuitryDensity || density > mediaexr.MaxTexCircuitryDensity {
			return clikit.Usagef("-density must be between %g and %g, got %v", mediaexr.MinTexCircuitryDensity, mediaexr.MaxTexCircuitryDensity, density)
		}
		if chips < mediaexr.MinTexCircuitryChips || chips > mediaexr.MaxTexCircuitryChips {
			return clikit.Usagef("-chips must be between %d and %d, got %d", mediaexr.MinTexCircuitryChips, mediaexr.MaxTexCircuitryChips, chips)
		}
		if err := tcrcyCheckHex("bg-color", bgColor); err != nil {
			return err
		}
		if err := tcrcyCheckHex("trace-color", traceColor); err != nil {
			return err
		}
		if err := tcrcyCheckHex("pad-color", padColor); err != nil {
			return err
		}

		opts := mediaexr.TexCircuitryOptions{
			Width:      width,
			Height:     height,
			Style:      style,
			Mode:       mode,
			Grid:       grid,
			Density:    density,
			Chips:      chips,
			BgColor:    strings.TrimSpace(bgColor),
			TraceColor: strings.TrimSpace(traceColor),
			PadColor:   strings.TrimSpace(padColor),
			Seed:       seed,
		}
		outs := mediaexr.TexCircuitryOutputs{
			Primary:  strings.TrimSpace(out),
			Emissive: strings.TrimSpace(outEmissive),
			Height:   strings.TrimSpace(outHeight),
			Metallic: strings.TrimSpace(outMetallic),
		}

		report, err := mediaexr.TexCircuitryFiles(outs, opts)
		if err != nil {
			return err
		}

		doc := tcrcyResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texcircuitry"},
			TexCircuitryReport: &report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, grid=%d, density=%.2f, chips=%d/%d, segs=%d, vias=%d, seed=%d, meanLuma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Grid, report.Density, report.PlacedChips, report.Chips,
				report.TraceSegments, report.ViaCount, report.Seed, report.MeanLuma)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tcrcyPreset draws a -board circuit board through mediaexr.GenerateTexCircuitFile, where -mode height writes its grayscale height and emissive mask.
func tcrcyPreset(a *clikit.IO, set map[string]bool, out, presetStr, modeStr string, width, height, grid int, density, traceWidth float64, chips int, glow float64, bgColor, traceColor, padColor string, seed int64, asJSON bool) error {
	for _, name := range []string{"style", "out-emissive", "out-height", "out-metallic"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to a -board circuit board", name)
		}
	}
	preset, err := mediaexr.ParseTexCircuitPreset(presetStr)
	if err != nil {
		return clikit.Usagef("-board: %v", err)
	}
	heightMap := false
	switch modeStr {
	case string(mediaexr.TexCircuitryModeAlbedo):
	case string(mediaexr.TexCircuitryModeHeight):
		heightMap = true
	default:
		return clikit.Usagef("-mode must be %s or %s with -board, got %q", mediaexr.TexCircuitryModeAlbedo, mediaexr.TexCircuitryModeHeight, modeStr)
	}
	if err := tcrcyCheckIntRange("width", width, mediaexr.MinTexCircuitDim, mediaexr.MaxTexCircuitDim); err != nil {
		return err
	}
	if err := tcrcyCheckIntRange("height", height, mediaexr.MinTexCircuitDim, mediaexr.MaxTexCircuitDim); err != nil {
		return err
	}
	if err := tcrcyCheckIntRange("grid", grid, mediaexr.MinTexCircuitGrid, mediaexr.MaxTexCircuitGrid); err != nil {
		return err
	}
	if err := tcrcyCheckFloatRange("density", density, mediaexr.MinTexCircuitDensity, mediaexr.MaxTexCircuitDensity); err != nil {
		return err
	}
	if err := tcrcyCheckFloatRange("trace-width", traceWidth, mediaexr.MinTexCircuitTraceWidth, mediaexr.MaxTexCircuitTraceWidth); err != nil {
		return err
	}
	if err := tcrcyCheckIntRange("chips", chips, mediaexr.MinTexCircuitChips, mediaexr.MaxTexCircuitChips); err != nil {
		return err
	}
	if err := tcrcyCheckFloatRange("glow", glow, mediaexr.MinTexCircuitGlow, mediaexr.MaxTexCircuitGlow); err != nil {
		return err
	}
	report, err := mediaexr.GenerateTexCircuitFile(out, mediaexr.TexCircuitOptions{
		Width:         width,
		Height:        height,
		Preset:        preset,
		Grid:          grid,
		Density:       density,
		DensitySet:    true,
		TraceWidth:    traceWidth,
		TraceWidthSet: true,
		Chips:         chips,
		ChipsSet:      true,
		Glow:          glow,
		BgColor:       bgColor,
		TraceColor:    traceColor,
		PadColor:      padColor,
		HeightMap:     heightMap,
		Seed:          seed,
		SeedSet:       true,
	})
	if err != nil {
		return err
	}
	doc := tcrcyResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "texcircuitry"}, Circuit: &report}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, grid=%d, traces=%d, vias=%d, chips=%d, coverage=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Preset, report.Grid,
			report.TracesRouted, report.ViasPlaced, report.ChipsPlaced, report.TraceCoverage, report.SeamlessEdgeDiff)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

func tcrcyCheckHex(name, raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
		}
	}
	return nil
}

func tcrcyCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrcyCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
