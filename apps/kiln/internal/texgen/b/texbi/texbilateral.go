package texbi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexbilateralCommand = &clikit.Command{
	Name:    "texbilateral",
	Args:    "<input-image>",
	Summary: "Apply an edge-preserving bilateral denoise and painterly paint-smoothing filter to a texture",
	Define:  tbltDefine,
}

type tbltResult struct {
	clikit.Result
	mediatexpack.TexBilateralReport
}

func tbltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
			return clikit.Usagef("texbilateral takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texbilateral needs -o for the output file")
		}
		if radius < 1 || radius > 12 {
			return clikit.Usagef("-radius must be between 1 and 12, got %d", radius)
		}
		if math.IsNaN(sigmaSpace) || math.IsInf(sigmaSpace, 0) || sigmaSpace <= 0 {
			return clikit.Usagef("-sigma-space must be greater than 0, got %v", sigmaSpace)
		}
		if math.IsNaN(sigmaColor) || math.IsInf(sigmaColor, 0) || sigmaColor <= 0 || sigmaColor > 1.0 {
			return clikit.Usagef("-sigma-color must be in (0, 1], got %v", sigmaColor)
		}
		if iterations < 1 || iterations > 8 {
			return clikit.Usagef("-iterations must be between 1 and 8, got %d", iterations)
		}

		opts := mediatexpack.DefaultTexBilateralOptions()
		opts.Radius = radius
		opts.SigmaSpace = sigmaSpace
		opts.SigmaColor = sigmaColor
		opts.Iterations = iterations
		opts.Tileable = tile
		opts.PreserveAlpha = preserveAlpha

		report, err := mediatexpack.BilateralTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tbltResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texbilateral"},
			TexBilateralReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, radius=%d, sigmaSpace=%.2f, sigmaColor=%.3f, iterations=%d, tile=%t, meanDelta=%.4f, noiseVar=%.6f->%.6f)\n",
				report.Output, report.Width, report.Height,
				report.Radius, report.SigmaSpace, report.SigmaColor,
				report.Iterations, report.Tileable,
				report.MeanDelta, report.NoiseVarBefore, report.NoiseVarAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
