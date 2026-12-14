package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texlutCommand = &command{
	name:    "texlut",
	args:    "[input-image]",
	summary: "Generate or apply game-engine horizontal strip 3D color grading LUTs",
	define:  tlutDefine,
}

type tlutResult struct {
	result
	media.TexLUTReport
}

func tlutDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr       string
		presetStr     string
		size          int
		lutPath       string
		strength      float64
		preserveAlpha bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&modeStr, "mode", "apply", "operation `mode` (gen or apply)")
	fs.StringVar(&presetStr, "preset", "", "LUT look `preset` (identity, teal-orange, noir-bw, vintage-warm, cyber-magenta, bleach-bypass, forest-emerald or horror-desat; defaults to identity in gen mode)")
	fs.IntVar(&size, "size", 16, "LUT cube dimension `N` for -mode gen (8, 16 or 32; outputs N*N x N strip PNG)")
	fs.StringVar(&lutPath, "lut", "", "horizontal strip 3D LUT PNG `file` for -mode apply")
	fs.Float64Var(&strength, "strength", 1.0, "LUT blend `strength` for -mode apply (0..1)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the original alpha channel unmodified in -mode apply")
	fs.StringVar(&out, "o", "", "output image `file` (required; .png for gen, .png/.jpg/.jpeg for apply)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		mode := strings.ToLower(strings.TrimSpace(modeStr))
		if mode != "gen" && mode != "apply" {
			return usagef("-mode must be gen or apply, got %q", modeStr)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texlut needs -o <output-image>")
		}

		var report media.TexLUTReport
		var err error

		switch mode {
		case "gen":
			if len(args) != 0 {
				return usagef("texlut -mode gen takes no positional arguments, got %d", len(args))
			}
			if strings.TrimSpace(lutPath) != "" {
				return usagef("-lut is only valid with -mode apply")
			}
			if size != 8 && size != 16 && size != 32 {
				return usagef("-size must be 8, 16 or 32, got %d", size)
			}
			preset := media.TexLUTPresetIdentity
			if strings.TrimSpace(presetStr) != "" {
				preset, err = media.ParseTexLUTPreset(presetStr)
				if err != nil {
					return usagef("-preset: %v", err)
				}
			}
			report, err = media.GenerateStripLUTFile(out, media.TexLUTGenOptions{
				Preset: preset,
				Size:   size,
			})
			if err != nil {
				return err
			}

		case "apply":
			if len(args) != 1 {
				return usagef("texlut -mode apply takes one input image, got %d arguments", len(args))
			}
			if err := tlutCheckStrength(strength); err != nil {
				return err
			}
			lutClean := strings.TrimSpace(lutPath)
			presetClean := strings.TrimSpace(presetStr)
			if lutClean != "" && presetClean != "" {
				return usagef("-lut and -preset are mutually exclusive")
			}
			if lutClean == "" && presetClean == "" {
				return usagef("texlut -mode apply needs -lut <strip.png> or -preset <name>")
			}
			var preset media.TexLUTPreset
			if presetClean != "" {
				preset, err = media.ParseTexLUTPreset(presetClean)
				if err != nil {
					return usagef("-preset: %v", err)
				}
			}
			opts := media.DefaultTexLUTApplyOptions()
			opts.Preset = preset
			opts.LUTPath = lutClean
			opts.Strength = strength
			opts.PreserveAlpha = preserveAlpha

			report, err = media.ApplyLUTFile(args[0], out, opts)
			if err != nil {
				return err
			}
		}

		doc := tlutResult{
			result:       result{Version: jsonVersion, Command: "texlut"},
			TexLUTReport: report,
		}
		if !asJSON {
			if report.Mode == "gen" {
				fmt.Fprintf(a.stdout, "%s (%dx%d, lut=%d^3, preset=%s)\n",
					report.Output, report.Width, report.Height, report.LUTSize, report.Preset)
			} else {
				source := report.Preset
				if report.LUT != "" {
					source = report.LUT
				}
				fmt.Fprintf(a.stdout, "%s (%dx%d, lut=%d^3, source=%s, strength=%.2f)\n",
					report.Output, report.Width, report.Height, report.LUTSize, source, report.Strength)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tlutCheckStrength(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return usagef("-strength must be between 0 and 1, got %v", v)
	}
	return nil
}
