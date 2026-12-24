package texsc

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// tsclStyleValues maps the -style values of gen tex scale that draw the single-map scales kiln gen tex scales drew, before it was merged into scale, to the scales pattern each draws; its shingles pattern went to kiln gen tex roof -mode shingles.
var tsclStyleValues = map[string]mediasprite.TexScalesPattern{
	"teardrop": mediasprite.TexScalesDragon,
	"fish":     mediasprite.TexScalesFish,
	"lamellar": mediasprite.TexScalesArmor,
}

// tsclStyleNames lists tsclStyleValues in help order.
var tsclStyleNames = []string{"teardrop", "fish", "lamellar"}

// tsclFlags are the scale flags the single-map scale styles read, besides -style, -o, -seed and -json.
var tsclFlags = []string{"width", "height", "size", "mode", "cols", "rows", "tint", "variation", "color1", "color2"}

type tsclResult struct {
	clikit.Result
	mediasprite.TexScalesReport
}

// tsclRun draws a scales pattern with scales' generator into one PNG; -tint is its -preset, -mode height is its -heightmap, and -width, -height, -size, -cols, -rows, -tint, -variation and -seed take its defaults and ranges when unset, so every output scales wrote for the pattern is written byte for byte.
func tsclRun(a *clikit.IO, set map[string]bool, pattern mediasprite.TexScalesPattern, v txscArgs) error {
	if err := txscReject(set, v.style, tsclFlags); err != nil {
		return err
	}
	if strings.TrimSpace(v.out) == "" {
		return clikit.Usagef("gen tex scale requires -o <output.png>")
	}
	width, height, err := txscSize(set, v, mediasprite.DefaultTexScalesWidth, mediasprite.DefaultTexScalesHeight, mediasprite.MinTexScalesDim, mediasprite.MaxTexScalesDim)
	if err != nil {
		return err
	}
	heightMap := false
	if set["mode"] {
		switch strings.ToLower(strings.TrimSpace(v.mode)) {
		case string(txscModeAlbedo):
		case string(txscModeHeight):
			heightMap = true
		default:
			return clikit.Usagef("-mode must be albedo or height with -style %s, got %q", v.style, v.mode)
		}
	}
	presetStr := string(mediasprite.DefaultTexScalesPreset)
	if set["tint"] {
		presetStr = v.tint
	}
	preset, err := mediasprite.ParseTexScalesPreset(presetStr)
	if err != nil {
		return clikit.Usagef("-tint must be one of %s with -style %s, got %q", strings.Join(mediasprite.ListTexScalesPresets(), ", "), v.style, presetStr)
	}
	cols := txscPickInt(set, "cols", v.cols, mediasprite.DefaultTexScalesCols)
	rows := txscPickInt(set, "rows", v.rows, mediasprite.DefaultTexScalesRows)
	variation := txscPickFloat(set, "variation", v.variation, mediasprite.DefaultTexScalesVariation)
	seed := v.seed
	if !set["seed"] {
		seed = mediasprite.DefaultTexScalesSeed
	}
	if err := txscCheckIntRange("cols", cols, mediasprite.MinTexScalesCols, mediasprite.MaxTexScalesCols); err != nil {
		return err
	}
	if err := txscCheckIntRange("rows", rows, mediasprite.MinTexScalesRows, mediasprite.MaxTexScalesRows); err != nil {
		return err
	}
	if err := txscCheckFloatRange("variation", variation, mediasprite.MinTexScalesVariation, mediasprite.MaxTexScalesVariation); err != nil {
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
		HeightMap: heightMap,
		Seed:      seed,
	}

	report, err := mediasprite.GenerateTexScalesFile(v.out, opts)
	if err != nil {
		return err
	}

	doc := tsclResult{
		Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texscale"},
		TexScalesReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, grid=%dx%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Pattern, report.Preset,
			report.Cols, report.Rows, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
