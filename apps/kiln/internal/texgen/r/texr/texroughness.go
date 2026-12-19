package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexroughnessCommand = &clikit.Command{
	Name:    "texroughness",
	Summary: "Synthesize a physically bounded PBR roughness or Unity smoothness map from an albedo or height texture",
	Define:  trghRoughnessDefine,
}

type trghRoughnessResult struct {
	clikit.Result
	mediatexsandstone.TexRoughnessReport
}

func trghRoughnessDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath     string
		outPath    string
		preset     string
		minVal     float64
		maxVal     float64
		variance   float64
		radius     int
		contrast   float64
		invertLuma bool
		smoothness bool
		wrap       bool
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input albedo or height texture `file` (required)")
	fs.StringVar(&outPath, "out", "", "output grayscale RGBA PNG or JPEG `file` (required)")
	fs.StringVar(&preset, "preset", "custom", "material roughness `preset` ("+strings.Join(mediatexsandstone.ListTexRoughnessPresets(), ", ")+")")
	fs.Float64Var(&minVal, "min", 0.15, "minimum roughness `bound` in [0, 1] (overrides preset when set)")
	fs.Float64Var(&maxVal, "max", 0.85, "maximum roughness `bound` in [0, 1] (overrides preset when set)")
	fs.Float64Var(&variance, "variance", 0.30, "local micro-variance blend `weight` in [0, 1] (overrides preset when set)")
	fs.IntVar(&radius, "radius", 2, "local micro-variance neighborhood `radius` in pixels (1..16)")
	fs.Float64Var(&contrast, "contrast", 1.0, "roughness contrast `multiplier` around 0.5 (>0)")
	fs.BoolVar(&invertLuma, "invert-luma", true, "invert luminance so dark crevices are rougher than bright ridges")
	fs.BoolVar(&smoothness, "smoothness", false, "output Unity-style smoothness map (1 - roughness)")
	fs.BoolVar(&wrap, "wrap", true, "wrap neighborhood sampling toroidally for tileable textures")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texroughness takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texroughness requires -in <input-file>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texroughness requires -out <output-file>")
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		if setFlags["min"] {
			if err := trghRoughnessCheckRange("min", minVal, 0, 1); err != nil {
				return err
			}
		}
		if setFlags["max"] {
			if err := trghRoughnessCheckRange("max", maxVal, 0, 1); err != nil {
				return err
			}
		}
		if setFlags["variance"] {
			if err := trghRoughnessCheckRange("variance", variance, 0, 1); err != nil {
				return err
			}
		}
		if radius < 1 || radius > 16 {
			return clikit.Usagef("-radius must be between 1 and 16, got %d", radius)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0 {
			return clikit.Usagef("-contrast must be greater than 0, got %v", contrast)
		}

		opts := mediatexsandstone.DefaultTexRoughnessOptions()
		opts.Preset = preset
		if setFlags["min"] {
			opts.Min = minVal
			opts.MinSet = true
		}
		if setFlags["max"] {
			opts.Max = maxVal
			opts.MaxSet = true
		}
		if setFlags["variance"] {
			opts.VarianceWeight = variance
			opts.VarianceWeightSet = true
		}
		opts.Radius = radius
		opts.RadiusSet = true
		opts.Contrast = contrast
		opts.ContrastSet = true
		opts.InvertLuma = invertLuma
		opts.InvertLumaSet = true
		opts.Smoothness = smoothness
		opts.Wrap = wrap
		opts.WrapSet = true

		if err := trghRoughnessValidatePresetAndBounds(opts); err != nil {
			return err
		}

		report, err := mediatexsandstone.TexRoughnessFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := trghRoughnessResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texroughness"},
			TexRoughnessReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, range=[%.2f,%.2f], smoothness=%t, actual=[%.3f,%.3f], mean=%.3f)\n",
				report.Output, report.Width, report.Height, report.Preset,
				report.Min, report.Max, report.Smoothness,
				report.ActualMin, report.ActualMax, report.MeanValue)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trghRoughnessCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func trghRoughnessValidatePresetAndBounds(opts mediatexsandstone.TexRoughnessOptions) error {
	valid := false
	p := strings.ToLower(strings.TrimSpace(opts.Preset))
	if p == "" {
		p = "custom"
	}
	for _, name := range mediatexsandstone.ListTexRoughnessPresets() {
		if p == name {
			valid = true
			break
		}
	}
	if !valid {
		return clikit.Usagef("-preset must be one of %s, got %q", strings.Join(mediatexsandstone.ListTexRoughnessPresets(), ", "), opts.Preset)
	}
	if opts.MinSet && opts.MaxSet && opts.Min > opts.Max {
		return clikit.Usagef("-min (%v) must be <= -max (%v)", opts.Min, opts.Max)
	}
	return nil
}
