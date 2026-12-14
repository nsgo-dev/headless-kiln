package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texchannelCommand = &command{
	name:    "texchannel",
	summary: "Swizzle, invert, extract luminance from, or remap RGBA texture channels with expressions and constants",
	define:  tchxDefine,
}

type tchxResult struct {
	result
	media.TexChannelRemapReport
}

func tchxDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath  string
		outPath string
		rExpr   string
		gExpr   string
		bExpr   string
		aExpr   string
		swizzle string
		invert  string
		asJSON  bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&rExpr, "r", "", "output R channel `expr` (default \"r\": r, g, b, a, luma, avg, min, max, constant in [0,1], or 1-/! prefix)")
	fs.StringVar(&gExpr, "g", "", "output G channel `expr` (default \"g\")")
	fs.StringVar(&bExpr, "b", "", "output B channel `expr` (default \"b\")")
	fs.StringVar(&aExpr, "a", "", "output A channel `expr` (default \"a\")")
	fs.StringVar(&swizzle, "swizzle", "", "4-character channel `swizzle` from r,g,b,a,0,1 (e.g. bgra, rrr1, grb1) overriding unset -r/-g/-b/-a")
	fs.StringVar(&invert, "invert", "", "output `channels` from r,g,b,a to invert after mapping (e.g. g, rgb, rgba)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texchannel takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texchannel requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texchannel requires -out <output.png>")
		}

		opts := media.DefaultTexChannelRemapOptions()
		opts.R = rExpr
		opts.G = gExpr
		opts.B = bExpr
		opts.A = aExpr
		opts.Swizzle = swizzle
		opts.Invert = invert

		if err := media.ValidateTexChannelRemapOptions(opts); err != nil {
			return usagef("%s", strings.TrimPrefix(err.Error(), "media: "))
		}

		report, err := media.TexChannelFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tchxResult{
			result:                result{Version: jsonVersion, Command: "texchannel"},
			TexChannelRemapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, rgba=[%s,%s,%s,%s], mean=[%.3f,%.3f,%.3f,%.3f])\n",
				report.Output, report.Width, report.Height,
				report.R, report.G, report.B, report.A,
				report.MeanRGBA[0], report.MeanRGBA[1], report.MeanRGBA[2], report.MeanRGBA[3])
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
