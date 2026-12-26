package texse

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexseamlessCommand = &clikit.Command{
	Name:    "texseamless",
	Args:    "<input-image>",
	Summary: "Make textures seamlessly tileable or audit border seam error",
	Define:  clikit.OneInput(tsmlDefine),
}

type tsmlResult struct {
	clikit.Result
	mediatexspecaa.TexSeamReport
}

func tsmlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr    string
		overlap    float64
		axisStr    string
		audit      bool
		sharpness  float64
		highPass   float64
		doubleSize bool
		centerSeam bool
		shiftX     float64
		shiftY     float64
		pxX        int
		pxY        int
		out        string
		asJSON     bool
	)
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.TexSeamBlend), "seamless synthesis `mode`: blend (half-offset cross-blend), mirror (mirror fold), edge (border feather) or offset (toroidal roll that moves the seam inside the tile, without blending)")
	fs.Float64Var(&overlap, "overlap", 0.25, "border feathering overlap `fraction` (0.05..0.5)")
	fs.StringVar(&axisStr, "axis", "xy", "tiling `axis` (xy, x or y)")
	fs.Float64Var(&sharpness, "sharpness", 1.0, "blend and edge transition curve `sharpness` (> 0; above 1 steepens the raised cosine, below 1 softens it)")
	fs.Float64Var(&highPass, "high-pass", 0, "even out low-frequency lighting before tiling: 0 disables it, up to 1 is the `strength` with a blur radius of a quarter of the shorter side, and above 1 is the blur radius in pixels")
	fs.BoolVar(&doubleSize, "double-size", false, "with -mode mirror, write the image beside its mirror copies, twice the size on each tiling axis, instead of folding it into the input size")
	fs.BoolVar(&centerSeam, "center-seam", false, "roll the result by half a tile on each tiling axis so the healed seam sits in the middle for inspection")
	fs.Float64Var(&shiftX, "shift-x", 0.5, "with -mode offset, horizontal roll as a `fraction` of the width in [0, 1)")
	fs.Float64Var(&shiftY, "shift-y", 0.5, "with -mode offset, vertical roll as a `fraction` of the height in [0, 1)")
	fs.IntVar(&pxX, "px-x", 0, "with -mode offset, horizontal roll in `pixels`, replacing -shift-x")
	fs.IntVar(&pxY, "px-y", 0, "with -mode offset, vertical roll in `pixels`, replacing -shift-y")
	fs.BoolVar(&audit, "audit", false, "measure border seam error without writing an output image")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required unless -audit)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texseamless takes one input image, got %d arguments", len(args))
		}
		if !audit && strings.TrimSpace(out) == "" {
			return clikit.Usagef("texseamless needs -o <output-image> unless -audit is set")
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
		if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness <= 0 {
			return clikit.Usagef("-sharpness must be greater than 0, got %v", sharpness)
		}
		if math.IsNaN(highPass) || math.IsInf(highPass, 0) || highPass < 0 {
			return clikit.Usagef("-high-pass must be >= 0, got %v", highPass)
		}
		for _, f := range []struct {
			name string
			v    float64
		}{{"shift-x", shiftX}, {"shift-y", shiftY}} {
			if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < 0 || f.v >= 1 {
				return clikit.Usagef("-%s must be in [0, 1), got %v", f.name, f.v)
			}
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if audit {
			for _, name := range []string{"sharpness", "high-pass", "double-size", "center-seam", "shift-x", "shift-y", "px-x", "px-y"} {
				if set[name] {
					return clikit.Usagef("-%s changes the output image, which -audit does not write", name)
				}
			}
		}
		if doubleSize && mode != mediatexspecaa.TexSeamMirror {
			return clikit.Usagef("-double-size needs -mode mirror")
		}
		if mode != mediatexspecaa.TexSeamOffset {
			for _, name := range []string{"shift-x", "shift-y", "px-x", "px-y"} {
				if set[name] {
					return clikit.Usagef("-%s needs -mode offset", name)
				}
			}
		}

		opts := mediatexspecaa.DefaultTexSeamOptions()
		opts.Mode = mode
		opts.Overlap = overlap
		opts.Axis = axis
		opts.AuditOnly = audit
		opts.Sharpness = sharpness
		opts.HighPass = highPass
		opts.DoubleSize = doubleSize
		opts.CenterSeam = centerSeam
		opts.ShiftX, opts.ShiftY, opts.ShiftSet = shiftX, shiftY, true
		opts.PxX, opts.PxXSet = pxX, set["px-x"]
		opts.PxY, opts.PxYSet = pxY, set["px-y"]

		report, err := mediatexspecaa.MakeSeamlessFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tsmlResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texseamless"},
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
