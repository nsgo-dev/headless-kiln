package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texdelightCommand = &command{
	name:    "texdelight",
	args:    "<input-image>",
	summary: "Remove uneven baked lighting gradients and directional shadows from an albedo texture",
	define:  tdltDefine,
}

type tdltResult struct {
	result
	media.TexDelightReport
}

func tdltDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		mode           string
		radius         int
		strength       float64
		shadowFloor    float64
		maxGain        float64
		targetLuma     float64
		preserveChroma bool
		tile           bool
		out            string
		asJSON         bool
	)
	fs.StringVar(&mode, "mode", media.TexDelightModeRatio, "de-lighting `mode`: ratio (multiplicative albedo recovery) or highpass (subtractive gradient removal)")
	fs.IntVar(&radius, "radius", 32, "low-pass Gaussian illumination blur `radius` in pixels (1..128)")
	fs.Float64Var(&strength, "strength", 0.85, "de-lighting correction `strength` (0..1)")
	fs.Float64Var(&shadowFloor, "shadow-floor", 0.08, "minimum low-pass luminance `floor` (0.01..0.5) to prevent dark shadow noise amplification")
	fs.Float64Var(&maxGain, "max-gain", 3.0, "maximum multiplicative gain `clamp` (1..8) in ratio mode")
	fs.Float64Var(&targetLuma, "target-luma", 0.0, "explicit target mean `luminance` in (0..1] (0 preserves the input mean luminance)")
	fs.BoolVar(&preserveChroma, "preserve-chroma", true, "preserve hue ratios when bright lifted pixels approach the highlight gamut limit")
	fs.BoolVar(&tile, "tile", true, "enable periodic toroidal wrapping for seamless tileable textures")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texdelight takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texdelight needs -o for the output file")
		}

		delightMode := strings.ToLower(strings.TrimSpace(mode))
		switch delightMode {
		case media.TexDelightModeRatio, media.TexDelightModeHighpass:
		default:
			return usagef("-mode must be %q or %q, got %q",
				media.TexDelightModeRatio, media.TexDelightModeHighpass, mode)
		}

		if radius < 1 || radius > 128 {
			return usagef("-radius must be between 1 and 128, got %d", radius)
		}
		if err := tdltCheckFlagRange("strength", strength, 0.0, 1.0); err != nil {
			return err
		}
		if err := tdltCheckFlagRange("shadow-floor", shadowFloor, 0.01, 0.5); err != nil {
			return err
		}
		if err := tdltCheckFlagRange("max-gain", maxGain, 1.0, 8.0); err != nil {
			return err
		}
		if err := tdltCheckFlagRange("target-luma", targetLuma, 0.0, 1.0); err != nil {
			return err
		}

		opts := media.DefaultTexDelightOptions()
		opts.Mode = delightMode
		opts.Radius = radius
		opts.Strength = strength
		opts.ShadowFloor = shadowFloor
		opts.MaxGain = maxGain
		opts.TargetLuma = targetLuma
		opts.PreserveChroma = preserveChroma
		opts.Tileable = tile

		report, err := media.DelightTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tdltResult{
			result:           result{Version: jsonVersion, Command: "texdelight"},
			TexDelightReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, radius=%d, strength=%.2f, tile=%t, mean=%.3f->%.3f, std=%.3f->%.3f)\n",
				report.Output, report.Width, report.Height,
				report.Mode, report.Radius, report.Strength, report.Tileable,
				report.MeanLumaBefore, report.MeanLumaAfter,
				report.LumaStdBefore, report.LumaStdAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tdltCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
