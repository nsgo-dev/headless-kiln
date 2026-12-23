package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var Texheight2normalCommand = &clikit.Command{
	Name:    "texheight2normal",
	Summary: "Convert a grayscale heightmap into a tangent-space normal map",
	Define:  th2nDefine,
}

type th2nResult struct {
	clikit.Result
	mediatexheight2normal.TexHeight2NormalReport
}

func th2nDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG normal map `file` (required)")
	fs.StringVar(&filter, "filter", mediatexheight2normal.TexHeight2NormalFilterSobel, "gradient `filter`: sobel, scharr, prewitt, or central")
	fs.StringVar(&channel, "channel", mediatexheight2normal.TexHeight2NormalChannelLuma, "height source `channel`: luma, r, g, b, or a")
	fs.Float64Var(&strength, "strength", 2.0, "slope `multiplier` before normalization (> 0)")
	fs.BoolVar(&flipY, "directx", false, "write the normal map in the DirectX convention (-Y, green down) instead of OpenGL's (+Y)")
	fs.BoolVar(&invert, "invert", false, "invert height values before differentiating")
	fs.BoolVar(&wrap, "wrap", true, "wrap border sampling seamlessly for tileable heightmaps (clamp when false)")
	fs.Float64Var(&blur, "blur", 0, "optional Gaussian pre-smoothing `sigma` in pixels (>= 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texheight2normal takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(in) == "" {
			return clikit.Usagef("texheight2normal needs -in for the input heightmap")
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texheight2normal needs -o for the output file")
		}

		filterNorm := strings.ToLower(strings.TrimSpace(filter))
		switch filterNorm {
		case mediatexheight2normal.TexHeight2NormalFilterSobel, mediatexheight2normal.TexHeight2NormalFilterScharr, mediatexheight2normal.TexHeight2NormalFilterPrewitt, mediatexheight2normal.TexHeight2NormalFilterCentral:
		default:
			return clikit.Usagef("-filter must be sobel, scharr, prewitt, or central, got %q", filter)
		}

		channelNorm := strings.ToLower(strings.TrimSpace(channel))
		switch channelNorm {
		case mediatexheight2normal.TexHeight2NormalChannelLuma, mediatexheight2normal.TexHeight2NormalChannelR, mediatexheight2normal.TexHeight2NormalChannelG, mediatexheight2normal.TexHeight2NormalChannelB, mediatexheight2normal.TexHeight2NormalChannelA:
		default:
			return clikit.Usagef("-channel must be luma, r, g, b, or a, got %q", channel)
		}

		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return clikit.Usagef("-strength must be > 0, got %v", strength)
		}
		if math.IsNaN(blur) || math.IsInf(blur, 0) || blur < 0 {
			return clikit.Usagef("-blur must be >= 0, got %v", blur)
		}

		opts := mediatexheight2normal.DefaultTexHeight2NormalOptions()
		opts.Filter = filterNorm
		opts.Channel = channelNorm
		opts.Strength = strength
		opts.FlipY = flipY
		opts.Invert = invert
		opts.Wrap = wrap
		opts.Blur = blur

		report, err := mediatexheight2normal.TexHeight2NormalFile(in, out, opts)
		if err != nil {
			return err
		}

		doc := th2nResult{
			Result:                 clikit.Result{Version: clikit.JSONVersion, Command: "texheight2normal"},
			TexHeight2NormalReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, filter=%s, channel=%s, strength=%.2f, flipY=%t, wrap=%t, avgZ=%.4f, maxSlope=%.4f)\n",
				report.Output, report.Width, report.Height, report.Filter, report.Channel,
				report.Strength, report.FlipY, report.Wrap, report.AvgZ, report.MaxSlope)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
