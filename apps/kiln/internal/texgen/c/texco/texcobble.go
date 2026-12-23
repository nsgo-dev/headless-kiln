package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcobbleCommand = &clikit.Command{
	Name:    "texcobble",
	Summary: "Synthesize seamless procedural cobblestone, flagstone, street sett, and medieval ashlar stone textures",
	Define:  tcblDefine,
}

type tcblResult struct {
	clikit.Result
	mediaexr.TexCobbleReport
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

	fs.IntVar(&width, "width", mediaexr.DefaultTexCobbleWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCobbleDim, mediaexr.MaxTexCobbleDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCobbleHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCobbleDim, mediaexr.MaxTexCobbleDim))
	fs.StringVar(&patternStr, "pattern", string(mediaexr.DefaultTexCobblePattern), "stone paving `pattern` ("+strings.Join(mediaexr.ListTexCobblePatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediaexr.DefaultTexCobblePreset), "stone color `preset` ("+strings.Join(mediaexr.ListTexCobblePresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexCobbleScale, fmt.Sprintf("periodic stone `count` across tile (%d..%d)", mediaexr.MinTexCobbleScale, mediaexr.MaxTexCobbleScale))
	fs.Float64Var(&mortar, "mortar", mediaexr.DefaultTexCobbleMortar, fmt.Sprintf("mortar joint `width` (%g..%g)", mediaexr.MinTexCobbleMortar, mediaexr.MaxTexCobbleMortar))
	fs.Float64Var(&moss, "moss", mediaexr.DefaultTexCobbleMoss, fmt.Sprintf("moss growth `amount` in mortar joints (%g..%g; preset mossy-ruin defaults to %g)", mediaexr.MinTexCobbleMoss, mediaexr.MaxTexCobbleMoss, mediaexr.DefaultTexCobbleMossyRuin))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map with domed stones bright and mortar joints dark")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCobbleSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output cobblestone texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex cobble takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex cobble requires -o <output.png>")
		}

		pattern, err := mediaexr.ParseTexCobblePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := mediaexr.ParseTexCobblePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tcblCheckIntRange("width", width, mediaexr.MinTexCobbleDim, mediaexr.MaxTexCobbleDim); err != nil {
			return err
		}
		if err := tcblCheckIntRange("height", height, mediaexr.MinTexCobbleDim, mediaexr.MaxTexCobbleDim); err != nil {
			return err
		}
		if err := tcblCheckIntRange("scale", scale, mediaexr.MinTexCobbleScale, mediaexr.MaxTexCobbleScale); err != nil {
			return err
		}
		if err := tcblCheckFloatRange("mortar", mortar, mediaexr.MinTexCobbleMortar, mediaexr.MaxTexCobbleMortar); err != nil {
			return err
		}
		if err := tcblCheckFloatRange("moss", moss, mediaexr.MinTexCobbleMoss, mediaexr.MaxTexCobbleMoss); err != nil {
			return err
		}

		mossSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "moss" {
				mossSet = true
			}
		})

		opts := mediaexr.TexCobbleOptions{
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

		report, err := mediaexr.GenerateTexCobbleFile(out, opts)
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
