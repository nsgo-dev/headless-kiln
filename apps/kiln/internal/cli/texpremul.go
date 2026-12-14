package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texpremulCommand = &command{
	name:    "texpremul",
	summary: "Convert textures between straight and premultiplied alpha, bleed RGB into transparent pixels, or flatten onto a solid matte",
	define:  tprmDefine,
}

type tprmResult struct {
	result
	media.TexPremulReport
}

func tprmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath  string
		outPath string
		modeStr string
		linear  bool
		bleed   int
		bgColor string
		asJSON  bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&modeStr, "mode", media.TexPremulModePremultiply, "alpha `mode`: premultiply, unpremultiply, bleed, or flatten")
	fs.BoolVar(&linear, "linear", false, "perform premultiply, unpremultiply, and flatten in linear light (sRGB <-> linear)")
	fs.IntVar(&bleed, "bleed", 0, "anti-halo RGB dilation `iterations` into alpha==0 pixels (>=0; defaults to 8 in bleed mode)")
	fs.StringVar(&bgColor, "bg-color", "#000000", "matte background `#RRGGBB` color for flatten mode")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texpremul takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texpremul requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texpremul requires -out <output.png>")
		}
		mode, err := media.ParseTexPremulMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if bleed < 0 {
			return usagef("-bleed must be >= 0, got %d", bleed)
		}

		opts := media.DefaultTexPremulOptions()
		opts.Mode = mode
		opts.Linear = linear
		opts.Bleed = bleed
		opts.BgColor = bgColor

		report, err := media.TexPremulFile(inPath, outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "bg-color") {
				return usagef("%v", err)
			}
			return err
		}

		doc := tprmResult{
			result:          result{Version: jsonVersion, Command: "texpremul"},
			TexPremulReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, linear=%t, bleed=%d, transparent=%d, semi=%d, opaque=%d, bled=%d)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Linear, report.Bleed,
				report.TransparentPixels, report.SemiTransparentPixels, report.OpaquePixels, report.BledPixels)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
