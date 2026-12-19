package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexcolorblindCommand = &clikit.Command{
	Name:    "texcolorblind",
	Summary: "Simulate color vision deficiency (protanopia, deuteranopia, tritanopia, achromatopsia) or apply Daltonize correction in linear RGB",
	Define:  tcbdDefine,
}

type tcbdResult struct {
	clikit.Result
	mediatexpack.TexColorBlindReport
}

func tcbdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath   string
		outPath  string
		cvdType  string
		mode     string
		severity float64
		asJSON   bool
	)
	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&cvdType, "type", mediatexpack.TexColorBlindTypeDeuteranopia, "deficiency `type`: protanopia, deuteranopia, tritanopia, or achromatopsia")
	fs.StringVar(&mode, "mode", mediatexpack.TexColorBlindModeSimulate, "processing `mode`: simulate (CVD preview) or daltonize (error-redistribution correction)")
	fs.Float64Var(&severity, "severity", 1.0, "deficiency or correction `severity` in [0..1]")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcolorblind takes no positional arguments, got %d (use -in and -out)", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texcolorblind needs -in for the input image")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texcolorblind needs -out for the output PNG file")
		}

		normType, err := mediatexpack.ParseTexColorBlindType(cvdType)
		if err != nil {
			return clikit.Usagef("-type must be protanopia, deuteranopia, tritanopia, or achromatopsia, got %q", cvdType)
		}
		normMode, err := mediatexpack.ParseTexColorBlindMode(mode)
		if err != nil {
			return clikit.Usagef("-mode must be simulate or daltonize, got %q", mode)
		}
		if math.IsNaN(severity) || math.IsInf(severity, 0) || severity < 0 || severity > 1 {
			return clikit.Usagef("-severity must be between 0 and 1, got %v", severity)
		}

		opts := mediatexpack.DefaultTexColorBlindOptions()
		opts.Type = normType
		opts.Mode = normMode
		opts.Severity = severity

		report, err := mediatexpack.TexColorBlindFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tcbdResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texcolorblind"},
			TexColorBlindReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, mode=%s, severity=%.2f, meanRGBDelta=%.4f, maxRGBDelta=%.4f)\n",
				report.Output, report.Width, report.Height, report.Type, report.Mode,
				report.Severity, report.MeanRGBDelta, report.MaxRGBDelta)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
