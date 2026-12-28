package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexlevelsCommand = &clikit.Command{
	Name:    "texlevels",
	Args:    "<input-image>",
	Summary: "Remap PBR texture histogram levels, gamma, auto-contrast and output range",
	Note:    "To grade a color texture, with exposure, white balance, contrast or saturation, use kiln texcolorgrade; to stretch each channel on its own, equalize the histogram or audit albedo limits, use kiln texhist.",
	Define:  clikit.OneInput(tlvlDefine),
}

type tlvlResult struct {
	clikit.Result
	mediatexmagic.TexLevelsReport
}

func tlvlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inBlack  float64
		inWhite  float64
		gamma    float64
		outBlack float64
		outWhite float64
		auto     bool
		autoClip float64
		channel  string
		out      string
		asJSON   bool
	)
	fs.Float64Var(&inBlack, "in-black", 0.0, "input shadow clip point in `[0..1]`")
	fs.Float64Var(&inWhite, "in-white", 1.0, "input highlight clip point in `[0..1]`")
	fs.Float64Var(&gamma, "gamma", 1.0, "midtone gamma `curve` (0.05..10; >1 brightens, <1 darkens)")
	fs.Float64Var(&outBlack, "out-black", 0.0, "output black point in `[0..1]`")
	fs.Float64Var(&outWhite, "out-white", 1.0, "output white point in `[0..1]`")
	fs.BoolVar(&auto, "auto", false, "compute input black and white points from histogram percentiles")
	fs.Float64Var(&autoClip, "auto-clip", 0.01, "tail percentile `fraction` clipped on each end with -auto (0..0.25)")
	fs.StringVar(&channel, "channel", mediatexmagic.TexLevelsChannelRGB, "target `channel` (rgb, r, g, b, a or rgba)")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texlevels takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texlevels needs -o <output-image>")
		}
		if err := clikit.NeedEdit(fs, "in-black", "in-white", "gamma", "out-black", "out-white", "auto"); err != nil {
			return err
		}
		if err := tlvlCheckFlagRange("in-black", inBlack, 0.0, 1.0); err != nil {
			return err
		}
		if err := tlvlCheckFlagRange("in-white", inWhite, 0.0, 1.0); err != nil {
			return err
		}
		if !auto && inBlack >= inWhite {
			return clikit.Usagef("-in-black (%g) must be less than -in-white (%g)", inBlack, inWhite)
		}
		if err := tlvlCheckFlagRange("gamma", gamma, 0.05, 10.0); err != nil {
			return err
		}
		if err := tlvlCheckFlagRange("out-black", outBlack, 0.0, 1.0); err != nil {
			return err
		}
		if err := tlvlCheckFlagRange("out-white", outWhite, 0.0, 1.0); err != nil {
			return err
		}
		if err := tlvlCheckFlagRange("auto-clip", autoClip, 0.0, 0.25); err != nil {
			return err
		}
		ch, err := mediatexmagic.ParseTexLevelsChannel(channel)
		if err != nil {
			return clikit.Usagef("-channel: %v", err)
		}

		opts := mediatexmagic.DefaultTexLevelsOptions()
		opts.InBlack = inBlack
		opts.InWhite = inWhite
		opts.Gamma = gamma
		opts.OutBlack = outBlack
		opts.OutWhite = outWhite
		opts.Auto = auto
		opts.AutoClip = autoClip
		opts.Channel = ch

		report, err := mediatexmagic.ApplyTexLevelsFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tlvlResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texlevels"},
			TexLevelsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, ch=%s, in=[%.3f..%.3f], gamma=%.2f, out=[%.3f..%.3f], mean %.3f->%.3f)\n",
				report.Output, report.Width, report.Height, report.Channel,
				report.ResolvedInBlack, report.ResolvedInWhite, report.Gamma,
				report.OutBlack, report.OutWhite, report.MeanBefore, report.MeanAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlvlCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
