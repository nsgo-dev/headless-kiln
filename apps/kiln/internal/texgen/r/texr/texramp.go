package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexrampCommand = &clikit.Command{
	Name:    "texramp",
	Summary: "Generate procedural color ramp, particle glow, vignette, checker or calibration grid PNG textures",
	Define:  trmpDefine,
}

type trmpResult struct {
	clikit.Result
	mediatexsandstone.TexRampReport
	Gradient *mediatexsandstone.TexRampGradientReport `json:"gradient,omitempty"`
}

func trmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		typeStr   string
		width     int
		height    int
		stopsSpec string
		angle     float64
		gamma     float64
		cells     int
		lineWidth int
		smooth    bool
		out       string
		gradient  string
		asJSON    bool
	)
	fs.StringVar(&typeStr, "type", string(mediatexsandstone.TexRampLinear), "ramp `type` (linear, radial, angular, diamond, checker or grid)")
	fs.IntVar(&width, "width", 256, "output width in `pixels` (1..4096)")
	fs.IntVar(&height, "height", 256, "output height in `pixels` (1..4096)")
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, 1, 4096)
	fs.StringVar(&stopsSpec, "stops", "", "comma-separated hex color `stops` (#RRGGBB or #RRGGBBAA with optional :pos in 0..1; defaults to #000000,#ffffff)")
	fs.Float64Var(&angle, "angle", 0.0, "orientation angle in `degrees` for linear and angular ramps")
	fs.Float64Var(&gamma, "exponent", 1.0, "falloff curve `exponent` (0.1..8.0; >1 darkens the middle)")
	fs.IntVar(&cells, "cells", 8, "subdivision `count` per axis for checker and grid types (2..128)")
	fs.IntVar(&lineWidth, "line-width", 2, "grid line thickness in `pixels` for grid type (1..16)")
	fs.BoolVar(&smooth, "smooth", false, "use smoothstep interpolation between ramp stops instead of linear")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.StringVar(&gradient, "gradient", "", "also write the ramp's colours as an NSGo Game gradient resource `file` <name>.gradient.yaml, stop for stop, or with extra stops where -exponent or -smooth bends the mix")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex ramp takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex ramp needs -o <output.png>")
		}
		rampType, err := mediatexsandstone.ParseTexRampType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		if width < 1 || width > 4096 {
			return clikit.Usagef("-width must be between 1 and 4096, got %d", width)
		}
		if height < 1 || height > 4096 {
			return clikit.Usagef("-height must be between 1 and 4096, got %d", height)
		}
		if err := trmpCheckFinite("angle", angle); err != nil {
			return err
		}
		if err := trmpCheckRange("exponent", gamma, 0.1, 8.0); err != nil {
			return err
		}
		if cells < 2 || cells > 128 {
			return clikit.Usagef("-cells must be between 2 and 128, got %d", cells)
		}
		if lineWidth < 1 || lineWidth > 16 {
			return clikit.Usagef("-line-width must be between 1 and 16, got %d", lineWidth)
		}

		opts := mediatexsandstone.DefaultTexRampOptions()
		opts.Type = rampType
		opts.Width = width
		opts.Height = height
		opts.AngleDeg = angle
		opts.Gamma = gamma
		opts.Cells = cells
		opts.LineWidth = lineWidth
		opts.Smooth = smooth

		if strings.TrimSpace(stopsSpec) != "" {
			stops, err := mediatexsandstone.ParseTexRampStops(stopsSpec)
			if err != nil {
				return clikit.Usagef("-stops: %v", err)
			}
			opts.Stops = stops
		}

		if gradient != "" {
			if _, ok := mediatexsandstone.TexRampGradientName(gradient); !ok {
				return clikit.Usagef("-gradient %q must be named <name>.gradient.yaml", gradient)
			}
			if rampType == mediatexsandstone.TexRampChecker || rampType == mediatexsandstone.TexRampGrid {
				return clikit.Usagef("-gradient needs a colour ramp, and a %s texture has none", rampType)
			}
		}

		report, err := mediatexsandstone.GenerateTexRampFile(out, opts)
		if err != nil {
			return err
		}
		var grad *mediatexsandstone.TexRampGradientReport
		if gradient != "" {
			g, err := mediatexsandstone.WriteTexRampGradient(gradient, opts)
			if err != nil {
				return err
			}
			grad = &g
		}

		doc := trmpResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texramp"},
			TexRampReport: report,
			Gradient:      grad,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, stops=%d, angle=%.1f, exponent=%.2f)\n",
				report.Output, report.Width, report.Height, report.Type, report.StopCount, report.AngleDeg, report.Gamma)
			if grad != nil {
				how := "stop for stop"
				if !grad.Exact {
					how = "resampled for " + grad.Resampled
				}
				fmt.Fprintf(a.Stdout, "%s (%d stops %s, max error %d levels)\n", grad.File, grad.Stops, how, grad.MaxError)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trmpCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func trmpCheckFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	return nil
}
