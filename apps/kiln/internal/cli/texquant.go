package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texquantCommand = &command{
	name:    "texquant",
	args:    "<input-image>",
	summary: "Quantize textures to N colors or retro console palettes with optional dithering",
	define:  tqntDefine,
}

type tqntResult struct {
	result
	media.TexQuantReport
}

func tqntDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		paletteStr    string
		colors        int
		ditherStr     string
		strength      float64
		preserveAlpha bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&paletteStr, "palette", string(media.TexQuantPaletteMedianCut), "quantization `palette` (median-cut, gameboy, pico8, nes, cga, c64 or ps1-5bit)")
	fs.IntVar(&colors, "colors", 16, "target color count `N` for median-cut palette (2..256)")
	fs.StringVar(&ditherStr, "dither", string(media.TexQuantDitherBayer4), "dithering `mode` (none, bayer4, bayer8 or floyd)")
	fs.Float64Var(&strength, "strength", 1.0, "dithering `strength` (0..1)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "preserve input alpha channel in output")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texquant takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texquant needs -o <output-image>")
		}
		palette, err := media.ParseTexQuantPalette(paletteStr)
		if err != nil {
			return usagef("-palette: %v", err)
		}
		if colors < 2 || colors > 256 {
			return usagef("-colors must be between 2 and 256, got %d", colors)
		}
		dither, err := media.ParseTexQuantDither(ditherStr)
		if err != nil {
			return usagef("-dither: %v", err)
		}
		if err := tqntCheckFlagRange("strength", strength, 0, 1); err != nil {
			return err
		}

		opts := media.DefaultTexQuantOptions()
		opts.Palette = palette
		opts.Colors = colors
		opts.Dither = dither
		opts.Strength = strength
		opts.PreserveAlpha = preserveAlpha

		report, err := media.QuantizeTextureFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tqntResult{
			result:         result{Version: jsonVersion, Command: "texquant"},
			TexQuantReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, palette=%s, dither=%s, colors %d->%d)\n",
				report.Output, report.Width, report.Height, report.Palette, report.Dither,
				report.UniqueColorsBefore, report.UniqueColorsAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tqntCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
