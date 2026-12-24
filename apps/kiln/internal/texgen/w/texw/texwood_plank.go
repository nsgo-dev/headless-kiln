package texw

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// twdpPatternValues maps the -pattern values of gen tex wood that draw the plank layouts kiln gen tex woodplank drew, before it was merged into wood, to the woodplank pattern each draws.
var twdpPatternValues = map[string]mediatrimsheet.TexWoodPlankPattern{
	"staggered": mediatrimsheet.TexWoodPlankStaggered,
	"decking":   mediatrimsheet.TexWoodPlankDecking,
	"parquet":   mediatrimsheet.TexWoodPlankParquet,
	"chevron":   mediatrimsheet.TexWoodPlankChevron,
	"shipdeck":  mediatrimsheet.TexWoodPlankShipdeck,
}

// twdpPatternNames lists twdpPatternValues in help order.
var twdpPatternNames = []string{"staggered", "decking", "parquet", "chevron", "shipdeck"}

// twdpFlags are the wood flags the plank layouts read, besides -pattern, -o, -seed and -json.
var twdpFlags = []string{"width", "height", "size", "mode", "heightmap", "planks-x", "planks-y", "seam", "bevel", "grain", "knots", "nails", "color1", "color2", "gap-color", "out-height", "out-roughness", "out-mask"}

type twdpResult struct {
	clikit.Result
	mediatrimsheet.TexWoodPlankReport
}

// twdpRun draws a woodplank pattern with woodplank's generator; -planks-y is its -rows, -planks-x its -cols, -seam its -gap, -heightmap is -mode height, and every flag takes its default and range when unset, so every output woodplank wrote is written byte for byte.
func twdpRun(a *clikit.IO, set map[string]bool, pattern mediatrimsheet.TexWoodPlankPattern, v twodArgs) error {
	if err := twodReject(set, v.pattern, twdpFlags); err != nil {
		return err
	}
	if strings.TrimSpace(v.out) == "" {
		return clikit.Usagef("gen tex wood requires -o <output.png>")
	}
	width, height, err := twodSize(set, v, mediatrimsheet.DefaultTexWoodPlankWidth, mediatrimsheet.DefaultTexWoodPlankHeight, mediatrimsheet.MinTexWoodPlankDim, mediatrimsheet.MaxTexWoodPlankDim)
	if err != nil {
		return err
	}
	modeStr := twodPick(set, "mode", v.mode, string(mediatrimsheet.DefaultTexWoodPlankMode))
	if set["heightmap"] && v.heightMap {
		if set["mode"] && strings.ToLower(strings.TrimSpace(modeStr)) != string(mediatrimsheet.TexWoodPlankModeHeight) {
			return clikit.Usagef("-heightmap writes the height map; it cannot be combined with -mode %s", modeStr)
		}
		modeStr = string(mediatrimsheet.TexWoodPlankModeHeight)
	}
	mode, err := mediatrimsheet.ParseTexWoodPlankMode(modeStr)
	if err != nil {
		return clikit.Usagef("-mode must be one of %s with -pattern %s, got %q", strings.Join(mediatrimsheet.ListTexWoodPlankModes(), ", "), v.pattern, modeStr)
	}
	rows := twodPickInt(set, "planks-y", v.planksY, mediatrimsheet.DefaultTexWoodPlankRows)
	cols := twodPickInt(set, "planks-x", v.planksX, mediatrimsheet.DefaultTexWoodPlankCols)
	gap := twodPickFloat(set, "seam", v.seam, mediatrimsheet.DefaultTexWoodPlankGap)
	bevel := twodPickFloat(set, "bevel", v.bevel, mediatrimsheet.DefaultTexWoodPlankBevel)
	grain := twodPickFloat(set, "grain", v.grain, mediatrimsheet.DefaultTexWoodPlankGrain)
	knots := twodPickFloat(set, "knots", v.knots, mediatrimsheet.DefaultTexWoodPlankKnots)
	seed := v.seed
	if !set["seed"] {
		seed = mediatrimsheet.DefaultTexWoodPlankSeed
	}
	if err := twodCheckIntRange("planks-y", rows, mediatrimsheet.MinTexWoodPlankRows, mediatrimsheet.MaxTexWoodPlankRows); err != nil {
		return err
	}
	if err := twodCheckIntRange("planks-x", cols, mediatrimsheet.MinTexWoodPlankCols, mediatrimsheet.MaxTexWoodPlankCols); err != nil {
		return err
	}
	if err := twodCheckFloatRange("seam", gap, mediatrimsheet.MinTexWoodPlankGap, mediatrimsheet.MaxTexWoodPlankGap); err != nil {
		return err
	}
	if err := twodCheckFloatRange("bevel", bevel, mediatrimsheet.MinTexWoodPlankBevel, mediatrimsheet.MaxTexWoodPlankBevel); err != nil {
		return err
	}
	if err := twodCheckFloatRange("grain", grain, mediatrimsheet.MinTexWoodPlankGrain, mediatrimsheet.MaxTexWoodPlankGrain); err != nil {
		return err
	}
	if err := twodCheckFloatRange("knots", knots, mediatrimsheet.MinTexWoodPlankKnots, mediatrimsheet.MaxTexWoodPlankKnots); err != nil {
		return err
	}

	opts := mediatrimsheet.TexWoodPlankOptions{
		Width:        width,
		Height:       height,
		Pattern:      pattern,
		Mode:         mode,
		Rows:         rows,
		Cols:         cols,
		Gap:          gap,
		Bevel:        bevel,
		Grain:        grain,
		Knots:        knots,
		Nails:        v.nails,
		Color1:       twodPick(set, "color1", v.color1, mediatrimsheet.DefaultTexWoodPlankColor1),
		Color2:       twodPick(set, "color2", v.color2, mediatrimsheet.DefaultTexWoodPlankColor2),
		GapColor:     twodPick(set, "gap-color", v.gapColor, mediatrimsheet.DefaultTexWoodPlankGapColor),
		Seed:         seed,
		OutHeight:    v.outHeight,
		OutRoughness: v.outRoughness,
		OutMask:      v.outMask,
	}

	report, err := mediatrimsheet.GenerateTexWoodPlankFile(v.out, opts)
	if err != nil {
		return err
	}

	doc := twdpResult{
		Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texwood"},
		TexWoodPlankReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, grid=%dx%d, seam=%.3f, luma=%.4f)\n",
			report.Output, report.Width, report.Height, report.Pattern, report.Mode,
			report.Rows, report.Cols, report.SeamFraction, report.MeanLuminance)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
