package texpr

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexpremulCommand = &clikit.Command{
	Name:    "texpremul",
	Summary: "Convert textures between straight and premultiplied alpha, bleed RGB into transparent pixels, or flatten onto a solid matte",
	Define:  tprmDefine,
}

type tprmResult struct {
	clikit.Result
	mediatexsandstone.TexPremulReport
}

func tprmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&modeStr, "mode", mediatexsandstone.TexPremulModePremultiply, "alpha `mode`: premultiply, unpremultiply, bleed, or flatten")
	fs.BoolVar(&linear, "linear", false, "perform premultiply, unpremultiply, and flatten in linear light (sRGB <-> linear)")
	fs.IntVar(&bleed, "bleed", 0, "bleed and unpremultiply modes: anti-halo RGB dilation `iterations` into alpha==0 pixels (>=0; defaults to 8 in bleed mode)")
	fs.StringVar(&bgColor, "bg-color", "#000000", "matte background `#RRGGBB` color for flatten mode")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texpremul takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texpremul requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texpremul requires -out <output.png>")
		}
		mode, err := mediatexsandstone.ParseTexPremulMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if bleed < 0 {
			return clikit.Usagef("-bleed must be >= 0, got %d", bleed)
		}
		if why := mediatexsandstone.TexPremulBleedReason(mode); bleed > 0 && why != "" {
			return clikit.Usagef("-bleed applies to -mode bleed and unpremultiply only, not %s: %s", mode, why)
		}

		opts := mediatexsandstone.DefaultTexPremulOptions()
		opts.Mode = mode
		opts.Linear = linear
		opts.Bleed = bleed
		opts.BgColor = bgColor

		report, err := mediatexsandstone.TexPremulFile(inPath, outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "bg-color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := tprmResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texpremul"},
			TexPremulReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, linear=%t, bleed=%d, transparent=%d, semi=%d, opaque=%d, bled=%d)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Linear, report.Bleed,
				report.TransparentPixels, report.SemiTransparentPixels, report.OpaquePixels, report.BledPixels)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
