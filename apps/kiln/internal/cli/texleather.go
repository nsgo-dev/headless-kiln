package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texleatherCommand = &command{
	name:    "texleather",
	summary: "Synthesize seamless procedural pebbled full-grain leather, crocodile hide, stitched saddle leather, and suede PBR textures",
	define:  tltrDefine,
}

type tltrResult struct {
	result
	media.TexLeatherReport
}

func tltrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		wear      float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexLeatherWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexLeatherDim, media.MaxTexLeatherDim))
	fs.IntVar(&height, "height", media.DefaultTexLeatherHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexLeatherDim, media.MaxTexLeatherDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexLeatherMode), "leather surface `mode` ("+strings.Join(media.ListTexLeatherModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexLeatherPreset), "color palette `preset` ("+strings.Join(media.ListTexLeatherPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexLeatherScale, fmt.Sprintf("periodic cell or panel repeat `scale` across the tile (%d..%d)", media.MinTexLeatherScale, media.MaxTexLeatherScale))
	fs.Float64Var(&wear, "wear", media.DefaultTexLeatherWear, fmt.Sprintf("distress creases, scuff lightening, and patina `wear` (%g..%g)", media.MinTexLeatherWear, media.MaxTexLeatherWear))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of color albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexLeatherSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output leather texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texleather takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texleather requires -o <output.png>")
		}

		mode, err := media.ParseTexLeatherMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexLeatherPreset(presetStr)
		if err != nil {
			return usagef("-preset: %v", err)
		}
		if err := tltrCheckIntRange("width", width, media.MinTexLeatherDim, media.MaxTexLeatherDim); err != nil {
			return err
		}
		if err := tltrCheckIntRange("height", height, media.MinTexLeatherDim, media.MaxTexLeatherDim); err != nil {
			return err
		}
		if err := tltrCheckIntRange("scale", scale, media.MinTexLeatherScale, media.MaxTexLeatherScale); err != nil {
			return err
		}
		if err := tltrCheckFloatRange("wear", wear, media.MinTexLeatherWear, media.MaxTexLeatherWear); err != nil {
			return err
		}

		opts := media.TexLeatherOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Wear:      wear,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexLeatherFile(out, opts)
		if err != nil {
			return err
		}

		doc := tltrResult{
			result:           result{Version: jsonVersion, Command: "texleather"},
			TexLeatherReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%t, luma=%.3f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tltrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tltrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
