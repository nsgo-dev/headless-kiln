package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texcomicCommand = &command{
	name:    "texcomic",
	args:    "<input-image>",
	summary: "Stylize textures with cel-shaded posterization, Sobel ink contours and rotated halftone dots",
	define:  tcmcDefine,
}

type tcmcResult struct {
	result
	media.TexComicReport
}

func tcmcDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		levels           int
		edgeStrength     float64
		edgeThreshold    float64
		inkColor         string
		halftoneSize     float64
		halftoneAngle    float64
		halftoneStrength float64
		saturation       float64
		preserveAlpha    bool
		out              string
		asJSON           bool
	)
	fs.IntVar(&levels, "levels", 5, "posterization tone bands per `channel` (2..16)")
	fs.Float64Var(&edgeStrength, "edge-strength", 0.85, "dark-ink Sobel contour blend `strength` (0..1)")
	fs.Float64Var(&edgeThreshold, "edge-threshold", 0.2, "Sobel gradient magnitude `cutoff` (0.05..0.95)")
	fs.StringVar(&inkColor, "ink-color", "#101014", "ink contour and halftone dot `#RRGGBB` color")
	fs.Float64Var(&halftoneSize, "halftone-size", 6.0, "Ben-Day halftone cell pitch in `pixels` (0 disables, or 2..32)")
	fs.Float64Var(&halftoneAngle, "halftone-angle", 45.0, "halftone screen rotation in `degrees`")
	fs.Float64Var(&halftoneStrength, "halftone-strength", 0.35, "halftone dot overlay `strength` (0..1)")
	fs.Float64Var(&saturation, "saturation", 1.15, "comic color pop saturation `multiplier` (0..2.5)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the original alpha channel unmodified")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texcomic takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texcomic needs -o <output-image>")
		}
		if levels < 2 || levels > 16 {
			return usagef("-levels must be between 2 and 16, got %d", levels)
		}
		if err := tcmcCheckFlagRange("edge-strength", edgeStrength, 0.0, 1.0); err != nil {
			return err
		}
		if err := tcmcCheckFlagRange("edge-threshold", edgeThreshold, 0.05, 0.95); err != nil {
			return err
		}
		if _, _, _, err := media.ParseTexComicInkColor(inkColor); err != nil {
			return usagef("-ink-color: %v", err)
		}
		if math.IsNaN(halftoneSize) || math.IsInf(halftoneSize, 0) || (halftoneSize != 0 && (halftoneSize < 2.0 || halftoneSize > 32.0)) {
			return usagef("-halftone-size must be 0 or between 2 and 32, got %v", halftoneSize)
		}
		if err := tcmcCheckFinite("halftone-angle", halftoneAngle); err != nil {
			return err
		}
		if err := tcmcCheckFlagRange("halftone-strength", halftoneStrength, 0.0, 1.0); err != nil {
			return err
		}
		if err := tcmcCheckFlagRange("saturation", saturation, 0.0, 2.5); err != nil {
			return err
		}

		opts := media.DefaultTexComicOptions()
		opts.Levels = levels
		opts.EdgeStrength = edgeStrength
		opts.EdgeThreshold = edgeThreshold
		opts.InkColor = inkColor
		opts.HalftoneSize = halftoneSize
		opts.HalftoneAngleDeg = halftoneAngle
		opts.HalftoneStrength = halftoneStrength
		opts.Saturation = saturation
		opts.PreserveAlpha = preserveAlpha

		report, err := media.StylizeComicFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tcmcResult{
			result:         result{Version: jsonVersion, Command: "texcomic"},
			TexComicReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, levels=%d, edges=%d (%.1f%%), halftone=%.1fpx)\n",
				report.Output, report.Width, report.Height, report.Levels,
				report.EdgePixels, report.EdgeCoveragePct, report.HalftoneSize)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tcmcCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcmcCheckFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return usagef("-%s must be finite, got %v", name, v)
	}
	return nil
}
