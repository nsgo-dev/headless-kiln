package texr

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

// tshgModeValues maps the -mode values of gen tex roof that draw the shingles kiln gen tex shingle drew for the -preset values it gave up to roof, to that preset.
var tshgModeValues = map[string]mediatexspecaa.TexShinglePreset{
	"fishscale": mediatexspecaa.TexShinglePresetFishscale,
}

// tshgModeNames lists tshgModeValues in help order.
var tshgModeNames = []string{"fishscale"}

// tshgFlags are the roof flags the modes kiln gen tex shingle gave up read.
var tshgFlags = []string{"width", "height", "size", "rows", "cols", "moss", "wear", "heightmap", "channel", "overlap", "grain-strength", "out-albedo", "out-normal", "out-roughness", "out-height", "out-ao"}

type tshgResult struct {
	clikit.Result
	mediatexspecaa.TexShingleReport
}

// tshgRun draws a shingle preset with shingle's generator; -channel is its -mode, -wear its -weathering, -moss its -moss-amount, -heightmap is -channel height, and -width, -height, -size, -rows, -cols, -overlap, -grain-strength, -wear, -moss and -seed take its defaults and ranges when unset, so every output shingle wrote for the preset is written byte for byte.
func tshgRun(a *clikit.IO, set map[string]bool, preset mediatexspecaa.TexShinglePreset, v trofArgs) error {
	if err := trofReject(set, v.mode, tshgFlags); err != nil {
		return err
	}
	if strings.TrimSpace(v.out) == "" {
		return clikit.Usagef("gen tex roof requires -o <output.png>")
	}
	width, height, err := trofSize(set, v, mediatexspecaa.DefaultTexShingleWidth, mediatexspecaa.DefaultTexShingleHeight, mediatexspecaa.MinTexShingleDim, mediatexspecaa.MaxTexShingleDim)
	if err != nil {
		return err
	}
	channel := trofPick(set, "channel", v.channel, string(mediatexspecaa.DefaultTexShingleMode))
	if set["heightmap"] && v.heightMap {
		if set["channel"] && channel != string(mediatexspecaa.TexShingleModeHeight) {
			return clikit.Usagef("-heightmap writes the height channel; it cannot be combined with -channel %s", channel)
		}
		channel = string(mediatexspecaa.TexShingleModeHeight)
	}
	mode, err := mediatexspecaa.ParseTexShingleMode(channel)
	if err != nil {
		return clikit.Usagef("-channel must be one of %s with -mode %s, got %q", strings.Join(mediatexspecaa.ListTexShingleModes(), ", "), v.mode, channel)
	}
	rows := trofPickInt(set, "rows", v.rows, mediatexspecaa.DefaultTexShingleRows)
	cols := trofPickInt(set, "cols", v.cols, mediatexspecaa.DefaultTexShingleCols)
	overlap := trofPickFloat(set, "overlap", v.overlap, mediatexspecaa.DefaultTexShingleOverlap)
	grainStrength := trofPickFloat(set, "grain-strength", v.grainStrength, mediatexspecaa.DefaultTexShingleGrainStrength)
	weathering := trofPickFloat(set, "wear", v.wear, mediatexspecaa.DefaultTexShingleWeathering)
	mossAmount := trofPickFloat(set, "moss", v.moss, mediatexspecaa.DefaultTexShingleMossAmount)
	seed := v.seed
	if !set["seed"] {
		seed = mediatexspecaa.DefaultTexShingleSeed
	}
	if err := trofCheckIntRange("rows", rows, mediatexspecaa.MinTexShingleRows, mediatexspecaa.MaxTexShingleRows); err != nil {
		return err
	}
	if err := trofCheckIntRange("cols", cols, mediatexspecaa.MinTexShingleCols, mediatexspecaa.MaxTexShingleCols); err != nil {
		return err
	}
	if err := trofCheckFloatRange("overlap", overlap, mediatexspecaa.MinTexShingleOverlap, mediatexspecaa.MaxTexShingleOverlap); err != nil {
		return err
	}
	if err := trofCheckFloatRange("grain-strength", grainStrength, mediatexspecaa.MinTexShingleGrainStrength, mediatexspecaa.MaxTexShingleGrainStrength); err != nil {
		return err
	}
	if err := trofCheckFloatRange("wear", weathering, mediatexspecaa.MinTexShingleWeathering, mediatexspecaa.MaxTexShingleWeathering); err != nil {
		return err
	}
	if err := trofCheckFloatRange("moss", mossAmount, mediatexspecaa.MinTexShingleMossAmount, mediatexspecaa.MaxTexShingleMossAmount); err != nil {
		return err
	}

	opts := mediatexspecaa.TexShingleOptions{
		Width:            width,
		Height:           height,
		Preset:           preset,
		Mode:             mode,
		Rows:             rows,
		Cols:             cols,
		Overlap:          overlap,
		GrainStrength:    grainStrength,
		GrainStrengthSet: true,
		Weathering:       weathering,
		WeatheringSet:    true,
		MossAmount:       mossAmount,
		MossAmountSet:    true,
		Seed:             seed,
	}
	outputs := mediatexspecaa.TexShingleOutputs{
		Primary:   v.out,
		Albedo:    v.outAlbedo,
		Normal:    v.outNormal,
		Roughness: v.outRoughness,
		Height:    v.outHeight,
		AO:        v.outAO,
	}

	report, err := mediatexspecaa.GenerateTexShingleFiles(outputs, opts)
	if err != nil {
		return err
	}

	doc := tshgResult{
		Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texroof"},
		TexShingleReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, grid=%dx%d, overlap=%.2f, seed=%d, luma=%.4f, ao=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Preset, report.Mode,
			report.Cols, report.Rows, report.Overlap, report.Seed,
			report.MeanLuminance, report.MeanAO, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
