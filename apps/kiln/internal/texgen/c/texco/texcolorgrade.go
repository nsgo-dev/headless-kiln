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
	Summary: "Color-grade textures with ASC-CDL lift/gamma/gain, exposure, white balance, contrast, saturation, vibrance and look presets",
	Define:  tcgdDefine,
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
		asJSON      bool
	)
	fs.StringVar(&in, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&out, "out", "", "output PNG or JPEG `file` (required)")
	fs.StringVar(&preset, "preset", mediatexpack.TexColorGradePresetNone, "look `preset` (none, cinematic, warm, cold, noir, vintage or cyberpunk)")
	fs.Float64Var(&exposure, "exposure", 0, "exposure shift in `stops` (-5..5)")
	fs.Float64Var(&temperature, "temperature", 0, "white-balance temperature `shift` (-1 cool blue .. +1 warm amber)")
	fs.Float64Var(&tint, "tint", 0, "white-balance tint `shift` (-1 green .. +1 magenta)")
	fs.StringVar(&liftStr, "lift", "0,0,0", "ASC-CDL shadow lift `r,g,b` (-1..1 per channel)")
	fs.StringVar(&gammaStr, "gamma", "1,1,1", "ASC-CDL midtone gamma `r,g,b` (>0 per channel)")
	fs.StringVar(&gainStr, "gain", "1,1,1", "ASC-CDL highlight gain `r,g,b` (>=0 per channel)")
	fs.Float64Var(&contrast, "contrast", 1, "contrast `multiplier` pivoted around 0.5 (0..4)")
	fs.Float64Var(&saturation, "saturation", 1, "saturation `multiplier` (0..4)")
	fs.Float64Var(&vibrance, "vibrance", 0, "vibrance `boost` (-1..1; boosts muted colors more than vivid colors)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcolorgrade takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(in) == "" {
			return clikit.Usagef("texcolorgrade needs -in <input-image>")
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcolorgrade needs -out <output-image>")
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
