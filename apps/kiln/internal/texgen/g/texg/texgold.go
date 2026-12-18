package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexgoldCommand = &clikit.Command{
	Name:    "texgold",
	Summary: "Synthesize seamless procedural hammered gold, ornate filigree, coin hoard, and Damascus forged steel PBR and heightmap textures",
	Define:  tgldDefine,
}

type tgldResult struct {
	clikit.Result
	media.TexGoldReport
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

	fs.IntVar(&width, "width", media.DefaultTexGoldWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexGoldDim, media.MaxTexGoldDim))
	fs.IntVar(&height, "height", media.DefaultTexGoldHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexGoldDim, media.MaxTexGoldDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexGoldMode), "precious-metal synthesis `mode` ("+strings.Join(media.ListTexGoldModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexGoldPreset), "metal alloy color `preset` ("+strings.Join(media.ListTexGoldPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexGoldScale, fmt.Sprintf("integer periodic motif `scale` across the texture (%d..%d)", media.MinTexGoldScale, media.MaxTexGoldScale))
	fs.Float64Var(&tarnish, "tarnish", media.DefaultTexGoldTarnish, fmt.Sprintf("antique oxidation and recess tarnish `amount` (%g..%g)", media.MinTexGoldTarnish, media.MaxTexGoldTarnish))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale relief heightmap instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexGoldSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output gold texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texgold takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texgold requires -o <output.png>")
		}

		mode, err := media.ParseTexGoldMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexGoldPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tgldCheckIntRange("width", width, media.MinTexGoldDim, media.MaxTexGoldDim); err != nil {
			return err
		}
		if err := tgldCheckIntRange("height", height, media.MinTexGoldDim, media.MaxTexGoldDim); err != nil {
			return err
		}
		if err := tgldCheckIntRange("scale", scale, media.MinTexGoldScale, media.MaxTexGoldScale); err != nil {
			return err
		}
		if err := tgldCheckFloatRange("tarnish", tarnish, media.MinTexGoldTarnish, media.MaxTexGoldTarnish); err != nil {
			return err
		}

		opts := media.TexGoldOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Tarnish:   tarnish,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexGoldFile(out, opts)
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
