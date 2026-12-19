package texcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexcrtCommand = &clikit.Command{
	Name:    "texcrt",
	Summary: "Apply retro CRT barrel curvature, scanlines, RGB phosphor grille, chromatic aberration, and vignette to a screen texture",
	Define:  tcrtDefine,
}

type tcrtResult struct {
	clikit.Result
	mediatexdelight.TexCRTReport
}

func tcrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexdelight.DefaultTexCRTOptions()
	var (
		inPath        string
		outPath       string
		curvature     float64
		scanlines     float64
		scanlinePitch float64
		phosphor      float64
		chromatic     float64
		vignette      float64
		brightness    float64
		asJSON        bool
	)

	fs.StringVar(&inPath, "in", "", "input screen or monitor texture `file` (required)")
	fs.StringVar(&outPath, "out", "", "output opaque 8-bit RGBA PNG `file` (required)")
	fs.Float64Var(&curvature, "curvature", defaults.Curvature, "CRT barrel distortion `strength` in [0, 1] (0 for flat screen)")
	fs.Float64Var(&scanlines, "scanlines", defaults.Scanlines, "horizontal scanline darkening `depth` in [0, 1]")
	fs.Float64Var(&scanlinePitch, "scanline-pitch", defaults.ScanlinePitch, "pixels per scanline `period` (>= 1.0)")
	fs.Float64Var(&phosphor, "phosphor", defaults.Phosphor, "RGB vertical aperture-grille phosphor `strength` in [0, 1]")
	fs.Float64Var(&chromatic, "chromatic", defaults.Chromatic, "radial horizontal R/B chromatic aberration `offset` in pixels [0, 16]")
	fs.Float64Var(&vignette, "vignette", defaults.Vignette, "CRT tube corner darkening `strength` in [0, 1]")
	fs.Float64Var(&brightness, "brightness", defaults.Brightness, "gain `multiplier` in (0, 4] to compensate for scanline/phosphor attenuation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcrt takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texcrt requires -in <input-file>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texcrt requires -out <output-file>")
		}

		if err := tcrtCheckRange("curvature", curvature, 0, 1); err != nil {
			return err
		}
		if err := tcrtCheckRange("scanlines", scanlines, 0, 1); err != nil {
			return err
		}
		if math.IsNaN(scanlinePitch) || math.IsInf(scanlinePitch, 0) || scanlinePitch < 1.0 {
			return clikit.Usagef("-scanline-pitch must be >= 1.0, got %v", scanlinePitch)
		}
		if err := tcrtCheckRange("phosphor", phosphor, 0, 1); err != nil {
			return err
		}
		if err := tcrtCheckRange("chromatic", chromatic, 0, 16); err != nil {
			return err
		}
		if err := tcrtCheckRange("vignette", vignette, 0, 1); err != nil {
			return err
		}
		if math.IsNaN(brightness) || math.IsInf(brightness, 0) || brightness <= 0 || brightness > 4 {
			return clikit.Usagef("-brightness must be in (0, 4], got %v", brightness)
		}

		opts := mediatexdelight.TexCRTOptions{
			Curvature:     curvature,
			Scanlines:     scanlines,
			ScanlinePitch: scanlinePitch,
			Phosphor:      phosphor,
			Chromatic:     chromatic,
			Vignette:      vignette,
			Brightness:    brightness,
		}

		report, err := mediatexdelight.TexCRTFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tcrtResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texcrt"},
			TexCRTReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, curvature=%.2f, scanlines=%.2f, phosphor=%.2f, chromatic=%.2f, bezel=%d, luma=%.4f->%.4f)\n",
				report.Output, report.Width, report.Height,
				report.Curvature, report.Scanlines, report.Phosphor, report.Chromatic,
				report.BezelPixels, report.MeanLumaBefore, report.MeanLumaAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrtCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
