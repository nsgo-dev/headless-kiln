package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texgammaCommand = &command{
	name:    "texgamma",
	args:    "<input-image>",
	summary: "Convert texture color spaces and transfer functions (IEC 61966-2-1 sRGB/linear, power gamma, linear EV exposure, Rec.709 luma, Rec.709-to-sRGB)",
	define:  tgamDefine,
}

type tgamResult struct {
	result
	media.TexGammaReport
}

func tgamDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		opStr         string
		gamma         float64
		ev            float64
		preserveAlpha bool
		out           string
		asJSON        bool
	)

	fs.StringVar(&opStr, "op", string(media.TexGammaSRGBToLinear), "color-space `operation`: srgb-to-linear, linear-to-srgb, pow, exposure, luma or rec709-to-srgb")
	fs.Float64Var(&gamma, "gamma", 2.2, "power-law `exponent` (0.05..10.0) for -op pow")
	fs.Float64Var(&ev, "ev", 0.0, "exposure `stops` (-10..10) applied in linear light for -op exposure")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the input alpha channel unchanged (false sets output alpha to 255)")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texgamma takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texgamma needs -o <output-image>")
		}
		op, err := media.ParseTexGammaOp(opStr)
		if err != nil {
			return usagef("%v", err)
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma < 0.05 || gamma > 10.0 {
			return usagef("-gamma must be between 0.05 and 10.0, got %v", gamma)
		}
		if math.IsNaN(ev) || math.IsInf(ev, 0) || ev < -10.0 || ev > 10.0 {
			return usagef("-ev must be between -10 and 10, got %v", ev)
		}

		opts := media.DefaultTexGammaOptions()
		opts.Op = op
		opts.Gamma = gamma
		opts.EV = ev
		opts.PreserveAlpha = preserveAlpha

		report, err := media.ConvertTextureGammaFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tgamResult{
			result:         result{Version: jsonVersion, Command: "texgamma"},
			TexGammaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, op=%s, luma=%.4f->%.4f)\n",
				report.Output, report.Width, report.Height, report.Op,
				report.MeanLumaBefore, report.MeanLumaAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
