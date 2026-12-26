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

var TexcolorgradeCommand = &clikit.Command{
	Name:    "texcolorgrade",
	Args:    "<input.png>",
	Summary: "Color-grade textures with exposure, white balance, ASC-CDL lift/gamma/gain, contrast, brightness, saturation, vibrance, HSV value, a multiply tint and look presets",
	Note:    "The steps run in this order: -exposure, -temperature and -tint, -lift, -gamma and -gain, -contrast and -brightness, -saturation, -vibrance, -hsv-saturation and -value, -tint-color. Use kiln texlevels for black and white points, kiln texcolorize to turn hues, kiln texchannel -invert-channels rgb to invert, and kiln texlut for a look as a LUT file.",
	Define:  clikit.OneInput(tcgdDefine),
}

type tcgdResult struct {
	clikit.Result
	mediatexpack.TexColorGradeReport
}

func tcgdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		in          string
		out         string
		preset      string
		exposure    float64
		temperature float64
		tint        float64
		liftStr     string
		gammaStr    string
		gainStr     string
		contrast    float64
		saturation  float64
		vibrance    float64
		brightness  float64
		hsvSat      float64
		value       float64
		tintColor   string
		tintAmount  float64
		asJSON      bool
	)
	fs.StringVar(&in, "in", "", "input PNG or JPEG `file` (the same as the argument)")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.StringVar(&preset, "preset", mediatexpack.TexColorGradePresetNone, "look `preset` (none, cinematic, warm, cold, noir, vintage or cyberpunk)")
	fs.Float64Var(&exposure, "exposure", 0, "exposure shift in `stops` (-5..5)")
	fs.Float64Var(&temperature, "temperature", 0, "white-balance temperature `shift` (-1 cool blue .. +1 warm amber)")
	fs.Float64Var(&tint, "tint", 0, "white-balance tint `shift` (-1 green .. +1 magenta)")
	fs.StringVar(&liftStr, "lift", "0,0,0", "ASC-CDL shadow lift `r,g,b` (-1..1 per channel)")
	fs.StringVar(&gammaStr, "gamma", "1,1,1", "ASC-CDL midtone gamma `r,g,b` (>0 per channel; >1 brightens)")
	fs.StringVar(&gainStr, "gain", "1,1,1", "ASC-CDL highlight gain `r,g,b` (>=0 per channel)")
	fs.Float64Var(&contrast, "contrast", 1, "contrast `multiplier` pivoted around 0.5 (0..4)")
	fs.Float64Var(&saturation, "saturation", 1, "saturation `multiplier` toward or away from each color's luminance (0..4)")
	fs.Float64Var(&vibrance, "vibrance", 0, "vibrance `boost` (-1..1; boosts muted colors more than vivid colors)")
	fs.Float64Var(&brightness, "brightness", 0, "`offset` added to every channel with -contrast (-1..1)")
	fs.Float64Var(&hsvSat, "hsv-saturation", 1, "HSV saturation `multiplier`, which keeps each color's brightest channel as it is (0..4)")
	fs.Float64Var(&value, "value", 1, "HSV value `multiplier`, which scales the brightness and keeps hue and saturation (0..4)")
	fs.StringVar(&tintColor, "tint-color", "", "`#RRGGBB` color to multiply the image by")
	fs.Float64Var(&tintAmount, "tint-strength", 0.5, "how much of -tint-color to `blend` in (0..1)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func([]string) error {
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcolorgrade needs -o <output-image>")
		}
		if err := clikit.NeedEdit(fs, "preset", "exposure", "temperature", "tint", "lift", "gamma", "gain", "contrast", "saturation", "vibrance", "brightness", "hsv-saturation", "value", "tint-color"); err != nil {
			return err
		}

		opts, err := mediatexpack.TexColorGradePresetOptions(preset)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["exposure"] {
			if err := tcgdCheckFlagRange("exposure", exposure, -5, 5); err != nil {
				return err
			}
			opts.Exposure = exposure
		}
		if visited["temperature"] {
			if err := tcgdCheckFlagRange("temperature", temperature, -1, 1); err != nil {
				return err
			}
			opts.Temperature = temperature
		}
		if visited["tint"] {
			if err := tcgdCheckFlagRange("tint", tint, -1, 1); err != nil {
				return err
			}
			opts.Tint = tint
		}
		if visited["lift"] {
			lift, err := tcgdParseRGBFlag("lift", liftStr)
			if err != nil {
				return err
			}
			for _, v := range lift {
				if err := tcgdCheckFlagRange("lift", v, -1, 1); err != nil {
					return err
				}
			}
			opts.Lift = lift
		}
		if visited["gamma"] {
			gamma, err := tcgdParseRGBFlag("gamma", gammaStr)
			if err != nil {
				return err
			}
			for _, v := range gamma {
				if v <= 0 {
					return clikit.Usagef("-gamma values must be > 0, got %q", gammaStr)
				}
			}
			opts.Gamma = gamma
		}
		if visited["gain"] {
			gain, err := tcgdParseRGBFlag("gain", gainStr)
			if err != nil {
				return err
			}
			for _, v := range gain {
				if v < 0 {
					return clikit.Usagef("-gain values must be >= 0, got %q", gainStr)
				}
			}
			opts.Gain = gain
		}
		if visited["contrast"] {
			if err := tcgdCheckFlagRange("contrast", contrast, 0, 4); err != nil {
				return err
			}
			opts.Contrast = contrast
		}
		if visited["saturation"] {
			if err := tcgdCheckFlagRange("saturation", saturation, 0, 4); err != nil {
				return err
			}
			opts.Saturation = saturation
		}
		if visited["vibrance"] {
			if err := tcgdCheckFlagRange("vibrance", vibrance, -1, 1); err != nil {
				return err
			}
			opts.Vibrance = vibrance
		}
		for _, f := range []struct {
			name      string
			v, lo, hi float64
			to        *float64
		}{
			{"brightness", brightness, -1, 1, &opts.Brightness},
			{"hsv-saturation", hsvSat, 0, 4, &opts.HSVSaturation},
			{"value", value, 0, 4, &opts.Value},
			{"tint-strength", tintAmount, 0, 1, &opts.TintStrength},
		} {
			if err := tcgdCheckFlagRange(f.name, f.v, f.lo, f.hi); err != nil {
				return err
			}
			*f.to = f.v
		}
		if visited["tint-color"] {
			if err := tclrCheckHexFlag("tint-color", tintColor); err != nil {
				return err
			}
			opts.TintColor = tintColor
		} else if visited["tint-strength"] {
			return clikit.Usagef("-tint-strength is how much of -tint-color to blend in: give the color too")
		}

		report, err := mediatexpack.TexColorGradeFile(strings.TrimSpace(in), strings.TrimSpace(out), opts)
		if err != nil {
			return err
		}

		doc := tcgdResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texcolorgrade"},
			TexColorGradeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, luma %.3f->%.3f, sat %.3f->%.3f)\n",
				report.Output, report.Width, report.Height, report.Preset,
				report.MeanLumaBefore, report.MeanLumaAfter,
				report.MeanSatBefore, report.MeanSatAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcgdCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcgdParseRGBFlag(name, raw string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 3 {
		return [3]float64{}, clikit.Usagef("-%s wants r,g,b (3 comma-separated numbers), got %q", name, raw)
	}
	var out [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, clikit.Usagef("-%s wants numeric r,g,b, got %q", name, raw)
		}
		out[i] = v
	}
	return out, nil
}
