package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texroughCommand = &command{
	name:    "texrough",
	args:    "<input-image>",
	summary: "Synthesize a physically calibrated PBR roughness or gloss map from an albedo or heightmap texture",
	define:  trghDefine,
}

type trghResult struct {
	result
	media.TexRoughReport
}

func trghDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		minRough       float64
		maxRough       float64
		invertLuma     bool
		varianceWeight float64
		edgePolish     float64
		radius         int
		contrast       float64
		gamma          float64
		gloss          bool
		tile           bool
		out            string
		asJSON         bool
	)
	fs.Float64Var(&minRough, "min", 0.2, "minimum PBR roughness `value` (0..1)")
	fs.Float64Var(&maxRough, "max", 0.85, "maximum PBR roughness `value` (0..1)")
	fs.BoolVar(&invertLuma, "invert-luma", true, "invert Rec.709 luminance so darker crevices are rougher and brighter highlights are smoother")
	fs.Float64Var(&varianceWeight, "variance-weight", 0.35, "local micro-contrast variance `weight` (0..1)")
	fs.Float64Var(&edgePolish, "edge-polish", -0.15, "Sobel edge roughness `bias` (-1..1; negative polishes worn edges, positive roughens chipped edges)")
	fs.IntVar(&radius, "radius", 2, "local variance window `radius` in pixels (1..32)")
	fs.Float64Var(&contrast, "contrast", 1.0, "roughness signal `contrast` (>0)")
	fs.Float64Var(&gamma, "gamma", 1.0, "roughness signal `gamma` (>0)")
	fs.BoolVar(&gloss, "gloss", false, "output inverted glossiness (1 - roughness) for specular-gloss workflows")
	fs.BoolVar(&tile, "tile", true, "enable seamless periodic wrapping for tileable game textures")
	fs.StringVar(&out, "o", "", "output 8-bit grayscale RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texrough takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texrough needs -o for the output file")
		}
		if err := trghCheckFlagRange("min", minRough, 0.0, 1.0); err != nil {
			return err
		}
		if err := trghCheckFlagRange("max", maxRough, 0.0, 1.0); err != nil {
			return err
		}
		if minRough > maxRough {
			return usagef("-min (%v) must be <= -max (%v)", minRough, maxRough)
		}
		if err := trghCheckFlagRange("variance-weight", varianceWeight, 0.0, 1.0); err != nil {
			return err
		}
		if err := trghCheckFlagRange("edge-polish", edgePolish, -1.0, 1.0); err != nil {
			return err
		}
		if radius < 1 || radius > 32 {
			return usagef("-radius must be between 1 and 32, got %d", radius)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0.0 {
			return usagef("-contrast must be greater than 0, got %v", contrast)
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0.0 {
			return usagef("-gamma must be greater than 0, got %v", gamma)
		}

		opts := media.DefaultTexRoughOptions()
		opts.Min = minRough
		opts.Max = maxRough
		opts.InvertLuma = invertLuma
		opts.VarianceWeight = varianceWeight
		opts.EdgePolish = edgePolish
		opts.Radius = radius
		opts.Contrast = contrast
		opts.Gamma = gamma
		opts.Gloss = gloss
		opts.Tileable = tile

		report, err := media.SynthesizeTexRoughFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := trghResult{
			result:         result{Version: jsonVersion, Command: "texrough"},
			TexRoughReport: report,
		}
		if !asJSON {
			kind := "roughness"
			if report.Gloss {
				kind = "gloss"
			}
			fmt.Fprintf(a.stdout, "%s (%dx%d, %s=[%.3f..%.3f], mean=%.3f, range=[%.2f..%.2f], tile=%t)\n",
				report.Output, report.Width, report.Height, kind,
				report.MinValue, report.MaxValue, report.MeanValue,
				report.Min, report.Max, report.Tileable)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func trghCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
