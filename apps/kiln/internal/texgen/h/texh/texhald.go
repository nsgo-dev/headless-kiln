package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexhaldCommand = &clikit.Command{
	Name:    "texhald",
	Summary: "Generate identity 3D LUT strips or Hald CLUTs and apply graded 3D LUTs via trilinear interpolation",
	Define:  thldDefine,
}

type thldResult struct {
	clikit.Result
	mediatexheight2normal.TexHaldReport
}

func thldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr   string
		layoutStr string
		size      int
		level     int
		inPath    string
		lutPath   string
		outPath   string
		strength  float64
		asJSON    bool
	)

	fs.StringVar(&modeStr, "mode", "", "workflow `mode`: identity (generate 3D LUT) or apply (grade image with LUT); defaults to identity when -in is empty, apply when -in and -lut are set")
	fs.StringVar(&layoutStr, "layout", mediatexheight2normal.TexHaldLayoutStrip, "identity LUT `layout`: strip (N*N x N horizontal strip) or hald (L^3 x L^3 square Hald CLUT)")
	fs.IntVar(&size, "size", 16, "cube `size` in [4..64] for strip layout (produces size*size x size, e.g. 16 -> 256x16)")
	fs.IntVar(&level, "level", 8, "Hald CLUT `level` in [2..16] for hald layout (produces level^3 x level^3, e.g. 8 -> 512x512)")
	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` for apply mode")
	fs.StringVar(&lutPath, "lut", "", "3D LUT strip or Hald CLUT PNG `file` for apply mode")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.Float64Var(&strength, "strength", 1.0, "color-grading blend `strength` in [0..1] for apply mode")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texhald takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texhald requires -out <output.png>")
		}

		mode, err := mediatexheight2normal.ParseTexHaldMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %s", strings.TrimPrefix(err.Error(), "media: "))
		}
		hasIn := strings.TrimSpace(inPath) != ""
		hasLUT := strings.TrimSpace(lutPath) != ""
		if mode == "" {
			switch {
			case !hasIn && !hasLUT:
				mode = mediatexheight2normal.TexHaldModeIdentity
			case hasIn && hasLUT:
				mode = mediatexheight2normal.TexHaldModeApply
			default:
				return clikit.Usagef("texhald apply mode requires both -in and -lut (omit both for identity mode)")
			}
		}

		layout, err := mediatexheight2normal.ParseTexHaldLayout(layoutStr)
		if err != nil {
			return clikit.Usagef("-layout: %s", strings.TrimPrefix(err.Error(), "media: "))
		}
		if size < 4 || size > 64 {
			return clikit.Usagef("-size must be in [4, 64], got %d", size)
		}
		if level < 2 || level > 16 {
			return clikit.Usagef("-level must be in [2, 16], got %d", level)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return clikit.Usagef("-strength must be in [0, 1], got %v", strength)
		}
		if mode == mediatexheight2normal.TexHaldModeApply {
			if !hasIn {
				return clikit.Usagef("texhald -mode apply requires -in <input-image>")
			}
			if !hasLUT {
				return clikit.Usagef("texhald -mode apply requires -lut <lut.png>")
			}
		}

		opts := mediatexheight2normal.DefaultTexHaldOptions()
		opts.Mode = mode
		opts.Layout = layout
		opts.Size = size
		opts.Level = level
		opts.Strength = strength

		report, err := mediatexheight2normal.TexHaldFile(inPath, lutPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := thldResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texhald"},
			TexHaldReport: report,
		}
		if !asJSON {
			if report.Mode == mediatexheight2normal.TexHaldModeApply {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, layout=%s, cube=%d, strength=%.3f, meanDeltaRGB=%.6f)\n",
					report.Output, report.Width, report.Height, report.Mode, report.Layout,
					report.CubeSize, report.Strength, report.MeanDeltaRGB)
			} else {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, layout=%s, cube=%d)\n",
					report.Output, report.Width, report.Height, report.Mode, report.Layout, report.CubeSize)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
