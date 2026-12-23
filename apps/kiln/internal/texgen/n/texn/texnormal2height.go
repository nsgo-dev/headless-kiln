package texn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var Texnormal2heightCommand = &clikit.Command{
	Name:    "texnormal2height",
	Summary: "Reconstruct a grayscale height or displacement map from a tangent-space normal map via multi-scale Poisson integration",
	Define:  tn2hDefine,
}

type tn2hResult struct {
	clikit.Result
	mediatexnormal2height.TexNormal2HeightReport
}

func tn2hDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexnormal2height.DefaultTexNormal2HeightOptions()
	var (
		inPath     string
		outPath    string
		iterations int
		flipY      bool
		wrap       bool
		normalize  bool
		scale      float64
		invert     bool
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input tangent-space normal map PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "o", "", "output grayscale heightmap PNG or JPEG `file` (required)")
	fs.IntVar(&iterations, "iterations", defaults.Iterations, "Gauss-Seidel relaxation `iterations` per pyramid level (1..1024)")
	fs.BoolVar(&flipY, "directx", defaults.FlipY, "read the input as a DirectX (-Y, green down) normal map instead of an OpenGL (+Y) one")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "use seamless toroidal boundary conditions")
	fs.BoolVar(&normalize, "normalize", defaults.Normalize, "stretch reconstructed height to [0, 1] (false centers around 0.5 scaled by -scale)")
	fs.Float64Var(&scale, "scale", defaults.Scale, "height scale `multiplier` (>0) before clamping to [0, 1]")
	fs.BoolVar(&invert, "invert", defaults.Invert, "invert final grayscale heightmap")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texnormal2height takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texnormal2height requires -in <normal.png>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texnormal2height requires -o <height.png>")
		}
		if iterations < 1 || iterations > 1024 {
			return clikit.Usagef("-iterations must be between 1 and 1024, got %d", iterations)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and greater than 0, got %v", scale)
		}

		opts := mediatexnormal2height.TexNormal2HeightOptions{
			Iterations: iterations,
			FlipY:      flipY,
			Wrap:       wrap,
			Normalize:  normalize,
			Scale:      scale,
			Invert:     invert,
		}

		report, err := mediatexnormal2height.TexNormal2HeightFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tn2hResult{
			Result:                 clikit.Result{Version: clikit.JSONVersion, Command: "texnormal2height"},
			TexNormal2HeightReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, levels=%d, iterations=%d, flipY=%t, wrap=%t, normalize=%t, min=%.3f, max=%.3f, mean=%.3f)\n",
				report.Output, report.Width, report.Height, report.Levels, report.Iterations,
				report.FlipY, report.Wrap, report.Normalize,
				report.MinHeight, report.MaxHeight, report.MeanHeight)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
