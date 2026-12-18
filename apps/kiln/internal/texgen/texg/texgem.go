package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexgemCommand = &clikit.Command{
	Name:    "texgem",
	Summary: "Synthesize seamless tileable procedural faceted crystal gem, geode quartz cluster, iridescent opal, and glowing mana crystal PBR/height textures",
	Define:  tgemDefine,
}

type tgemResult struct {
	clikit.Result
	media.TexGemReport
}

func tgemDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		sparkle   float64
		edgeGlow  float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexGemWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexGemDim, media.MaxTexGemDim))
	fs.IntVar(&height, "height", media.DefaultTexGemHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexGemDim, media.MaxTexGemDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexGemMode), "crystal synthesis `mode` ("+strings.Join(media.ListTexGemModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexGemPreset), "gemstone palette `preset` ("+strings.Join(media.ListTexGemPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexGemScale, fmt.Sprintf("integer periodic crystal facet `frequency` for seamless tiling (%d..%d)", media.MinTexGemScale, media.MaxTexGemScale))
	fs.Float64Var(&sparkle, "sparkle", media.DefaultTexGemSparkle, fmt.Sprintf("specular facet highlight glint `intensity` (%g..%g)", media.MinTexGemSparkle, media.MaxTexGemSparkle))
	fs.Float64Var(&edgeGlow, "edge-glow", media.DefaultTexGemEdgeGlow, fmt.Sprintf("bright crystal ridge and bevel edge `accent` (%g..%g)", media.MinTexGemEdgeGlow, media.MaxTexGemEdgeGlow))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of albedo RGB")
	fs.Int64Var(&seed, "seed", media.DefaultTexGemSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output crystal gem texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texgem takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texgem requires -o <output.png>")
		}

		mode, err := media.ParseTexGemMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexGemPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tgemCheckIntRange("width", width, media.MinTexGemDim, media.MaxTexGemDim); err != nil {
			return err
		}
		if err := tgemCheckIntRange("height", height, media.MinTexGemDim, media.MaxTexGemDim); err != nil {
			return err
		}
		if err := tgemCheckIntRange("scale", scale, media.MinTexGemScale, media.MaxTexGemScale); err != nil {
			return err
		}
		if err := tgemCheckFloatRange("sparkle", sparkle, media.MinTexGemSparkle, media.MaxTexGemSparkle); err != nil {
			return err
		}
		if err := tgemCheckFloatRange("edge-glow", edgeGlow, media.MinTexGemEdgeGlow, media.MaxTexGemEdgeGlow); err != nil {
			return err
		}

		opts := media.TexGemOptions{
			Width:       width,
			Height:      height,
			Mode:        mode,
			Preset:      preset,
			Scale:       scale,
			Sparkle:     sparkle,
			SparkleSet:  true,
			EdgeGlow:    edgeGlow,
			EdgeGlowSet: true,
			HeightMap:   heightMap,
			Seed:        seed,
		}

		report, err := media.GenerateTexGemFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgemResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texgem"},
			TexGemReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, sparkle=%.2f, edgeGlow=%.2f, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.Sparkle, report.EdgeGlow, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgemCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgemCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
