package texmu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexmudCommand = &clikit.Command{
	Name:    "texmud",
	Summary: "Synthesize seamless tileable wet swamp mud, tire-rut dirt road, forest humus soil, and rain-puddled clay PBR albedo, height, and roughness textures",
	Define:  tmudDefine,
}

type tmudResult struct {
	clikit.Result
	media.TexMudReport
}

func tmudDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		presetStr    string
		scale        int
		wetness      float64
		pebbles      float64
		heightMap    bool
		roughnessMap bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexMudWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexMudDim, media.MaxTexMudDim))
	fs.IntVar(&height, "height", media.DefaultTexMudHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexMudDim, media.MaxTexMudDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexMudMode), "mud terrain synthesis `mode` ("+strings.Join(media.ListTexMudModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexMudPreset), "soil color `preset` ("+strings.Join(media.ListTexMudPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexMudScale, fmt.Sprintf("integer periodic lump or rut `frequency` for seamless tiling (%d..%d)", media.MinTexMudScale, media.MaxTexMudScale))
	fs.Float64Var(&wetness, "wetness", media.DefaultTexMudWetness, fmt.Sprintf("water puddle flood `level` (%g..%g)", media.MinTexMudWetness, media.MaxTexMudWetness))
	fs.Float64Var(&pebbles, "pebbles", media.DefaultTexMudPebbles, fmt.Sprintf("embedded stone and grit `density` (%g..%g)", media.MinTexMudPebbles, media.MaxTexMudPebbles))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (puddle basins flat-dark, mud ridges bright)")
	fs.BoolVar(&roughnessMap, "roughness-map", false, "output grayscale PBR roughness map (water puddles smooth/dark, dry soil rough/bright)")
	fs.Int64Var(&seed, "seed", media.DefaultTexMudSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output mud texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texmud takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmud requires -o <output.png>")
		}
		if heightMap && roughnessMap {
			return clikit.Usagef("-heightmap and -roughness-map are mutually exclusive")
		}

		mode, err := media.ParseTexMudMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexMudPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tmudCheckIntRange("width", width, media.MinTexMudDim, media.MaxTexMudDim); err != nil {
			return err
		}
		if err := tmudCheckIntRange("height", height, media.MinTexMudDim, media.MaxTexMudDim); err != nil {
			return err
		}
		if err := tmudCheckIntRange("scale", scale, media.MinTexMudScale, media.MaxTexMudScale); err != nil {
			return err
		}
		if err := tmudCheckFloatRange("wetness", wetness, media.MinTexMudWetness, media.MaxTexMudWetness); err != nil {
			return err
		}
		if err := tmudCheckFloatRange("pebbles", pebbles, media.MinTexMudPebbles, media.MaxTexMudPebbles); err != nil {
			return err
		}

		opts := media.TexMudOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Preset:       preset,
			Scale:        scale,
			Wetness:      wetness,
			WetnessSet:   true,
			Pebbles:      pebbles,
			PebblesSet:   true,
			HeightMap:    heightMap,
			RoughnessMap: roughnessMap,
			Seed:         seed,
		}

		report, err := media.GenerateTexMudFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmudResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texmud"},
			TexMudReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, puddle=%.4f, heightmap=%t, roughness=%t, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Scale, report.PuddleFraction, report.HeightMap, report.RoughnessMap,
				report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmudCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmudCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
