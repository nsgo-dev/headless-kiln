package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcobbleCommand = &clikit.Command{
	Name:    "texcobble",
	Summary: "Synthesize seamless procedural cobblestone, flagstone, street sett, and medieval ashlar stone textures",
	Define:  tcblDefine,
}

type tcblResult struct {
	clikit.Result
	media.TexCobbleReport
}

func tcblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      int
		mortar     float64
		moss       float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexCobbleWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCobbleDim, media.MaxTexCobbleDim))
	fs.IntVar(&height, "height", media.DefaultTexCobbleHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCobbleDim, media.MaxTexCobbleDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexCobblePattern), "stone paving `pattern` ("+strings.Join(media.ListTexCobblePatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexCobblePreset), "stone color `preset` ("+strings.Join(media.ListTexCobblePresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexCobbleScale, fmt.Sprintf("periodic stone `count` across tile (%d..%d)", media.MinTexCobbleScale, media.MaxTexCobbleScale))
	fs.Float64Var(&mortar, "mortar", media.DefaultTexCobbleMortar, fmt.Sprintf("mortar joint `width` (%g..%g)", media.MinTexCobbleMortar, media.MaxTexCobbleMortar))
	fs.Float64Var(&moss, "moss", media.DefaultTexCobbleMoss, fmt.Sprintf("moss growth `amount` in mortar joints (%g..%g; preset mossy-ruin defaults to %g)", media.MinTexCobbleMoss, media.MaxTexCobbleMoss, media.DefaultTexCobbleMossyRuin))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map with domed stones bright and mortar joints dark")
	fs.Int64Var(&seed, "seed", media.DefaultTexCobbleSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output cobblestone texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcobble takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcobble requires -o <output.png>")
		}

		pattern, err := media.ParseTexCobblePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := media.ParseTexCobblePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tcblCheckIntRange("width", width, media.MinTexCobbleDim, media.MaxTexCobbleDim); err != nil {
			return err
		}
		if err := tcblCheckIntRange("height", height, media.MinTexCobbleDim, media.MaxTexCobbleDim); err != nil {
			return err
		}
		if err := tcblCheckIntRange("scale", scale, media.MinTexCobbleScale, media.MaxTexCobbleScale); err != nil {
			return err
		}
		if err := tcblCheckFloatRange("mortar", mortar, media.MinTexCobbleMortar, media.MaxTexCobbleMortar); err != nil {
			return err
		}
		if err := tcblCheckFloatRange("moss", moss, media.MinTexCobbleMoss, media.MaxTexCobbleMoss); err != nil {
			return err
		}

		mossSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "moss" {
				mossSet = true
			}
		})

		opts := media.TexCobbleOptions{
			Width:     width,
			Height:    height,
			Pattern:   pattern,
			Preset:    preset,
			Scale:     scale,
			Mortar:    mortar,
			Moss:      moss,
			MossSet:   mossSet,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexCobbleFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcblResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texcobble"},
			TexCobbleReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, mortar=%.4f, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
				report.MortarFraction, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcblCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcblCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
