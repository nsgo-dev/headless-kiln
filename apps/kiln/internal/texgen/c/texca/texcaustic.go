package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcausticCommand = &clikit.Command{
	Name:    "texcaustic",
	Summary: "Synthesize seamless tileable underwater and glass light-caustics textures with optional RGB chromatic dispersion",
	Define:  tcstDefine,
}

type tcstResult struct {
	clikit.Result
	mediaexr.TexCausticReport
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

	fs.IntVar(&width, "width", mediaexr.DefaultTexCausticWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCausticDim, mediaexr.MaxTexCausticDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCausticHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCausticDim, mediaexr.MaxTexCausticDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCausticDim, mediaexr.MaxTexCausticDim)
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexCausticMode), "caustic synthesis `mode` ("+strings.Join(mediaexr.ListTexCausticModes(), ", ")+")")
	fs.IntVar(&cells, "cells", mediaexr.DefaultTexCausticCells, fmt.Sprintf("periodic cell grid `count` for seamless tiling (%d..%d)", mediaexr.MinTexCausticCells, mediaexr.MaxTexCausticCells))
	fs.Float64Var(&phase, "phase", mediaexr.DefaultTexCausticPhase, "periodic animation `phase` in [0, 1) where 0 and 1 match identically")
	fs.Float64Var(&sharpness, "sharpness", mediaexr.DefaultTexCausticSharpness, fmt.Sprintf("caustic filament contrast `exponent` (%g..%g)", mediaexr.MinTexCausticSharpness, mediaexr.MaxTexCausticSharpness))
	fs.Float64Var(&dispersion, "dispersion", mediaexr.DefaultTexCausticDispersion, fmt.Sprintf("RGB chromatic `offset` used in prism mode (%g..%g)", mediaexr.MinTexCausticDispersion, mediaexr.MaxTexCausticDispersion))
	fs.Float64Var(&brightness, "brightness", mediaexr.DefaultTexCausticBrightness, fmt.Sprintf("caustic intensity `multiplier` (%g..%g)", mediaexr.MinTexCausticBrightness, mediaexr.MaxTexCausticBrightness))
	fs.StringVar(&color, "color", mediaexr.DefaultTexCausticColor, "caustic light `#RRGGBB` hex tint")
	fs.StringVar(&bgColor, "bg-color", mediaexr.DefaultTexCausticBgColor, "deep water background `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCausticSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output caustic texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex caustic takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex caustic requires -o <output.png>")
		}

		mode, err := mediaexr.ParseTexCausticMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcstCheckIntRange("width", width, mediaexr.MinTexCausticDim, mediaexr.MaxTexCausticDim); err != nil {
			return err
		}
		if err := tcstCheckIntRange("height", height, mediaexr.MinTexCausticDim, mediaexr.MaxTexCausticDim); err != nil {
			return err
		}
		if err := tcstCheckIntRange("cells", cells, mediaexr.MinTexCausticCells, mediaexr.MaxTexCausticCells); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if err := tcstCheckFloatRange("sharpness", sharpness, mediaexr.MinTexCausticSharpness, mediaexr.MaxTexCausticSharpness); err != nil {
			return err
		}
		if err := tcstCheckFloatRange("dispersion", dispersion, mediaexr.MinTexCausticDispersion, mediaexr.MaxTexCausticDispersion); err != nil {
			return err
		}
		if err := tcstCheckFloatRange("brightness", brightness, mediaexr.MinTexCausticBrightness, mediaexr.MaxTexCausticBrightness); err != nil {
			return err
		}

		opts := mediaexr.TexCausticOptions{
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

		report, err := mediaexr.GenerateTexCausticFile(out, opts)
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
