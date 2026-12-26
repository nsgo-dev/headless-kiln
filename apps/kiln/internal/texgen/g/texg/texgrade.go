package texg

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgradeCommand = &clikit.Command{
	Name:    "texgrade",
	Args:    "<input-image>",
	Summary: "Color-grade PBR textures with HSV, levels, brightness/contrast, gamma, temperature, tint and invert",
	Define:  clikit.OneInput(tgrdDefine),
}

type tgrdResult struct {
	clikit.Result
	mediatexheight2normal.GradeReport
}

func tgrdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		hue          float64
		saturation   float64
		value        float64
		brightness   float64
		contrast     float64
		gamma        float64
		temp         float64
		tint         string
		tintStrength float64
		levelsIn     string
		invert       bool
		out          string
		asJSON       bool
	)
	fs.Float64Var(&hue, "hue", 0, "hue rotation in `degrees` (-180..180)")
	fs.Float64Var(&saturation, "saturation", 1, "HSV saturation `multiplier` (0..3)")
	fs.Float64Var(&value, "value", 1, "HSV value `multiplier` (0..3)")
	fs.Float64Var(&brightness, "brightness", 0, "additive brightness `offset` (-1..1)")
	fs.Float64Var(&contrast, "contrast", 1, "contrast `multiplier` pivoted around 0.5 (0..3)")
	fs.Float64Var(&gamma, "gamma", 1, "gamma `exponent` pow(c, gamma) (0.1..5; >1 darkens, <1 brightens)")
	fs.Float64Var(&temp, "temp", 0, "color temperature `shift` (-1 cool .. +1 warm)")
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex multiply tint")
	fs.Float64Var(&tintStrength, "tint-strength", 0.5, "tint blend `strength` (0..1)")
	fs.StringVar(&levelsIn, "levels-in", "0,1", "input levels remap `min,max` in 0..1")
	fs.BoolVar(&invert, "invert", false, "invert RGB channels while preserving alpha")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texgrade takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texgrade needs -o <output-image>")
		}
		if err := tgrdCheckFlagRange("hue", hue, -180, 180); err != nil {
			return err
		}
		if err := tgrdCheckFlagRange("saturation", saturation, 0, 3); err != nil {
			return err
		}
		if err := tgrdCheckFlagRange("value", value, 0, 3); err != nil {
			return err
		}
		if err := tgrdCheckFlagRange("brightness", brightness, -1, 1); err != nil {
			return err
		}
		if err := tgrdCheckFlagRange("contrast", contrast, 0, 3); err != nil {
			return err
		}
		if err := tgrdCheckFlagRange("gamma", gamma, 0.1, 5); err != nil {
			return err
		}
		if err := tgrdCheckFlagRange("temp", temp, -1, 1); err != nil {
			return err
		}
		if err := tgrdCheckFlagRange("tint-strength", tintStrength, 0, 1); err != nil {
			return err
		}
		if trimmedTint := strings.TrimSpace(tint); trimmedTint != "" {
			if err := tgrdValidHex(trimmedTint); err != nil {
				return err
			}
		}

		inMin, inMax, err := tgrdParseLevelsIn(levelsIn)
		if err != nil {
			return err
		}

		opts := mediatexheight2normal.DefaultGradeOptions()
		opts.Hue = hue
		opts.Saturation = saturation
		opts.Value = value
		opts.Brightness = brightness
		opts.Contrast = contrast
		opts.Gamma = gamma
		opts.Temp = temp
		opts.Tint = strings.TrimSpace(tint)
		opts.TintStrength = tintStrength
		opts.LevelsInMin = inMin
		opts.LevelsInMax = inMax
		opts.Invert = invert

		report, err := mediatexheight2normal.GradeFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tgrdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texgrade"},
			GradeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, luma %.3f->%.3f, sat %.3f->%.3f)\n",
				report.Output, report.Width, report.Height,
				report.MeanLumaBefore, report.MeanLumaAfter,
				report.MeanSatBefore, report.MeanSatAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrdCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tgrdValidHex(s string) error {
	raw := strings.TrimPrefix(s, "#")
	if len(raw) != 6 {
		return clikit.Usagef("-tint must be #RRGGBB, got %q", s)
	}
	if _, err := strconv.ParseUint(raw, 16, 32); err != nil {
		return clikit.Usagef("-tint must be #RRGGBB, got %q", s)
	}
	return nil
}

func tgrdParseLevelsIn(s string) (float64, float64, error) {
	minStr, maxStr, ok := strings.Cut(strings.TrimSpace(s), ",")
	if !ok {
		return 0, 0, clikit.Usagef("-levels-in wants min,max in 0..1, got %q", s)
	}
	lo, errLo := strconv.ParseFloat(strings.TrimSpace(minStr), 64)
	hi, errHi := strconv.ParseFloat(strings.TrimSpace(maxStr), 64)
	if errLo != nil || errHi != nil || math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsNaN(hi) || math.IsInf(hi, 0) {
		return 0, 0, clikit.Usagef("-levels-in wants numeric min,max in 0..1, got %q", s)
	}
	if lo < 0 || lo > 1 || hi < 0 || hi > 1 || lo >= hi {
		return 0, 0, clikit.Usagef("-levels-in requires 0 <= min < max <= 1, got %q", s)
	}
	return lo, hi, nil
}
