package texbo

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexboundsCommand = &clikit.Command{
	Name:    "texbounds",
	Args:    "<input-image>",
	Summary: "Audit texture alpha bounds, recommend alpha mode and trim transparent borders",
	Define:  tbndDefine,
}

type tbndResult struct {
	clikit.Result
	mediatexpack.TexBoundsReport
}

func tbndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		alphaThreshold int
		margin         int
		pow2           bool
		square         bool
		out            string
		asJSON         bool
	)
	fs.IntVar(&alphaThreshold, "alpha-threshold", 0, "alpha cutoff `value` (0..254); pixels with A > threshold count as visible")
	fs.IntVar(&margin, "margin", 0, "transparent border padding in `pixels` (0..256) around the trimmed bounding box when writing -o")
	fs.BoolVar(&pow2, "pow2", false, "expand trimmed canvas centered up to the next power-of-two width and height when writing -o")
	fs.BoolVar(&square, "square", false, "pad trimmed canvas centered to a square (max(w,h) x max(w,h)) when writing -o")
	fs.StringVar(&out, "o", "", "optional output PNG `file` for the trimmed texture")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texbounds takes one image <input-image>, got %d arguments", len(args))
		}
		if alphaThreshold < 0 || alphaThreshold > 254 {
			return clikit.Usagef("-alpha-threshold must be between 0 and 254, got %d", alphaThreshold)
		}
		if margin < 0 || margin > 256 {
			return clikit.Usagef("-margin must be between 0 and 256, got %d", margin)
		}

		opts := mediatexpack.TexBoundsOptions{
			AlphaThreshold: uint8(alphaThreshold),
			Margin:         margin,
			Pow2:           pow2,
			Square:         square,
		}

		report, err := mediatexpack.AnalyzeTextureBoundsFile(args[0], strings.TrimSpace(out), opts)
		if err != nil {
			return err
		}

		doc := tbndResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texbounds"},
			TexBoundsReport: report,
		}
		if !asJSON {
			if report.HasContent {
				fmt.Fprintf(a.Stdout, "%dx%d -> bbox (%d,%d %dx%d) trimmed %dx%d, alpha=%s, occupied=%.1f%%, wasted=%.1f%%, savings=%.1f%%\n",
					report.Width, report.Height,
					report.BBox.X, report.BBox.Y, report.BBox.W, report.BBox.H,
					report.TrimmedWidth, report.TrimmedHeight,
					report.RecommendedAlphaMode,
					report.OccupiedPct, report.WastedAreaPct, report.PixelSavingsPct)
			} else {
				fmt.Fprintf(a.Stdout, "%dx%d -> empty (no pixels above alpha %d), alpha=%s, wasted=%.1f%%\n",
					report.Width, report.Height, alphaThreshold,
					report.RecommendedAlphaMode, report.WastedAreaPct)
			}
			if report.Output != "" {
				fmt.Fprintln(a.Stdout, report.Output)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
