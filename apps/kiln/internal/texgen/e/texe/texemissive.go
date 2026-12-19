package texe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexemissiveCommand = &clikit.Command{
	Name:    "texemissive",
	Summary: "Extract a PBR emissive map and optional Gaussian glow halo from an albedo texture using luminance, chroma, or color keying",
	Define:  temsDefine,
}

type temsResult struct {
	clikit.Result
	mediatexfoam.TexEmissiveReport
}

func temsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath       string
		outPath      string
		mode         string
		threshold    float64
		softness     float64
		minSat       float64
		colorHex     string
		tolerance    float64
		tintHex      string
		intensity    float64
		glowRadius   float64
		glowStrength float64
		wrap         bool
		asJSON       bool
	)

	fs.StringVar(&inPath, "in", "", "input albedo image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output opaque RGBA PNG emissive map `file` (required)")
	fs.StringVar(&mode, "mode", mediatexfoam.TexEmissiveModeLuma, "extraction `mode` (luma, chroma or color)")
	fs.Float64Var(&threshold, "threshold", 0.75, "Rec.709 luminance `threshold` in [0, 1] for luma and chroma modes")
	fs.Float64Var(&softness, "softness", 0.1, "smooth knee feather `width` in [0, 1]")
	fs.Float64Var(&minSat, "min-sat", 0.4, "minimum HSV saturation `threshold` in [0, 1] for chroma mode")
	fs.StringVar(&colorHex, "color", "#00ffff", "target key `#RRGGBB` hex color for color mode")
	fs.Float64Var(&tolerance, "tolerance", 0.25, "Euclidean RGB distance `tolerance` in (0, 1.74] for color mode")
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex tint multiplied onto extracted emissive pixels")
	fs.Float64Var(&intensity, "intensity", 1.0, "emissive gain `multiplier` (> 0) applied before clamping to [0, 1]")
	fs.Float64Var(&glowRadius, "glow-radius", 0, "optional separable Gaussian halo `radius` in pixels (>= 0)")
	fs.Float64Var(&glowStrength, "glow-strength", 0.5, "additive Gaussian glow `strength` (>= 0)")
	fs.BoolVar(&wrap, "wrap", true, "wrap glow blur seamlessly across image borders for tileable textures")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texemissive takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texemissive requires -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texemissive requires -out for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexfoam.TexEmissiveModeLuma, mediatexfoam.TexEmissiveModeChroma, mediatexfoam.TexEmissiveModeColor:
		default:
			return clikit.Usagef("-mode must be luma, chroma or color, got %q", mode)
		}
		if err := temsCheckRange("threshold", threshold, 0, 1); err != nil {
			return err
		}
		if err := temsCheckRange("softness", softness, 0, 1); err != nil {
			return err
		}
		if err := temsCheckRange("min-sat", minSat, 0, 1); err != nil {
			return err
		}
		if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance <= 0 || tolerance > 1.74 {
			return clikit.Usagef("-tolerance must be in (0, 1.74], got %v", tolerance)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 {
			return clikit.Usagef("-intensity must be > 0, got %v", intensity)
		}
		if math.IsNaN(glowRadius) || math.IsInf(glowRadius, 0) || glowRadius < 0 {
			return clikit.Usagef("-glow-radius must be >= 0, got %v", glowRadius)
		}
		if math.IsNaN(glowStrength) || math.IsInf(glowStrength, 0) || glowStrength < 0 {
			return clikit.Usagef("-glow-strength must be >= 0, got %v", glowStrength)
		}

		opts := mediatexfoam.DefaultTexEmissiveOptions()
		opts.Mode = modeNorm
		opts.Threshold = threshold
		opts.Softness = softness
		opts.MinSat = minSat
		opts.Color = colorHex
		opts.Tolerance = tolerance
		opts.Tint = tintHex
		opts.Intensity = intensity
		opts.GlowRadius = glowRadius
		opts.GlowStrength = glowStrength
		opts.Wrap = wrap

		report, err := mediatexfoam.TexEmissiveFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := temsResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texemissive"},
			TexEmissiveReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, threshold=%.2f, emissive=%.4f, mean=%.4f, peak=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Threshold,
				report.EmissiveFraction, report.MeanLuminance, report.PeakLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func temsCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be in [%g, %g], got %v", name, lo, hi, v)
	}
	return nil
}
