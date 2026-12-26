package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexglitchCommand = &clikit.Command{
	Name:    "texglitch",
	Args:    "<input.png>",
	Summary: "Apply deterministic cyberpunk, VHS, datamosh, or CRT glitch post-processing to a PNG image",
	Define:  clikit.OneInput(tgltDefine),
}

type tgltResult struct {
	clikit.Result
	mediatexheight2normal.TexGlitchReport
}

func tgltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode      string
		intensity float64
		slices    int
		shiftPx   float64
		rgbSplit  float64
		scanlines float64
		noise     float64
		seed      int64
		mix       float64
		out       string
		asJSON    bool
	)
	fs.StringVar(&mode, "mode", mediatexheight2normal.TexGlitchModeCyber, "glitch `mode`: cyber, vhs, datamosh, or crt")
	fs.Float64Var(&intensity, "intensity", 0.5, "overall glitch `strength` (0..1)")
	fs.IntVar(&slices, "slices", 12, "number of torn horizontal displacement `bands` (0..128)")
	fs.Float64Var(&shiftPx, "shift", 12.0, "maximum horizontal tear `shift` in pixels (0..256)")
	fs.Float64Var(&rgbSplit, "rgb-split", 4.0, "horizontal red/blue chromatic split `offset` in pixels (0..64)")
	fs.Float64Var(&scanlines, "scanlines", 0.25, "CRT scanline darkening `depth` (0..1)")
	fs.Float64Var(&noise, "noise", 0.1, "digital static snow and grain `amount` (0..1)")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed`")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` with the original image (0..1)")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texglitch takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texglitch needs -o for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexheight2normal.TexGlitchModeCyber, mediatexheight2normal.TexGlitchModeVHS, mediatexheight2normal.TexGlitchModeDatamosh, mediatexheight2normal.TexGlitchModeCRT:
		default:
			return clikit.Usagef("-mode must be cyber, vhs, datamosh, or crt, got %q", mode)
		}

		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0.0 || intensity > 1.0 {
			return clikit.Usagef("-intensity must be between 0 and 1, got %v", intensity)
		}
		if slices < 0 || slices > 128 {
			return clikit.Usagef("-slices must be between 0 and 128, got %d", slices)
		}
		if math.IsNaN(shiftPx) || math.IsInf(shiftPx, 0) || shiftPx < 0.0 || shiftPx > 256.0 {
			return clikit.Usagef("-shift must be between 0 and 256, got %v", shiftPx)
		}
		if math.IsNaN(rgbSplit) || math.IsInf(rgbSplit, 0) || rgbSplit < 0.0 || rgbSplit > 64.0 {
			return clikit.Usagef("-rgb-split must be between 0 and 64, got %v", rgbSplit)
		}
		if math.IsNaN(scanlines) || math.IsInf(scanlines, 0) || scanlines < 0.0 || scanlines > 1.0 {
			return clikit.Usagef("-scanlines must be between 0 and 1, got %v", scanlines)
		}
		if math.IsNaN(noise) || math.IsInf(noise, 0) || noise < 0.0 || noise > 1.0 {
			return clikit.Usagef("-noise must be between 0 and 1, got %v", noise)
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
			return clikit.Usagef("-mix must be between 0 and 1, got %v", mix)
		}

		opts := mediatexheight2normal.DefaultTexGlitchOptions()
		opts.Mode = modeNorm
		opts.Intensity = intensity
		opts.Slices = slices
		opts.ShiftPx = shiftPx
		opts.RGBSplit = rgbSplit
		opts.Scanlines = scanlines
		opts.Noise = noise
		opts.Seed = seed
		opts.Mix = mix

		report, err := mediatexheight2normal.ApplyTexGlitchFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tgltResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texglitch"},
			TexGlitchReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, intensity=%.2f, slices=%d, meanDelta=%.4f, maxDelta=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Intensity,
				report.SlicesApplied, report.MeanDelta, report.MaxDelta)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
