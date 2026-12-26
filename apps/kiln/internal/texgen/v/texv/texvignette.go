package texv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexvignetteCommand = &clikit.Command{
	Name:    "texvignette",
	Args:    "<input-image>",
	Summary: "Apply a radial, box, or superellipse vignette, alpha border fade, or decal falloff mask to a texture",
	Define:  clikit.OneInput(tvigDefine),
}

type tvigResult struct {
	clikit.Result
	mediatexwear.TexVignetteReport
}

func tvigDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		shape     string
		mode      string
		radius    float64
		softness  float64
		strength  float64
		power     float64
		roundness float64
		centerX   float64
		centerY   float64
		colorHex  string
		invert    bool
		out       string
		asJSON    bool
	)
	fs.StringVar(&shape, "shape", mediatexwear.TexVignetteShapeCircle, "falloff `shape`: circle (elliptical radial), box (rectangular Chebyshev), or superellipse (rounded-rect Lp norm)")
	fs.StringVar(&mode, "mode", mediatexwear.TexVignetteModeAlpha, "vignette `mode`: alpha (fade border alpha), darken (darken RGB toward black), or color (blend RGB toward -color)")
	fs.Float64Var(&radius, "radius", 0.65, "inner untouched `radius` in [0..1] before falloff begins")
	fs.Float64Var(&softness, "softness", 0.35, "transition `width` in (0..1] from inner radius to full falloff")
	fs.Float64Var(&strength, "strength", 1.0, "maximum falloff `strength` in [0..1]")
	fs.Float64Var(&power, "power", 1.0, "falloff curve `exponent` (>0; higher values push fade closer to the edge)")
	fs.Float64Var(&roundness, "roundness", 4.0, "superellipse Lp `exponent` (>=1; 2 matches circle, higher values approach box)")
	fs.Float64Var(&centerX, "center-x", 0.5, "normalized horizontal `center` in [0..1]")
	fs.Float64Var(&centerY, "center-y", 0.5, "normalized vertical `center` in [0..1]")
	fs.StringVar(&colorHex, "color", "#000000", "target hex `color` (#RGB or #RRGGBB) used when -mode is color")
	fs.BoolVar(&invert, "invert", false, "invert falloff to fade the center instead of the outer edges")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texvignette takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texvignette needs -o for the output file")
		}

		normShape, err := mediatexwear.ParseTexVignetteShape(shape)
		if err != nil {
			return clikit.Usagef("-shape must be circle, box, or superellipse, got %q", shape)
		}
		normMode, err := mediatexwear.ParseTexVignetteMode(mode)
		if err != nil {
			return clikit.Usagef("-mode must be alpha, darken, or color, got %q", mode)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 || radius > 1 {
			return clikit.Usagef("-radius must be in [0, 1], got %v", radius)
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness <= 0 || softness > 1 {
			return clikit.Usagef("-softness must be in (0, 1], got %v", softness)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return clikit.Usagef("-strength must be in [0, 1], got %v", strength)
		}
		if math.IsNaN(power) || math.IsInf(power, 0) || power <= 0 {
			return clikit.Usagef("-power must be greater than 0, got %v", power)
		}
		if math.IsNaN(roundness) || math.IsInf(roundness, 0) || roundness < 1 {
			return clikit.Usagef("-roundness must be >= 1, got %v", roundness)
		}
		if math.IsNaN(centerX) || math.IsInf(centerX, 0) || centerX < 0 || centerX > 1 {
			return clikit.Usagef("-center-x must be in [0, 1], got %v", centerX)
		}
		if math.IsNaN(centerY) || math.IsInf(centerY, 0) || centerY < 0 || centerY > 1 {
			return clikit.Usagef("-center-y must be in [0, 1], got %v", centerY)
		}
		normColor, err := mediatexwear.ParseTexVignetteColor(colorHex)
		if err != nil {
			return clikit.Usagef("-color must be a #RGB or #RRGGBB hex string, got %q", colorHex)
		}

		opts := mediatexwear.DefaultTexVignetteOptions()
		opts.Shape = normShape
		opts.Mode = normMode
		opts.Radius = radius
		opts.Softness = softness
		opts.Strength = strength
		opts.Power = power
		opts.Roundness = roundness
		opts.CenterX = centerX
		opts.CenterY = centerY
		opts.Color = normColor
		opts.Invert = invert

		report, err := mediatexwear.VignetteTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tvigResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texvignette"},
			TexVignetteReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, shape=%s, mode=%s, radius=%.2f, softness=%.2f, strength=%.2f, meanFalloff=%.4f, maxBorderAlpha=%d)\n",
				report.Output, report.Width, report.Height,
				report.Shape, report.Mode,
				report.Radius, report.Softness, report.Strength,
				report.MeanFalloff, report.MaxBorderAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
