package texsr

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexsrgbCommand = &clikit.Command{
	Name:    "texsrgb",
	Summary: "Convert a texture between sRGB, linear light and Rec.709, apply a gamma curve or an exposure change, or tone map it with ACES Filmic or Reinhard",
	Define:  tsrgDefine,
}

type tsrgResult struct {
	clikit.Result
	mediatexthatch.TexSRGBReport
}

func tsrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath      string
		outPath     string
		mode        string
		gamma       float64
		exposure    float64
		affectAlpha bool
		keepAlpha   bool
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input texture image `file` (required)")
	fs.StringVar(&outPath, "o", "", "output PNG or JPEG `file` (required)")
	fs.StringVar(&mode, "mode", mediatexthatch.TexSRGBModeToLinear, "conversion `mode`: to-linear, to-srgb, gamma (-exponent), exposure (-exposure stops on an sRGB image, in linear light), rec709-to-srgb, aces or reinhard")
	fs.Float64Var(&gamma, "exponent", 2.2, "power-curve `exponent` (> 0, out = c^exponent) for gamma mode")
	fs.Float64Var(&exposure, "exposure", 0, "exposure `stops` in [-10, 10] (light scaled by 2^exposure) for exposure, aces and reinhard modes")
	fs.BoolVar(&affectAlpha, "affect-alpha", false, "also transform the alpha channel instead of preserving it untouched")
	fs.BoolVar(&keepAlpha, "preserve-alpha", true, "keep the alpha channel; false writes an opaque image")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texsrgb takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texsrgb requires -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texsrgb requires -o for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		if !slices.Contains(mediatexthatch.TexSRGBModes(), modeNorm) {
			return clikit.Usagef("-mode must be one of %s, got %q", strings.Join(mediatexthatch.TexSRGBModes(), ", "), mode)
		}
		if affectAlpha && !keepAlpha {
			return clikit.Usagef("-affect-alpha transforms the alpha channel that -preserve-alpha=false drops; give one of them")
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0 {
			return clikit.Usagef("-exponent must be > 0, got %v", gamma)
		}
		if math.IsNaN(exposure) || math.IsInf(exposure, 0) || exposure < -10 || exposure > 10 {
			return clikit.Usagef("-exposure must be in [-10, 10], got %v", exposure)
		}

		opts := mediatexthatch.DefaultTexSRGBOptions()
		opts.Mode = modeNorm
		opts.Gamma = gamma
		opts.Exposure = exposure
		opts.AffectAlpha = affectAlpha
		opts.OpaqueAlpha = !keepAlpha

		report, err := mediatexthatch.TexSRGBFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tsrgResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texsrgb"},
			TexSRGBReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, luma=%.6f->%.6f)\n",
				report.Output, report.Width, report.Height, report.Mode,
				report.MeanLumaBefore, report.MeanLumaAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
