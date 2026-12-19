package texbl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var Texblur2dCommand = &clikit.Command{
	Name:    "texblur2d",
	Summary: "Apply premultiplied-alpha Gaussian, box, directional motion, radial zoom, or rotational spin blur to a 2D texture",
	Define:  tb2dDefine,
}

type tb2dResult struct {
	clikit.Result
	mediatexpack.TexBlur2DReport
}

func tb2dDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath     string
		outPath    string
		mode       string
		radius     float64
		iterations int
		angle      float64
		strength   float64
		samples    int
		centerX    float64
		centerY    float64
		wrap       bool
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", mediatexpack.TexBlur2DModeGaussian, "blur `mode`: gaussian, box, motion, zoom, or spin")
	fs.Float64Var(&radius, "radius", 3.0, "blur radius in `pixels` (> 0; sigma for gaussian, half-width for box, length for motion)")
	fs.IntVar(&iterations, "iterations", 1, "box blur `passes` (1..8)")
	fs.Float64Var(&angle, "angle", 0.0, "motion direction or spin arc in `degrees` (spin defaults to 15 when 0)")
	fs.Float64Var(&strength, "strength", 0.15, "radial zoom `strength` (0..1; must be > 0 for zoom)")
	fs.IntVar(&samples, "samples", 16, "bilinear `samples` for motion, zoom, and spin modes (2..128)")
	fs.Float64Var(&centerX, "center-x", 0.5, "normalized horizontal origin `x` for zoom and spin modes")
	fs.Float64Var(&centerY, "center-y", 0.5, "normalized vertical origin `y` for zoom and spin modes")
	fs.BoolVar(&wrap, "wrap", false, "wrap coordinates toroidally for seamless tiling textures")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texblur2d takes no positional arguments, got %d (use -in and -out)", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texblur2d needs -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texblur2d needs -out <output.png>")
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		switch normMode {
		case mediatexpack.TexBlur2DModeGaussian,
			mediatexpack.TexBlur2DModeBox,
			mediatexpack.TexBlur2DModeMotion,
			mediatexpack.TexBlur2DModeZoom,
			mediatexpack.TexBlur2DModeSpin:
		default:
			return clikit.Usagef("-mode must be gaussian, box, motion, zoom, or spin, got %q", mode)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be > 0, got %v", radius)
		}
		if iterations < 1 || iterations > 8 {
			return clikit.Usagef("-iterations must be between 1 and 8, got %d", iterations)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return clikit.Usagef("-strength must be between 0 and 1, got %v", strength)
		}
		if normMode == mediatexpack.TexBlur2DModeZoom && strength <= 0 {
			return clikit.Usagef("-strength must be > 0 for zoom mode, got %v", strength)
		}
		if samples < 2 || samples > 128 {
			return clikit.Usagef("-samples must be between 2 and 128, got %d", samples)
		}
		if math.IsNaN(centerX) || math.IsInf(centerX, 0) {
			return clikit.Usagef("-center-x must be finite, got %v", centerX)
		}
		if math.IsNaN(centerY) || math.IsInf(centerY, 0) {
			return clikit.Usagef("-center-y must be finite, got %v", centerY)
		}

		opts := mediatexpack.DefaultTexBlur2DOptions()
		opts.Mode = normMode
		opts.Radius = radius
		opts.Iterations = iterations
		opts.Angle = angle
		opts.Strength = strength
		opts.Samples = samples
		opts.CenterX = centerX
		opts.CenterY = centerY
		opts.Wrap = wrap

		report, err := mediatexpack.TexBlur2DFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tb2dResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texblur2d"},
			TexBlur2DReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, radius=%.2f, angle=%.1f, samples=%d, wrap=%t, meanDelta=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Radius,
				report.Angle, report.Samples, report.Wrap, report.MeanDelta)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
