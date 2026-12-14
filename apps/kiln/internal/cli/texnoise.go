package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texnoiseCommand = &command{
	name:    "texnoise",
	args:    "",
	summary: "Generate strictly 2D-seamless procedural noise PNG textures",
	define:  tnoiDefine,
}

type tnoiResult struct {
	result
	media.TexNoiseReport
}

func tnoiDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		typeStr    string
		width      int
		height     int
		scale      int
		octaves    int
		lacunarity int
		gain       float64
		contrast   float64
		invert     bool
		colorA     string
		colorB     string
		seed       int64
		out        string
		asJSON     bool
	)
	fs.StringVar(&typeStr, "type", string(media.DefaultTexNoiseType), "noise `type` (perlin, fbm, ridged, voronoi-f1, voronoi-edge, voronoi-color, marble or wood-rings)")
	fs.IntVar(&width, "width", media.DefaultTexNoiseWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", media.MinTexNoiseDim, media.MaxTexNoiseDim))
	fs.IntVar(&height, "height", media.DefaultTexNoiseHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", media.MinTexNoiseDim, media.MaxTexNoiseDim))
	fs.IntVar(&scale, "scale", media.DefaultTexNoiseScale, fmt.Sprintf("integer periodic cell `frequency` (%d..%d)", media.MinTexNoiseScale, media.MaxTexNoiseScale))
	fs.IntVar(&octaves, "octaves", media.DefaultTexNoiseOctaves, fmt.Sprintf("fractal `octaves` (%d..%d)", media.MinTexNoiseOctaves, media.MaxTexNoiseOctaves))
	fs.IntVar(&lacunarity, "lacunarity", media.DefaultTexNoiseLacunarity, fmt.Sprintf("integer frequency `multiplier` per octave (%d..%d)", media.MinTexNoiseLacunarity, media.MaxTexNoiseLacunarity))
	fs.Float64Var(&gain, "gain", media.DefaultTexNoiseGain, fmt.Sprintf("amplitude `persistence` per octave (%g..%g)", media.MinTexNoiseGain, media.MaxTexNoiseGain))
	fs.Float64Var(&contrast, "contrast", media.DefaultTexNoiseContrast, fmt.Sprintf("contrast `multiplier` around 0.5 (%g..%g)", media.MinTexNoiseContrast, media.MaxTexNoiseContrast))
	fs.BoolVar(&invert, "invert", false, "invert output values (1 - x)")
	fs.StringVar(&colorA, "color-a", media.DefaultTexNoiseColorA, "low-value hex `color` (#RRGGBB)")
	fs.StringVar(&colorB, "color-b", media.DefaultTexNoiseColorB, "high-value hex `color` (#RRGGBB)")
	fs.Int64Var(&seed, "seed", media.DefaultTexNoiseSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texnoise takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texnoise needs -o <output-png>")
		}
		noiseType, err := media.ParseTexNoiseType(typeStr)
		if err != nil {
			return usagef("-type: %v", err)
		}
		if err := tnoiCheckIntRange("width", width, media.MinTexNoiseDim, media.MaxTexNoiseDim); err != nil {
			return err
		}
		if err := tnoiCheckIntRange("height", height, media.MinTexNoiseDim, media.MaxTexNoiseDim); err != nil {
			return err
		}
		if err := tnoiCheckIntRange("scale", scale, media.MinTexNoiseScale, media.MaxTexNoiseScale); err != nil {
			return err
		}
		if err := tnoiCheckIntRange("octaves", octaves, media.MinTexNoiseOctaves, media.MaxTexNoiseOctaves); err != nil {
			return err
		}
		if err := tnoiCheckIntRange("lacunarity", lacunarity, media.MinTexNoiseLacunarity, media.MaxTexNoiseLacunarity); err != nil {
			return err
		}
		if err := tnoiCheckFloatRange("gain", gain, media.MinTexNoiseGain, media.MaxTexNoiseGain); err != nil {
			return err
		}
		if err := tnoiCheckFloatRange("contrast", contrast, media.MinTexNoiseContrast, media.MaxTexNoiseContrast); err != nil {
			return err
		}
		if err := tnoiCheckHex("color-a", colorA); err != nil {
			return err
		}
		if err := tnoiCheckHex("color-b", colorB); err != nil {
			return err
		}

		opts := media.TexNoiseOptions{
			Type:       noiseType,
			Width:      width,
			Height:     height,
			Scale:      scale,
			Octaves:    octaves,
			Lacunarity: lacunarity,
			Gain:       gain,
			Contrast:   contrast,
			Invert:     invert,
			ColorA:     colorA,
			ColorB:     colorB,
			Seed:       seed,
		}

		report, err := media.GenerateTexNoiseFile(out, opts)
		if err != nil {
			return err
		}

		doc := tnoiResult{
			result:         result{Version: jsonVersion, Command: "texnoise"},
			TexNoiseReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s %dx%d, scale=%d, octaves=%d, seed=%d, luma=%.3f, seam=%.4f/%.4f)\n",
				report.Output, report.Type, report.Width, report.Height,
				report.Scale, report.Octaves, report.Seed,
				report.MeanLuma, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tnoiCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tnoiCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tnoiCheckHex(name, s string) error {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 3 && len(raw) != 6 {
		return usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
	}
	for i := range len(raw) {
		c := raw[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
		}
	}
	return nil
}
