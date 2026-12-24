package texw

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

// tstrStyleValues maps the -style values of gen tex warning that draw the stripes kiln gen tex stripes drew, before it was merged into warning, to the stripes pattern each draws.
var tstrStyleValues = map[string]mediatexthatch.TexStripesPattern{
	"hazard":          mediatexthatch.TexStripesPatternHazard,
	"chevron-stripes": mediatexthatch.TexStripesPatternChevron,
	"racing":          mediatexthatch.TexStripesPatternRacing,
	"crosswalk":       mediatexthatch.TexStripesPatternCrosswalk,
	"barber":          mediatexthatch.TexStripesPatternBarber,
}

// tstrStyleNames lists tstrStyleValues in help order.
var tstrStyleNames = []string{"hazard", "chevron-stripes", "racing", "crosswalk", "barber"}

// tstrFlags are the warning flags the stripe styles read, besides -style, -o, -seed and -json.
var tstrFlags = []string{"width", "height", "size", "tint", "stripes", "duty", "wear", "color1", "color2", "transparent"}

type tstrResult struct {
	clikit.Result
	mediatexthatch.TexStripesReport
}

// tstrRun draws a stripes pattern with stripes' generator into one PNG; -tint is its -preset, -stripes its -repeat, and -width, -height, -size, -tint, -stripes, -duty, -wear, -color1, -color2 and -seed take its defaults and ranges when unset, so every output stripes wrote is written byte for byte.
func tstrRun(a *clikit.IO, set map[string]bool, pattern mediatexthatch.TexStripesPattern, v twrnArgs) error {
	if err := twrnReject(set, v.style, tstrFlags); err != nil {
		return err
	}
	if strings.TrimSpace(v.out) == "" {
		return clikit.Usagef("gen tex warning requires -o <output.png>")
	}
	width, height, err := twrnSize(set, v, mediatexthatch.DefaultTexStripesWidth, mediatexthatch.DefaultTexStripesHeight, mediatexthatch.MinTexStripesDim, mediatexthatch.MaxTexStripesDim)
	if err != nil {
		return err
	}
	presetStr := string(mediatexthatch.DefaultTexStripesPreset)
	if set["tint"] {
		presetStr = v.tint
	}
	preset, err := mediatexthatch.ParseTexStripesPreset(presetStr)
	if err != nil {
		return clikit.Usagef("-tint must be one of %s with -style %s, got %q", strings.Join(mediatexthatch.ListTexStripesPresets(), ", "), v.style, presetStr)
	}
	repeat := mediatexthatch.DefaultTexStripesRepeat
	if set["stripes"] {
		repeat = v.stripes
	}
	duty := mediatexthatch.DefaultTexStripesDuty
	if set["duty"] {
		duty = v.duty
	}
	wear := mediatexthatch.DefaultTexStripesWear
	if set["wear"] {
		wear = v.wear
	}
	colorA, colorB := "", ""
	if set["color1"] {
		colorA = v.color1
	}
	if set["color2"] {
		colorB = v.color2
	}
	seed := v.seed
	if !set["seed"] {
		seed = mediatexthatch.DefaultTexStripesSeed
	}
	if err := twrnCheckIntRange("stripes", repeat, mediatexthatch.MinTexStripesRepeat, mediatexthatch.MaxTexStripesRepeat); err != nil {
		return err
	}
	if err := twrnCheckFloatRange("duty", duty, mediatexthatch.MinTexStripesDuty, mediatexthatch.MaxTexStripesDuty); err != nil {
		return err
	}
	if err := twrnCheckFloatRange("wear", wear, mediatexthatch.MinTexStripesWear, mediatexthatch.MaxTexStripesWear); err != nil {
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
		Transparent: v.transparent,
		Seed:        seed,
	}

	report, err := mediatexthatch.GenerateTexStripesFile(v.out, opts)
	if err != nil {
		return err
	}

	doc := tstrResult{
		Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texwarning"},
		TexStripesReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, repeat=%d, coverage=%.4f, wear=%.2f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Repeat, report.PrimaryCoverage, report.Wear, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
