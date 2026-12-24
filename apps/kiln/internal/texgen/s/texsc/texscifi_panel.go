package texsc

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

// txsfPanelPresets maps the -preset values of gen tex scifi that draw what kiln gen tex panel drew, before it was merged into scifi, to that command's -mode values.
var txsfPanelPresets = map[string]mediatexpixelscale.TexPanelMode{
	"armor-plates":    mediatexpixelscale.TexPanelHull,
	"ribbed-bulkhead": mediatexpixelscale.TexPanelBulkhead,
	"greeble":         mediatexpixelscale.TexPanelGreeble,
	"trim":            mediatexpixelscale.TexPanelTrim,
}

// txsfPanelNames are the keys of txsfPanelPresets in kiln gen tex panel's order of its modes.
var txsfPanelNames = []string{"armor-plates", "ribbed-bulkhead", "greeble", "trim"}

// txsfPanelOnly are the scifi flags that only the presets in txsfPanelPresets read.
var txsfPanelOnly = []string{"tint", "mode", "width", "height"}

type tpnlResult struct {
	clikit.Result
	mediatexpixelscale.TexPanelReport
}

// txsfPanelArgs are the scifi flags the presets in txsfPanelPresets read.
type txsfPanelArgs struct {
	preset, out, tint, mode string
	width, height, panels   int
	bevel, wear             float64
	emissive                bool
	seed                    int64
	asJSON                  bool
}

// tpnlRun draws the -preset values in txsfPanelPresets into one PNG with the generator kiln gen tex panel ran before it was merged into scifi: its -preset is -tint, -grid is -panels, -lights is -emissive, -heightmap and -emissive are -mode height and -mode emissive, and -tint, -panels, -bevel and -wear take its defaults when unset.
func tpnlRun(a *clikit.IO, set map[string]bool, v txsfPanelArgs) error {
	var heightMap, emissiveOnly bool
	switch v.mode {
	case "albedo":
	case "height":
		heightMap = true
	case "emissive":
		emissiveOnly = true
	default:
		return clikit.Usagef("-mode must be albedo, height or emissive, got %q", v.mode)
	}
	presetStr, grid, bevel, wear := v.tint, v.panels, v.bevel, v.wear
	if !set["tint"] {
		presetStr = string(mediatexpixelscale.DefaultTexPanelPreset)
	}
	if !set["panels"] {
		grid = mediatexpixelscale.DefaultTexPanelGrid
	}
	if !set["bevel"] {
		bevel = mediatexpixelscale.DefaultTexPanelBevel
	}
	if !set["wear"] {
		wear = mediatexpixelscale.DefaultTexPanelWear
	}
	width, height := v.width, v.height
	preset, err := mediatexpixelscale.ParseTexPanelPreset(presetStr)
	if err != nil {
		return clikit.Usagef("-tint: %v", err)
	}
	if err := tpnlCheckIntRange("width", width, mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim); err != nil {
		return err
	}
	if err := tpnlCheckIntRange("height", height, mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim); err != nil {
		return err
	}
	if err := tpnlCheckIntRange("panels", grid, mediatexpixelscale.MinTexPanelGrid, mediatexpixelscale.MaxTexPanelGrid); err != nil {
		return err
	}
	if err := tpnlCheckFloatRange("bevel", bevel, mediatexpixelscale.MinTexPanelBevel, mediatexpixelscale.MaxTexPanelBevel); err != nil {
		return err
	}
	if err := tpnlCheckFloatRange("wear", wear, mediatexpixelscale.MinTexPanelWear, mediatexpixelscale.MaxTexPanelWear); err != nil {
		return err
	}

	opts := mediatexpixelscale.TexPanelOptions{
		Width:        width,
		Height:       height,
		Mode:         txsfPanelPresets[v.preset],
		Preset:       preset,
		Grid:         grid,
		Bevel:        bevel,
		Wear:         wear,
		WearSet:      true,
		Lights:       v.emissive,
		LightsSet:    true,
		HeightMap:    heightMap,
		EmissiveOnly: emissiveOnly,
		Seed:         v.seed,
		SeedSet:      true,
	}

	report, err := mediatexpixelscale.GenerateTexPanelFile(v.out, opts)
	if err != nil {
		return err
	}

	doc := tpnlResult{
		Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texscifi"},
		TexPanelReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, panels=%d, vents=%d, heightmap=%t, emissive=%t, lum=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Mode, report.Preset,
			report.PanelsGenerated, report.VentsGenerated, report.HeightMap, report.EmissiveOnly,
			report.MeanLuminance, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func tpnlCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpnlCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
