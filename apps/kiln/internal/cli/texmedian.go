package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texmedianCommand = &command{
	name:    "texmedian",
	summary: "Apply an edge-preserving 2D median/rank filter and Cycles firefly despeckler to a texture",
	define:  tmedDefine,
}

type tmedResult struct {
	result
	media.TexMedianReport
}

func tmedDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath      string
		outPath     string
		radius      int
		percentile  float64
		threshold   float64
		mix         float64
		wrap        bool
		filterAlpha bool
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.IntVar(&radius, "radius", 1, "neighborhood half-size `radius` in pixels (1..16)")
	fs.Float64Var(&percentile, "percentile", 0.5, "rank order `percentile` in [0, 1] (0=erosion, 0.5=median, 1=dilation)")
	fs.Float64Var(&threshold, "threshold", 0.0, "despeckle RGB difference `threshold` in [0, 1] (>0 replaces only outlier fireflies)")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` in [0, 1] between original and filtered pixel")
	fs.BoolVar(&wrap, "wrap", true, "enable toroidal border wrapping for seamless tileable textures")
	fs.BoolVar(&filterAlpha, "filter-alpha", false, "also median-filter the alpha channel instead of preserving it")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texmedian takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texmedian requires -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texmedian requires -out for the output file")
		}
		if radius < 1 || radius > 16 {
			return usagef("-radius must be between 1 and 16, got %d", radius)
		}
		if err := tmedCheckRange("percentile", percentile, 0, 1); err != nil {
			return err
		}
		if err := tmedCheckRange("threshold", threshold, 0, 1); err != nil {
			return err
		}
		if err := tmedCheckRange("mix", mix, 0, 1); err != nil {
			return err
		}

		opts := media.DefaultTexMedianOptions()
		opts.Radius = radius
		opts.Percentile = percentile
		opts.Threshold = threshold
		opts.Mix = mix
		opts.Wrap = wrap
		opts.FilterAlpha = filterAlpha

		report, err := media.TexMedianFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tmedResult{
			result:          result{Version: jsonVersion, Command: "texmedian"},
			TexMedianReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, radius=%d, percentile=%.2f, threshold=%.2f, mix=%.2f, wrap=%t, modified=%d, maxDelta=%d)\n",
				report.Output, report.Width, report.Height,
				report.Radius, report.Percentile, report.Threshold, report.Mix,
				report.Wrap, report.ModifiedPixels, report.MaxDelta)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tmedCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be in [%g, %g], got %v", name, lo, hi, v)
	}
	return nil
}
