package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmaskCommand = &clikit.Command{
	Name:    "texmask",
	Args:    "<input-image>",
	Summary: "Shrink or grow the bright or opaque area of a texture by a disk, as a black and white mask",
	Define:  clikit.OneInput(tmskDefine),
}

type tmskResult struct {
	clikit.Result
	mediatexnormal2height.TexMaskReport
}

// tmskMovedModes maps the modes texmask had that another command does to that command and how to call it.
var tmskMovedModes = map[string]string{
	"threshold": "texthreshold: run it with -cutoff for -threshold and -channel for -source, where r is red, g is green and b is blue; -softness S is -softness 2*S, -invert keeps its name and -o must be a .png",
	"sdf":       "texsdf: run it with -channel for -source, luma being texmask's default; -threshold, -spread and -invert keep their names, and values differ by up to half a pixel of distance, since texsdf measures from pixel centres",
	"sobel":     "texedge: run it with -strength 1 -color-edges=false; -invert keeps its name, values may differ by one step, transparent pixels stay transparent, -o must be a .png, and for a -source other than luma first copy that channel into the colour, as kiln texchannel -swizzle aaa1 does for alpha",
}

func tmskDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr   string
		sourceStr string
		threshold float64
		radius    int
		invert    bool
		out       string
		asJSON    bool
	)

	fs.StringVar(&modeStr, "mode", "", "`mode` (required): erode shrinks the area at or over -threshold, dilate grows it")
	fs.StringVar(&sourceStr, "source", "luma", "input channel `source` (luma, alpha, r, g or b)")
	fs.Float64Var(&threshold, "threshold", 0.5, "foreground `threshold` (0..1)")
	fs.IntVar(&radius, "radius", 2, "radius of the disk in `pixels` (1..32)")
	fs.BoolVar(&invert, "invert", false, "invert output mask values")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texmask takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmask needs -o <output-image>")
		}
		if moved := tmskMovedModes[strings.ToLower(strings.TrimSpace(modeStr))]; moved != "" {
			return clikit.Usagef("-mode %s was merged into kiln %s", modeStr, moved)
		}
		if strings.TrimSpace(modeStr) == "" {
			return clikit.Usagef("texmask needs -mode erode or -mode dilate; the sdf mask it drew without -mode is now kiln %s", tmskMovedModes["sdf"])
		}
		mode, err := mediatexnormal2height.ParseTexMaskMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		source, err := mediatexnormal2height.ParseTexMaskSource(sourceStr)
		if err != nil {
			return clikit.Usagef("-source: %v", err)
		}
		if err := tmskCheckFlagRange("threshold", threshold, 0.0, 1.0); err != nil {
			return err
		}
		if radius < 1 || radius > 32 {
			return clikit.Usagef("-radius must be between 1 and 32, got %d", radius)
		}

		opts := mediatexnormal2height.DefaultTexMaskOptions()
		opts.Mode = mode
		opts.Source = source
		opts.Threshold = threshold
		opts.Radius = radius
		opts.Invert = invert

		report, err := mediatexnormal2height.GenerateTextureMaskFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tmskResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texmask"},
			TexMaskReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, source=%s, fg=%.1f%%, mean=%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Source,
				report.ForegroundPct, report.MeanValue)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmskCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
