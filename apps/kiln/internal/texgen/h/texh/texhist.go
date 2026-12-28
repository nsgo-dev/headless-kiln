package texh

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexhistCommand = &clikit.Command{
	Name:    "texhist",
	Args:    "<input-image>",
	Summary: "Compute texture histograms, audit PBR albedo limits and normalize levels",
	Note:    "To set the levels by hand, or to stretch the channels together so that hues stay, use kiln texlevels.",
	Define:  clikit.OneInput(thstDefine),
}

type thstResult struct {
	clikit.Result
	mediatexmagic.TexHistReport
}

func thstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mapTypeStr string
		pbrMin     int
		pbrMax     int
		fixPBR     bool
		autoLevels bool
		equalize   bool
		strict     bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&mapTypeStr, "type", mediatexmagic.TexHistMapAlbedo, "PBR texture map `type` (albedo, roughness, metallic, ao or generic)")
	fs.IntVar(&pbrMin, "pbr-min", 30, "minimum dielectric albedo sRGB `value` (0..254)")
	fs.IntVar(&pbrMax, "pbr-max", 240, "maximum dielectric albedo sRGB `value` (1..255)")
	fs.BoolVar(&fixPBR, "fix-pbr", false, "clamp out-of-range albedo RGB into [pbr-min, pbr-max] when writing -o")
	fs.BoolVar(&autoLevels, "auto-levels", false, "stretch per-channel [p01, p99] range to [0, 255] when writing -o")
	fs.BoolVar(&equalize, "equalize", false, "apply luminance-preserving CDF histogram equalization when writing -o")
	fs.BoolVar(&strict, "strict", false, "exit non-zero when the PBR histogram audit fails")
	fs.StringVar(&out, "o", "", "optional output PNG or JPEG `file` for the normalized texture")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texhist takes one image <input-image>, got %d arguments", len(args))
		}
		mapType, err := mediatexmagic.ParseTexHistMapType(mapTypeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		if pbrMin < 0 || pbrMin > 254 {
			return clikit.Usagef("-pbr-min must be between 0 and 254, got %d", pbrMin)
		}
		if pbrMax < 1 || pbrMax > 255 {
			return clikit.Usagef("-pbr-max must be between 1 and 255, got %d", pbrMax)
		}
		if pbrMin >= pbrMax {
			return clikit.Usagef("-pbr-min (%d) must be less than -pbr-max (%d)", pbrMin, pbrMax)
		}
		if autoLevels && equalize {
			return clikit.Usagef("-auto-levels and -equalize are mutually exclusive")
		}

		opts := mediatexmagic.DefaultTexHistOptions()
		opts.MapType = mapType
		opts.PBRMinSRGB = pbrMin
		opts.PBRMaxSRGB = pbrMax
		opts.FixPBR = fixPBR
		opts.AutoLevels = autoLevels
		opts.Equalize = equalize

		report, err := mediatexmagic.AnalyzeTextureHistogramFile(args[0], strings.TrimSpace(out), opts)
		if err != nil {
			return err
		}

		doc := thstResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texhist"},
			TexHistReport: report,
		}
		if strict && !report.Pass {
			doc.Error = fmt.Sprintf("pbr histogram audit failed: %s", strings.Join(report.Issues, "; "))
		}
		if !asJSON {
			status := "PASS"
			if !report.Pass {
				status = "FAIL"
			}
			fmt.Fprintf(a.Stdout, "%s (%s %dx%d, luma min=%d p01=%d p50=%d p99=%d max=%d mean=%.1f, dark=%.2f%%, bright=%.2f%%)\n",
				status, report.MapType, report.Width, report.Height,
				report.Luma.Min, report.Luma.P01, report.Luma.P50, report.Luma.P99, report.Luma.Max, report.Luma.Mean,
				report.DarkViolationPct, report.BrightViolationPct)
			for _, issue := range report.Issues {
				fmt.Fprintf(a.Stdout, "  issue: %s\n", issue)
			}
			if report.Output != "" {
				fmt.Fprintln(a.Stdout, report.Output)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
