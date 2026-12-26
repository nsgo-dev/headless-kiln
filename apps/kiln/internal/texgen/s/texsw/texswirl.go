package texsw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexswirlCommand = &clikit.Command{
	Name:    "texswirl",
	Args:    "<input.png>",
	Summary: "Apply smooth bilinear UV distortion warps (swirl, bulge/pinch, ripple, or barrel lens) to a PNG image",
	Define:  clikit.OneInput(tswrDefine),
}

type tswrResult struct {
	clikit.Result
	mediatexthatch.TexSwirlReport
}

func tswrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode      string
		angle     float64
		strength  float64
		radius    float64
		frequency float64
		phase     float64
		cx        float64
		cy        float64
		edge      string
		mix       float64
		out       string
		asJSON    bool
	)
	fs.StringVar(&mode, "mode", mediatexthatch.TexSwirlModeSwirl, "distortion `mode`: swirl, bulge, ripple, or barrel")
	fs.Float64Var(&angle, "angle", 180.0, "peak vortex twist `angle` in degrees for swirl mode (-1440..1440)")
	fs.Float64Var(&strength, "strength", 0.5, "warp `intensity` for bulge/pinch, ripple, or barrel/pincushion mode (-2..2)")
	fs.Float64Var(&radius, "radius", 0.5, "normalized effect `radius` for swirl and bulge modes (0.05..2)")
	fs.Float64Var(&frequency, "frequency", 6.0, "wave `cycles` across the image for ripple mode (0.5..64)")
	fs.Float64Var(&phase, "phase", 0.0, "periodic wave `phase` in [0, 1) for ripple mode")
	fs.Float64Var(&cx, "cx", 0.5, "normalized horizontal warp `center`")
	fs.Float64Var(&cy, "cy", 0.5, "normalized vertical warp `center`")
	fs.StringVar(&edge, "edge", mediatexthatch.TexSwirlEdgeClamp, "out-of-bounds `edge` sampling mode: clamp, wrap, or transparent")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` with the original image (0..1)")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texswirl takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texswirl needs -o for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexthatch.TexSwirlModeSwirl, mediatexthatch.TexSwirlModeBulge, mediatexthatch.TexSwirlModeRipple, mediatexthatch.TexSwirlModeBarrel:
		default:
			return clikit.Usagef("-mode must be swirl, bulge, ripple, or barrel, got %q", mode)
		}

		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < -1440.0 || angle > 1440.0 {
			return clikit.Usagef("-angle must be between -1440 and 1440, got %v", angle)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < -2.0 || strength > 2.0 {
			return clikit.Usagef("-strength must be between -2 and 2, got %v", strength)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0.05 || radius > 2.0 {
			return clikit.Usagef("-radius must be between 0.05 and 2, got %v", radius)
		}
		if math.IsNaN(frequency) || math.IsInf(frequency, 0) || frequency < 0.5 || frequency > 64.0 {
			return clikit.Usagef("-frequency must be between 0.5 and 64, got %v", frequency)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if math.IsNaN(cx) || math.IsInf(cx, 0) {
			return clikit.Usagef("-cx must be finite, got %v", cx)
		}
		if math.IsNaN(cy) || math.IsInf(cy, 0) {
			return clikit.Usagef("-cy must be finite, got %v", cy)
		}

		edgeNorm := strings.ToLower(strings.TrimSpace(edge))
		switch edgeNorm {
		case mediatexthatch.TexSwirlEdgeClamp, mediatexthatch.TexSwirlEdgeWrap, mediatexthatch.TexSwirlEdgeTransparent:
		default:
			return clikit.Usagef("-edge must be clamp, wrap, or transparent, got %q", edge)
		}

		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
			return clikit.Usagef("-mix must be between 0 and 1, got %v", mix)
		}

		opts := mediatexthatch.DefaultTexSwirlOptions()
		opts.Mode = modeNorm
		opts.Angle = angle
		opts.Strength = strength
		opts.Radius = radius
		opts.Frequency = frequency
		opts.Phase = phase
		opts.CenterX = cx
		opts.CenterY = cy
		opts.Edge = edgeNorm
		opts.Mix = mix

		report, err := mediatexthatch.ApplyTexSwirlFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tswrResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texswirl"},
			TexSwirlReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, maxDisp=%.2fpx, meanDelta=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode,
				report.MaxDisplacementPx, report.MeanDelta)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
