package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexstripesCommand = &clikit.Command{
	Name:    "texstripes",
	Summary: "Synthesize seamless procedural industrial hazard, chevron, racing, crosswalk, and barber-pole stripe textures",
	Define:  tstrDefine,
}

type tstrResult struct {
	clikit.Result
	mediatexthatch.TexStripesReport
}

func tstrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width       int
		height      int
		patternStr  string
		presetStr   string
		repeat      int
		duty        float64
		wear        float64
		colorA      string
		colorB      string
		transparent bool
		seed        int64
		out         string
		asJSON      bool
	)

	fs.IntVar(&width, "width", mediatexthatch.DefaultTexStripesWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexStripesDim, mediatexthatch.MaxTexStripesDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexStripesHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexStripesDim, mediatexthatch.MaxTexStripesDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexStripesDim, mediatexthatch.MaxTexStripesDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexthatch.DefaultTexStripesPattern), "stripe `pattern` ("+strings.Join(mediatexthatch.ListTexStripesPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatexthatch.DefaultTexStripesPreset), "color palette `preset` ("+strings.Join(mediatexthatch.ListTexStripesPresets(), ", ")+")")
	fs.IntVar(&repeat, "repeat", mediatexthatch.DefaultTexStripesRepeat, fmt.Sprintf("integer tile `repeat` count for seamless tiling (%d..%d)", mediatexthatch.MinTexStripesRepeat, mediatexthatch.MaxTexStripesRepeat))
	fs.Float64Var(&duty, "duty", mediatexthatch.DefaultTexStripesDuty, fmt.Sprintf("primary stripe width `fraction` (%g..%g)", mediatexthatch.MinTexStripesDuty, mediatexthatch.MaxTexStripesDuty))
	fs.Float64Var(&wear, "wear", mediatexthatch.DefaultTexStripesWear, fmt.Sprintf("painted-wear chipping and tire-scuff grime `amount` (%g..%g)", mediatexthatch.MinTexStripesWear, mediatexthatch.MaxTexStripesWear))
	fs.StringVar(&colorA, "color1", "", "primary stripe `#RRGGBB` or #RRGGBBAA hex color override")
	fs.StringVar(&colorB, "color2", "", "background stripe `#RRGGBB` or #RRGGBBAA hex color override (ignored with -transparent)")
	fs.BoolVar(&transparent, "transparent", false, "make the background transparent alpha for trim-sheet and road-decal overlays")
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexStripesSeed, "deterministic `seed` for -wear distress noise")
	fs.StringVar(&out, "o", "", "output stripe texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex stripes takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex stripes requires -o <output.png>")
		}

		pattern, err := mediatexthatch.ParseTexStripesPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := mediatexthatch.ParseTexStripesPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tstrCheckIntRange("width", width, mediatexthatch.MinTexStripesDim, mediatexthatch.MaxTexStripesDim); err != nil {
			return err
		}
		if err := tstrCheckIntRange("height", height, mediatexthatch.MinTexStripesDim, mediatexthatch.MaxTexStripesDim); err != nil {
			return err
		}
		if err := tstrCheckIntRange("repeat", repeat, mediatexthatch.MinTexStripesRepeat, mediatexthatch.MaxTexStripesRepeat); err != nil {
			return err
		}
		if err := tstrCheckFloatRange("duty", duty, mediatexthatch.MinTexStripesDuty, mediatexthatch.MaxTexStripesDuty); err != nil {
			return err
		}
		if err := tstrCheckFloatRange("wear", wear, mediatexthatch.MinTexStripesWear, mediatexthatch.MaxTexStripesWear); err != nil {
			return err
		}

		opts := mediatexthatch.TexStripesOptions{
			Width:       width,
			Height:      height,
			Pattern:     pattern,
			Preset:      preset,
			Repeat:      repeat,
			Duty:        duty,
			Wear:        wear,
			ColorA:      colorA,
			ColorB:      colorB,
			Transparent: transparent,
			Seed:        seed,
		}

		report, err := mediatexthatch.GenerateTexStripesFile(out, opts)
		if err != nil {
			return err
		}

		doc := tstrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texstripes"},
			TexStripesReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, repeat=%d, coverage=%.4f, wear=%.2f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Repeat, report.PrimaryCoverage, report.Wear, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tstrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tstrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
