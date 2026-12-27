package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgridCommand = &clikit.Command{
	Name:    "texgrid",
	Summary: "Synthesize anti-aliased procedural sci-fi tech-grid, blueprint, polar radar, isometric, and HUD reticle textures",
	Define:  tgrdGridDefine,
}

type tgrdGridResult struct {
	clikit.Result
	mediatexheight2normal.TexGridReport
}

func tgrdGridDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		cells        int
		subdivisions int
		lineWidth    float64
		minorWidth   float64
		glow         float64
		bgColor      string
		majorColor   string
		minorColor   string
		transparent  bool
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexGridWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexGridDim, mediatexheight2normal.MaxTexGridDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexGridHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexGridDim, mediatexheight2normal.MaxTexGridDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexGridDim, mediatexheight2normal.MaxTexGridDim)
	fs.StringVar(&modeStr, "mode", string(mediatexheight2normal.DefaultTexGridMode), "pattern `mode` ("+strings.Join(mediatexheight2normal.ListTexGridModes(), ", ")+"); kiln gen tex crosshair makes aiming reticles")
	fs.IntVar(&cells, "cells", mediatexheight2normal.DefaultTexGridCells, fmt.Sprintf("major cell or polar ring `count` (%d..%d)", mediatexheight2normal.MinTexGridCells, mediatexheight2normal.MaxTexGridCells))
	fs.IntVar(&subdivisions, "subdiv", mediatexheight2normal.DefaultTexGridSubdivisions, fmt.Sprintf("minor subdivisions per major cell or polar spoke `multiplier` (%d..%d)", mediatexheight2normal.MinTexGridSubdivisions, mediatexheight2normal.MaxTexGridSubdivisions))
	fs.Float64Var(&lineWidth, "line-width", mediatexheight2normal.DefaultTexGridLineWidth, fmt.Sprintf("major line thickness in `pixels` (%g..%g)", mediatexheight2normal.MinTexGridLineWidth, mediatexheight2normal.MaxTexGridLineWidth))
	fs.Float64Var(&minorWidth, "minor-width", mediatexheight2normal.DefaultTexGridMinorWidth, fmt.Sprintf("minor line thickness in `pixels` (%g..%g; 0 hides minor lines)", mediatexheight2normal.MinTexGridMinorWidth, mediatexheight2normal.MaxTexGridMinorWidth))
	fs.Float64Var(&glow, "glow", mediatexheight2normal.DefaultTexGridGlow, fmt.Sprintf("soft outer glow halo `radius` in pixels around major lines (%g..%g)", mediatexheight2normal.MinTexGridGlow, mediatexheight2normal.MaxTexGridGlow))
	fs.StringVar(&bgColor, "bg-color", "", "background `#RRGGBB` or #RRGGBBAA hex color (defaults to mode palette, or transparent with -transparent)")
	fs.StringVar(&majorColor, "major", "", "major line `#RRGGBB` or #RRGGBBAA hex color (defaults to mode palette)")
	fs.StringVar(&minorColor, "minor", "", "minor line `#RRGGBB` or #RRGGBBAA hex color (defaults to mode palette)")
	fs.BoolVar(&transparent, "transparent", false, "render on a transparent alpha background for HUD and decal overlays")
	fs.StringVar(&out, "o", "", "output grid texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex grid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex grid requires -o <output.png>")
		}

		mode, err := mediatexheight2normal.ParseTexGridMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tgrdGridCheckIntRange("width", width, mediatexheight2normal.MinTexGridDim, mediatexheight2normal.MaxTexGridDim); err != nil {
			return err
		}
		if err := tgrdGridCheckIntRange("height", height, mediatexheight2normal.MinTexGridDim, mediatexheight2normal.MaxTexGridDim); err != nil {
			return err
		}
		if err := tgrdGridCheckIntRange("cells", cells, mediatexheight2normal.MinTexGridCells, mediatexheight2normal.MaxTexGridCells); err != nil {
			return err
		}
		if err := tgrdGridCheckIntRange("subdiv", subdivisions, mediatexheight2normal.MinTexGridSubdivisions, mediatexheight2normal.MaxTexGridSubdivisions); err != nil {
			return err
		}
		if err := tgrdGridCheckFloatRange("line-width", lineWidth, mediatexheight2normal.MinTexGridLineWidth, mediatexheight2normal.MaxTexGridLineWidth); err != nil {
			return err
		}
		if err := tgrdGridCheckFloatRange("minor-width", minorWidth, mediatexheight2normal.MinTexGridMinorWidth, mediatexheight2normal.MaxTexGridMinorWidth); err != nil {
			return err
		}
		if err := tgrdGridCheckFloatRange("glow", glow, mediatexheight2normal.MinTexGridGlow, mediatexheight2normal.MaxTexGridGlow); err != nil {
			return err
		}

		opts := mediatexheight2normal.TexGridOptions{
			Width:         width,
			Height:        height,
			Mode:          mode,
			Cells:         cells,
			Subdivisions:  subdivisions,
			LineWidth:     lineWidth,
			MinorWidth:    minorWidth,
			MinorWidthSet: true,
			Glow:          glow,
			BgColor:       bgColor,
			MajorColor:    majorColor,
			MinorColor:    minorColor,
			Transparent:   transparent,
		}

		report, err := mediatexheight2normal.GenerateTexGridFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgrdGridResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texgrid"},
			TexGridReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, cells=%d, subdivisions=%d, glow=%.1f, coverage=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Cells, report.Subdivisions, report.Glow, report.LineCoverage)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrdGridCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgrdGridCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
