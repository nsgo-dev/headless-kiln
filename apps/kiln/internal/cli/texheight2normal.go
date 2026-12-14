package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texheight2normalCommand = &command{
	name:    "texheight2normal",
	summary: "Convert a grayscale heightmap into a tangent-space normal map",
	define:  th2nDefine,
}

type th2nResult struct {
	result
	media.TexHeight2NormalReport
}

func th2nDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		in       string
		out      string
		filter   string
		channel  string
		strength float64
		flipY    bool
		invert   bool
		wrap     bool
		blur     float64
		asJSON   bool
	)
	fs.StringVar(&in, "in", "", "input heightmap `file` (PNG or JPEG, required)")
	fs.StringVar(&out, "out", "", "output 8-bit RGBA PNG normal map `file` (required)")
	fs.StringVar(&filter, "filter", media.TexHeight2NormalFilterSobel, "gradient `filter`: sobel, scharr, prewitt, or central")
	fs.StringVar(&channel, "channel", media.TexHeight2NormalChannelLuma, "height source `channel`: luma, r, g, b, or a")
	fs.Float64Var(&strength, "strength", 2.0, "slope `multiplier` before normalization (> 0)")
	fs.BoolVar(&flipY, "flip-y", false, "flip green channel from OpenGL (+Y up) to DirectX (-Y down)")
	fs.BoolVar(&invert, "invert", false, "invert height values before differentiating")
	fs.BoolVar(&wrap, "wrap", true, "wrap border sampling seamlessly for tileable heightmaps (clamp when false)")
	fs.Float64Var(&blur, "blur", 0, "optional Gaussian pre-smoothing `sigma` in pixels (>= 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texheight2normal takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(in) == "" {
			return usagef("texheight2normal needs -in for the input heightmap")
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texheight2normal needs -out for the output file")
		}

		filterNorm := strings.ToLower(strings.TrimSpace(filter))
		switch filterNorm {
		case media.TexHeight2NormalFilterSobel, media.TexHeight2NormalFilterScharr, media.TexHeight2NormalFilterPrewitt, media.TexHeight2NormalFilterCentral:
		default:
			return usagef("-filter must be sobel, scharr, prewitt, or central, got %q", filter)
		}

		channelNorm := strings.ToLower(strings.TrimSpace(channel))
		switch channelNorm {
		case media.TexHeight2NormalChannelLuma, media.TexHeight2NormalChannelR, media.TexHeight2NormalChannelG, media.TexHeight2NormalChannelB, media.TexHeight2NormalChannelA:
		default:
			return usagef("-channel must be luma, r, g, b, or a, got %q", channel)
		}

		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return usagef("-strength must be > 0, got %v", strength)
		}
		if math.IsNaN(blur) || math.IsInf(blur, 0) || blur < 0 {
			return usagef("-blur must be >= 0, got %v", blur)
		}

		opts := media.DefaultTexHeight2NormalOptions()
		opts.Filter = filterNorm
		opts.Channel = channelNorm
		opts.Strength = strength
		opts.FlipY = flipY
		opts.Invert = invert
		opts.Wrap = wrap
		opts.Blur = blur

		report, err := media.TexHeight2NormalFile(in, out, opts)
		if err != nil {
			return err
		}

		doc := th2nResult{
			result:                 result{Version: jsonVersion, Command: "texheight2normal"},
			TexHeight2NormalReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, filter=%s, channel=%s, strength=%.2f, flipY=%t, wrap=%t, avgZ=%.4f, maxSlope=%.4f)\n",
				report.Output, report.Width, report.Height, report.Filter, report.Channel,
				report.Strength, report.FlipY, report.Wrap, report.AvgZ, report.MaxSlope)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
