package texsd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexsdfCommand = &clikit.Command{
	Name:    "texsdf",
	Args:    "<input-image>",
	Summary: "Bake an exact 2D Signed Distance Field (SDF) texture from an alpha or channel mask",
	Define:  clikit.OneInput(tsdfDefine),
}

type tsdfResult struct {
	clikit.Result
	mediasprite.TexSDFReport
}

func tsdfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		channel   string
		mode      string
		threshold float64
		spread    float64
		invert    bool
		tile      bool
		alphaCopy bool
		out       string
		asJSON    bool
	)
	fs.StringVar(&channel, "channel", mediasprite.TexSDFChannelAlpha, "source mask `channel`: alpha, luma (Rec.709), r, g, or b")
	fs.StringVar(&mode, "mode", mediasprite.TexSDFModeSigned, "distance output `mode`: signed (0.5 on boundary), unsigned (exterior halo), or inner (interior bevel)")
	fs.Float64Var(&threshold, "threshold", 0.5, "mask binarization `threshold` in [0..1]")
	fs.Float64Var(&spread, "spread", 16.0, "SDF falloff `radius` in pixels (>0)")
	fs.BoolVar(&invert, "invert", false, "swap inside and outside mask regions")
	fs.BoolVar(&tile, "wrap", false, "enable periodic toroidal wrapping for seamless tileable masks")
	fs.BoolVar(&alphaCopy, "alpha-copy", false, "write the baked SDF into the output alpha channel as well as RGB")
	fs.StringVar(&out, "o", "", "output grayscale RGBA PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texsdf takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texsdf needs -o for the output file")
		}

		ch := strings.ToLower(strings.TrimSpace(channel))
		switch ch {
		case mediasprite.TexSDFChannelAlpha, mediasprite.TexSDFChannelLuma, mediasprite.TexSDFChannelR, mediasprite.TexSDFChannelG, mediasprite.TexSDFChannelB:
		default:
			return clikit.Usagef("-channel must be %q, %q, %q, %q, or %q, got %q",
				mediasprite.TexSDFChannelAlpha, mediasprite.TexSDFChannelLuma, mediasprite.TexSDFChannelR, mediasprite.TexSDFChannelG, mediasprite.TexSDFChannelB, channel)
		}

		m := strings.ToLower(strings.TrimSpace(mode))
		switch m {
		case mediasprite.TexSDFModeSigned, mediasprite.TexSDFModeUnsigned, mediasprite.TexSDFModeInner:
		default:
			return clikit.Usagef("-mode must be %q, %q, or %q, got %q",
				mediasprite.TexSDFModeSigned, mediasprite.TexSDFModeUnsigned, mediasprite.TexSDFModeInner, mode)
		}

		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
			return clikit.Usagef("-threshold must be between 0 and 1, got %v", threshold)
		}
		if math.IsNaN(spread) || math.IsInf(spread, 0) || spread <= 0 {
			return clikit.Usagef("-spread must be greater than 0, got %v", spread)
		}

		opts := mediasprite.DefaultTexSDFOptions()
		opts.Channel = ch
		opts.Mode = m
		opts.Threshold = threshold
		opts.Spread = spread
		opts.Invert = invert
		opts.Tileable = tile
		opts.AlphaCopy = alphaCopy

		report, err := mediasprite.BakeTexSDFFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tsdfResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texsdf"},
			TexSDFReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, channel=%s, mode=%s, spread=%.2f, threshold=%.2f, tile=%t, invert=%t, inside=%.3f, meanSDF=%.3f, minSDF=%.3f, maxSDF=%.3f)\n",
				report.Output, report.Width, report.Height, report.Channel, report.Mode,
				report.Spread, report.Threshold, report.Tileable, report.Invert,
				report.InsideFraction, report.MeanSDF, report.MinSDF, report.MaxSDF)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
