package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texcircuitryCommand = &command{
	name:    "texcircuitry",
	summary: "Synthesize seamless procedural sci-fi PCB, cyberpunk glowing traces, IC chip pads, and alien circuitry PBR textures",
	define:  tcrcyDefine,
}

type tcrcyResult struct {
	result
	media.TexCircuitryReport
}

func tcrcyDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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
	)

	fs.StringVar(&out, "o", "", "output circuitry texture PNG `file` for -mode (required)")
	fs.IntVar(&width, "width", media.DefaultTexCircuitryWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCircuitryDim, media.MaxTexCircuitryDim))
	fs.IntVar(&height, "height", media.DefaultTexCircuitryHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCircuitryDim, media.MaxTexCircuitryDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexCircuitryStyle), "circuitry visual `style` ("+strings.Join(media.ListTexCircuitryStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCircuitryMode), "primary output PBR `mode` ("+strings.Join(media.ListTexCircuitryModes(), ", ")+")")
	fs.IntVar(&grid, "grid", media.DefaultTexCircuitryGrid, fmt.Sprintf("routing grid cell `count` (%d..%d)", media.MinTexCircuitryGrid, media.MaxTexCircuitryGrid))
	fs.Float64Var(&density, "density", media.DefaultTexCircuitryDensity, fmt.Sprintf("trace fill `density` (%g..%g)", media.MinTexCircuitryDensity, media.MaxTexCircuitryDensity))
	fs.IntVar(&chips, "chips", media.DefaultTexCircuitryChips, fmt.Sprintf("number of IC chip `packages` (%d..%d)", media.MinTexCircuitryChips, media.MaxTexCircuitryChips))
	fs.StringVar(&bgColor, "bg-color", "", "optional substrate `#RRGGBB` hex color override")
	fs.StringVar(&traceColor, "trace-color", "", "optional conductive trace `#RRGGBB` hex color override")
	fs.StringVar(&padColor, "pad-color", "", "optional via pad `#RRGGBB` hex color override")
	fs.Int64Var(&seed, "seed", media.DefaultTexCircuitrySeed, "deterministic routing and chip layout `seed`")
	fs.StringVar(&outEmissive, "out-emissive", "", "optional companion emissive mask PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion heightmap PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional companion metallic mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texcircuitry takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texcircuitry requires -o <output.png>")
		}
		if width < media.MinTexCircuitryDim || width > media.MaxTexCircuitryDim {
			return usagef("-width must be between %d and %d, got %d", media.MinTexCircuitryDim, media.MaxTexCircuitryDim, width)
		}
		if height < media.MinTexCircuitryDim || height > media.MaxTexCircuitryDim {
			return usagef("-height must be between %d and %d, got %d", media.MinTexCircuitryDim, media.MaxTexCircuitryDim, height)
		}
		style, err := media.ParseTexCircuitryStyle(styleStr)
		if err != nil {
			return usagef("-style: %v", err)
		}
		mode, err := media.ParseTexCircuitryMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if grid < media.MinTexCircuitryGrid || grid > media.MaxTexCircuitryGrid {
			return usagef("-grid must be between %d and %d, got %d", media.MinTexCircuitryGrid, media.MaxTexCircuitryGrid, grid)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density < media.MinTexCircuitryDensity || density > media.MaxTexCircuitryDensity {
			return usagef("-density must be between %g and %g, got %v", media.MinTexCircuitryDensity, media.MaxTexCircuitryDensity, density)
		}
		if chips < media.MinTexCircuitryChips || chips > media.MaxTexCircuitryChips {
			return usagef("-chips must be between %d and %d, got %d", media.MinTexCircuitryChips, media.MaxTexCircuitryChips, chips)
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

		opts := media.TexCircuitryOptions{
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
		outs := media.TexCircuitryOutputs{
			Primary:  strings.TrimSpace(out),
			Emissive: strings.TrimSpace(outEmissive),
			Height:   strings.TrimSpace(outHeight),
			Metallic: strings.TrimSpace(outMetallic),
		}

		report, err := media.TexCircuitryFiles(outs, opts)
		if err != nil {
			return err
		}

		doc := tcrcyResult{
			result:             result{Version: jsonVersion, Command: "texcircuitry"},
			TexCircuitryReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, style=%s, mode=%s, grid=%d, density=%.2f, chips=%d/%d, segs=%d, vias=%d, seed=%d, meanLuma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Grid, report.Density, report.PlacedChips, report.Chips,
				report.TraceSegments, report.ViaCount, report.Seed, report.MeanLuma)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tcrcyCheckHex(name, raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return usagef("-%s must be #RRGGBB, got %q", name, raw)
		}
	}
	return nil
}
