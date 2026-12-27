package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgrassCommand = &clikit.Command{
	Name:    "texgrass",
	Summary: "Synthesize one seamless tileable colour texture of meadow grass blades, forest moss, autumn fallen leaves or a mowed turf lawn, or its height map with -heightmap",
	Define:  tgrsDefine,
}

type tgrsResult struct {
	clikit.Result
	mediatexheight2normal.TexGrassReport
}

func tgrsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		density   float64
		scale     int
		flowers   float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexGrassWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexGrassDim, mediatexheight2normal.MaxTexGrassDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexGrassHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexGrassDim, mediatexheight2normal.MaxTexGrassDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexGrassDim, mediatexheight2normal.MaxTexGrassDim)
	fs.StringVar(&modeStr, "mode", string(mediatexheight2normal.DefaultTexGrassMode), "ground foliage synthesis `mode` ("+strings.Join(mediatexheight2normal.ListTexGrassModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexheight2normal.DefaultTexGrassPreset), "foliage color palette `finish` ("+strings.Join(mediatexheight2normal.ListTexGrassPresets(), ", ")+")")
	fs.Float64Var(&density, "density", mediatexheight2normal.DefaultTexGrassDensity, fmt.Sprintf("blade, leaf, or clump coverage `density` (%g..%g)", mediatexheight2normal.MinTexGrassDensity, mediatexheight2normal.MaxTexGrassDensity))
	fs.IntVar(&scale, "scale", mediatexheight2normal.DefaultTexGrassScale, fmt.Sprintf("base integer periodic `frequency` for seamless tiling (%d..%d)", mediatexheight2normal.MinTexGrassScale, mediatexheight2normal.MaxTexGrassScale))
	fs.Float64Var(&flowers, "flowers", mediatexheight2normal.DefaultTexGrassFlowers, fmt.Sprintf("scattered wildflower or clover accent `density` (%g..%g)", mediatexheight2normal.MinTexGrassFlowers, mediatexheight2normal.MaxTexGrassFlowers))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (bright raised tips/leaves/tufts, dark soil gaps)")
	fs.Int64Var(&seed, "seed", mediatexheight2normal.DefaultTexGrassSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output grass texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex grass takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex grass requires -o <output.png>")
		}

		mode, err := mediatexheight2normal.ParseTexGrassMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexheight2normal.ParseTexGrassPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tgrsCheckIntRange("width", width, mediatexheight2normal.MinTexGrassDim, mediatexheight2normal.MaxTexGrassDim); err != nil {
			return err
		}
		if err := tgrsCheckIntRange("height", height, mediatexheight2normal.MinTexGrassDim, mediatexheight2normal.MaxTexGrassDim); err != nil {
			return err
		}
		if err := tgrsCheckFloatRange("density", density, mediatexheight2normal.MinTexGrassDensity, mediatexheight2normal.MaxTexGrassDensity); err != nil {
			return err
		}
		if err := tgrsCheckIntRange("scale", scale, mediatexheight2normal.MinTexGrassScale, mediatexheight2normal.MaxTexGrassScale); err != nil {
			return err
		}
		if err := tgrsCheckFloatRange("flowers", flowers, mediatexheight2normal.MinTexGrassFlowers, mediatexheight2normal.MaxTexGrassFlowers); err != nil {
			return err
		}

		opts := mediatexheight2normal.TexGrassOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Density:   density,
			Scale:     scale,
			Flowers:   flowers,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexheight2normal.GenerateTexGrassFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgrsResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texgrass"},
			TexGrassReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, density=%.2f, heightmap=%t, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Density, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgrsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
