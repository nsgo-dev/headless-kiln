package texbl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexbloomCommand = &clikit.Command{
	Name:    "texbloom",
	Args:    "<input-image>",
	Summary: "Apply Blender Compositor-style fog-glow, anamorphic streaks, or starburst bloom to a texture",
	Define:  clikit.OneInput(tblmDefine),
}

type tblmResult struct {
	clikit.Result
	mediatexpack.TexBloomReport
}

func tblmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode      string
		threshold float64
		softKnee  float64
		radius    float64
		intensity float64
		tint      string
		angle     float64
		streaks   int
		wrap      bool
		bloomOnly bool
		out       string
		asJSON    bool
	)
	fs.StringVar(&mode, "mode", mediatexpack.TexBloomModeFogGlow, "bloom `mode` (fog-glow, streaks or star)")
	fs.Float64Var(&threshold, "threshold", 0.75, "luminance `threshold` above which pixels emit bloom (0..1)")
	fs.Float64Var(&softKnee, "soft-knee", 0.25, "quadratic soft-knee `width` around threshold (0..1)")
	fs.Float64Var(&radius, "radius", 8.0, "bloom spread `radius` in pixels (1..128)")
	fs.Float64Var(&intensity, "intensity", 0.85, "additive bloom `strength` (0..5)")
	fs.StringVar(&tint, "tint", "#FFFFFF", "bloom color `hex` tint (#RGB or #RRGGBB)")
	fs.Float64Var(&angle, "angle", 0.0, "streak or starburst rotation `angle` in degrees")
	fs.IntVar(&streaks, "streaks", 4, "number of glare `rays` for star mode (1..8)")
	fs.BoolVar(&wrap, "wrap", false, "wrap coordinates seamlessly across borders for tileable emissive textures")
	fs.BoolVar(&bloomOnly, "bloom-only", false, "output only the extracted bloom pass for additive engine compositing")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texbloom takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texbloom needs -o for the output file")
		}
		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexpack.TexBloomModeFogGlow, mediatexpack.TexBloomModeStreaks, mediatexpack.TexBloomModeStar:
		default:
			return clikit.Usagef("-mode must be fog-glow, streaks or star, got %q", mode)
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
			return clikit.Usagef("-threshold must be in [0, 1], got %v", threshold)
		}
		if math.IsNaN(softKnee) || math.IsInf(softKnee, 0) || softKnee < 0 || softKnee > 1 {
			return clikit.Usagef("-soft-knee must be in [0, 1], got %v", softKnee)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 1 || radius > 128 {
			return clikit.Usagef("-radius must be in [1, 128], got %v", radius)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0 || intensity > 5 {
			return clikit.Usagef("-intensity must be in [0, 5], got %v", intensity)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if streaks < 1 || streaks > 8 {
			return clikit.Usagef("-streaks must be between 1 and 8, got %d", streaks)
		}

		opts := mediatexpack.DefaultTexBloomOptions()
		opts.Mode = modeNorm
		opts.Threshold = threshold
		opts.SoftKnee = softKnee
		opts.Radius = radius
		opts.Intensity = intensity
		opts.Tint = tint
		opts.Angle = angle
		opts.Streaks = streaks
		opts.Wrap = wrap
		opts.BloomOnly = bloomOnly

		report, err := mediatexpack.ApplyTexBloomFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tblmResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texbloom"},
			TexBloomReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, threshold=%.2f, radius=%.1f, intensity=%.2f, bright=%.4f, peak=%.4f)\n",
				report.Output, report.Width, report.Height,
				report.Mode, report.Threshold, report.Radius, report.Intensity,
				report.BrightPixelFraction, report.PeakBloom)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
