package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texfabricCommand = &command{
	name:    "texfabric",
	summary: "Synthesize seamless procedural woven cloth, denim twill, tartan plaid, quilted gambeson, and chainmail PBR textures",
	define:  tfbrDefine,
}

type tfbrResult struct {
	result
	media.TexFabricReport
}

func tfbrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		weaveStr  string
		presetStr string
		threads   int
		roughness float64
		warpColor string
		weftColor string
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexFabricWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexFabricDim, media.MaxTexFabricDim))
	fs.IntVar(&height, "height", media.DefaultTexFabricHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexFabricDim, media.MaxTexFabricDim))
	fs.StringVar(&weaveStr, "weave", string(media.DefaultTexFabricWeave), "fabric `weave` pattern ("+strings.Join(media.ListTexFabricWeaves(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexFabricPreset), "color palette `preset` ("+strings.Join(media.ListTexFabricPresets(), ", ")+")")
	fs.IntVar(&threads, "threads", media.DefaultTexFabricThreads, fmt.Sprintf("seamless thread or cell repeat `count` across the tile (%d..%d)", media.MinTexFabricThreads, media.MaxTexFabricThreads))
	fs.Float64Var(&roughness, "roughness", media.DefaultTexFabricRoughness, fmt.Sprintf("fiber micro-variation and fuzz noise `strength` (%g..%g)", media.MinTexFabricRoughness, media.MaxTexFabricRoughness))
	fs.StringVar(&warpColor, "warp", "", "optional warp `#RRGGBB` hex color override")
	fs.StringVar(&weftColor, "weft", "", "optional weft `#RRGGBB` hex color override")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of color albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexFabricSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output fabric texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texfabric takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texfabric requires -o <output.png>")
		}

		weave, err := media.ParseTexFabricWeave(weaveStr)
		if err != nil {
			return usagef("-weave: %v", err)
		}
		preset, err := media.ParseTexFabricPreset(presetStr)
		if err != nil {
			return usagef("-preset: %v", err)
		}
		if err := tfbrCheckIntRange("width", width, media.MinTexFabricDim, media.MaxTexFabricDim); err != nil {
			return err
		}
		if err := tfbrCheckIntRange("height", height, media.MinTexFabricDim, media.MaxTexFabricDim); err != nil {
			return err
		}
		if err := tfbrCheckIntRange("threads", threads, media.MinTexFabricThreads, media.MaxTexFabricThreads); err != nil {
			return err
		}
		if err := tfbrCheckFloatRange("roughness", roughness, media.MinTexFabricRoughness, media.MaxTexFabricRoughness); err != nil {
			return err
		}

		opts := media.TexFabricOptions{
			Width:     width,
			Height:    height,
			Weave:     weave,
			Preset:    preset,
			Threads:   threads,
			Roughness: roughness,
			WarpColor: warpColor,
			WeftColor: weftColor,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexFabricFile(out, opts)
		if err != nil {
			return err
		}

		doc := tfbrResult{
			result:          result{Version: jsonVersion, Command: "texfabric"},
			TexFabricReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, weave=%s, preset=%s, threads=%d, heightmap=%t, luma=%.3f, contrast=%.3f)\n",
				report.Output, report.Width, report.Height, report.Weave, report.Preset, report.Threads,
				report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tfbrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfbrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
