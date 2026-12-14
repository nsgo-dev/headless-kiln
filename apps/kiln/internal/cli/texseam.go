package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texseamCommand = &command{
	name:    "texseam",
	args:    "<input-image>",
	summary: "Make textures seamlessly tileable or audit border seam error",
	define:  tsmlDefine,
}

type tsmlResult struct {
	result
	media.TexSeamReport
}

func tsmlDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr string
		overlap float64
		axisStr string
		audit   bool
		out     string
		asJSON  bool
	)
	fs.StringVar(&modeStr, "mode", string(media.TexSeamBlend), "seamless synthesis `mode` (blend, mirror or edge)")
	fs.Float64Var(&overlap, "overlap", 0.25, "border feathering overlap `fraction` (0.05..0.5)")
	fs.StringVar(&axisStr, "axis", "xy", "tiling `axis` (xy, x or y)")
	fs.BoolVar(&audit, "audit", false, "measure border seam error without writing an output image")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required unless -audit)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texseam takes one input image, got %d arguments", len(args))
		}
		if !audit && strings.TrimSpace(out) == "" {
			return usagef("texseam needs -o <output-image> unless -audit is set")
		}
		mode, err := media.ParseTexSeamMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if err := tsmlCheckFlagRange("overlap", overlap, 0.05, 0.5); err != nil {
			return err
		}
		axis, err := tsmlParseAxis(axisStr)
		if err != nil {
			return err
		}

		opts := media.DefaultTexSeamOptions()
		opts.Mode = mode
		opts.Overlap = overlap
		opts.Axis = axis
		opts.AuditOnly = audit

		report, err := media.MakeSeamlessFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tsmlResult{
			result:        result{Version: jsonVersion, Command: "texseam"},
			TexSeamReport: report,
		}
		if !asJSON {
			if audit {
				fmt.Fprintf(a.stdout, "%s (%dx%d, audit, axis=%s, horiz=%.4f, vert=%.4f, overall=%.4f)\n",
					report.Input, report.Width, report.Height, report.Axis,
					report.Before.HorizSeamMAE, report.Before.VertSeamMAE, report.Before.OverallSeamMAE)
			} else {
				fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, axis=%s, seam %.4f->%.4f, -%.1f%%)\n",
					report.Output, report.Width, report.Height, report.Mode, report.Axis,
					report.Before.OverallSeamMAE, report.After.OverallSeamMAE, report.ReductionPct)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tsmlCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tsmlParseAxis(s string) (string, error) {
	axis := strings.ToLower(strings.TrimSpace(s))
	switch axis {
	case "xy", "x", "y":
		return axis, nil
	default:
		return "", usagef("-axis must be xy, x or y, got %q", s)
	}
}
