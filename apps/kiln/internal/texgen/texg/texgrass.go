package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexgrassCommand = &clikit.Command{
	Name:    "texgrass",
	Summary: "Synthesize seamless tileable procedural meadow grass blades, forest moss, autumn fallen leaves, and mowed turf lawn PBR/height textures",
	Define:  tgrsDefine,
}

type tgrsResult struct {
	clikit.Result
	media.TexGrassReport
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

	fs.IntVar(&width, "width", media.DefaultTexGrassWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexGrassDim, media.MaxTexGrassDim))
	fs.IntVar(&height, "height", media.DefaultTexGrassHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexGrassDim, media.MaxTexGrassDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexGrassMode), "ground foliage synthesis `mode` ("+strings.Join(media.ListTexGrassModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexGrassPreset), "foliage color palette `preset` ("+strings.Join(media.ListTexGrassPresets(), ", ")+")")
	fs.Float64Var(&density, "density", media.DefaultTexGrassDensity, fmt.Sprintf("blade, leaf, or clump coverage `density` (%g..%g)", media.MinTexGrassDensity, media.MaxTexGrassDensity))
	fs.IntVar(&scale, "scale", media.DefaultTexGrassScale, fmt.Sprintf("base integer periodic `frequency` for seamless tiling (%d..%d)", media.MinTexGrassScale, media.MaxTexGrassScale))
	fs.Float64Var(&flowers, "flowers", media.DefaultTexGrassFlowers, fmt.Sprintf("scattered wildflower or clover accent `density` (%g..%g)", media.MinTexGrassFlowers, media.MaxTexGrassFlowers))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (bright raised tips/leaves/tufts, dark soil gaps)")
	fs.Int64Var(&seed, "seed", media.DefaultTexGrassSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output grass texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texgrass takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texgrass requires -o <output.png>")
		}

		mode, err := media.ParseTexGrassMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexGrassPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tgrsCheckIntRange("width", width, media.MinTexGrassDim, media.MaxTexGrassDim); err != nil {
			return err
		}
		if err := tgrsCheckIntRange("height", height, media.MinTexGrassDim, media.MaxTexGrassDim); err != nil {
			return err
		}
		if err := tgrsCheckFloatRange("density", density, media.MinTexGrassDensity, media.MaxTexGrassDensity); err != nil {
			return err
		}
		if err := tgrsCheckIntRange("scale", scale, media.MinTexGrassScale, media.MaxTexGrassScale); err != nil {
			return err
		}
		if err := tgrsCheckFloatRange("flowers", flowers, media.MinTexGrassFlowers, media.MaxTexGrassFlowers); err != nil {
			return err
		}

		opts := media.TexGrassOptions{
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

		report, err := media.GenerateTexGrassFile(out, opts)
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
