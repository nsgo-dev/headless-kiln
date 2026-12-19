package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexgradientmapCommand = &clikit.Command{
	Name:    "texgradientmap",
	Summary: "Remap a grayscale, luminance, or channel texture through a multi-stop color ramp or game-art preset",
	Define:  tgrmpDefine,
}

type tgrmpResult struct {
	clikit.Result
	mediatrimsheet.TexGradientMapReport
}

func tgrmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath      string
		outPath     string
		preset      string
		stops       string
		interp      string
		source      string
		mix         float64
		invert      bool
		linearLight bool
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input grayscale or color image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&preset, "preset", mediatrimsheet.TexGradientMapPresetCustom, "built-in ramp `preset` (custom, fire, ice, thermal, terrain, gold, toxic or sunset)")
	fs.StringVar(&stops, "stops", "", "custom ramp `stops` as pos:#RRGGBB,... or evenly spaced #RRGGBB,... (at least 2)")
	fs.StringVar(&interp, "interp", mediatrimsheet.TexGradientMapInterpLinear, "stop `interpolation` mode (linear, smooth or constant)")
	fs.StringVar(&source, "source", mediatrimsheet.TexGradientMapSourceLuma, "input scalar `channel` (luma, r, g, b or a)")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` in [0, 1] between original RGB (0) and remapped ramp (1)")
	fs.BoolVar(&invert, "invert", false, "reverse ramp lookup direction (t = 1 - t)")
	fs.BoolVar(&linearLight, "linear", false, "interpolate stops and mix in linear RGB instead of sRGB")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texgradientmap takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texgradientmap requires -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texgradientmap requires -out for the output file")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case mediatrimsheet.TexGradientMapPresetCustom,
			mediatrimsheet.TexGradientMapPresetFire,
			mediatrimsheet.TexGradientMapPresetIce,
			mediatrimsheet.TexGradientMapPresetThermal,
			mediatrimsheet.TexGradientMapPresetTerrain,
			mediatrimsheet.TexGradientMapPresetGold,
			mediatrimsheet.TexGradientMapPresetToxic,
			mediatrimsheet.TexGradientMapPresetSunset:
		default:
			return clikit.Usagef("-preset must be custom, fire, ice, thermal, terrain, gold, toxic or sunset, got %q", preset)
		}
		if presetNorm == mediatrimsheet.TexGradientMapPresetCustom && strings.TrimSpace(stops) == "" {
			return clikit.Usagef("texgradientmap requires -stops when -preset is custom (or choose a named -preset)")
		}

		interpNorm := strings.ToLower(strings.TrimSpace(interp))
		switch interpNorm {
		case mediatrimsheet.TexGradientMapInterpLinear, mediatrimsheet.TexGradientMapInterpSmooth, mediatrimsheet.TexGradientMapInterpConstant:
		default:
			return clikit.Usagef("-interp must be linear, smooth or constant, got %q", interp)
		}

		sourceNorm := strings.ToLower(strings.TrimSpace(source))
		switch sourceNorm {
		case mediatrimsheet.TexGradientMapSourceLuma, mediatrimsheet.TexGradientMapSourceR, mediatrimsheet.TexGradientMapSourceG, mediatrimsheet.TexGradientMapSourceB, mediatrimsheet.TexGradientMapSourceA:
		default:
			return clikit.Usagef("-source must be luma, r, g, b or a, got %q", source)
		}

		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
			return clikit.Usagef("-mix must be in [0, 1], got %v", mix)
		}

		opts := mediatrimsheet.DefaultTexGradientMapOptions()
		opts.Preset = presetNorm
		opts.Stops = stops
		opts.Interp = interpNorm
		opts.Source = sourceNorm
		opts.Mix = mix
		opts.Invert = invert
		opts.LinearLight = linearLight

		report, err := mediatrimsheet.TexGradientMapFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tgrmpResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texgradientmap"},
			TexGradientMapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, interp=%s, source=%s, stops=%d, mix=%.2f)\n",
				report.Output, report.Width, report.Height, report.Preset,
				report.Interp, report.Source, report.StopCount, report.Mix)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
