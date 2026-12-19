package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmaskCommand = &clikit.Command{
	Name:    "texmask",
	Args:    "<input-image>",
	Summary: "Generate binary threshold, Sobel edge, morphological erode/dilate or exact Euclidean SDF masks from textures",
	Define:  tmskDefine,
}

type tmskResult struct {
	clikit.Result
	mediatexnormal2height.TexMaskReport
}

func tmskDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&modeStr, "mode", string(mediatexnormal2height.TexMaskSDF), "mask `mode` (sdf, threshold, sobel, erode or dilate)")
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
			return clikit.Usagef("texmask takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmask needs -o <output-image>")
		}
		mode, err := mediatexnormal2height.ParseTexMaskMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		source, err := mediatexnormal2height.ParseTexMaskSource(sourceStr)
		if err != nil {
			return clikit.Usagef("-source: %v", err)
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
			return clikit.Usagef("-radius must be between 1 and 32, got %d", radius)
		}

		opts := mediatexnormal2height.DefaultTexMaskOptions()
		opts.Mode = mode
		opts.Source = source
		opts.Threshold = threshold
		opts.Softness = softness
		opts.Spread = spread
		opts.Radius = radius
		opts.Invert = invert

		report, err := mediatexnormal2height.GenerateTextureMaskFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tmskResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texmask"},
			TexMaskReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, source=%s, fg=%.1f%%, mean=%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Source,
				report.ForegroundPct, report.MeanValue)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmskCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
