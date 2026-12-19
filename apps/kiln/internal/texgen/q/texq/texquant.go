package texq

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexquantCommand = &clikit.Command{
	Name:    "texquant",
	Args:    "<input-image>",
	Summary: "Quantize textures to N colors or retro console palettes with optional dithering",
	Define:  tqntDefine,
}

type tqntResult struct {
	clikit.Result
	mediatexsandstone.TexQuantReport
}

func tqntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		paletteStr    string
		colors        int
		ditherStr     string
		strength      float64
		preserveAlpha bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&paletteStr, "palette", string(mediatexsandstone.TexQuantPaletteMedianCut), "quantization `palette` (median-cut, gameboy, pico8, nes, cga, c64 or ps1-5bit)")
	fs.IntVar(&colors, "colors", 16, "target color count `N` for median-cut palette (2..256)")
	fs.StringVar(&ditherStr, "dither", string(mediatexsandstone.TexQuantDitherBayer4), "dithering `mode` (none, bayer4, bayer8 or floyd)")
	fs.Float64Var(&strength, "strength", 1.0, "dithering `strength` (0..1)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "preserve input alpha channel in output")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texquant takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texquant needs -o <output-image>")
		}
		palette, err := mediatexsandstone.ParseTexQuantPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if colors < 2 || colors > 256 {
			return clikit.Usagef("-colors must be between 2 and 256, got %d", colors)
		}
		dither, err := mediatexsandstone.ParseTexQuantDither(ditherStr)
		if err != nil {
			return clikit.Usagef("-dither: %v", err)
		}
		if err := tqntCheckFlagRange("strength", strength, 0, 1); err != nil {
			return err
		}

		opts := mediatexsandstone.DefaultTexQuantOptions()
		opts.Palette = palette
		opts.Colors = colors
		opts.Dither = dither
		opts.Strength = strength
		opts.PreserveAlpha = preserveAlpha

		report, err := mediatexsandstone.QuantizeTextureFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tqntResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texquant"},
			TexQuantReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, palette=%s, dither=%s, colors %d->%d)\n",
				report.Output, report.Width, report.Height, report.Palette, report.Dither,
				report.UniqueColorsBefore, report.UniqueColorsAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tqntCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
