package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texbilateralCommand = &command{
	name:    "texbilateral",
	args:    "<input-image>",
	summary: "Apply an edge-preserving bilateral denoise and painterly paint-smoothing filter to a texture",
	define:  tbltDefine,
}

type tbltResult struct {
	result
	media.TexBilateralReport
}

func tbltDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		radius        int
		sigmaSpace    float64
		sigmaColor    float64
		iterations    int
		tile          bool
		preserveAlpha bool
		out           string
		asJSON        bool
	)
	fs.IntVar(&radius, "radius", 3, "spatial kernel `radius` in pixels (1..12)")
	fs.Float64Var(&sigmaSpace, "sigma-space", 2.0, "spatial Gaussian `sigma` in pixels (>0)")
	fs.Float64Var(&sigmaColor, "sigma-color", 0.15, "color range `sigma` in normalized [0..1] RGB distance ((0..1])")
	fs.IntVar(&iterations, "iterations", 1, "number of bilateral filter `passes` (1..8; 3-5 for stylized paint smoothing)")
	fs.BoolVar(&tile, "tile", true, "enable periodic toroidal wrapping for seamless tileable textures")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "preserve the input alpha channel verbatim instead of filtering it")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texbilateral takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texbilateral needs -o for the output file")
		}
		if radius < 1 || radius > 12 {
			return usagef("-radius must be between 1 and 12, got %d", radius)
		}
		if math.IsNaN(sigmaSpace) || math.IsInf(sigmaSpace, 0) || sigmaSpace <= 0 {
			return usagef("-sigma-space must be greater than 0, got %v", sigmaSpace)
		}
		if math.IsNaN(sigmaColor) || math.IsInf(sigmaColor, 0) || sigmaColor <= 0 || sigmaColor > 1.0 {
			return usagef("-sigma-color must be in (0, 1], got %v", sigmaColor)
		}
		if iterations < 1 || iterations > 8 {
			return usagef("-iterations must be between 1 and 8, got %d", iterations)
		}

		opts := media.DefaultTexBilateralOptions()
		opts.Radius = radius
		opts.SigmaSpace = sigmaSpace
		opts.SigmaColor = sigmaColor
		opts.Iterations = iterations
		opts.Tileable = tile
		opts.PreserveAlpha = preserveAlpha

		report, err := media.BilateralTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tbltResult{
			result:             result{Version: jsonVersion, Command: "texbilateral"},
			TexBilateralReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, radius=%d, sigmaSpace=%.2f, sigmaColor=%.3f, iterations=%d, tile=%t, meanDelta=%.4f, noiseVar=%.6f->%.6f)\n",
				report.Output, report.Width, report.Height,
				report.Radius, report.SigmaSpace, report.SigmaColor,
				report.Iterations, report.Tileable,
				report.MeanDelta, report.NoiseVarBefore, report.NoiseVarAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
