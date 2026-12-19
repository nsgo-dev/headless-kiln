package texch

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexchannelmixCommand = &clikit.Command{
	Name:    "texchannelmix",
	Summary: "Transform texture RGB channels with a 3x3 color matrix, bias offsets, row normalization, linear-light mode and presets",
	Define:  tcmxDefine,
}

type tcmxResult struct {
	clikit.Result
	mediatexpack.TexChannelMixReport
}

func tcmxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		in            string
		out           string
		preset        string
		redStr        string
		greenStr      string
		blueStr       string
		offsetStr     string
		mix           float64
		linear        bool
		normalizeRows bool
		asJSON        bool
	)

	fs.StringVar(&in, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&out, "out", "", "output PNG or JPEG `file` (required)")
	fs.StringVar(&preset, "preset", mediatexpack.TexChannelMixPresetCustom, "color-matrix `preset` ("+strings.Join(mediatexpack.ListTexChannelMixPresets(), ", ")+")")
	fs.StringVar(&redStr, "red", "1,0,0", "output red row weights `r,g,b` (overrides preset)")
	fs.StringVar(&greenStr, "green", "0,1,0", "output green row weights `r,g,b` (overrides preset)")
	fs.StringVar(&blueStr, "blue", "0,0,1", "output blue row weights `r,g,b` (overrides preset)")
	fs.StringVar(&offsetStr, "offset", "0,0,0", "additive RGB bias `r,g,b` (-1..1 per channel; overrides preset)")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` between original and matrix-mixed RGB (0..1)")
	fs.BoolVar(&linear, "linear", false, "apply matrix multiply in IEC linear light instead of sRGB")
	fs.BoolVar(&normalizeRows, "normalize-rows", false, "normalize each matrix row with non-zero sum to sum to 1.0")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texchannelmix takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(in) == "" {
			return clikit.Usagef("texchannelmix needs -in <input-image>")
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texchannelmix needs -out <output-image>")
		}

		opts, err := mediatexpack.TexChannelMixPresetOptions(preset)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["red"] {
			v, err := tcmxParseVec3Flag("red", redStr)
			if err != nil {
				return err
			}
			opts.Red = v
		}
		if visited["green"] {
			v, err := tcmxParseVec3Flag("green", greenStr)
			if err != nil {
				return err
			}
			opts.Green = v
		}
		if visited["blue"] {
			v, err := tcmxParseVec3Flag("blue", blueStr)
			if err != nil {
				return err
			}
			opts.Blue = v
		}
		if visited["offset"] {
			v, err := tcmxParseVec3Flag("offset", offsetStr)
			if err != nil {
				return err
			}
			for _, c := range v {
				if c < -1 || c > 1 {
					return clikit.Usagef("-offset values must be between -1 and 1, got %q", offsetStr)
				}
			}
			opts.Offset = v
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
			return clikit.Usagef("-mix must be between 0 and 1, got %v", mix)
		}
		opts.Mix = mix
		opts.Linear = linear
		opts.NormalizeRows = normalizeRows

		report, err := mediatexpack.TexChannelMixFile(strings.TrimSpace(in), strings.TrimSpace(out), opts)
		if err != nil {
			return err
		}

		doc := tcmxResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texchannelmix"},
			TexChannelMixReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mix=%.2f, linear=%t, rgb [%.3f,%.3f,%.3f]->[%.3f,%.3f,%.3f])\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mix, report.Linear,
				report.MeanRGBBefore[0], report.MeanRGBBefore[1], report.MeanRGBBefore[2],
				report.MeanRGBAfter[0], report.MeanRGBAfter[1], report.MeanRGBAfter[2])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcmxParseVec3Flag(name, raw string) ([3]float64, error) {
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
