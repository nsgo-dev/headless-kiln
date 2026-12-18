package texsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexsandCommand = &clikit.Command{
	Name:    "texsand",
	Summary: "Synthesize seamless tileable procedural desert sand ripples, wet beach sand, cracked dry mudflats, and riverbed gravel PBR/height textures",
	Define:  tsndDefine,
}

type tsndResult struct {
	clikit.Result
	media.TexSandReport
}

func tsndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		grain     float64
		warp      float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexSandWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexSandDim, media.MaxTexSandDim))
	fs.IntVar(&height, "height", media.DefaultTexSandHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexSandDim, media.MaxTexSandDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexSandMode), "terrain synthesis `mode` ("+strings.Join(media.ListTexSandModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexSandPreset), "mineral color `preset` ("+strings.Join(media.ListTexSandPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexSandScale, fmt.Sprintf("integer periodic ripple or plate `frequency` for seamless tiling (%d..%d)", media.MinTexSandScale, media.MaxTexSandScale))
	fs.Float64Var(&grain, "grain", media.DefaultTexSandGrain, fmt.Sprintf("fine mineral sand grain micro-noise `amplitude` (%g..%g)", media.MinTexSandGrain, media.MaxTexSandGrain))
	fs.Float64Var(&warp, "warp", media.DefaultTexSandWarp, fmt.Sprintf("wind-drift domain-warp `distortion` (%g..%g)", media.MinTexSandWarp, media.MaxTexSandWarp))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (ripple crests and pebbles bright, troughs and cracks dark)")
	fs.Int64Var(&seed, "seed", media.DefaultTexSandSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output sand texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texsand takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texsand requires -o <output.png>")
		}

		mode, err := media.ParseTexSandMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexSandPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tsndCheckIntRange("width", width, media.MinTexSandDim, media.MaxTexSandDim); err != nil {
			return err
		}
		if err := tsndCheckIntRange("height", height, media.MinTexSandDim, media.MaxTexSandDim); err != nil {
			return err
		}
		if err := tsndCheckIntRange("scale", scale, media.MinTexSandScale, media.MaxTexSandScale); err != nil {
			return err
		}
		if err := tsndCheckFloatRange("grain", grain, media.MinTexSandGrain, media.MaxTexSandGrain); err != nil {
			return err
		}
		if err := tsndCheckFloatRange("warp", warp, media.MinTexSandWarp, media.MaxTexSandWarp); err != nil {
			return err
		}

		opts := media.TexSandOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Grain:     grain,
			GrainSet:  true,
			Warp:      warp,
			WarpSet:   true,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexSandFile(out, opts)
		if err != nil {
			return err
		}

		doc := tsndResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texsand"},
			TexSandReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%t, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Scale, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsndCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsndCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
