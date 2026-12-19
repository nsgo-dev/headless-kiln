package texbl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexblurCommand = &clikit.Command{
	Name:    "texblur",
	Args:    "<input-image>",
	Summary: "Blur or sharpen PBR textures with Gaussian, box, bilateral, directional or unsharp filters",
	Define:  tblrDefine,
}

type tblrResult struct {
	clikit.Result
	mediatexpack.TexBlurReport
}

func tblrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr       string
		radius        float64
		sigmaColor    float64
		angle         float64
		amount        float64
		threshold     float64
		tile          bool
		preserveAlpha bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&modeStr, "mode", string(mediatexpack.TexBlurGaussian), "blur `mode` (gaussian, box, bilateral, directional or unsharp)")
	fs.Float64Var(&radius, "radius", 2.0, "filter radius in `pixels` (0.5..64)")
	fs.Float64Var(&sigmaColor, "sigma-color", 0.15, "range sigma `value` for bilateral mode (0.01..1.0)")
	fs.Float64Var(&angle, "angle", 0.0, "motion blur direction in `degrees` for directional mode")
	fs.Float64Var(&amount, "amount", 1.0, "sharpening `strength` for unsharp mode (0..5.0)")
	fs.Float64Var(&threshold, "threshold", 0.0, "luma `threshold` for unsharp mode (0..1)")
	fs.BoolVar(&tile, "tile", false, "wrap coordinates toroidally so seamless textures stay tileable across borders")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the original alpha channel unmodified")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texblur takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texblur needs -o <output-image>")
		}
		mode, err := mediatexpack.ParseTexBlurMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tblrCheckFlagRange("radius", radius, 0.5, 64.0); err != nil {
			return err
		}
		if err := tblrCheckFlagRange("sigma-color", sigmaColor, 0.01, 1.0); err != nil {
			return err
		}
		if err := tblrCheckFinite("angle", angle); err != nil {
			return err
		}
		if err := tblrCheckFlagRange("amount", amount, 0.0, 5.0); err != nil {
			return err
		}
		if err := tblrCheckFlagRange("threshold", threshold, 0.0, 1.0); err != nil {
			return err
		}

		opts := mediatexpack.DefaultTexBlurOptions()
		opts.Mode = mode
		opts.Radius = radius
		opts.SigmaColor = sigmaColor
		opts.AngleDeg = angle
		opts.Amount = amount
		opts.Threshold = threshold
		opts.Tile = tile
		opts.PreserveAlpha = preserveAlpha

		report, err := mediatexpack.BlurTextureFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tblrResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texblur"},
			TexBlurReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, radius=%.2f, tile=%t, luma %.3f->%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Radius, report.Tile,
				report.MeanLumaBefore, report.MeanLumaAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tblrCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tblrCheckFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	return nil
}
