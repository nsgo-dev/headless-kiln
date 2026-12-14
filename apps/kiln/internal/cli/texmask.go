package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texmaskCommand = &command{
	name:    "texmask",
	args:    "<input-image>",
	summary: "Generate binary threshold, Sobel edge, morphological erode/dilate or exact Euclidean SDF masks from textures",
	define:  tmskDefine,
}

type tmskResult struct {
	result
	media.TexMaskReport
}

func tmskDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr   string
		sourceStr string
		threshold float64
		softness  float64
		spread    float64
		radius    int
		invert    bool
		out       string
		asJSON    bool
	)

	fs.StringVar(&modeStr, "mode", string(media.TexMaskSDF), "mask `mode` (sdf, threshold, sobel, erode or dilate)")
	fs.StringVar(&sourceStr, "source", "luma", "input channel `source` (luma, alpha, r, g or b)")
	fs.Float64Var(&threshold, "threshold", 0.5, "foreground `threshold` (0..1)")
	fs.Float64Var(&softness, "softness", 0.0, "smoothstep feather `width` for threshold mode (0..0.5)")
	fs.Float64Var(&spread, "spread", 16.0, "SDF max distance spread in `pixels` (1..128)")
	fs.IntVar(&radius, "radius", 2, "morphological disk kernel radius in `pixels` for erode/dilate modes (1..32)")
	fs.BoolVar(&invert, "invert", false, "invert output mask values")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texmask takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texmask needs -o <output-image>")
		}
		mode, err := media.ParseTexMaskMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		source, err := media.ParseTexMaskSource(sourceStr)
		if err != nil {
			return usagef("-source: %v", err)
		}
		if err := tmskCheckFlagRange("threshold", threshold, 0.0, 1.0); err != nil {
			return err
		}
		if err := tmskCheckFlagRange("softness", softness, 0.0, 0.5); err != nil {
			return err
		}
		if err := tmskCheckFlagRange("spread", spread, 1.0, 128.0); err != nil {
			return err
		}
		if radius < 1 || radius > 32 {
			return usagef("-radius must be between 1 and 32, got %d", radius)
		}

		opts := media.DefaultTexMaskOptions()
		opts.Mode = mode
		opts.Source = source
		opts.Threshold = threshold
		opts.Softness = softness
		opts.Spread = spread
		opts.Radius = radius
		opts.Invert = invert

		report, err := media.GenerateTextureMaskFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tmskResult{
			result:        result{Version: jsonVersion, Command: "texmask"},
			TexMaskReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, source=%s, fg=%.1f%%, mean=%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Source,
				report.ForegroundPct, report.MeanValue)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tmskCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
