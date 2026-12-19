package cmdo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var Outline3dCommand = &clikit.Command{
	Name:    "outline3d",
	Args:    "<input.glb>",
	Summary: "Generate a watertight cel-shaded inverted-hull 3D outline shell around a mesh",
	Define:  out3Define,
}

type out3Result struct {
	clikit.Result
	authormeshcolorbake.Outline3DReport
}

func out3Define(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		thickness float64
		color     string
		shellOnly bool
		weldTol   float64
		out       string
		asJSON    bool
	)
	fs.Float64Var(&thickness, "thickness", authormeshcolorbake.DefaultOutline3DThickness, "outward outline shell inflation in `metres` (> 0)")
	fs.StringVar(&color, "color", authormeshcolorbake.DefaultOutline3DColor, "outline ink hex `color` (#RRGGBB)")
	fs.BoolVar(&shellOnly, "shell-only", false, "output only the inverted outline shell without the original mesh")
	fs.Float64Var(&weldTol, "weld-tol", authormeshcolorbake.DefaultOutline3DWeldTol, "spatial weld tolerance in `metres` for smooth corner normal averaging (> 0)")
	fs.StringVar(&out, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("outline3d takes one input GLB file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("outline3d needs -o <output.glb>")
		}
		if err := out3CheckPositive("thickness", thickness); err != nil {
			return err
		}
		if err := out3CheckPositive("weld-tol", weldTol); err != nil {
			return err
		}
		if _, _, err := authormeshcolorbake.ParseOutline3DColor(color); err != nil {
			return clikit.Usagef("-color: %v", err)
		}

		opts := authormeshcolorbake.DefaultOutline3DOptions()
		opts.Thickness = thickness
		opts.Color = color
		opts.ShellOnly = shellOnly
		opts.WeldTol = weldTol

		report, err := authormeshcolorbake.GenerateOutline3DGLB(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := out3Result{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "outline3d"},
			Outline3DReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (orig %d tris, outline %d tris, total %d tris, thickness %.4g m, color %s, shell-only=%t)\n",
				report.Output, report.OriginalTriangles, report.OutlineTriangles, report.TotalTriangles,
				report.Thickness, report.Color, report.ShellOnly)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func out3CheckPositive(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return clikit.Usagef("-%s must be > 0, got %v", name, v)
	}
	return nil
}
