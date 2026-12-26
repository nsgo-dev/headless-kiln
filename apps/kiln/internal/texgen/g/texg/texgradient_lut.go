package texg

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

// tgradPatterns are the -type values that are no gradient but a calibration pattern of the first and last stop.
var tgradPatterns = []string{string(mediatexsandstone.TexRampChecker), string(mediatexsandstone.TexRampGrid)}

// tgradLUTTypes are the -type values -lut takes.
var tgradLUTTypes = []string{string(mediatexsandstone.TexRampLinear), string(mediatexsandstone.TexRampRadial), string(mediatexsandstone.TexRampAngular), string(mediatexsandstone.TexRampDiamond)}

func tgradTypes() []string {
	return append(mediatexheight2normal.ListTexGradientTypes(), tgradPatterns...)
}

// tgradCheckFlags rejects the flags that do nothing for -type kind with or without -lut.
func tgradCheckFlags(fs *flag.FlagSet, kind string, lut bool) error {
	pattern := slices.Contains(tgradPatterns, kind)
	if lut && !pattern && !slices.Contains(tgradLUTTypes, kind) {
		return clikit.Usagef("-lut needs -type %s, got -type %s", strings.Join(tgradLUTTypes, ", "), kind)
	}
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err != nil {
			return
		}
		switch f.Name {
		case "center-x", "center-y", "scale", "repeat", "invert", "dither", "alpha-from-fac":
			if pattern {
				err = clikit.Usagef("-%s does not apply to -type %s", f.Name, kind)
			} else if lut {
				err = clikit.Usagef("-%s does not apply with -lut", f.Name)
			}
		case "angle", "lut":
			if pattern {
				err = clikit.Usagef("-%s does not apply to -type %s", f.Name, kind)
			}
		case "exponent", "smooth", "gradient":
			if pattern {
				err = clikit.Usagef("-%s does not apply to -type %s", f.Name, kind)
			} else if !lut {
				err = clikit.Usagef("-%s needs -lut", f.Name)
			}
		case "cells":
			if !pattern {
				err = clikit.Usagef("-cells needs -type checker or grid")
			}
		case "line-width":
			if kind != string(mediatexsandstone.TexRampGrid) {
				err = clikit.Usagef("-line-width needs -type grid")
			}
		}
	})
	return err
}

// tgradStops rewrites the stops of spec, each a color with an optional position on either side of a colon, as the ramp engine takes them, #RRGGBB:pos, or as the gradient engine does, pos:#RRGGBB. The engines report what is wrong with a stop.
func tgradStops(spec string, ramp bool) string {
	stops := strings.Split(spec, ",")
	for i, stop := range stops {
		color, pos, hasPos := strings.Cut(stop, ":")
		color, pos = strings.TrimSpace(color), strings.TrimSpace(pos)
		if hasPos && !strings.HasPrefix(color, "#") && (strings.HasPrefix(pos, "#") || !tgradIsHex(color)) {
			color, pos = pos, color
		}
		if hex := strings.TrimPrefix(color, "#"); tgradIsHex(hex) && len(hex) < 6 {
			var long strings.Builder
			for _, digit := range hex {
				fmt.Fprintf(&long, "%c%c", digit, digit)
			}
			color = "#" + long.String()
		}
		switch {
		case !hasPos:
			stops[i] = color
		case ramp:
			stops[i] = color + ":" + pos
		default:
			stops[i] = pos + ":" + color
		}
	}
	return strings.Join(stops, ",")
}

func tgradIsHex(s string) bool {
	switch len(s) {
	case 3, 4, 6, 8:
		return strings.Trim(s, "0123456789abcdefABCDEF") == ""
	}
	return false
}

// tgradRamp holds the flags of -lut, checker and grid, which gen tex ramp drew before it was merged into gradient.
type tgradRamp struct {
	gamma     float64
	cells     int
	lineWidth int
	smooth    bool
	gradient  string
}

type tgradRampResult struct {
	clikit.Result
	mediatexsandstone.TexRampReport
	LUT      bool                                     `json:"lut"`
	Gradient *mediatexsandstone.TexRampGradientReport `json:"gradient,omitempty"`
}

func (r *tgradRamp) define(fs *flag.FlagSet) {
	fs.Float64Var(&r.gamma, "exponent", 1.0, "with -lut, falloff curve `exponent` (0.1..8.0; >1 darkens the middle)")
	fs.BoolVar(&r.smooth, "smooth", false, "with -lut, use smoothstep interpolation between the stops instead of linear")
	fs.StringVar(&r.gradient, "gradient", "", "with -lut, also write the ramp's colours as an NSGo Game gradient resource `file` <name>.gradient.yaml, stop for stop, or with extra stops where -exponent or -smooth bends the mix")
	fs.IntVar(&r.cells, "cells", 8, "with -type checker or grid, subdivision `count` per axis (2..128)")
	fs.IntVar(&r.lineWidth, "line-width", 2, "with -type grid, line thickness in `pixels` (1..16)")
}

func (r *tgradRamp) run(a *clikit.IO, out string, asJSON bool, kind, stopsSpec string, width, height int, angle float64) error {
	if err := tgradCheckFloatRange("exponent", r.gamma, 0.1, 8.0); err != nil {
		return err
	}
	if err := tgradCheckIntRange("cells", r.cells, 2, 128); err != nil {
		return err
	}
	if err := tgradCheckIntRange("line-width", r.lineWidth, 1, 16); err != nil {
		return err
	}
	stops, err := mediatexsandstone.ParseTexRampStops(tgradStops(stopsSpec, true))
	if err != nil {
		return clikit.Usagef("-stops: %v", err)
	}
	if r.gradient != "" {
		if _, ok := mediatexsandstone.TexRampGradientName(r.gradient); !ok {
			return clikit.Usagef("-gradient %q must be named <name>.gradient.yaml", r.gradient)
		}
	}
	opts := mediatexsandstone.TexRampOptions{
		Type:      mediatexsandstone.TexRampType(kind),
		Width:     width,
		Height:    height,
		Stops:     stops,
		AngleDeg:  angle,
		Gamma:     r.gamma,
		Cells:     r.cells,
		LineWidth: r.lineWidth,
		Smooth:    r.smooth,
	}

	report, err := mediatexsandstone.GenerateTexRampFile(out, opts)
	if err != nil {
		return err
	}
	doc := tgradRampResult{
		Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texgradient"},
		TexRampReport: report,
		LUT:           !slices.Contains(tgradPatterns, kind),
	}
	if r.gradient != "" {
		g, err := mediatexsandstone.WriteTexRampGradient(r.gradient, opts)
		if err != nil {
			return err
		}
		doc.Gradient = &g
	}
	if !asJSON {
		if doc.LUT {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, lut, stops=%d, angle=%.1f, exponent=%.2f)\n",
				report.Output, report.Width, report.Height, report.Type, report.StopCount, report.AngleDeg, report.Gamma)
		} else {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, cells=%d)\n", report.Output, report.Width, report.Height, report.Type, r.cells)
		}
		if grad := doc.Gradient; grad != nil {
			how := "stop for stop"
			if !grad.Exact {
				how = "resampled for " + grad.Resampled
			}
			fmt.Fprintf(a.Stdout, "%s (%d stops %s, max error %d levels)\n", grad.File, grad.Stops, how, grad.MaxError)
		}
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}
