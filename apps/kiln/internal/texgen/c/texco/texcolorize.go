package texco

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexcolorizeCommand = &clikit.Command{
	Name:    "texcolorize",
	Args:    "<input.png>",
	Summary: "Recolor a texture via global or selective-hue HSV shifting, or fixed-hue colorize",
	Note:    "To map brightness to two, three or more colors instead (duotone, tritone, a color ramp), use kiln texgradientmap -stops. To grade exposure, contrast or white balance, use kiln texcolorgrade.",
	Define:  clikit.OneInput(tclrDefine),
}

type tclrResult struct {
	clikit.Result
	mediatexpack.TexColorizeReport
}

func tclrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexpack.DefaultTexColorizeOptions()
	var (
		inPath     string
		outPath    string
		mode       string
		hueShift   float64
		targetHue  float64
		hueRange   float64
		minSat     float64
		satScale   float64
		valScale   float64
		saturation float64
		mix        float64
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input image `file` (the same as the argument)")
	fs.StringVar(&outPath, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", defaults.Mode, "recolor `mode` (hsv or colorize)")
	fs.Float64Var(&hueShift, "hue-shift", defaults.HueShift, "hue rotation in `degrees` [-360..360] for hsv mode")
	fs.Float64Var(&targetHue, "target-hue", defaults.TargetHue, "target hue in `degrees` [0..360) for selective hsv or colorize")
	fs.Float64Var(&hueRange, "hue-range", defaults.HueRange, "selective hue half-width in `degrees` [0..180] (0 shifts all hues)")
	fs.Float64Var(&minSat, "min-sat", defaults.MinSat, "minimum saturation threshold [0..1] for selective hue shifting")
	fs.Float64Var(&satScale, "saturation", defaults.SatScale, "saturation `multiplier` [0..4] for hsv mode")
	fs.Float64Var(&valScale, "val-scale", defaults.ValScale, "value multiplier [0..4] for hsv mode")
	fs.Float64Var(&saturation, "target-saturation", defaults.Saturation, "target saturation `value` [0..1] for colorize mode")
	fs.Float64Var(&mix, "mix", defaults.Mix, "blend factor [0..1] between original and recolored texture")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func([]string) error {
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texcolorize needs -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		mode = strings.ToLower(strings.TrimSpace(mode))
		switch mode {
		case mediatexpack.TexColorizeModeHSV, mediatexpack.TexColorizeModeColorize:
		case "duotone":
			return clikit.Usagef("-mode duotone was removed: map brightness to two colors with kiln texgradientmap -stops '#1a1033,#ffdd88'")
		case "tritone":
			return clikit.Usagef("-mode tritone was removed: map brightness to three colors with kiln texgradientmap -stops '#1a1033,#cc4466,#ffdd88'")
		default:
			return clikit.Usagef("-mode must be hsv or colorize, got %q", mode)
		}
		if set["saturation"] && mode != mediatexpack.TexColorizeModeHSV {
			return clikit.Usagef("-saturation multiplies saturation in -mode hsv; -mode %s takes -target-saturation", mode)
		}
		hsv := mode == mediatexpack.TexColorizeModeHSV
		for _, only := range []error{
			clikit.OnlyWith(fs, hsv, "-mode hsv", "hue-shift", "hue-range", "min-sat", "val-scale"),
			clikit.OnlyWith(fs, !hsv, "-mode colorize", "target-saturation"),
		} {
			if only != nil {
				return only
			}
		}
		if hsv {
			if err := clikit.NeedEdit(fs, "hue-shift", "saturation", "val-scale"); err != nil {
				return fmt.Errorf("%w; or -mode colorize", err)
			}
		}
		if err := tclrCheckFlagRange("hue-shift", hueShift, -360, 360); err != nil {
			return err
		}
		if math.IsNaN(targetHue) || math.IsInf(targetHue, 0) || targetHue < 0 || targetHue >= 360 {
			return clikit.Usagef("-target-hue must be in [0, 360), got %v", targetHue)
		}
		if err := tclrCheckFlagRange("hue-range", hueRange, 0, 180); err != nil {
			return err
		}
		if err := tclrCheckFlagRange("min-sat", minSat, 0, 1); err != nil {
			return err
		}
		if err := tclrCheckFlagRange("saturation", satScale, 0, 4); err != nil {
			return err
		}
		if err := tclrCheckFlagRange("val-scale", valScale, 0, 4); err != nil {
			return err
		}
		if err := tclrCheckFlagRange("target-saturation", saturation, 0, 1); err != nil {
			return err
		}
		if err := tclrCheckFlagRange("mix", mix, 0, 1); err != nil {
			return err
		}

		opts := mediatexpack.TexColorizeOptions{
			Mode:       mode,
			HueShift:   hueShift,
			TargetHue:  targetHue,
			HueRange:   hueRange,
			MinSat:     minSat,
			SatScale:   satScale,
			ValScale:   valScale,
			Saturation: saturation,
			Mix:        mix,
		}

		report, err := mediatexpack.TexColorizeFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tclrResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texcolorize"},
			TexColorizeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, modified=%d)\n",
				report.Output, report.Width, report.Height, report.Mode, report.ModifiedPixels)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tclrCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tclrCheckHexFlag(name, raw string) error {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	if _, err := strconv.ParseUint(s[1:], 16, 24); err != nil {
		return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	return nil
}
