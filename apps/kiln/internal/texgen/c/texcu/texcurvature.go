package texcu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexcurvatureCommand = &clikit.Command{
	Name:    "texcurvature",
	Summary: "Derive convex edge-wear and concave cavity curvature masks from a tangent-space normal map",
	Define:  tcrvMapDefine,
}

type tcrvMapResult struct {
	clikit.Result
	mediasprite.TexCurvatureReport
}

func tcrvMapDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediasprite.DefaultTexCurvatureOptions()
	var (
		inPath     string
		outPath    string
		mode       string
		strength   float64
		radius     int
		multiScale bool
		flipY      bool
		wrap       bool
		blur       float64
		invert     bool
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input tangent-space normal map `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit grayscale RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", defaults.Mode, "curvature output `mode`: both (0.5 flat), convex (edge wear), or concave (cavity)")
	fs.Float64Var(&strength, "strength", defaults.Strength, "curvature contrast `strength` multiplier (>0)")
	fs.IntVar(&radius, "radius", defaults.Radius, fmt.Sprintf("sample step `radius` in pixels (%d..%d)", mediasprite.TexCurvatureMinRadius, mediasprite.TexCurvatureMaxRadius))
	fs.BoolVar(&multiScale, "multi-scale", defaults.MultiScale, "combine dyadic sample scales (1, 2, 4, ...) up to -radius")
	fs.BoolVar(&flipY, "flip-y", defaults.FlipY, "flip normal map green channel for DirectX (-Y) normal maps")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "enable seamless toroidal border sampling")
	fs.Float64Var(&blur, "blur", defaults.Blur, "optional Gaussian post-smoothing `radius` in pixels (>=0)")
	fs.BoolVar(&invert, "invert", defaults.Invert, "invert output mask")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcurvature takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texcurvature requires -in <normal.png>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texcurvature requires -out <curvature.png>")
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		switch normMode {
		case mediasprite.TexCurvatureModeBoth, mediasprite.TexCurvatureModeConvex, mediasprite.TexCurvatureModeConcave:
		default:
			return clikit.Usagef("-mode must be %q, %q, or %q, got %q",
				mediasprite.TexCurvatureModeBoth, mediasprite.TexCurvatureModeConvex, mediasprite.TexCurvatureModeConcave, mode)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return clikit.Usagef("-strength must be greater than 0, got %v", strength)
		}
		if radius < mediasprite.TexCurvatureMinRadius || radius > mediasprite.TexCurvatureMaxRadius {
			return clikit.Usagef("-radius must be between %d and %d, got %d",
				mediasprite.TexCurvatureMinRadius, mediasprite.TexCurvatureMaxRadius, radius)
		}
		if math.IsNaN(blur) || math.IsInf(blur, 0) || blur < 0 {
			return clikit.Usagef("-blur must be >= 0, got %v", blur)
		}

		opts := mediasprite.TexCurvatureOptions{
			Mode:       normMode,
			Strength:   strength,
			Radius:     radius,
			MultiScale: multiScale,
			FlipY:      flipY,
			Wrap:       wrap,
			Blur:       blur,
			Invert:     invert,
		}

		report, err := mediasprite.TexCurvatureFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tcrvMapResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texcurvature"},
			TexCurvatureReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, radius=%d, multiScale=%t, strength=%.2f, flipY=%t, wrap=%t, mean=%.3f, convex=%.3f, concave=%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Radius, report.MultiScale,
				report.Strength, report.FlipY, report.Wrap, report.MeanValue, report.ConvexFraction, report.ConcaveFraction)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
