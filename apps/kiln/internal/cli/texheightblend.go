package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texheightblendCommand = &command{
	name:    "texheightblend",
	summary: "Blend two PBR textures using heightmaps, an optional weight mask, and adjustable transition contrast",
	define:  thblDefine,
}

type thblResult struct {
	result
	media.TexHeightBlendReport
}

func thblDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		aPath       string
		bPath       string
		heightAPath string
		heightBPath string
		maskPath    string
		outPath     string
		maskOutPath string
		factor      float64
		contrast    float64
		offset      float64
		linear      bool
		asJSON      bool
	)
	fs.StringVar(&aPath, "a", "", "material A texture image `file` (required)")
	fs.StringVar(&bPath, "b", "", "material B texture image `file` (required)")
	fs.StringVar(&heightAPath, "height-a", "", "optional heightmap image `file` for material A (defaults to material A luminance)")
	fs.StringVar(&heightBPath, "height-b", "", "optional heightmap image `file` for material B (defaults to material B luminance)")
	fs.StringVar(&maskPath, "mask", "", "optional grayscale spatial blend mask `file` modulated by -factor")
	fs.StringVar(&outPath, "out", "", "output blended 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&maskOutPath, "mask-out", "", "optional output PNG `file` for the computed grayscale height-blend mask")
	fs.Float64Var(&factor, "factor", 0.5, "material B blend `factor` in [0, 1]")
	fs.Float64Var(&contrast, "contrast", 0.2, "height transition `contrast` width in [0.001, 1.0] (smaller is sharper)")
	fs.Float64Var(&offset, "offset", 0.0, "height bias `offset` added to material A in [-1, 1]")
	fs.BoolVar(&linear, "linear", false, "blend RGB channels in linear light instead of sRGB")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texheightblend takes no positional arguments (use -a, -b, -out), got %d", len(args))
		}
		if strings.TrimSpace(aPath) == "" {
			return usagef("texheightblend needs -a <material-a.png>")
		}
		if strings.TrimSpace(bPath) == "" {
			return usagef("texheightblend needs -b <material-b.png>")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texheightblend needs -out <output.png>")
		}
		if err := thblCheckRange("factor", factor, 0.0, 1.0); err != nil {
			return err
		}
		if err := thblCheckRange("contrast", contrast, 0.001, 1.0); err != nil {
			return err
		}
		if err := thblCheckRange("offset", offset, -1.0, 1.0); err != nil {
			return err
		}

		opts := media.DefaultTexHeightBlendOptions()
		opts.Factor = factor
		opts.Contrast = contrast
		opts.Offset = offset
		opts.Linear = linear
		opts.HeightAPath = strings.TrimSpace(heightAPath)
		opts.HeightBPath = strings.TrimSpace(heightBPath)
		opts.MaskPath = strings.TrimSpace(maskPath)
		opts.MaskOut = strings.TrimSpace(maskOutPath)

		report, err := media.TexHeightBlendFile(aPath, bPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := thblResult{
			result:               result{Version: jsonVersion, Command: "texheightblend"},
			TexHeightBlendReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, factor=%.2f, contrast=%.3f, meanB=%.4f, covB=%.4f)\n",
				report.Output, report.Width, report.Height,
				report.Factor, report.Contrast, report.MeanBlendB, report.CoverageB)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func thblCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
