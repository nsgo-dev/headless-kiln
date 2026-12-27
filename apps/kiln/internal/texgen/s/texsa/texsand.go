package texsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexsandCommand = &clikit.Command{
	Name:    "texsand",
	Summary: "Synthesize seamless tileable procedural desert sand ripples, wet beach sand, cracked dry mudflats and riverbed gravel, or five PBR maps of Sahara and quartz-flecked dunes, damp shoreline, wet beach and Martian sand",
	Define:  tsndDefine,
	Out:     clikit.OutByStyle,
}

type tsndResult struct {
	clikit.Result
	mediatexsandstone.TexSandReport
}

// tsndVariants are the generators merged into gen tex sand.
var tsndVariants = []clikit.Variant{tsndnsVariant, tsndnVariant}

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

	fs.IntVar(&width, "width", mediatexsandstone.DefaultTexSandWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexsandstone.MinTexSandDim, mediatexsandstone.MaxTexSandDim))
	fs.IntVar(&height, "height", mediatexsandstone.DefaultTexSandHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexsandstone.MinTexSandDim, mediatexsandstone.MaxTexSandDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexsandstone.MinTexSandDim, mediatexsandstone.MaxTexSandDim)
	fs.StringVar(&modeStr, "mode", string(mediatexsandstone.DefaultTexSandMode), "terrain synthesis `mode` ("+strings.Join(mediatexsandstone.ListTexSandModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexsandstone.DefaultTexSandPreset), "mineral color `finish` ("+strings.Join(mediatexsandstone.ListTexSandPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexsandstone.DefaultTexSandScale, fmt.Sprintf("integer periodic ripple or plate `frequency` for seamless tiling (%d..%d)", mediatexsandstone.MinTexSandScale, mediatexsandstone.MaxTexSandScale))
	fs.Float64Var(&grain, "grain", mediatexsandstone.DefaultTexSandGrain, fmt.Sprintf("fine mineral sand grain micro-noise `amplitude` (%g..%g)", mediatexsandstone.MinTexSandGrain, mediatexsandstone.MaxTexSandGrain))
	fs.Float64Var(&warp, "warp", mediatexsandstone.DefaultTexSandWarp, fmt.Sprintf("wind-drift domain-warp `distortion` (%g..%g)", mediatexsandstone.MinTexSandWarp, mediatexsandstone.MaxTexSandWarp))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (ripple crests and pebbles bright, troughs and cracks dark)")
	fs.Int64Var(&seed, "seed", mediatexsandstone.DefaultTexSandSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output sand texture PNG `file`; with a mode other than "+strings.Join(mediatexsandstone.ListTexSandModes(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "mode", tsndVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex sand takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex sand requires -o <output.png>")
		}

		mode, err := mediatexsandstone.ParseTexSandMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexsandstone.ListTexSandModes(), tsndVariants...), ", "), modeStr)
		}
		preset, err := mediatexsandstone.ParseTexSandPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tsndCheckIntRange("width", width, mediatexsandstone.MinTexSandDim, mediatexsandstone.MaxTexSandDim); err != nil {
			return err
		}
		if err := tsndCheckIntRange("height", height, mediatexsandstone.MinTexSandDim, mediatexsandstone.MaxTexSandDim); err != nil {
			return err
		}
		if err := tsndCheckIntRange("scale", scale, mediatexsandstone.MinTexSandScale, mediatexsandstone.MaxTexSandScale); err != nil {
			return err
		}
		if err := tsndCheckFloatRange("grain", grain, mediatexsandstone.MinTexSandGrain, mediatexsandstone.MaxTexSandGrain); err != nil {
			return err
		}
		if err := tsndCheckFloatRange("warp", warp, mediatexsandstone.MinTexSandWarp, mediatexsandstone.MaxTexSandWarp); err != nil {
			return err
		}

		opts := mediatexsandstone.TexSandOptions{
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

		report, err := mediatexsandstone.GenerateTexSandFile(out, opts)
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
