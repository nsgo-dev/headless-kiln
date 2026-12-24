package texr

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

// trfgModeValues maps the -mode values of gen tex roof that draw the colorable roofing kiln gen tex roofing drew, before it was merged into roof, to the roofing style each draws.
var trfgModeValues = map[string]mediatexsandstone.TexRoofingStyle{
	"clay-barrel":  mediatexsandstone.TexRoofingTerracotta,
	"stone-slate":  mediatexsandstone.TexRoofingSlate,
	"scallop":      mediatexsandstone.TexRoofingScallop,
	"shake":        mediatexsandstone.TexRoofingShake,
	"straw-thatch": mediatexsandstone.TexRoofingThatch,
}

// trfgModeNames lists trfgModeValues in help order.
var trfgModeNames = []string{"clay-barrel", "stone-slate", "scallop", "shake", "straw-thatch"}

// trfgFlags are the roof flags the colorable roofing modes read.
var trfgFlags = []string{"width", "height", "size", "rows", "cols", "moss", "wear", "heightmap", "channel", "color1", "color2", "moss-color", "out-height", "out-roughness", "out-mask"}

type trfgResult struct {
	clikit.Result
	mediatexsandstone.TexRoofingReport
}

// trfgRun draws a roofing style with roofing's generator; -channel is its -mode, -heightmap is -channel height, and -width, -height, -size, -rows, -cols, -moss, -wear and -seed take its defaults and ranges when unset, so every output roofing wrote is written byte for byte.
func trfgRun(a *clikit.IO, set map[string]bool, style mediatexsandstone.TexRoofingStyle, v trofArgs) error {
	if err := trofReject(set, v.mode, trfgFlags); err != nil {
		return err
	}
	if strings.TrimSpace(v.out) == "" {
		return clikit.Usagef("gen tex roof requires -o <output.png>")
	}
	width, height, err := trofSize(set, v, mediatexsandstone.DefaultTexRoofingWidth, mediatexsandstone.DefaultTexRoofingHeight, mediatexsandstone.MinTexRoofingDim, mediatexsandstone.MaxTexRoofingDim)
	if err != nil {
		return err
	}
	channel := trofPick(set, "channel", v.channel, string(mediatexsandstone.DefaultTexRoofingMode))
	if set["heightmap"] && v.heightMap {
		if set["channel"] && channel != string(mediatexsandstone.TexRoofingHeight) {
			return clikit.Usagef("-heightmap writes the height channel; it cannot be combined with -channel %s", channel)
		}
		channel = string(mediatexsandstone.TexRoofingHeight)
	}
	mode, err := mediatexsandstone.ParseTexRoofingMode(channel)
	if err != nil {
		return clikit.Usagef("-channel must be one of %s with -mode %s, got %q", strings.Join(mediatexsandstone.ListTexRoofingModes(), ", "), v.mode, channel)
	}
	rows := trofPickInt(set, "rows", v.rows, mediatexsandstone.DefaultTexRoofingRows)
	cols := trofPickInt(set, "cols", v.cols, mediatexsandstone.DefaultTexRoofingCols)
	moss := trofPickFloat(set, "moss", v.moss, mediatexsandstone.DefaultTexRoofingMoss)
	wear := trofPickFloat(set, "wear", v.wear, mediatexsandstone.DefaultTexRoofingWear)
	seed := v.seed
	if !set["seed"] {
		seed = mediatexsandstone.DefaultTexRoofingSeed
	}
	if err := trofCheckIntRange("rows", rows, mediatexsandstone.MinTexRoofingRows, mediatexsandstone.MaxTexRoofingRows); err != nil {
		return err
	}
	if err := trofCheckIntRange("cols", cols, mediatexsandstone.MinTexRoofingCols, mediatexsandstone.MaxTexRoofingCols); err != nil {
		return err
	}
	if err := trofCheckFloatRange("moss", moss, mediatexsandstone.MinTexRoofingMoss, mediatexsandstone.MaxTexRoofingMoss); err != nil {
		return err
	}
	if err := trofCheckFloatRange("wear", wear, mediatexsandstone.MinTexRoofingWear, mediatexsandstone.MaxTexRoofingWear); err != nil {
		return err
	}

	opts := mediatexsandstone.TexRoofingOptions{
		Width:     width,
		Height:    height,
		Style:     style,
		Mode:      mode,
		Rows:      rows,
		Cols:      cols,
		Moss:      moss,
		Wear:      wear,
		Color1:    v.color1,
		Color2:    v.color2,
		MossColor: trofPick(set, "moss-color", v.mossColor, mediatexsandstone.DefaultTexRoofingMossColor),
		Seed:      seed,
	}
	outputs := mediatexsandstone.TexRoofingOutputs{
		Primary:   v.out,
		Height:    v.outHeight,
		Roughness: v.outRoughness,
		Mask:      v.outMask,
	}

	report, err := mediatexsandstone.GenerateTexRoofingFiles(outputs, opts)
	if err != nil {
		if strings.Contains(err.Error(), "invalid hex color") {
			return clikit.Usagef("%v", err)
		}
		return err
	}

	doc := trfgResult{
		Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texroof"},
		TexRoofingReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, grid=%dx%d, luma=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Style, report.Mode,
			report.Cols, report.Rows, report.MeanLuminance, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
