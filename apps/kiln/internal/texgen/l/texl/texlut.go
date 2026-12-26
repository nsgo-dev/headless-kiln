package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexlutCommand = &clikit.Command{
	Name:    "texlut",
	Args:    "[input-image]",
	Summary: "Generate or apply 3D color grading LUTs, as game-engine horizontal strips or square Hald CLUTs",
	Define:  clikit.OneInput(tlutDefine),
}

type tlutResult struct {
	clikit.Result
	mediatexmagic.TexLUTReport
}

func tlutDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr       string
		presetStr     string
		size          int
		layoutStr     string
		lutPath       string
		strength      float64
		preserveAlpha bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&modeStr, "mode", "apply", "operation `mode` (gen or apply)")
	fs.StringVar(&presetStr, "preset", "", "LUT look `preset` (identity, teal-orange, noir-bw, vintage-warm, cyber-magenta, bleach-bypass, forest-emerald or horror-desat; defaults to identity in gen mode)")
	fs.StringVar(&layoutStr, "layout", mediatexmagic.TexLUTLayoutStrip, "image `layout` of the LUT -mode gen writes: strip, the N*N x N row of slices game engines read, or hald, the square Hald CLUT photo tools read")
	fs.IntVar(&size, "size", 0, "`N` colours along each axis of the cube -mode gen writes: 4..64 for a strip (default 16) or a square number from 4 to 256 for hald (default 64, a 512x512 image)")
	fs.StringVar(&lutPath, "lut", "", "3D LUT image `file` for -mode apply, a strip or a Hald CLUT")
	fs.Float64Var(&strength, "mix", 1.0, "LUT blend `strength` for -mode apply (0..1)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the original alpha channel unmodified in -mode apply")
	fs.StringVar(&out, "o", "", "output image `file` (required; .png for gen, .png/.jpg/.jpeg for apply)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		mode := strings.ToLower(strings.TrimSpace(modeStr))
		if mode != "gen" && mode != "apply" {
			return clikit.Usagef("-mode must be gen or apply, got %q", modeStr)
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texlut needs -o <output-image>")
		}

		var report mediatexmagic.TexLUTReport
		var err error

		switch mode {
		case "gen":
			if len(args) != 0 {
				return clikit.Usagef("texlut -mode gen takes no positional arguments, got %d", len(args))
			}
			if strings.TrimSpace(lutPath) != "" {
				return clikit.Usagef("-lut is only valid with -mode apply")
			}
			layout := strings.ToLower(strings.TrimSpace(layoutStr))
			sizeSet := false
			fs.Visit(func(f *flag.Flag) { sizeSet = sizeSet || f.Name == "size" })
			switch layout {
			case mediatexmagic.TexLUTLayoutStrip:
				if sizeSet && (size < 4 || size > 64) {
					return clikit.Usagef("-size must be 4..64 for a strip, got %d", size)
				}
			case mediatexmagic.TexLUTLayoutHald:
				if r := int(math.Round(math.Sqrt(float64(max(size, 0))))); sizeSet && (size < 4 || size > 256 || r*r != size) {
					return clikit.Usagef("-size must be a square number from 4 to 256 for -layout hald, such as 16, 25, 36 or 64, got %d", size)
				}
			default:
				return clikit.Usagef("-layout must be strip or hald, got %q", layoutStr)
			}
			preset := mediatexmagic.TexLUTPresetIdentity
			if strings.TrimSpace(presetStr) != "" {
				preset, err = mediatexmagic.ParseTexLUTPreset(presetStr)
				if err != nil {
					return clikit.Usagef("-preset: %v", err)
				}
			}
			report, err = mediatexmagic.GenerateLUTFile(out, mediatexmagic.TexLUTGenOptions{
				Preset: preset,
				Layout: layout,
				Size:   size,
			})
			if err != nil {
				return err
			}

		case "apply":
			if len(args) != 1 {
				return clikit.Usagef("texlut -mode apply takes one input image, got %d arguments", len(args))
			}
			if err := tlutCheckStrength(strength); err != nil {
				return err
			}
			lutClean := strings.TrimSpace(lutPath)
			presetClean := strings.TrimSpace(presetStr)
			if lutClean != "" && presetClean != "" {
				return clikit.Usagef("-lut and -preset are mutually exclusive")
			}
			if lutClean == "" && presetClean == "" {
				return clikit.Usagef("texlut -mode apply needs -lut <lut.png> or -preset <name>")
			}
			var preset mediatexmagic.TexLUTPreset
			if presetClean != "" {
				preset, err = mediatexmagic.ParseTexLUTPreset(presetClean)
				if err != nil {
					return clikit.Usagef("-preset: %v", err)
				}
			}
			opts := mediatexmagic.DefaultTexLUTApplyOptions()
			opts.Preset = preset
			opts.LUTPath = lutClean
			opts.Strength = strength
			opts.PreserveAlpha = preserveAlpha

			report, err = mediatexmagic.ApplyLUTFile(args[0], out, opts)
			if err != nil {
				return err
			}
		}

		doc := tlutResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texlut"},
			TexLUTReport: report,
		}
		if !asJSON {
			if report.Mode == "gen" {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, lut=%d^3, preset=%s)\n",
					report.Output, report.Width, report.Height, report.LUTSize, report.Preset)
			} else {
				source := report.Preset
				if report.LUT != "" {
					source = report.LUT
				}
				fmt.Fprintf(a.Stdout, "%s (%dx%d, lut=%d^3, source=%s, strength=%.2f)\n",
					report.Output, report.Width, report.Height, report.LUTSize, source, report.Strength)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlutCheckStrength(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return clikit.Usagef("-mix must be between 0 and 1, got %v", v)
	}
	return nil
}
