package texci

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcircuitCommand = &clikit.Command{
	Name:    "texcircuit",
	Summary: "Synthesize seamless procedural sci-fi PCB circuit board, 45-degree trace, via pad, and microchip textures",
	Define:  tcrcDefine,
}

type tcrcResult struct {
	clikit.Result
	mediaexr.TexCircuitReport
}

func tcrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		presetStr  string
		grid       int
		density    float64
		traceWidth float64
		chips      int
		glow       float64
		bgColor    string
		traceColor string
		padColor   string
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexCircuitWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCircuitDim, mediaexr.MaxTexCircuitDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCircuitHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCircuitDim, mediaexr.MaxTexCircuitDim))
	fs.StringVar(&presetStr, "preset", string(mediaexr.DefaultTexCircuitPreset), "circuit palette `preset` ("+strings.Join(mediaexr.ListTexCircuitPresets(), ", ")+")")
	fs.IntVar(&grid, "grid", mediaexr.DefaultTexCircuitGrid, fmt.Sprintf("toroidal routing grid `cells` per axis (%d..%d)", mediaexr.MinTexCircuitGrid, mediaexr.MaxTexCircuitGrid))
	fs.Float64Var(&density, "density", mediaexr.DefaultTexCircuitDensity, fmt.Sprintf("trace population `density` (%g..%g)", mediaexr.MinTexCircuitDensity, mediaexr.MaxTexCircuitDensity))
	fs.Float64Var(&traceWidth, "trace-width", mediaexr.DefaultTexCircuitTraceWidth, fmt.Sprintf("trace line width in `pixels` (%g..%g)", mediaexr.MinTexCircuitTraceWidth, mediaexr.MaxTexCircuitTraceWidth))
	fs.IntVar(&chips, "chips", mediaexr.DefaultTexCircuitChips, fmt.Sprintf("number of IC microchip `blocks` with perimeter pins (%d..%d)", mediaexr.MinTexCircuitChips, mediaexr.MaxTexCircuitChips))
	fs.Float64Var(&glow, "glow", mediaexr.DefaultTexCircuitGlow, fmt.Sprintf("outer emissive glow `radius` in pixels around traces and vias (%g..%g)", mediaexr.MinTexCircuitGlow, mediaexr.MaxTexCircuitGlow))
	fs.StringVar(&bgColor, "bg", "", "board solder-mask `#RRGGBB` hex color override")
	fs.StringVar(&traceColor, "trace", "", "copper or neon trace `#RRGGBB` hex color override")
	fs.StringVar(&padColor, "pad", "", "solder via pad `#RRGGBB` hex color override")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height and emissive mask (bright features on black)")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCircuitSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output circuit texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex circuit takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex circuit requires -o <output.png>")
		}

		preset, err := mediaexr.ParseTexCircuitPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tcrcCheckIntRange("width", width, mediaexr.MinTexCircuitDim, mediaexr.MaxTexCircuitDim); err != nil {
			return err
		}
		if err := tcrcCheckIntRange("height", height, mediaexr.MinTexCircuitDim, mediaexr.MaxTexCircuitDim); err != nil {
			return err
		}
		if err := tcrcCheckIntRange("grid", grid, mediaexr.MinTexCircuitGrid, mediaexr.MaxTexCircuitGrid); err != nil {
			return err
		}
		if err := tcrcCheckFloatRange("density", density, mediaexr.MinTexCircuitDensity, mediaexr.MaxTexCircuitDensity); err != nil {
			return err
		}
		if err := tcrcCheckFloatRange("trace-width", traceWidth, mediaexr.MinTexCircuitTraceWidth, mediaexr.MaxTexCircuitTraceWidth); err != nil {
			return err
		}
		if err := tcrcCheckIntRange("chips", chips, mediaexr.MinTexCircuitChips, mediaexr.MaxTexCircuitChips); err != nil {
			return err
		}
		if err := tcrcCheckFloatRange("glow", glow, mediaexr.MinTexCircuitGlow, mediaexr.MaxTexCircuitGlow); err != nil {
			return err
		}

		opts := mediaexr.TexCircuitOptions{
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
		}

		report, err := mediaexr.GenerateTexCircuitFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcrcResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcircuit"},
			TexCircuitReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, grid=%d, traces=%d, vias=%d, chips=%d, coverage=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Grid,
				report.TracesRouted, report.ViasPlaced, report.ChipsPlaced, report.TraceCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
