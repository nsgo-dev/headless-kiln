package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpanelCommand = &clikit.Command{
	Name:    "texpanel",
	Summary: "Synthesize seamless procedural sci-fi hull plating, greeble bulkhead, and trim-sheet armor PBR, height, and emissive textures",
	Define:  tpnlDefine,
}

type tpnlResult struct {
	clikit.Result
	mediatexpixelscale.TexPanelReport
}

func tpnlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		presetStr    string
		grid         int
		bevel        float64
		wear         float64
		lights       bool
		heightMap    bool
		emissiveOnly bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexpixelscale.DefaultTexPanelWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim))
	fs.IntVar(&height, "height", mediatexpixelscale.DefaultTexPanelHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim)
	fs.StringVar(&modeStr, "mode", string(mediatexpixelscale.DefaultTexPanelMode), "panel synthesis `mode` ("+strings.Join(mediatexpixelscale.ListTexPanelModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatexpixelscale.DefaultTexPanelPreset), "sci-fi armor color `preset` ("+strings.Join(mediatexpixelscale.ListTexPanelPresets(), ", ")+")")
	fs.IntVar(&grid, "grid", mediatexpixelscale.DefaultTexPanelGrid, fmt.Sprintf("base periodic tile subdivision `count` (%d..%d)", mediatexpixelscale.MinTexPanelGrid, mediatexpixelscale.MaxTexPanelGrid))
	fs.Float64Var(&bevel, "bevel", mediatexpixelscale.DefaultTexPanelBevel, fmt.Sprintf("seam groove and panel bevel `width` (%g..%g)", mediatexpixelscale.MinTexPanelBevel, mediatexpixelscale.MaxTexPanelBevel))
	fs.Float64Var(&wear, "wear", mediatexpixelscale.DefaultTexPanelWear, fmt.Sprintf("edge scuffing and seam grime `amount` (%g..%g)", mediatexpixelscale.MinTexPanelWear, mediatexpixelscale.MaxTexPanelWear))
	fs.BoolVar(&lights, "lights", mediatexpixelscale.DefaultTexPanelLights, "include small emissive status LED strips and indicator dots on selected panels")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (raised beveled plates and bolts bright, seams and vents dark)")
	fs.BoolVar(&emissiveOnly, "emissive", false, "output pure glowing LED emissive mask on black")
	fs.Int64Var(&seed, "seed", mediatexpixelscale.DefaultTexPanelSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output panel texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex panel takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex panel requires -o <output.png>")
		}
		if heightMap && emissiveOnly {
			return clikit.Usagef("-heightmap and -emissive are mutually exclusive")
		}

		mode, err := mediatexpixelscale.ParseTexPanelMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexpixelscale.ParseTexPanelPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tpnlCheckIntRange("width", width, mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim); err != nil {
			return err
		}
		if err := tpnlCheckIntRange("height", height, mediatexpixelscale.MinTexPanelDim, mediatexpixelscale.MaxTexPanelDim); err != nil {
			return err
		}
		if err := tpnlCheckIntRange("grid", grid, mediatexpixelscale.MinTexPanelGrid, mediatexpixelscale.MaxTexPanelGrid); err != nil {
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
			Mode:         mode,
			Preset:       preset,
			Grid:         grid,
			Bevel:        bevel,
			Wear:         wear,
			WearSet:      true,
			Lights:       lights,
			LightsSet:    true,
			HeightMap:    heightMap,
			EmissiveOnly: emissiveOnly,
			Seed:         seed,
			SeedSet:      true,
		}

		report, err := mediatexpixelscale.GenerateTexPanelFile(out, opts)
		if err != nil {
			return err
		}

		doc := tpnlResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texpanel"},
			TexPanelReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, panels=%d, vents=%d, heightmap=%t, emissive=%t, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.PanelsGenerated, report.VentsGenerated, report.HeightMap, report.EmissiveOnly,
				report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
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
