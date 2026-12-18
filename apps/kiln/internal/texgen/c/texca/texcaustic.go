package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcausticCommand = &clikit.Command{
	Name:    "texcaustic",
	Summary: "Synthesize seamless tileable underwater and glass light-caustics textures with optional RGB chromatic dispersion",
	Define:  tcstDefine,
}

type tcstResult struct {
	clikit.Result
	media.TexCausticReport
}

func tcstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		modeStr    string
		cells      int
		phase      float64
		sharpness  float64
		dispersion float64
		brightness float64
		color      string
		bgColor    string
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexCausticWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCausticDim, media.MaxTexCausticDim))
	fs.IntVar(&height, "height", media.DefaultTexCausticHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCausticDim, media.MaxTexCausticDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCausticMode), "caustic synthesis `mode` ("+strings.Join(media.ListTexCausticModes(), ", ")+")")
	fs.IntVar(&cells, "cells", media.DefaultTexCausticCells, fmt.Sprintf("periodic cell grid `count` for seamless tiling (%d..%d)", media.MinTexCausticCells, media.MaxTexCausticCells))
	fs.Float64Var(&phase, "phase", media.DefaultTexCausticPhase, "periodic animation `phase` in [0, 1) where 0 and 1 match identically")
	fs.Float64Var(&sharpness, "sharpness", media.DefaultTexCausticSharpness, fmt.Sprintf("caustic filament contrast `exponent` (%g..%g)", media.MinTexCausticSharpness, media.MaxTexCausticSharpness))
	fs.Float64Var(&dispersion, "dispersion", media.DefaultTexCausticDispersion, fmt.Sprintf("RGB chromatic `offset` used in prism mode (%g..%g)", media.MinTexCausticDispersion, media.MaxTexCausticDispersion))
	fs.Float64Var(&brightness, "brightness", media.DefaultTexCausticBrightness, fmt.Sprintf("caustic intensity `multiplier` (%g..%g)", media.MinTexCausticBrightness, media.MaxTexCausticBrightness))
	fs.StringVar(&color, "color", media.DefaultTexCausticColor, "caustic light `#RRGGBB` hex tint")
	fs.StringVar(&bgColor, "bg", media.DefaultTexCausticBgColor, "deep water background `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexCausticSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output caustic texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcaustic takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcaustic requires -o <output.png>")
		}

		mode, err := media.ParseTexCausticMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcstCheckIntRange("width", width, media.MinTexCausticDim, media.MaxTexCausticDim); err != nil {
			return err
		}
		if err := tcstCheckIntRange("height", height, media.MinTexCausticDim, media.MaxTexCausticDim); err != nil {
			return err
		}
		if err := tcstCheckIntRange("cells", cells, media.MinTexCausticCells, media.MaxTexCausticCells); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if err := tcstCheckFloatRange("sharpness", sharpness, media.MinTexCausticSharpness, media.MaxTexCausticSharpness); err != nil {
			return err
		}
		if err := tcstCheckFloatRange("dispersion", dispersion, media.MinTexCausticDispersion, media.MaxTexCausticDispersion); err != nil {
			return err
		}
		if err := tcstCheckFloatRange("brightness", brightness, media.MinTexCausticBrightness, media.MaxTexCausticBrightness); err != nil {
			return err
		}

		opts := media.TexCausticOptions{
			Width:         width,
			Height:        height,
			Mode:          mode,
			Cells:         cells,
			Phase:         phase,
			Sharpness:     sharpness,
			Dispersion:    dispersion,
			DispersionSet: true,
			Brightness:    brightness,
			Color:         color,
			BgColor:       bgColor,
			Seed:          seed,
		}

		report, err := media.GenerateTexCausticFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcstResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcaustic"},
			TexCausticReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, cells=%d, phase=%.3f, mean=%.4f, peak=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Cells, report.Phase,
				report.MeanIntensity, report.PeakIntensity, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcstCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcstCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
