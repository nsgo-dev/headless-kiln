package texg

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgrayscaleCommand = &clikit.Command{
	Name:    "texgrayscale",
	Summary: "Convert a color texture into a perceptual grayscale, channel-mixed, auto-normalized, or tinted monochrome map",
	Define:  tgryDefine,
}

type tgryResult struct {
	clikit.Result
	mediatexheight2normal.TexGrayscaleReport
}

func tgryDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath        string
		outPath       string
		mode          string
		weightsStr    string
		autoNormalize bool
		invert        bool
		tintHex       string
		preserveAlpha bool
		asJSON        bool
	)

	fs.StringVar(&inPath, "in", "", "input color image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output PNG grayscale map `file` (required)")
	fs.StringVar(&mode, "mode", mediatexheight2normal.TexGrayscaleModeLuma709, "conversion `mode` (luma709, luma601, average, lightness, max, min or weights)")
	fs.StringVar(&weightsStr, "weights", "0.2126,0.7152,0.0722", "comma-separated `r,g,b` channel-mixer weights for weights mode")
	fs.BoolVar(&autoNormalize, "auto-normalize", false, "linearly stretch grayscale range [min, max] to [0, 1]")
	fs.BoolVar(&invert, "invert", false, "invert output grayscale values (1 - v)")
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color multiplied onto grayscale values")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "preserve input alpha channel instead of forcing opaque alpha")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texgrayscale takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texgrayscale requires -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texgrayscale requires -out for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexheight2normal.TexGrayscaleModeLuma709,
			mediatexheight2normal.TexGrayscaleModeLuma601,
			mediatexheight2normal.TexGrayscaleModeAverage,
			mediatexheight2normal.TexGrayscaleModeLightness,
			mediatexheight2normal.TexGrayscaleModeMax,
			mediatexheight2normal.TexGrayscaleModeMin,
			mediatexheight2normal.TexGrayscaleModeWeights:
		default:
			return clikit.Usagef("-mode must be luma709, luma601, average, lightness, max, min or weights, got %q", mode)
		}

		weights, err := tgryParseWeights(weightsStr)
		if err != nil {
			return err
		}

		opts := mediatexheight2normal.DefaultTexGrayscaleOptions()
		opts.Mode = modeNorm
		opts.Weights = weights
		opts.AutoNormalize = autoNormalize
		opts.Invert = invert
		opts.Tint = tintHex
		opts.PreserveAlpha = preserveAlpha

		report, err := mediatexheight2normal.TexGrayscaleFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tgryResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texgrayscale"},
			TexGrayscaleReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, range=%.4f..%.4f -> %.4f..%.4f, mean=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode,
				report.MinBefore, report.MaxBefore, report.MinAfter, report.MaxAfter, report.MeanAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgryParseWeights(raw string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 3 {
		return [3]float64{}, clikit.Usagef("-weights must be three comma-separated numbers r,g,b, got %q", raw)
	}
	var out [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, clikit.Usagef("-weights entry %d must be a finite number, got %q", i, part)
		}
		out[i] = v
	}
	return out, nil
}
