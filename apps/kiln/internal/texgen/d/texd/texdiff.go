package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

var TexdiffCommand = &clikit.Command{
	Name:    "texdiff",
	Args:    "<image-a> <image-b>",
	Summary: "Compare two PNG or JPEG images with regression metrics and visual diff output",
	Define:  tdifDefine,
}

type tdifResult struct {
	clikit.Result
	mediacore.TexDiffReport
}

func tdifDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		tol            int
		maxMismatchPct float64
		minPSNR        float64
		amplify        float64
		visualStr      string
		compareAlpha   bool
		strict         bool
		failOnDiff     bool
		out            string
		asJSON         bool
	)
	fs.IntVar(&tol, "tolerance", 3, "per-channel mismatch tolerance `N` (0..255)")
	fs.Float64Var(&maxMismatchPct, "max-mismatch-pct", 0.5, "maximum mismatched pixel percentage `P` (0..100) for pass")
	fs.Float64Var(&minPSNR, "min-psnr", 0, "minimum PSNR in `dB` for pass (0 disables)")
	fs.Float64Var(&amplify, "amplify", 8.0, "visual error amplification `factor` (1..64)")
	fs.StringVar(&visualStr, "visual", string(mediacore.TexDiffVisualHeatmap), "visual diff `mode` (heatmap, abs, overlay, side-by-side or panel, a labelled A | B | DIFF sheet with the mismatched pixels boxed)")
	fs.BoolVar(&compareAlpha, "compare-alpha", false, "include the alpha channel in metrics and mismatch detection")
	fs.BoolVar(&strict, "strict", false, "exit non-zero when the comparison fails thresholds")
	fs.BoolVar(&failOnDiff, "fail-on-diff", false, "exit 1 when any pixel differs beyond -tolerance, whatever -max-mismatch-pct and -min-psnr allow")
	fs.StringVar(&out, "o", "", "optional output PNG `file` for the visual diff image")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clikit.Usagef("texdiff takes two images <image-a> <image-b>, got %d arguments", len(args))
		}
		if tol < 0 || tol > 255 {
			return clikit.Usagef("-tolerance must be between 0 and 255, got %d", tol)
		}
		if err := tdifCheckRange("max-mismatch-pct", maxMismatchPct, 0, 100); err != nil {
			return err
		}
		if math.IsNaN(minPSNR) || math.IsInf(minPSNR, 0) || minPSNR < 0 {
			return clikit.Usagef("-min-psnr must be >= 0 and finite, got %v", minPSNR)
		}
		if err := tdifCheckRange("amplify", amplify, 1.0, 64.0); err != nil {
			return err
		}
		visual, err := mediacore.ParseTexDiffVisual(visualStr)
		if err != nil {
			return clikit.Usagef("-visual: %v", err)
		}

		opts := mediacore.DefaultTexDiffOptions()
		opts.ChannelTol = tol
		opts.MaxMismatchPct = maxMismatchPct
		opts.MinPSNR = minPSNR
		opts.Amplify = amplify
		opts.Visual = visual
		opts.CompareAlpha = compareAlpha

		report, err := mediacore.DiffTextureFiles(args[0], args[1], strings.TrimSpace(out), opts)
		if err != nil {
			return err
		}

		doc := tdifResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texdiff"},
			TexDiffReport: report,
		}
		if failOnDiff && report.MismatchedPixels > 0 {
			doc.Error = fmt.Sprintf("%d of %d pixels differ beyond -tolerance %d (%.4f%%, max channel diff %d, PSNR %.2f dB, bbox %v)",
				report.MismatchedPixels, report.TotalPixels, tol, report.MismatchPct, report.MaxChannelDiff, report.PSNR, report.DiffBBox)
		} else if strict && !report.Pass {
			doc.Error = fmt.Sprintf("regression check failed: %.4f%% mismatched (%d/%d pixels, max channel diff %d, PSNR %.2f dB)",
				report.MismatchPct, report.MismatchedPixels, report.TotalPixels, report.MaxChannelDiff, report.PSNR)
		}
		if !asJSON {
			status := "PASS"
			if !report.Pass {
				status = "FAIL"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mismatch=%.4f%% [%d/%d], maxDiff=%d, MAE=%.4f, RMSE=%.4f, PSNR=%.2f dB)\n",
				status, report.Width, report.Height, report.MismatchPct, report.MismatchedPixels, report.TotalPixels,
				report.MaxChannelDiff, report.MAE, report.RMSE, report.PSNR)
			if report.Output != "" {
				fmt.Fprintln(a.Stdout, report.Output)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdifCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
