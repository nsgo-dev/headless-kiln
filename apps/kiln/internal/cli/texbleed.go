package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texbleedCommand = &command{
	name:    "texbleed",
	args:    "<input-image>",
	summary: "Extrude opaque edge RGB colors into transparent pixels while preserving alpha to prevent bilinear and mipmap halos",
	define:  tbldDefine,
}

type tbldResult struct {
	result
	media.TexBleedReport
}

func tbldDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		alphaCutoff   int
		radius        int
		preserveAlpha bool
		tile          bool
		out           string
		asJSON        bool
	)

	fs.IntVar(&alphaCutoff, "alpha-cutoff", 0, "alpha `threshold` (0..254): pixels with alpha <= threshold receive bled RGB")
	fs.IntVar(&radius, "radius", 0, "maximum dilation passes in `pixels` (0 flood-fills the entire transparent region)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the original alpha channel unchanged (false sets bled pixels to A=255 for inspection)")
	fs.BoolVar(&tile, "tile", false, "wrap 8-neighbor lookups across opposite edges for seamless textures")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texbleed takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texbleed needs -o <output-image>")
		}
		if alphaCutoff < 0 || alphaCutoff > 254 {
			return usagef("-alpha-cutoff must be between 0 and 254, got %d", alphaCutoff)
		}
		if radius < 0 {
			return usagef("-radius must be >= 0, got %d", radius)
		}

		opts := media.DefaultTexBleedOptions()
		opts.AlphaCutoff = uint8(alphaCutoff)
		opts.Radius = radius
		opts.PreserveAlpha = preserveAlpha
		opts.Tile = tile

		report, err := media.BleedTextureAlphaFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tbldResult{
			result:         result{Version: jsonVersion, Command: "texbleed"},
			TexBleedReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, cutoff=%d, radius=%d, passes=%d, filled=%d/%d)\n",
				report.Output, report.Width, report.Height, report.AlphaCutoff, report.Radius,
				report.PassesRun, report.PixelsFilled, report.TransparentPixels)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
