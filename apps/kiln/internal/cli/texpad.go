package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texpadCommand = &command{
	name:    "texpad",
	summary: "Dilate UV island border colors into empty texture gutters with iterative dilation or Voronoi bleed",
	define:  tpadDefine,
}

type tpadResult struct {
	result
	media.TexPadReport
}

func tpadDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath         string
		outPath        string
		pixels         int
		modeStr        string
		alphaThreshold int
		preserveAlpha  bool
		wrap           bool
		asJSON         bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.IntVar(&pixels, "pixels", 16, "dilation margin in `pixels` (>=0; 0 fills the entire empty gutter)")
	fs.StringVar(&modeStr, "mode", media.TexPadModeDilate, "padding `mode`: dilate (iterative 8-neighbor RGB average) or voronoi (nearest valid pixel)")
	fs.IntVar(&alphaThreshold, "alpha-threshold", 0, "alpha `threshold` in [0..254]: pixels with alpha > threshold are UV island foreground")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", false, "keep original gutter alpha while writing bled RGB (false sets padded pixels to A=255)")
	fs.BoolVar(&wrap, "wrap", false, "wrap padding toroidally across opposite image borders")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texpad takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texpad requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texpad requires -out <output.png>")
		}
		if pixels < 0 {
			return usagef("-pixels must be >= 0, got %d", pixels)
		}
		mode, err := media.ParseTexPadMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if alphaThreshold < 0 || alphaThreshold > 254 {
			return usagef("-alpha-threshold must be between 0 and 254, got %d", alphaThreshold)
		}

		opts := media.DefaultTexPadOptions()
		opts.Mode = mode
		opts.Pixels = pixels
		opts.AlphaThreshold = alphaThreshold
		opts.PreserveAlpha = preserveAlpha
		opts.Wrap = wrap

		report, err := media.TexPadFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tpadResult{
			result:       result{Version: jsonVersion, Command: "texpad"},
			TexPadReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, pixels=%d, valid=%d, padded=%d, remaining=%d, preserveAlpha=%t)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Pixels,
				report.InitialValidPixels, report.PaddedPixels, report.RemainingEmptyPixels, report.PreserveAlpha)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
