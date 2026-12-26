package text

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexthresholdCommand = &clikit.Command{
	Name:    "texthreshold",
	Args:    "<input.png>",
	Summary: "Extract binary or soft-feathered masks, alpha cutouts, and duotone ramps from a texture",
	Define:  clikit.OneInput(tthrDefine),
}

type tthrResult struct {
	clikit.Result
	mediatexwear.TexThresholdReport
}

func tthrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		method   string
		channel  string
		output   string
		cutoff   float64
		low      float64
		high     float64
		softness float64
		window   int
		bias     float64
		invert   bool
		fg       string
		bg       string
		out      string
		asJSON   bool
	)

	fs.StringVar(&method, "method", mediatexwear.TexThresholdMethodFixed, "thresholding `method` (fixed, otsu, range, adaptive)")
	fs.StringVar(&channel, "channel", mediatexwear.TexThresholdChannelLuma, "source `channel` (luma, red, green, blue, alpha, saturation)")
	fs.StringVar(&output, "output", mediatexwear.TexThresholdOutputMask, "output `mode` (mask, cutout, duotone)")
	fs.Float64Var(&cutoff, "cutoff", 0.5, "normalized threshold `cutoff` in [0, 1] for fixed mode")
	fs.Float64Var(&low, "low", 0.25, "lower bandpass `bound` in [0, 1) for range mode")
	fs.Float64Var(&high, "high", 0.75, "upper bandpass `bound` in (0, 1] for range mode")
	fs.Float64Var(&softness, "softness", 0.0, "smoothstep feather `width` in [0, 1], centred on the threshold (0 for crisp binary)")
	fs.IntVar(&window, "window", 15, "local neighborhood `width` (odd 3..127) for adaptive mode")
	fs.Float64Var(&bias, "bias", 0.0, "offset `bias` in [-0.5, 0.5] added to local mean in adaptive mode")
	fs.BoolVar(&invert, "invert", false, "invert the resulting mask")
	fs.StringVar(&fg, "fg", "#FFFFFF", "foreground `#RRGGBB` color for duotone output")
	fs.StringVar(&bg, "bg-color", "#000000", "background `#RRGGBB` color for duotone output")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texthreshold takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texthreshold needs -o for the output file")
		}
		switch strings.ToLower(strings.TrimSpace(method)) {
		case mediatexwear.TexThresholdMethodFixed, mediatexwear.TexThresholdMethodOtsu,
			mediatexwear.TexThresholdMethodRange, mediatexwear.TexThresholdMethodAdaptive:
		default:
			return clikit.Usagef("-method must be fixed, otsu, range, or adaptive, got %q", method)
		}
		switch strings.ToLower(strings.TrimSpace(channel)) {
		case mediatexwear.TexThresholdChannelLuma, mediatexwear.TexThresholdChannelRed,
			mediatexwear.TexThresholdChannelGreen, mediatexwear.TexThresholdChannelBlue,
			mediatexwear.TexThresholdChannelAlpha, mediatexwear.TexThresholdChannelSaturation:
		default:
			return clikit.Usagef("-channel must be luma, red, green, blue, alpha, or saturation, got %q", channel)
		}
		switch strings.ToLower(strings.TrimSpace(output)) {
		case mediatexwear.TexThresholdOutputMask, mediatexwear.TexThresholdOutputCutout, mediatexwear.TexThresholdOutputDuotone:
		default:
			return clikit.Usagef("-output must be mask, cutout, or duotone, got %q", output)
		}
		if math.IsNaN(cutoff) || math.IsInf(cutoff, 0) || cutoff < 0 || cutoff > 1 {
			return clikit.Usagef("-cutoff must be in [0, 1], got %v", cutoff)
		}
		if math.IsNaN(low) || math.IsInf(low, 0) || math.IsNaN(high) || math.IsInf(high, 0) ||
			low < 0 || high > 1 || low >= high {
			return clikit.Usagef("-low and -high must satisfy 0 <= low < high <= 1, got low=%v high=%v", low, high)
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0 || softness > 1 {
			return clikit.Usagef("-softness must be in [0, 1], got %v", softness)
		}
		if window < 3 || window > 127 || window%2 == 0 {
			return clikit.Usagef("-window must be an odd integer between 3 and 127, got %d", window)
		}
		if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < -0.5 || bias > 0.5 {
			return clikit.Usagef("-bias must be in [-0.5, 0.5], got %v", bias)
		}
		if !tthrValidHex(fg) {
			return clikit.Usagef("-fg must be a #RRGGBB hex color, got %q", fg)
		}
		if !tthrValidHex(bg) {
			return clikit.Usagef("-bg-color must be a #RRGGBB hex color, got %q", bg)
		}

		opts := mediatexwear.DefaultTexThresholdOptions()
		opts.Method = method
		opts.Channel = channel
		opts.Output = output
		opts.Cutoff = cutoff
		opts.Low = low
		opts.High = high
		opts.Softness = softness
		opts.Window = window
		opts.Bias = bias
		opts.Invert = invert
		opts.FgColor = fg
		opts.BgColor = bg

		report, err := mediatexwear.TexThresholdFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tthrResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texthreshold"},
			TexThresholdReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, method=%s, channel=%s, output=%s, cutoff=%.4f, pass=%.4f, mean=%.4f)\n",
				report.OutputPath, report.Width, report.Height,
				report.Method, report.Channel, report.Output,
				report.ResolvedCutoff, report.PassFraction, report.MeanMask)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tthrValidHex(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
