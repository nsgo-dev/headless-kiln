package texsp

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexsplatmapCommand = &clikit.Command{
	Name:    "texsplatmap",
	Summary: "Generate a normalized 4-layer RGBA terrain splatmap (sand, grass, rock slope, snow) from a grayscale heightmap",
	Define:  tsplmDefine,
}

type tsplmResult struct {
	clikit.Result
	mediatexthatch.TexSplatmapReport
}

func tsplmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexthatch.DefaultTexSplatmapOptions()
	var (
		inPath      string
		outPath     string
		sandMax     float64
		snowMin     float64
		rockSlope   float64
		heightScale float64
		blend       float64
		noise       float64
		seed        int64
		wrap        bool
		asJSON      bool
	)
	fs.StringVar(&inPath, "in", "", "input grayscale heightmap PNG/JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG splatmap `file` (required)")
	fs.Float64Var(&sandMax, "sand-max", defaults.SandMax, "maximum normalized elevation for lowland/sand R layer in `[0..1]`")
	fs.Float64Var(&snowMin, "snow-min", defaults.SnowMin, "minimum normalized elevation for highland/snow A layer in `[0..1]`")
	fs.Float64Var(&rockSlope, "rock-slope", defaults.RockSlope, "minimum normalized slope for cliff/rock B layer in `[0..1]`")
	fs.Float64Var(&heightScale, "height-scale", defaults.HeightScale, "Sobel gradient height `scale` factor (> 0)")
	fs.Float64Var(&blend, "blend", defaults.Blend, "smoothstep transition band `width` in `(0..0.5]`")
	fs.Float64Var(&noise, "noise", defaults.NoiseAmount, "organic boundary noise breakup `amount` in `[0..0.5]`")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic noise `seed`")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "wrap Sobel neighborhood across tile borders for seamless heightmaps")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texsplatmap takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texsplatmap needs -in for the input heightmap file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texsplatmap needs -out for the output splatmap file")
		}
		if math.IsNaN(sandMax) || math.IsInf(sandMax, 0) || sandMax < 0 || sandMax > 1 {
			return clikit.Usagef("-sand-max must be in [0, 1], got %v", sandMax)
		}
		if math.IsNaN(snowMin) || math.IsInf(snowMin, 0) || snowMin < 0 || snowMin > 1 {
			return clikit.Usagef("-snow-min must be in [0, 1], got %v", snowMin)
		}
		if sandMax > snowMin {
			return clikit.Usagef("-sand-max (%v) must be <= -snow-min (%v)", sandMax, snowMin)
		}
		if math.IsNaN(rockSlope) || math.IsInf(rockSlope, 0) || rockSlope < 0 || rockSlope > 1 {
			return clikit.Usagef("-rock-slope must be in [0, 1], got %v", rockSlope)
		}
		if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
			return clikit.Usagef("-height-scale must be > 0, got %v", heightScale)
		}
		if math.IsNaN(blend) || math.IsInf(blend, 0) || blend <= 0 || blend > 0.5 {
			return clikit.Usagef("-blend must be in (0, 0.5], got %v", blend)
		}
		if math.IsNaN(noise) || math.IsInf(noise, 0) || noise < 0 || noise > 0.5 {
			return clikit.Usagef("-noise must be in [0, 0.5], got %v", noise)
		}

		opts := mediatexthatch.DefaultTexSplatmapOptions()
		opts.SandMax = sandMax
		opts.SnowMin = snowMin
		opts.RockSlope = rockSlope
		opts.HeightScale = heightScale
		opts.Blend = blend
		opts.NoiseAmount = noise
		opts.Seed = seed
		opts.Wrap = wrap

		report, err := mediatexthatch.TexSplatmapFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tsplmResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texsplatmap"},
			TexSplatmapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, sand=%.2f grass=%.2f rock=%.2f snow=%.2f, wrap=%t)\n",
				report.Output, report.Width, report.Height,
				report.MeanWeights[0], report.MeanWeights[1], report.MeanWeights[2], report.MeanWeights[3],
				report.Wrap)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
