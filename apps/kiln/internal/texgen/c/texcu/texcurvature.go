package texcu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexcurvatureCommand = &clikit.Command{
	Name:    "texcurvature",
	Args:    "<input-image>",
	Summary: "Bake a signed curvature, convexity edge-wear, or concave cavity map from a heightmap or normal map",
	Note:    "For normal, ambient-occlusion and curvature maps in one run use kiln texheightbake.",
	Define:  clikit.OneInput(tcrvDefine),
}

type tcrvResult struct {
	clikit.Result
	mediatexdelight.TexCurvReport
}

func tcrvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inputMode  string
		outputMode string
		radius     int
		strength   float64
		contrast   float64
		directX    bool
		tile       bool
		multiScale bool
		blur       float64
		invert     bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&inputMode, "input", mediatexdelight.TexCurvInputHeight, "input map `kind`: height (luminance heightmap) or normal (tangent-space normal map)")
	fs.StringVar(&outputMode, "mode", mediatexdelight.TexCurvModeSigned, "output curvature `mode`: signed (0.5 flat), convex (edge-wear mask), or concave (cavity grime mask)")
	fs.IntVar(&radius, "radius", 2, "multi-scale curvature sampling `radius` in pixels (1..16)")
	fs.Float64Var(&strength, "strength", 4.0, "curvature amplitude `strength` multiplier (>0)")
	fs.Float64Var(&contrast, "contrast", 1.0, "output tonal `contrast` (>0)")
	fs.BoolVar(&directX, "directx", false, "flip normal map green channel for DirectX (-Y-up) tangent-space normal maps")
	fs.BoolVar(&tile, "wrap", true, "enable periodic toroidal wrapping for seamless tileable textures")
	fs.BoolVar(&multiScale, "multi-scale", false, "average every dyadic sampling scale 1, 2, 4, ... up to -radius instead of blending -radius with -radius/2")
	fs.Float64Var(&blur, "blur", 0, "Gaussian post-smoothing `sigma` in pixels (>=0, 0 disables)")
	fs.BoolVar(&invert, "invert", false, "invert the output mask")
	fs.StringVar(&out, "o", "", "output 8-bit grayscale RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texcurvature takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcurvature needs -o for the output file")
		}

		inMode := strings.ToLower(strings.TrimSpace(inputMode))
		switch inMode {
		case mediatexdelight.TexCurvInputHeight, mediatexdelight.TexCurvInputNormal:
		default:
			return clikit.Usagef("-input must be %q or %q, got %q", mediatexdelight.TexCurvInputHeight, mediatexdelight.TexCurvInputNormal, inputMode)
		}

		outMode := strings.ToLower(strings.TrimSpace(outputMode))
		switch outMode {
		case mediatexdelight.TexCurvModeSigned, mediatexdelight.TexCurvModeConvex, mediatexdelight.TexCurvModeConcave:
		default:
			return clikit.Usagef("-mode must be %q, %q, or %q, got %q", mediatexdelight.TexCurvModeSigned, mediatexdelight.TexCurvModeConvex, mediatexdelight.TexCurvModeConcave, outputMode)
		}

		if radius < 1 || radius > 16 {
			return clikit.Usagef("-radius must be between 1 and 16, got %d", radius)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return clikit.Usagef("-strength must be greater than 0, got %v", strength)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0 {
			return clikit.Usagef("-contrast must be greater than 0, got %v", contrast)
		}

		if math.IsNaN(blur) || math.IsInf(blur, 0) || blur < 0 {
			return clikit.Usagef("-blur must be >= 0, got %v", blur)
		}

		opts := mediatexdelight.DefaultTexCurvOptions()
		opts.InputMode = inMode
		opts.OutputMode = outMode
		opts.Radius = radius
		opts.Strength = strength
		opts.Contrast = contrast
		opts.DirectX = directX
		opts.Tileable = tile
		opts.MultiScale = multiScale
		opts.Blur = blur
		opts.Invert = invert

		report, err := mediatexdelight.BakeTexCurvFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tcrvResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texcurvature"},
			TexCurvReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, input=%s, mode=%s, radius=%d, strength=%.2f, tile=%t, mean=%.3f, convex=%.3f, concave=%.3f)\n",
				report.Output, report.Width, report.Height, report.InputMode, report.OutputMode,
				report.Radius, report.Strength, report.Tileable,
				report.MeanCurvature, report.ConvexFraction, report.ConcaveFraction)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
