package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgammaCommand = &clikit.Command{
	Name:    "texgamma",
	Args:    "<input-image>",
	Summary: "Convert texture color spaces and transfer functions (IEC 61966-2-1 sRGB/linear, power gamma, linear EV exposure, Rec.709-to-sRGB)",
	Define:  tgamDefine,
}

type tgamResult struct {
	clikit.Result
	mediatexheight2normal.TexGammaReport
}

func tgamDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		opStr         string
		gamma         float64
		ev            float64
		preserveAlpha bool
		out           string
		asJSON        bool
	)

	fs.StringVar(&opStr, "op", string(mediatexheight2normal.TexGammaSRGBToLinear), "color-space `operation`: srgb-to-linear, linear-to-srgb, pow, exposure or rec709-to-srgb")
	fs.Float64Var(&gamma, "exponent", 2.2, "power-law `exponent` (0.05..10.0, out = c^exponent) for -op pow")
	fs.Float64Var(&ev, "ev", 0.0, "exposure `stops` (-10..10) applied in linear light for -op exposure")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the input alpha channel unchanged (false sets output alpha to 255)")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texgamma takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texgamma needs -o <output-image>")
		}
		if s := strings.ToLower(strings.TrimSpace(opStr)); s == "luma" || s == "rgb-to-luma" {
			return clikit.Usagef("-op %s was removed: kiln texgrayscale -in %s -o <output.png> writes the same Rec.709 luma", opStr, args[0])
		}
		op, err := mediatexheight2normal.ParseTexGammaOp(opStr)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma < 0.05 || gamma > 10.0 {
			return clikit.Usagef("-exponent must be between 0.05 and 10.0, got %v", gamma)
		}
		if math.IsNaN(ev) || math.IsInf(ev, 0) || ev < -10.0 || ev > 10.0 {
			return clikit.Usagef("-ev must be between -10 and 10, got %v", ev)
		}

		opts := mediatexheight2normal.DefaultTexGammaOptions()
		opts.Op = op
		opts.Gamma = gamma
		opts.EV = ev
		opts.PreserveAlpha = preserveAlpha

		report, err := mediatexheight2normal.ConvertTextureGammaFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tgamResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texgamma"},
			TexGammaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, op=%s, luma=%.4f->%.4f)\n",
				report.Output, report.Width, report.Height, report.Op,
				report.MeanLumaBefore, report.MeanLumaAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
