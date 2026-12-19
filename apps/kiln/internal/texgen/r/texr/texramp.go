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
		asJSON    bool
	)
	fs.StringVar(&typeStr, "type", string(mediatexsandstone.TexRampLinear), "ramp `type` (linear, radial, angular, diamond, checker or grid)")
	fs.IntVar(&width, "width", 256, "output width in `pixels` (1..4096)")
	fs.IntVar(&height, "height", 256, "output height in `pixels` (1..4096)")
	fs.StringVar(&stopsSpec, "stops", "", "comma-separated hex color `stops` (#RRGGBB or #RRGGBBAA with optional :pos in 0..1; defaults to #000000,#ffffff)")
	fs.Float64Var(&angle, "angle", 0.0, "orientation angle in `degrees` for linear and angular ramps")
	fs.Float64Var(&gamma, "gamma", 1.0, "falloff curve `exponent` (0.1..8.0)")
	fs.IntVar(&cells, "cells", 8, "subdivision `count` per axis for checker and grid types (2..128)")
	fs.IntVar(&lineWidth, "line-width", 2, "grid line thickness in `pixels` for grid type (1..16)")
	fs.BoolVar(&smooth, "smooth", false, "use smoothstep interpolation between ramp stops instead of linear")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texramp takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texramp needs -o <output.png>")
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
		if err := trmpCheckRange("gamma", gamma, 0.1, 8.0); err != nil {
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

		report, err := mediatexsandstone.GenerateTexRampFile(out, opts)
		if err != nil {
			return err
		}

		doc := trmpResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texramp"},
			TexRampReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, stops=%d, angle=%.1f, gamma=%.2f)\n",
				report.Output, report.Width, report.Height, report.Type, report.StopCount, report.AngleDeg, report.Gamma)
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
