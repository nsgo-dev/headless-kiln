package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texdetailCommand = &command{
	name:    "texdetail",
	summary: "Extract high-pass albedo and normal micro-detail maps, low-pass macro bases, or detail-enhanced textures",
	define:  tdtlDefine,
}

type tdtlResult struct {
	result
	media.TexDetailReport
}

func tdtlDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath    string
		outPath   string
		mode      string
		radius    float64
		strength  float64
		grayscale bool
		wrap      bool
		asJSON    bool
	)
	fs.StringVar(&inPath, "in", "", "input texture image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", media.TexDetailModeOverlay, "extraction `mode`: overlay, enhance, lowpass, or normal")
	fs.Float64Var(&radius, "radius", 4.0, "Gaussian low-pass blur `radius` in pixels (>0)")
	fs.Float64Var(&strength, "strength", 1.0, "high-pass detail residual `strength` multiplier (>0)")
	fs.BoolVar(&grayscale, "grayscale", false, "convert extracted detail output to grayscale luminance")
	fs.BoolVar(&wrap, "wrap", true, "wrap border sampling toroidally for seamless tiling")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texdetail takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texdetail needs -in for the input image")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texdetail needs -out for the output file")
		}

		normMode, err := media.ParseTexDetailMode(mode)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return usagef("-radius must be > 0, got %v", radius)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return usagef("-strength must be > 0, got %v", strength)
		}

		opts := media.DefaultTexDetailOptions()
		opts.Mode = normMode
		opts.Radius = radius
		opts.Strength = strength
		opts.Grayscale = grayscale
		opts.Wrap = wrap

		report, err := media.TexDetailFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tdtlResult{
			result:          result{Version: jsonVersion, Command: "texdetail"},
			TexDetailReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, radius=%.2f, strength=%.2f, detailRMS=%.6f)\n",
				report.Output, report.Width, report.Height, report.Mode,
				report.Radius, report.Strength, report.DetailRMS)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
