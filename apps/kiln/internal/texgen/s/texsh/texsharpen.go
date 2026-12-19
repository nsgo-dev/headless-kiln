package texsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexsharpenCommand = &clikit.Command{
	Name:    "texsharpen",
	Args:    "<input-image>",
	Summary: "Sharpen or isolate high-frequency detail in a texture with unsharp mask, high-pass, or Laplacian filtering",
	Define:  tshpDefine,
}

type tshpResult struct {
	clikit.Result
	mediatexspecaa.TexSharpenReport
}

func tshpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode      string
		radius    int
		amount    float64
		threshold float64
		lumaOnly  bool
		tile      bool
		out       string
		asJSON    bool
	)
	fs.StringVar(&mode, "mode", mediatexspecaa.TexSharpenModeUnsharp, "sharpening `mode`: unsharp (Gaussian unsharp mask), highpass (0.5-centered detail layer), or laplacian (3x3 8-neighbor kernel)")
	fs.IntVar(&radius, "radius", 2, "Gaussian blur `radius` in pixels for unsharp and highpass modes (1..32)")
	fs.Float64Var(&amount, "amount", 1.0, "sharpening `amount` multiplier (>=0)")
	fs.Float64Var(&threshold, "threshold", 0.0, "minimum detail difference `threshold` before sharpening (0..1)")
	fs.BoolVar(&lumaOnly, "luma-only", false, "sharpen luminance only while preserving original chroma ratios")
	fs.BoolVar(&tile, "tile", true, "enable periodic toroidal wrapping for seamless tileable textures")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texsharpen takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texsharpen needs -o for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexspecaa.TexSharpenModeUnsharp, mediatexspecaa.TexSharpenModeHighPass, mediatexspecaa.TexSharpenModeLaplacian:
		default:
			return clikit.Usagef("-mode must be %q, %q, or %q, got %q",
				mediatexspecaa.TexSharpenModeUnsharp, mediatexspecaa.TexSharpenModeHighPass, mediatexspecaa.TexSharpenModeLaplacian, mode)
		}

		if radius < 1 || radius > 32 {
			return clikit.Usagef("-radius must be between 1 and 32, got %d", radius)
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
			return clikit.Usagef("-amount must be >= 0, got %v", amount)
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
			return clikit.Usagef("-threshold must be between 0 and 1, got %v", threshold)
		}

		opts := mediatexspecaa.DefaultTexSharpenOptions()
		opts.Mode = modeNorm
		opts.Radius = radius
		opts.Amount = amount
		opts.Threshold = threshold
		opts.LumaOnly = lumaOnly
		opts.Tileable = tile

		report, err := mediatexspecaa.SharpenTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tshpResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texsharpen"},
			TexSharpenReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, radius=%d, amount=%.2f, threshold=%.3f, lumaOnly=%t, tile=%t, edge=%.4f->%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Radius,
				report.Amount, report.Threshold, report.LumaOnly, report.Tileable,
				report.MeanEdgeBefore, report.MeanEdgeAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
