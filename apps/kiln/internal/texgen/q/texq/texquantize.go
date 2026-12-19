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
	Summary: "Quantize a sprite or texture to an N-color median-cut, retro preset, or custom palette with optional dithering",
	Define:  tqntzDefine,
}

type tqntzResult struct {
	clikit.Result
	mediatexsandstone.TexQuantizeReport
}

func tqntzDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath         string
		outPath        string
		colors         int
		preset         string
		palette        string
		dither         string
		ditherStrength float64
		alphaThreshold int
		binaryAlpha    bool
		asJSON         bool
	)
	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.IntVar(&colors, "colors", 16, "target palette color `count` for median-cut or grayscale (2..256)")
	fs.StringVar(&preset, "preset", mediatexsandstone.TexQuantizePresetMedianCut, "palette `preset`: median-cut, gameboy, pico8, cga, grayscale, or custom")
	fs.StringVar(&palette, "palette", "", "comma-separated #RRGGBB hex `colors` when -preset custom")
	fs.StringVar(&dither, "dither", mediatexsandstone.TexQuantizeDitherNone, "dithering `mode`: none, bayer4, or floyd")
	fs.Float64Var(&ditherStrength, "dither-strength", 0.5, "dithering `strength` (0..1)")
	fs.IntVar(&alphaThreshold, "alpha-threshold", 128, "minimum alpha `value` included in quantization and binary cutout (0..255)")
	fs.BoolVar(&binaryAlpha, "binary-alpha", false, "snap output alpha to 0 or 255 at -alpha-threshold instead of preserving alpha")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texquantize takes no positional arguments, got %d (use -in and -out)", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texquantize needs -in for the input image")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texquantize needs -out for the output PNG file")
		}
		if colors < 2 || colors > 256 {
			return clikit.Usagef("-colors must be between 2 and 256, got %d", colors)
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case mediatexsandstone.TexQuantizePresetMedianCut,
			mediatexsandstone.TexQuantizePresetGameBoy,
			mediatexsandstone.TexQuantizePresetPico8,
			mediatexsandstone.TexQuantizePresetCGA,
			mediatexsandstone.TexQuantizePresetGrayscale,
			mediatexsandstone.TexQuantizePresetCustom:
		default:
			return clikit.Usagef("-preset must be median-cut, gameboy, pico8, cga, grayscale, or custom, got %q", preset)
		}
		if presetNorm == mediatexsandstone.TexQuantizePresetCustom && strings.TrimSpace(palette) == "" {
			return clikit.Usagef("-preset custom requires -palette with comma-separated #RRGGBB values")
		}

		ditherNorm := strings.ToLower(strings.TrimSpace(dither))
		switch ditherNorm {
		case mediatexsandstone.TexQuantizeDitherNone, mediatexsandstone.TexQuantizeDitherBayer4, mediatexsandstone.TexQuantizeDitherFloyd:
		default:
			return clikit.Usagef("-dither must be none, bayer4, or floyd, got %q", dither)
		}

		if math.IsNaN(ditherStrength) || math.IsInf(ditherStrength, 0) || ditherStrength < 0 || ditherStrength > 1 {
			return clikit.Usagef("-dither-strength must be between 0 and 1, got %v", ditherStrength)
		}
		if alphaThreshold < 0 || alphaThreshold > 255 {
			return clikit.Usagef("-alpha-threshold must be between 0 and 255, got %d", alphaThreshold)
		}

		opts := mediatexsandstone.DefaultTexQuantizeOptions()
		opts.Colors = colors
		opts.Preset = presetNorm
		opts.Palette = palette
		opts.Dither = ditherNorm
		opts.DitherStrength = ditherStrength
		opts.AlphaThreshold = alphaThreshold
		opts.BinaryAlpha = binaryAlpha

		report, err := mediatexsandstone.TexQuantizeFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tqntzResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texquantize"},
			TexQuantizeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, dither=%s, colors=%d->%d, palette=%d, meanRGBError=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Dither,
				report.UniqueColorsBefore, report.UniqueColorsAfter, len(report.Palette), report.MeanRGBError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
