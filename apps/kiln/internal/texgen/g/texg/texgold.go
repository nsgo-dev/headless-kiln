package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgoldCommand = &clikit.Command{
	Name:    "texgold",
	Summary: "Synthesize one seamless tileable colour texture of hammered gold, ornate filigree, a coin hoard or Damascus forged steel, or its height map with -heightmap",
	Define:  tgldDefine,
}

type tgldResult struct {
	clikit.Result
	mediatexheight2normal.TexGoldReport
}

func tgldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		tarnish   float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexGoldWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexGoldDim, mediatexheight2normal.MaxTexGoldDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexGoldHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexGoldDim, mediatexheight2normal.MaxTexGoldDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexGoldDim, mediatexheight2normal.MaxTexGoldDim)
	fs.StringVar(&modeStr, "mode", string(mediatexheight2normal.DefaultTexGoldMode), "precious-metal synthesis `mode` ("+strings.Join(mediatexheight2normal.ListTexGoldModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexheight2normal.DefaultTexGoldPreset), "metal alloy color `finish` ("+strings.Join(mediatexheight2normal.ListTexGoldPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexheight2normal.DefaultTexGoldScale, fmt.Sprintf("integer periodic motif `scale` across the texture (%d..%d)", mediatexheight2normal.MinTexGoldScale, mediatexheight2normal.MaxTexGoldScale))
	fs.Float64Var(&tarnish, "tarnish", mediatexheight2normal.DefaultTexGoldTarnish, fmt.Sprintf("antique oxidation and recess tarnish `amount` (%g..%g)", mediatexheight2normal.MinTexGoldTarnish, mediatexheight2normal.MaxTexGoldTarnish))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale relief heightmap instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatexheight2normal.DefaultTexGoldSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output gold texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex gold takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex gold requires -o <output.png>")
		}

		mode, err := mediatexheight2normal.ParseTexGoldMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexheight2normal.ParseTexGoldPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tgldCheckIntRange("width", width, mediatexheight2normal.MinTexGoldDim, mediatexheight2normal.MaxTexGoldDim); err != nil {
			return err
		}
		if err := tgldCheckIntRange("height", height, mediatexheight2normal.MinTexGoldDim, mediatexheight2normal.MaxTexGoldDim); err != nil {
			return err
		}
		if err := tgldCheckIntRange("scale", scale, mediatexheight2normal.MinTexGoldScale, mediatexheight2normal.MaxTexGoldScale); err != nil {
			return err
		}
		if err := tgldCheckFloatRange("tarnish", tarnish, mediatexheight2normal.MinTexGoldTarnish, mediatexheight2normal.MaxTexGoldTarnish); err != nil {
			return err
		}

		opts := mediatexheight2normal.TexGoldOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Tarnish:   tarnish,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexheight2normal.GenerateTexGoldFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgldResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texgold"},
			TexGoldReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgldCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgldCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
