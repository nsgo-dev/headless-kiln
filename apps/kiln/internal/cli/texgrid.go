package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texgridCommand = &command{
	name:    "texgrid",
	summary: "Synthesize anti-aliased procedural sci-fi tech-grid, blueprint, polar radar, isometric, and HUD reticle textures",
	define:  tgrdGridDefine,
}

type tgrdGridResult struct {
	result
	media.TexGridReport
}

func tgrdGridDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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

	fs.IntVar(&width, "width", media.DefaultTexGridWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexGridDim, media.MaxTexGridDim))
	fs.IntVar(&height, "height", media.DefaultTexGridHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexGridDim, media.MaxTexGridDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexGridMode), "pattern `mode` ("+strings.Join(media.ListTexGridModes(), ", ")+")")
	fs.IntVar(&cells, "cells", media.DefaultTexGridCells, fmt.Sprintf("major cell or polar ring `count` (%d..%d)", media.MinTexGridCells, media.MaxTexGridCells))
	fs.IntVar(&subdivisions, "subdivisions", media.DefaultTexGridSubdivisions, fmt.Sprintf("minor subdivisions per major cell or polar spoke `multiplier` (%d..%d)", media.MinTexGridSubdivisions, media.MaxTexGridSubdivisions))
	fs.Float64Var(&lineWidth, "line-width", media.DefaultTexGridLineWidth, fmt.Sprintf("major line thickness in `pixels` (%g..%g)", media.MinTexGridLineWidth, media.MaxTexGridLineWidth))
	fs.Float64Var(&minorWidth, "minor-width", media.DefaultTexGridMinorWidth, fmt.Sprintf("minor line thickness in `pixels` (%g..%g; 0 hides minor lines)", media.MinTexGridMinorWidth, media.MaxTexGridMinorWidth))
	fs.Float64Var(&glow, "glow", media.DefaultTexGridGlow, fmt.Sprintf("soft outer glow halo `radius` in pixels around major lines (%g..%g)", media.MinTexGridGlow, media.MaxTexGridGlow))
	fs.StringVar(&bgColor, "bg", "", "background `#RRGGBB` or `#RRGGBBAA` hex color (defaults to mode palette, or transparent with -transparent)")
	fs.StringVar(&majorColor, "major", "", "major line `#RRGGBB` or `#RRGGBBAA` hex color (defaults to mode palette)")
	fs.StringVar(&minorColor, "minor", "", "minor line `#RRGGBB` or `#RRGGBBAA` hex color (defaults to mode palette)")
	fs.BoolVar(&transparent, "transparent", false, "render on a transparent alpha background for HUD and decal overlays")
	fs.StringVar(&out, "o", "", "output grid texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texgrid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texgrid requires -o <output.png>")
		}

		mode, err := media.ParseTexGridMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if err := tgrdGridCheckIntRange("width", width, media.MinTexGridDim, media.MaxTexGridDim); err != nil {
			return err
		}
		if err := tgrdGridCheckIntRange("height", height, media.MinTexGridDim, media.MaxTexGridDim); err != nil {
			return err
		}
		if err := tgrdGridCheckIntRange("cells", cells, media.MinTexGridCells, media.MaxTexGridCells); err != nil {
			return err
		}
		if err := tgrdGridCheckIntRange("subdivisions", subdivisions, media.MinTexGridSubdivisions, media.MaxTexGridSubdivisions); err != nil {
			return err
		}
		if err := tgrdGridCheckFloatRange("line-width", lineWidth, media.MinTexGridLineWidth, media.MaxTexGridLineWidth); err != nil {
			return err
		}
		if err := tgrdGridCheckFloatRange("minor-width", minorWidth, media.MinTexGridMinorWidth, media.MaxTexGridMinorWidth); err != nil {
			return err
		}
		if err := tgrdGridCheckFloatRange("glow", glow, media.MinTexGridGlow, media.MaxTexGridGlow); err != nil {
			return err
		}

		opts := media.TexGridOptions{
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

		report, err := media.GenerateTexGridFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgrdGridResult{
			result:        result{Version: jsonVersion, Command: "texgrid"},
			TexGridReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, cells=%d, subdivisions=%d, glow=%.1f, coverage=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Cells, report.Subdivisions, report.Glow, report.LineCoverage)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tgrdGridCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgrdGridCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
