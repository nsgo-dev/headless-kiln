package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texcurvCommand = &command{
	name:    "texcurv",
	args:    "<input-image>",
	summary: "Bake a signed curvature, convexity edge-wear, or concave cavity map from a heightmap or normal map",
	define:  tcrvDefine,
}

type tcrvResult struct {
	result
	media.TexCurvReport
}

func tcrvDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inputMode  string
		outputMode string
		radius     int
		strength   float64
		contrast   float64
		directX    bool
		tile       bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&inputMode, "input", media.TexCurvInputHeight, "input map `kind`: height (luminance heightmap) or normal (tangent-space normal map)")
	fs.StringVar(&outputMode, "mode", media.TexCurvModeSigned, "output curvature `mode`: signed (0.5 flat), convex (edge-wear mask), or concave (cavity grime mask)")
	fs.IntVar(&radius, "radius", 2, "multi-scale curvature sampling `radius` in pixels (1..16)")
	fs.Float64Var(&strength, "strength", 4.0, "curvature amplitude `strength` multiplier (>0)")
	fs.Float64Var(&contrast, "contrast", 1.0, "output tonal `contrast` (>0)")
	fs.BoolVar(&directX, "directx", false, "flip normal map green channel for DirectX (-Y-up) tangent-space normal maps")
	fs.BoolVar(&tile, "tile", true, "enable periodic toroidal wrapping for seamless tileable textures")
	fs.StringVar(&out, "o", "", "output 8-bit grayscale RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texcurv takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texcurv needs -o for the output file")
		}

		inMode := strings.ToLower(strings.TrimSpace(inputMode))
		switch inMode {
		case media.TexCurvInputHeight, media.TexCurvInputNormal:
		default:
			return usagef("-input must be %q or %q, got %q", media.TexCurvInputHeight, media.TexCurvInputNormal, inputMode)
		}

		outMode := strings.ToLower(strings.TrimSpace(outputMode))
		switch outMode {
		case media.TexCurvModeSigned, media.TexCurvModeConvex, media.TexCurvModeConcave:
		default:
			return usagef("-mode must be %q, %q, or %q, got %q", media.TexCurvModeSigned, media.TexCurvModeConvex, media.TexCurvModeConcave, outputMode)
		}

		if radius < 1 || radius > 16 {
			return usagef("-radius must be between 1 and 16, got %d", radius)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return usagef("-strength must be greater than 0, got %v", strength)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0 {
			return usagef("-contrast must be greater than 0, got %v", contrast)
		}

		opts := media.DefaultTexCurvOptions()
		opts.InputMode = inMode
		opts.OutputMode = outMode
		opts.Radius = radius
		opts.Strength = strength
		opts.Contrast = contrast
		opts.DirectX = directX
		opts.Tileable = tile

		report, err := media.BakeTexCurvFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tcrvResult{
			result:        result{Version: jsonVersion, Command: "texcurv"},
			TexCurvReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, input=%s, mode=%s, radius=%d, strength=%.2f, tile=%t, mean=%.3f, convex=%.3f, concave=%.3f)\n",
				report.Output, report.Width, report.Height, report.InputMode, report.OutputMode,
				report.Radius, report.Strength, report.Tileable,
				report.MeanCurvature, report.ConvexFraction, report.ConcaveFraction)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
