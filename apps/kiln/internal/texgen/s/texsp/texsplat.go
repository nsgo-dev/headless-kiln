package texsp

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexsplatCommand = &clikit.Command{
	Name:    "texsplat",
	Args:    "<heightmap.png>",
	Summary: "Synthesize a normalized 4-layer RGBA terrain splat weight map from a heightmap",
	Define:  tsplDefine,
}

type tsplResult struct {
	clikit.Result
	mediatexthatch.TexSplatReport
}

func tsplDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		preset     string
		sandHeight float64
		snowHeight float64
		rockSlope  float64
		blend      float64
		strength   float64
		noise      float64
		seed       int64
		wrap       bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&preset, "preset", mediatexthatch.TexSplatPresetAlpine, "biome `preset`: alpine, desert, volcanic, coastal, or tundra")
	fs.Float64Var(&sandHeight, "sand-height", 0.25, "normalized elevation `threshold` in [0..1] below which sand/dirt dominates (overrides preset)")
	fs.Float64Var(&snowHeight, "snow-height", 0.72, "normalized elevation `threshold` in [0..1] above which snow/peak dominates (overrides preset)")
	fs.Float64Var(&rockSlope, "rock-slope", 0.35, "normalized Sobel slope `threshold` in [0..1] above which rock/cliff dominates (overrides preset)")
	fs.Float64Var(&blend, "blend", 0.12, "smoothstep transition `width` in [0.01..0.5] between material bands (overrides preset)")
	fs.Float64Var(&strength, "strength", 4.0, "height-to-slope Sobel `multiplier` in [0.1..20] (overrides preset)")
	fs.Float64Var(&noise, "noise", 0.06, "deterministic 2D value-noise breakup `amplitude` in [0..0.5] (overrides preset)")
	fs.Int64Var(&seed, "seed", 1, "deterministic RNG/noise `seed`")
	fs.BoolVar(&wrap, "wrap", false, "wrap Sobel gradient sampling at edges for seamless tiling")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texsplat takes one heightmap image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texsplat needs -o for the output file")
		}

		normPreset, err := mediatexthatch.ParseTexSplatPreset(preset)
		if err != nil {
			return clikit.Usagef("-preset must be alpine, desert, volcanic, coastal, or tundra, got %q", preset)
		}

		visited := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		opts := mediatexthatch.TexSplatOptions{
			Preset: normPreset,
			Wrap:   wrap,
		}

		if visited["sand-height"] {
			if math.IsNaN(sandHeight) || math.IsInf(sandHeight, 0) || sandHeight < 0 || sandHeight > 1 {
				return clikit.Usagef("-sand-height must be in [0, 1], got %v", sandHeight)
			}
			opts.SandHeight = sandHeight
			opts.SandHeightSet = true
		}
		if visited["snow-height"] {
			if math.IsNaN(snowHeight) || math.IsInf(snowHeight, 0) || snowHeight < 0 || snowHeight > 1 {
				return clikit.Usagef("-snow-height must be in [0, 1], got %v", snowHeight)
			}
			opts.SnowHeight = snowHeight
			opts.SnowHeightSet = true
		}
		if visited["sand-height"] && visited["snow-height"] && sandHeight > snowHeight {
			return clikit.Usagef("-sand-height (%v) must be <= -snow-height (%v)", sandHeight, snowHeight)
		}
		if visited["rock-slope"] {
			if math.IsNaN(rockSlope) || math.IsInf(rockSlope, 0) || rockSlope < 0 || rockSlope > 1 {
				return clikit.Usagef("-rock-slope must be in [0, 1], got %v", rockSlope)
			}
			opts.RockSlope = rockSlope
			opts.RockSlopeSet = true
		}
		if visited["blend"] {
			if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < 0.01 || blend > 0.5 {
				return clikit.Usagef("-blend must be in [0.01, 0.5], got %v", blend)
			}
			opts.Blend = blend
			opts.BlendSet = true
		}
		if visited["strength"] {
			if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0.1 || strength > 20.0 {
				return clikit.Usagef("-strength must be in [0.1, 20], got %v", strength)
			}
			opts.Strength = strength
			opts.StrengthSet = true
		}
		if visited["noise"] {
			if math.IsNaN(noise) || math.IsInf(noise, 0) || noise < 0 || noise > 0.5 {
				return clikit.Usagef("-noise must be in [0, 0.5], got %v", noise)
			}
			opts.Noise = noise
			opts.NoiseSet = true
		}
		if visited["seed"] {
			opts.Seed = seed
			opts.SeedSet = true
		}

		report, err := mediatexthatch.SynthesizeTexSplatFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tsplResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texsplat"},
			TexSplatReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, rock=%.3f, grass=%.3f, sand=%.3f, snow=%.3f, meanSlope=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset,
				report.RockCoverage, report.GrassCoverage, report.SandCoverage, report.SnowCoverage,
				report.MeanSlope)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
