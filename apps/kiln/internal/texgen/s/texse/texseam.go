package texse

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexseamCommand = &clikit.Command{
	Name:    "texseam",
	Args:    "<input-image>",
	Summary: "Make textures seamlessly tileable or audit border seam error",
	Define:  tsmlDefine,
}

type tsmlResult struct {
	clikit.Result
	mediatexspecaa.TexSeamReport
}

func tsmlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr string
		overlap float64
		axisStr string
		audit   bool
		out     string
		asJSON  bool
	)
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.TexSeamBlend), "seamless synthesis `mode` (blend, mirror or edge)")
	fs.Float64Var(&overlap, "overlap", 0.25, "border feathering overlap `fraction` (0.05..0.5)")
	fs.StringVar(&axisStr, "axis", "xy", "tiling `axis` (xy, x or y)")
	fs.BoolVar(&audit, "audit", false, "measure border seam error without writing an output image")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required unless -audit)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texseam takes one input image, got %d arguments", len(args))
		}
		if !audit && strings.TrimSpace(out) == "" {
			return clikit.Usagef("texseam needs -o <output-image> unless -audit is set")
		}
		mode, err := mediatexspecaa.ParseTexSeamMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsmlCheckFlagRange("overlap", overlap, 0.05, 0.5); err != nil {
			return err
		}
		axis, err := tsmlParseAxis(axisStr)
		if err != nil {
			return err
		}

		opts := mediatexspecaa.DefaultTexSeamOptions()
		opts.Mode = mode
		opts.Overlap = overlap
		opts.Axis = axis
		opts.AuditOnly = audit

		report, err := mediatexspecaa.MakeSeamlessFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tsmlResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texseam"},
			TexSeamReport: report,
		}
		if !asJSON {
			if audit {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, audit, axis=%s, horiz=%.4f, vert=%.4f, overall=%.4f)\n",
					report.Input, report.Width, report.Height, report.Axis,
					report.Before.HorizSeamMAE, report.Before.VertSeamMAE, report.Before.OverallSeamMAE)
			} else {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, axis=%s, seam %.4f->%.4f, -%.1f%%)\n",
					report.Output, report.Width, report.Height, report.Mode, report.Axis,
					report.Before.OverallSeamMAE, report.After.OverallSeamMAE, report.ReductionPct)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsmlCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tsmlParseAxis(s string) (string, error) {
	axis := strings.ToLower(strings.TrimSpace(s))
	switch axis {
	case "xy", "x", "y":
		return axis, nil
	default:
		return "", clikit.Usagef("-axis must be xy, x or y, got %q", s)
	}
}
