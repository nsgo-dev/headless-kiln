package texr

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// tsclModeValues maps the -mode values of gen tex roof that draw the shingles kiln gen tex scales drew, before it was merged into scale and roof, to the scales pattern each draws.
var tsclModeValues = map[string]mediasprite.TexScalesPattern{
	"shingles": mediasprite.TexScalesShingles,
}

// tsclModeNames lists tsclModeValues in help order.
var tsclModeNames = []string{"shingles"}

// tsclFlags are the roof flags the scales shingle modes read.
var tsclFlags = []string{"width", "height", "size", "finish", "cols", "rows", "variation", "color1", "color2", "heightmap"}

type tsclResult struct {
	clikit.Result
	mediasprite.TexScalesReport
}

// tsclRun draws a scales pattern with scales' generator into one PNG; -finish takes its color presets, and -width, -height, -size, -finish, -cols, -rows, -variation and -seed take its defaults and ranges when unset, so every output scales wrote for the pattern is written byte for byte.
func tsclRun(a *clikit.IO, set map[string]bool, pattern mediasprite.TexScalesPattern, v trofArgs) error {
	if err := trofReject(set, v.mode, tsclFlags); err != nil {
		return err
	}
	if strings.TrimSpace(v.out) == "" {
		return clikit.Usagef("gen tex roof requires -o <output.png>")
	}
	width, height, err := trofSize(set, v, mediasprite.DefaultTexScalesWidth, mediasprite.DefaultTexScalesHeight, mediasprite.MinTexScalesDim, mediasprite.MaxTexScalesDim)
	if err != nil {
		return err
	}
	presetStr := trofPick(set, "finish", v.preset, string(mediasprite.DefaultTexScalesPreset))
	preset, err := mediasprite.ParseTexScalesPreset(presetStr)
	if err != nil {
		return clikit.Usagef("-finish must be one of %s with -mode %s, got %q", strings.Join(mediasprite.ListTexScalesPresets(), ", "), v.mode, presetStr)
	}
	cols := trofPickInt(set, "cols", v.cols, mediasprite.DefaultTexScalesCols)
	rows := trofPickInt(set, "rows", v.rows, mediasprite.DefaultTexScalesRows)
	variation := trofPickFloat(set, "variation", v.variation, mediasprite.DefaultTexScalesVariation)
	seed := v.seed
	if !set["seed"] {
		seed = mediasprite.DefaultTexScalesSeed
	}
	if err := trofCheckIntRange("cols", cols, mediasprite.MinTexScalesCols, mediasprite.MaxTexScalesCols); err != nil {
		return err
	}
	if err := trofCheckIntRange("rows", rows, mediasprite.MinTexScalesRows, mediasprite.MaxTexScalesRows); err != nil {
		return err
	}
	if err := trofCheckFloatRange("variation", variation, mediasprite.MinTexScalesVariation, mediasprite.MaxTexScalesVariation); err != nil {
		return err
	}

	opts := mediasprite.TexScalesOptions{
		Width:     width,
		Height:    height,
		Pattern:   pattern,
		Preset:    preset,
		Cols:      cols,
		Rows:      rows,
		Variation: variation,
		ColorA:    v.color1,
		ColorB:    v.color2,
		HeightMap: v.heightMap,
		Seed:      seed,
	}

	report, err := mediasprite.GenerateTexScalesFile(v.out, opts)
	if err != nil {
		return err
	}

	doc := tsclResult{
		Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texroof"},
		TexScalesReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, grid=%dx%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Pattern, report.Preset,
			report.Cols, report.Rows, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
