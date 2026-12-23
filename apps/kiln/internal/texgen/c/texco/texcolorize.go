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
	Summary: "Recolor a texture via global or selective-hue HSV shifting, fixed-hue colorize, or duotone/tritone remapping",
	Define:  tclrDefine,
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
		shadow     string
		midtone    string
		highlight  string
		mix        float64
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input image `file` (required)")
	fs.StringVar(&outPath, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", defaults.Mode, "recolor `mode` (hsv, colorize, duotone, or tritone)")
	fs.Float64Var(&hueShift, "hue-shift", defaults.HueShift, "hue rotation in `degrees` [-360..360] for hsv mode")
	fs.Float64Var(&targetHue, "target-hue", defaults.TargetHue, "target hue in `degrees` [0..360) for selective hsv or colorize")
	fs.Float64Var(&hueRange, "hue-range", defaults.HueRange, "selective hue half-width in `degrees` [0..180] (0 shifts all hues)")
	fs.Float64Var(&minSat, "min-sat", defaults.MinSat, "minimum saturation threshold [0..1] for selective hue shifting")
	fs.Float64Var(&satScale, "saturation", defaults.SatScale, "saturation `multiplier` [0..4] for hsv mode")
	fs.Float64Var(&valScale, "val-scale", defaults.ValScale, "value multiplier [0..4] for hsv mode")
	fs.Float64Var(&saturation, "target-saturation", defaults.Saturation, "target saturation `value` [0..1] for colorize mode")
	fs.StringVar(&shadow, "shadow", defaults.ShadowColor, "shadow `#RRGGBB` color for duotone/tritone")
	fs.StringVar(&midtone, "midtone", defaults.MidtoneColor, "midtone `#RRGGBB` color for tritone")
	fs.StringVar(&highlight, "highlight", defaults.HighlightColor, "highlight `#RRGGBB` color for duotone/tritone")
	fs.Float64Var(&mix, "mix", defaults.Mix, "blend factor [0..1] between original and recolored texture")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcolorize takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texcolorize needs -in <input.png>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texcolorize needs -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		mode = strings.ToLower(strings.TrimSpace(mode))
		if set["saturation"] && mode != mediatexpack.TexColorizeModeHSV {
			return clikit.Usagef("-saturation multiplies saturation in -mode hsv; -mode %s takes -target-saturation", mode)
		}
		switch mode {
		case mediatexpack.TexColorizeModeHSV, mediatexpack.TexColorizeModeColorize, mediatexpack.TexColorizeModeDuotone, mediatexpack.TexColorizeModeTritone:
		default:
			return clikit.Usagef("-mode must be hsv, colorize, duotone, or tritone, got %q", mode)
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
		if err := tclrCheckHexFlag("shadow", shadow); err != nil {
			return err
		}
		if err := tclrCheckHexFlag("midtone", midtone); err != nil {
			return err
		}
		if err := tclrCheckHexFlag("highlight", highlight); err != nil {
			return err
		}

		opts := mediatexpack.TexColorizeOptions{
			Mode:           mode,
			HueShift:       hueShift,
			TargetHue:      targetHue,
			HueRange:       hueRange,
			MinSat:         minSat,
			SatScale:       satScale,
			ValScale:       valScale,
			Saturation:     saturation,
			ShadowColor:    shadow,
			MidtoneColor:   midtone,
			HighlightColor: highlight,
			Mix:            mix,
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
