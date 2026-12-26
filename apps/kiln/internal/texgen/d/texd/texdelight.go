package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexdelightCommand = &clikit.Command{
	Name:    "texdelight",
	Args:    "<input-image>",
	Summary: "Remove uneven baked lighting gradients and directional shadows from an albedo texture",
	Define:  clikit.OneInput(tdltDefine),
}

type tdltResult struct {
	clikit.Result
	mediatexdelight.TexDelightReport
}

func tdltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&mode, "mode", mediatexdelight.TexDelightModeRatio, "de-lighting `mode`: ratio (multiplicative albedo recovery) or highpass (subtractive gradient removal)")
	fs.IntVar(&radius, "radius", 32, "low-pass Gaussian illumination blur `radius` in pixels (1..128)")
	fs.Float64Var(&strength, "strength", 0.85, "de-lighting correction `strength` (0..1)")
	fs.Float64Var(&shadowFloor, "shadow-floor", 0.08, "minimum low-pass luminance `floor` (0.01..0.5) to prevent dark shadow noise amplification")
	fs.Float64Var(&maxGain, "max-gain", 3.0, "maximum multiplicative gain `clamp` (1..8) in ratio mode")
	fs.Float64Var(&targetLuma, "target-luma", 0.0, "explicit target mean `luminance` in (0..1] (0 preserves the input mean luminance)")
	fs.BoolVar(&preserveChroma, "preserve-chroma", true, "preserve hue ratios when bright lifted pixels approach the highlight gamut limit")
	fs.BoolVar(&tile, "wrap", true, "enable periodic toroidal wrapping for seamless tileable textures")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texdelight takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texdelight needs -o for the output file")
		}

		delightMode := strings.ToLower(strings.TrimSpace(mode))
		switch delightMode {
		case mediatexdelight.TexDelightModeRatio, mediatexdelight.TexDelightModeHighpass:
		default:
			return clikit.Usagef("-mode must be %q or %q, got %q",
				mediatexdelight.TexDelightModeRatio, mediatexdelight.TexDelightModeHighpass, mode)
		}

		if radius < 1 || radius > 128 {
			return clikit.Usagef("-radius must be between 1 and 128, got %d", radius)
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

		opts := mediatexdelight.DefaultTexDelightOptions()
		opts.Mode = delightMode
		opts.Radius = radius
		opts.Strength = strength
		opts.ShadowFloor = shadowFloor
		opts.MaxGain = maxGain
		opts.TargetLuma = targetLuma
		opts.PreserveChroma = preserveChroma
		opts.Tileable = tile

		report, err := mediatexdelight.DelightTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tdltResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texdelight"},
			TexDelightReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, radius=%d, strength=%.2f, tile=%t, mean=%.3f->%.3f, std=%.3f->%.3f)\n",
				report.Output, report.Width, report.Height,
				report.Mode, report.Radius, report.Strength, report.Tileable,
				report.MeanLumaBefore, report.MeanLumaAfter,
				report.LumaStdBefore, report.LumaStdAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdltCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
