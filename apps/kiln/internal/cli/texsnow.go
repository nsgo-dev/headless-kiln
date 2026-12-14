package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texsnowCommand = &command{
	name:    "texsnow",
	summary: "Synthesize seamless tileable procedural fresh powder snow, wind-swept alpine drifts, packed trail footprints, and road slush PBR or height textures",
	define:  tsnwDefine,
}

type tsnwResult struct {
	result
	media.TexSnowReport
}

func tsnwDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		sparkle   float64
		depth     float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexSnowWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexSnowDim, media.MaxTexSnowDim))
	fs.IntVar(&height, "height", media.DefaultTexSnowHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexSnowDim, media.MaxTexSnowDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexSnowMode), "snow surface synthesis `mode` ("+strings.Join(media.ListTexSnowModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexSnowPreset), "snow lighting and color `preset` ("+strings.Join(media.ListTexSnowPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexSnowScale, fmt.Sprintf("integer periodic drift `frequency` for seamless tiling (%d..%d)", media.MinTexSnowScale, media.MaxTexSnowScale))
	fs.Float64Var(&sparkle, "sparkle", media.DefaultTexSnowSparkle, fmt.Sprintf("crystalline ice-glint sparkle `density` (%g..%g)", media.MinTexSnowSparkle, media.MaxTexSnowSparkle))
	fs.Float64Var(&depth, "depth", media.DefaultTexSnowDepth, fmt.Sprintf("shadow and height relief `contrast` (%g..%g)", media.MinTexSnowDepth, media.MaxTexSnowDepth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (drift crests bright, shadow troughs and footprints dark)")
	fs.Int64Var(&seed, "seed", media.DefaultTexSnowSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output snow texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texsnow takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texsnow requires -o <output.png>")
		}

		mode, err := media.ParseTexSnowMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexSnowPreset(presetStr)
		if err != nil {
			return usagef("-preset: %v", err)
		}
		if err := tsnwCheckIntRange("width", width, media.MinTexSnowDim, media.MaxTexSnowDim); err != nil {
			return err
		}
		if err := tsnwCheckIntRange("height", height, media.MinTexSnowDim, media.MaxTexSnowDim); err != nil {
			return err
		}
		if err := tsnwCheckIntRange("scale", scale, media.MinTexSnowScale, media.MaxTexSnowScale); err != nil {
			return err
		}
		if err := tsnwCheckFloatRange("sparkle", sparkle, media.MinTexSnowSparkle, media.MaxTexSnowSparkle); err != nil {
			return err
		}
		if err := tsnwCheckFloatRange("depth", depth, media.MinTexSnowDepth, media.MaxTexSnowDepth); err != nil {
			return err
		}

		opts := media.TexSnowOptions{
			Width:      width,
			Height:     height,
			Mode:       mode,
			Preset:     preset,
			Scale:      scale,
			Sparkle:    sparkle,
			SparkleSet: true,
			Depth:      depth,
			HeightMap:  heightMap,
			Seed:       seed,
		}

		report, err := media.GenerateTexSnowFile(out, opts)
		if err != nil {
			return err
		}

		doc := tsnwResult{
			result:        result{Version: jsonVersion, Command: "texsnow"},
			TexSnowReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, sparkles=%d, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.SparklePixels, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tsnwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsnwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
