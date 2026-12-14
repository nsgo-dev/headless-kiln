package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texcurvatureCommand = &command{
	name:    "texcurvature",
	summary: "Derive convex edge-wear and concave cavity curvature masks from a tangent-space normal map",
	define:  tcrvMapDefine,
}

type tcrvMapResult struct {
	result
	media.TexCurvatureReport
}

func tcrvMapDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexCurvatureOptions()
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
	fs.IntVar(&radius, "radius", defaults.Radius, fmt.Sprintf("sample step `radius` in pixels (%d..%d)", media.TexCurvatureMinRadius, media.TexCurvatureMaxRadius))
	fs.BoolVar(&multiScale, "multi-scale", defaults.MultiScale, "combine dyadic sample scales (1, 2, 4, ...) up to -radius")
	fs.BoolVar(&flipY, "flip-y", defaults.FlipY, "flip normal map green channel for DirectX (-Y) normal maps")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "enable seamless toroidal border sampling")
	fs.Float64Var(&blur, "blur", defaults.Blur, "optional Gaussian post-smoothing `radius` in pixels (>=0)")
	fs.BoolVar(&invert, "invert", defaults.Invert, "invert output mask")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texcurvature takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texcurvature requires -in <normal.png>")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texcurvature requires -out <curvature.png>")
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		switch normMode {
		case media.TexCurvatureModeBoth, media.TexCurvatureModeConvex, media.TexCurvatureModeConcave:
		default:
			return usagef("-mode must be %q, %q, or %q, got %q",
				media.TexCurvatureModeBoth, media.TexCurvatureModeConvex, media.TexCurvatureModeConcave, mode)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return usagef("-strength must be greater than 0, got %v", strength)
		}
		if radius < media.TexCurvatureMinRadius || radius > media.TexCurvatureMaxRadius {
			return usagef("-radius must be between %d and %d, got %d",
				media.TexCurvatureMinRadius, media.TexCurvatureMaxRadius, radius)
		}
		if math.IsNaN(blur) || math.IsInf(blur, 0) || blur < 0 {
			return usagef("-blur must be >= 0, got %v", blur)
		}

		opts := media.TexCurvatureOptions{
			Mode:       normMode,
			Strength:   strength,
			Radius:     radius,
			MultiScale: multiScale,
			FlipY:      flipY,
			Wrap:       wrap,
			Blur:       blur,
			Invert:     invert,
		}

		report, err := media.TexCurvatureFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tcrvMapResult{
			result:             result{Version: jsonVersion, Command: "texcurvature"},
			TexCurvatureReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, radius=%d, multiScale=%t, strength=%.2f, flipY=%t, wrap=%t, mean=%.3f, convex=%.3f, concave=%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Radius, report.MultiScale,
				report.Strength, report.FlipY, report.Wrap, report.MeanValue, report.ConvexFraction, report.ConcaveFraction)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
