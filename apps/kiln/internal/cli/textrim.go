package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var textrimCommand = &command{
	name:    "textrim",
	summary: "Auto-crop transparent or solid-color margins from sprites and UI icons with padding, canvas snapping, and pivot reporting",
	define:  ttrmDefine,
}

type ttrmResult struct {
	result
	media.TexTrimReport
}

func ttrmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		in             string
		out            string
		mode           string
		alphaThreshold int
		bgColor        string
		tolerance      int
		padding        int
		square         bool
		even           bool
		pot            bool
		asJSON         bool
	)

	fs.StringVar(&in, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&out, "out", "", "output PNG `file` (required)")
	fs.StringVar(&mode, "mode", media.TexTrimModeAlpha, "trim `mode`: alpha or color")
	fs.IntVar(&alphaThreshold, "alpha-threshold", 0, "alpha cutoff `value` in [0, 254] for alpha mode; pixels with alpha <= threshold are trimmed")
	fs.StringVar(&bgColor, "bg-color", "", "background hex `color` (#RRGGBB or #RGB) for color mode; defaults to top-left pixel when empty")
	fs.IntVar(&tolerance, "tolerance", 0, "per-channel RGB `tolerance` in [0, 255] for color mode")
	fs.IntVar(&padding, "padding", 0, "uniform transparent border in `pixels` (>= 0) around the trimmed sprite")
	fs.BoolVar(&square, "square", false, "expand trimmed canvas symmetrically to max(w, h) x max(w, h), centered")
	fs.BoolVar(&even, "even", false, "round output width and height up to even numbers")
	fs.BoolVar(&pot, "pot", false, "round output width and height up to the next power of two, centered")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("textrim takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(in) == "" {
			return usagef("textrim needs -in <input-image>")
		}
		if strings.TrimSpace(out) == "" {
			return usagef("textrim needs -out <output.png>")
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		if normMode != media.TexTrimModeAlpha && normMode != media.TexTrimModeColor {
			return usagef("-mode must be %q or %q, got %q", media.TexTrimModeAlpha, media.TexTrimModeColor, mode)
		}
		if alphaThreshold < 0 || alphaThreshold > 254 {
			return usagef("-alpha-threshold must be between 0 and 254, got %d", alphaThreshold)
		}
		if tolerance < 0 || tolerance > 255 {
			return usagef("-tolerance must be between 0 and 255, got %d", tolerance)
		}
		if padding < 0 {
			return usagef("-padding must be >= 0, got %d", padding)
		}

		opts := media.DefaultTexTrimOptions()
		opts.Mode = normMode
		opts.AlphaThreshold = alphaThreshold
		opts.BgColor = strings.TrimSpace(bgColor)
		opts.Tolerance = tolerance
		opts.Padding = padding
		opts.Square = square
		opts.Even = even
		opts.PowerOfTwo = pot

		report, err := media.TexTrimFile(in, out, opts)
		if err != nil {
			return err
		}

		doc := ttrmResult{
			result:        result{Version: jsonVersion, Command: "textrim"},
			TexTrimReport: report,
		}
		if !asJSON {
			if report.Empty {
				fmt.Fprintf(a.stdout, "%s (%dx%d -> %dx%d, empty, mode=%s)\n",
					report.Output, report.OrigWidth, report.OrigHeight,
					report.OutWidth, report.OutHeight, report.Mode)
			} else {
				fmt.Fprintf(a.stdout, "%s (%dx%d -> %dx%d, trim=%d,%d %dx%d, pivot=%.4f,%.4f, saved=%.1f%%)\n",
					report.Output, report.OrigWidth, report.OrigHeight,
					report.OutWidth, report.OutHeight,
					report.TrimX, report.TrimY, report.TrimWidth, report.TrimHeight,
					report.PivotX, report.PivotY, report.SavedPixelFraction*100.0)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
