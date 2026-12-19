package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexflowmapCommand = &clikit.Command{
	Name:    "texflowmap",
	Summary: "Synthesize RG-encoded 2D UV flowmaps (curl, swirl, radial, river, waves) for water, lava, and VFX shaders",
	Define:  tflwmDefine,
}

type tflwmResult struct {
	clikit.Result
	mediatexfoam.TexFlowmapReport
}

func tflwmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexfoam.DefaultTexFlowmapOptions()
	var (
		out         string
		width       int
		height      int
		mode        string
		scale       float64
		octaves     int
		strength    float64
		angle       float64
		turbulence  float64
		flipY       bool
		encodeSpeed bool
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&out, "out", "", "output flowmap PNG `file` (required)")
	fs.IntVar(&width, "width", defaults.Width, "output texture `width` in pixels (16..4096)")
	fs.IntVar(&height, "height", defaults.Height, "output texture `height` in pixels (16..4096)")
	fs.StringVar(&mode, "mode", defaults.Mode, "flow pattern `mode` (curl, swirl, radial, river, waves)")
	fs.Float64Var(&scale, "scale", defaults.Scale, "noise/wave frequency `scale` (> 0, rounded to integer periods)")
	fs.IntVar(&octaves, "octaves", defaults.Octaves, "periodic FBM `octaves` (1..8)")
	fs.Float64Var(&strength, "strength", defaults.Strength, "flow velocity `strength` (-4..4, non-zero)")
	fs.Float64Var(&angle, "angle", defaults.Angle, "flow direction `degrees` for river mode")
	fs.Float64Var(&turbulence, "turbulence", defaults.Turbulence, "periodic curl turbulence `amount` for river mode (0..1)")
	fs.BoolVar(&flipY, "flip-y", defaults.FlipY, "negate green-channel Y velocity for DirectX/Unreal UV convention")
	fs.BoolVar(&encodeSpeed, "encode-speed", defaults.EncodeSpeed, "encode normalized flow speed in blue channel (false writes 128)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texflowmap takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texflowmap requires -out <output.png>")
		}
		if width < 16 || width > 4096 {
			return clikit.Usagef("-width must be between 16 and 4096, got %d", width)
		}
		if height < 16 || height > 4096 {
			return clikit.Usagef("-height must be between 16 and 4096, got %d", height)
		}
		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case "curl", "swirl", "radial", "river", "waves":
		default:
			return clikit.Usagef("-mode must be one of curl, swirl, radial, river, waves; got %q", mode)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if octaves < 1 || octaves > 8 {
			return clikit.Usagef("-octaves must be between 1 and 8, got %d", octaves)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < -4 || strength > 4 || strength == 0 {
			return clikit.Usagef("-strength must be non-zero in [-4, 4], got %v", strength)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if math.IsNaN(turbulence) || math.IsInf(turbulence, 0) || turbulence < 0 || turbulence > 1 {
			return clikit.Usagef("-turbulence must be between 0 and 1, got %v", turbulence)
		}

		opts := mediatexfoam.TexFlowmapOptions{
			Width:       width,
			Height:      height,
			Mode:        modeNorm,
			Scale:       scale,
			Octaves:     octaves,
			Strength:    strength,
			Angle:       angle,
			Turbulence:  turbulence,
			FlipY:       flipY,
			EncodeSpeed: encodeSpeed,
			Seed:        seed,
		}

		report, err := mediatexfoam.TexFlowmapFile(out, opts)
		if err != nil {
			return err
		}

		doc := tflwmResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texflowmap"},
			TexFlowmapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, seed=%d, flipY=%v, avgSpeed=%.4f, maxSpeed=%.4f, meanV=(%.4f,%.4f))\n",
				report.Output, report.Width, report.Height, report.Mode, report.Seed,
				report.FlipY, report.AvgSpeed, report.MaxSpeed, report.MeanVX, report.MeanVY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
