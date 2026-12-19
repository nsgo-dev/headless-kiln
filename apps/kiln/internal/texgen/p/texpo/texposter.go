package texpo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexposterCommand = &clikit.Command{
	Name:    "texposter",
	Args:    "<input-image>",
	Summary: "Quantize, palette-map, pixelate, and ordered-dither a texture into a retro or pixel-art style",
	Define:  tpstDefine,
}

type tpstResult struct {
	clikit.Result
	mediatexsandstone.TexPosterReport
}

func tpstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		palette        string
		colors         string
		levels         int
		dither         string
		ditherStrength float64
		pixelSize      int
		alphaCut       float64
		out            string
		asJSON         bool
	)
	fs.StringVar(&palette, "palette", mediatexsandstone.TexPosterPaletteLevels, "palette `mode`: levels (uniform channel steps), gameboy, pico8, sweetie16, cga, sepia, or custom")
	fs.StringVar(&colors, "colors", "", "comma-separated #RRGGBB hex `colors` for -palette custom")
	fs.IntVar(&levels, "levels", 6, "per-channel quantization `steps` for -palette levels (2..64)")
	fs.StringVar(&dither, "dither", mediatexsandstone.TexPosterDitherBayer4, "ordered dithering `matrix`: none, bayer2, bayer4, or bayer8")
	fs.Float64Var(&ditherStrength, "dither-strength", 0.35, "ordered dithering `strength` (0..1)")
	fs.IntVar(&pixelSize, "pixel-size", 1, "macro-pixel block `size` in pixels before palette mapping (>=1)")
	fs.Float64Var(&alphaCut, "alpha-cut", 0.0, "alpha cutout `threshold` (0 preserves alpha; >0 snaps alpha to 0/255)")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texposter takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texposter needs -o for the output file")
		}

		palNorm := strings.ToLower(strings.TrimSpace(palette))
		switch palNorm {
		case mediatexsandstone.TexPosterPaletteLevels,
			mediatexsandstone.TexPosterPaletteGameBoy,
			mediatexsandstone.TexPosterPalettePico8,
			mediatexsandstone.TexPosterPaletteSweetie16,
			mediatexsandstone.TexPosterPaletteCGA,
			mediatexsandstone.TexPosterPaletteSepia,
			mediatexsandstone.TexPosterPaletteCustom:
		default:
			return clikit.Usagef("-palette must be levels, gameboy, pico8, sweetie16, cga, sepia, or custom, got %q", palette)
		}
		if palNorm == mediatexsandstone.TexPosterPaletteCustom && strings.TrimSpace(colors) == "" {
			return clikit.Usagef("-palette custom requires -colors with comma-separated #RRGGBB values")
		}

		if levels < 2 || levels > 64 {
			return clikit.Usagef("-levels must be between 2 and 64, got %d", levels)
		}

		ditherNorm := strings.ToLower(strings.TrimSpace(dither))
		switch ditherNorm {
		case mediatexsandstone.TexPosterDitherNone, mediatexsandstone.TexPosterDitherBayer2, mediatexsandstone.TexPosterDitherBayer4, mediatexsandstone.TexPosterDitherBayer8:
		default:
			return clikit.Usagef("-dither must be none, bayer2, bayer4, or bayer8, got %q", dither)
		}

		if math.IsNaN(ditherStrength) || math.IsInf(ditherStrength, 0) || ditherStrength < 0 || ditherStrength > 1 {
			return clikit.Usagef("-dither-strength must be between 0 and 1, got %v", ditherStrength)
		}
		if pixelSize < 1 {
			return clikit.Usagef("-pixel-size must be >= 1, got %d", pixelSize)
		}
		if math.IsNaN(alphaCut) || math.IsInf(alphaCut, 0) || alphaCut < 0 || alphaCut > 1 {
			return clikit.Usagef("-alpha-cut must be between 0 and 1, got %v", alphaCut)
		}

		opts := mediatexsandstone.DefaultTexPosterOptions()
		opts.Palette = palNorm
		opts.Colors = colors
		opts.Levels = levels
		opts.Dither = ditherNorm
		opts.DitherStrength = ditherStrength
		opts.PixelSize = pixelSize
		opts.AlphaCut = alphaCut

		report, err := mediatexsandstone.PosterTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tpstResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texposter"},
			TexPosterReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, palette=%s, dither=%s, levels=%d, pixelSize=%d, paletteSize=%d, uniqueColors=%d, meanRGBError=%.4f)\n",
				report.Output, report.Width, report.Height, report.Palette, report.Dither,
				report.Levels, report.PixelSize, report.PaletteSize, report.UniqueColorsOut, report.MeanRGBError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
