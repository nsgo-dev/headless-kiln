package texq

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexquantizeCommand = &clikit.Command{
	Name:    "texquantize",
	Args:    "<input-image>",
	Summary: "Quantize textures to N colors, retro console or custom palettes or per-channel levels, with ordered or error-diffusion dithering and optional pixelation",
	Define:  clikit.OneInput(tqntDefine),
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
		levels        int
		serpentine    bool
		pixelSize     int
		alphaThresh   int
		binaryAlpha   bool
		alphaDither   bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&paletteStr, "palette", string(mediatexsandstone.TexQuantPaletteMedianCut), "quantization `palette`: median-cut, gameboy, pico8, nes, cga, c64, ps1-5bit, sweetie16, sepia, 1bit, grayscale (-colors evenly spaced grays), levels (-levels steps per channel) or a comma-separated #RRGGBB list")
	fs.IntVar(&colors, "colors", 16, "target color count `N` for the median-cut and grayscale palettes (2..256)")
	fs.StringVar(&ditherStr, "dither", string(mediatexsandstone.TexQuantDitherBayer4), "dithering `mode`: none, bayer2, bayer4 or bayer8 (ordered), or floyd, atkinson, stucki or sierra-lite (error diffusion)")
	fs.Float64Var(&strength, "strength", 1.0, "dithering `strength` (0..1)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "preserve input alpha channel in output")
	fs.IntVar(&levels, "levels", 6, "quantization `steps` per channel for -palette levels (2..64)")
	fs.BoolVar(&serpentine, "serpentine", false, "alternate the scan direction on odd rows for the error-diffusion dithers")
	fs.IntVar(&pixelSize, "pixel-size", 1, "average blocks of `N`xN pixels into one macro-pixel before quantizing (1 keeps every pixel)")
	fs.IntVar(&alphaThresh, "alpha-threshold", 1, "lowest alpha `value` counted in the median-cut palette and kept opaque by -binary-alpha (0..255)")
	fs.BoolVar(&binaryAlpha, "binary-alpha", false, "snap alpha to 255 at or above -alpha-threshold and to 0 below it")
	fs.BoolVar(&alphaDither, "alpha-dither", false, "dither alpha to 0 or 255 with -dither, cutting at 128")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texquantize takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texquantize needs -o <output-image>")
		}
		var customColors string
		if strings.ContainsAny(paletteStr, "#,") {
			customColors = paletteStr
			paletteStr = string(mediatexsandstone.TexQuantPaletteCustom)
		}
		palette, err := mediatexsandstone.ParseTexQuantPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if palette == mediatexsandstone.TexQuantPaletteCustom && customColors == "" {
			return clikit.Usagef("-palette takes the custom colors themselves as a comma-separated #RRGGBB list, not the word custom")
		}
		if customColors != "" {
			if err := mediatexsandstone.CheckTexQuantColors(customColors); err != nil {
				return clikit.Usagef("-palette: %v", err)
			}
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
		if levels < 2 || levels > 64 {
			return clikit.Usagef("-levels must be between 2 and 64, got %d", levels)
		}
		if pixelSize < 1 {
			return clikit.Usagef("-pixel-size must be at least 1, got %d", pixelSize)
		}
		if alphaThresh < 0 || alphaThresh > 255 {
			return clikit.Usagef("-alpha-threshold must be between 0 and 255, got %d", alphaThresh)
		}
		if binaryAlpha && alphaDither {
			return clikit.Usagef("-binary-alpha and -alpha-dither cannot be combined")
		}
		if !preserveAlpha && (binaryAlpha || alphaDither) {
			return clikit.Usagef("-binary-alpha and -alpha-dither need -preserve-alpha")
		}

		opts := mediatexsandstone.DefaultTexQuantOptions()
		opts.Palette = palette
		opts.Colors = colors
		opts.Dither = dither
		opts.Strength = strength
		opts.PreserveAlpha = preserveAlpha
		opts.CustomColors = customColors
		opts.Levels = levels
		opts.Serpentine = serpentine
		opts.PixelSize = pixelSize
		opts.AlphaThreshold = alphaThresh
		opts.BinaryAlpha = binaryAlpha
		opts.AlphaDither = alphaDither

		report, err := mediatexsandstone.QuantizeTextureFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tqntResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texquantize"},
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
