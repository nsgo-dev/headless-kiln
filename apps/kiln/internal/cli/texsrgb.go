package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texsrgbCommand = &command{
	name:    "texsrgb",
	summary: "Convert a texture between IEC sRGB and linear light, apply custom gamma, or apply ACES Filmic or Reinhard tone mapping",
	define:  tsrgDefine,
}

type tsrgResult struct {
	result
	media.TexSRGBReport
}

func tsrgDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath      string
		outPath     string
		mode        string
		gamma       float64
		exposure    float64
		affectAlpha bool
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input texture image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", media.TexSRGBModeToLinear, "conversion `mode` (to-linear, to-srgb, gamma, aces or reinhard)")
	fs.Float64Var(&gamma, "gamma", 2.2, "power-curve `exponent` (> 0, out = c^gamma) for gamma mode")
	fs.Float64Var(&exposure, "exposure", 0, "linear exposure `stops` in [-6, 6] (scaled by 2^exposure) for aces and reinhard modes")
	fs.BoolVar(&affectAlpha, "affect-alpha", false, "also transform the alpha channel instead of preserving it untouched")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texsrgb takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texsrgb requires -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texsrgb requires -out for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case media.TexSRGBModeToLinear, media.TexSRGBModeToSRGB, media.TexSRGBModeGamma, media.TexSRGBModeACES, media.TexSRGBModeReinhard:
		default:
			return usagef("-mode must be to-linear, to-srgb, gamma, aces or reinhard, got %q", mode)
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0 {
			return usagef("-gamma must be > 0, got %v", gamma)
		}
		if math.IsNaN(exposure) || math.IsInf(exposure, 0) || exposure < -6 || exposure > 6 {
			return usagef("-exposure must be in [-6, 6], got %v", exposure)
		}

		opts := media.DefaultTexSRGBOptions()
		opts.Mode = modeNorm
		opts.Gamma = gamma
		opts.Exposure = exposure
		opts.AffectAlpha = affectAlpha

		report, err := media.TexSRGBFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tsrgResult{
			result:        result{Version: jsonVersion, Command: "texsrgb"},
			TexSRGBReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, luma=%.6f->%.6f)\n",
				report.Output, report.Width, report.Height, report.Mode,
				report.MeanLumaBefore, report.MeanLumaAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
