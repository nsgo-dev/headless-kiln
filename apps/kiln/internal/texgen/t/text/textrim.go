package text

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TextrimCommand = &clikit.Command{
	Name:    "textrim",
	Summary: "Auto-crop transparent or solid-color margins from sprites and UI icons with padding, canvas snapping, and pivot reporting",
	Define:  ttrmDefine,
}

type ttrmResult struct {
	clikit.Result
	mediatexwear.TexTrimReport
}

func ttrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.StringVar(&mode, "mode", mediatexwear.TexTrimModeAlpha, "trim `mode`: alpha or color")
	fs.IntVar(&alphaThreshold, "alpha-threshold", 1, "lowest alpha `value` (1..255) a pixel needs to be kept in alpha mode; pixels below it are trimmed")
	fs.StringVar(&bgColor, "bg-color", "", "background hex `color` (#RRGGBB or #RGB) for color mode; defaults to top-left pixel when empty")
	fs.IntVar(&tolerance, "tolerance", 0, "per-channel RGB `tolerance` in [0, 255] for color mode")
	fs.IntVar(&padding, "padding", 0, "uniform transparent border in `pixels` (>= 0) around the trimmed sprite")
	fs.BoolVar(&square, "square", false, "expand trimmed canvas symmetrically to max(w, h) x max(w, h), centered")
	fs.BoolVar(&even, "even", false, "round output width and height up to even numbers")
	fs.BoolVar(&pot, "pow2", false, "round output width and height up to the next power of two, centered")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("textrim takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(in) == "" {
			return clikit.Usagef("textrim needs -in <input-image>")
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("textrim needs -o <output.png>")
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		if normMode != mediatexwear.TexTrimModeAlpha && normMode != mediatexwear.TexTrimModeColor {
			return clikit.Usagef("-mode must be %q or %q, got %q", mediatexwear.TexTrimModeAlpha, mediatexwear.TexTrimModeColor, mode)
		}
		if alphaThreshold < 1 || alphaThreshold > 255 {
			return clikit.Usagef("-alpha-threshold must be between 1 and 255, got %d", alphaThreshold)
		}
		if tolerance < 0 || tolerance > 255 {
			return clikit.Usagef("-tolerance must be between 0 and 255, got %d", tolerance)
		}
		if padding < 0 {
			return clikit.Usagef("-padding must be >= 0, got %d", padding)
		}

		opts := mediatexwear.DefaultTexTrimOptions()
		opts.Mode = normMode
		opts.AlphaThreshold = alphaThreshold
		opts.BgColor = strings.TrimSpace(bgColor)
		opts.Tolerance = tolerance
		opts.Padding = padding
		opts.Square = square
		opts.Even = even
		opts.PowerOfTwo = pot

		report, err := mediatexwear.TexTrimFile(in, out, opts)
		if err != nil {
			return err
		}

		doc := ttrmResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "textrim"},
			TexTrimReport: report,
		}
		if !asJSON {
			if report.Empty {
				fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, empty, mode=%s)\n",
					report.Output, report.OrigWidth, report.OrigHeight,
					report.OutWidth, report.OutHeight, report.Mode)
			} else {
				fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, trim=%d,%d %dx%d, pivot=%.4f,%.4f, saved=%.1f%%)\n",
					report.Output, report.OrigWidth, report.OrigHeight,
					report.OutWidth, report.OutHeight,
					report.TrimX, report.TrimY, report.TrimWidth, report.TrimHeight,
					report.PivotX, report.PivotY, report.SavedPixelFraction*100.0)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
