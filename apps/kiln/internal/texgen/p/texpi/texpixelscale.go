package texpi

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpixelscaleCommand = &clikit.Command{
	Name:    "texpixelscale",
	Summary: "Upscale pixel-art sprites and tilesets by integer factors using Nearest, Scale2x/EPX, Scale3x, or Eagle2x",
	Define:  tpxsDefine,
}

type tpxsResult struct {
	clikit.Result
	mediatexpixelscale.TexPixelScaleReport
}

func tpxsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexpixelscale.DefaultTexPixelScaleOptions()
	var (
		inPath  string
		outPath string
		algo    string
		scale   int
		wrap    bool
		asJSON  bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output PNG `file` (required)")
	fs.StringVar(&algo, "algo", defaults.Algo, "upscaling `algorithm`: scale2x, scale3x, eagle2x, or nearest")
	fs.IntVar(&scale, "scale", defaults.Scale, "integer scale `factor` (0 = algo default; 2/4/8 for scale2x/eagle2x, 3/9 for scale3x, 1..16 for nearest)")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "sample borders toroidally for seamlessly tiling pixel-art tilesets")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texpixelscale takes no positional arguments, got %d", len(args))
		}
		inPath = strings.TrimSpace(inPath)
		if inPath == "" {
			return clikit.Usagef("texpixelscale needs -in <input-image>")
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("texpixelscale needs -out <output.png>")
		}

		opts := mediatexpixelscale.TexPixelScaleOptions{
			Algo:  algo,
			Scale: scale,
			Wrap:  wrap,
		}
		if _, _, err := mediatexpixelscale.ValidateTexPixelScaleOptions(opts); err != nil {
			return clikit.Usagef("%v", err)
		}

		report, err := mediatexpixelscale.TexPixelScaleFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tpxsResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texpixelscale"},
			TexPixelScaleReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, algo=%s, scale=%dx, passes=%d, wrap=%t, colors=%d->%d)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.Algo, report.Scale, report.Passes, report.Wrap,
				report.UniqueColorsBefore, report.UniqueColorsAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
