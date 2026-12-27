package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexfabricCommand = &clikit.Command{
	Name:    "texfabric",
	Summary: "Synthesize one seamless tileable colour texture of woven cloth, denim twill, tartan plaid, quilted gambeson or chainmail, or its height map with -heightmap",
	Define:  tfbrDefine,
}

type tfbrResult struct {
	clikit.Result
	mediatexfoam.TexFabricReport
}

func tfbrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.IntVar(&width, "width", mediatexfoam.DefaultTexFabricWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexfoam.MinTexFabricDim, mediatexfoam.MaxTexFabricDim))
	fs.IntVar(&height, "height", mediatexfoam.DefaultTexFabricHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexfoam.MinTexFabricDim, mediatexfoam.MaxTexFabricDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexfoam.MinTexFabricDim, mediatexfoam.MaxTexFabricDim)
	fs.StringVar(&weaveStr, "weave", string(mediatexfoam.DefaultTexFabricWeave), "fabric `weave` pattern ("+strings.Join(mediatexfoam.ListTexFabricWeaves(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexfoam.DefaultTexFabricPreset), "color palette `finish` ("+strings.Join(mediatexfoam.ListTexFabricPresets(), ", ")+")")
	fs.IntVar(&threads, "threads", mediatexfoam.DefaultTexFabricThreads, fmt.Sprintf("seamless thread or cell repeat `count` across the tile (%d..%d)", mediatexfoam.MinTexFabricThreads, mediatexfoam.MaxTexFabricThreads))
	fs.Float64Var(&roughness, "roughness", mediatexfoam.DefaultTexFabricRoughness, fmt.Sprintf("fiber micro-variation and fuzz noise `strength` (%g..%g)", mediatexfoam.MinTexFabricRoughness, mediatexfoam.MaxTexFabricRoughness))
	fs.StringVar(&warpColor, "warp", "", "optional warp `#RRGGBB` hex color override")
	fs.StringVar(&weftColor, "weft", "", "optional weft `#RRGGBB` hex color override")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of color albedo")
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexFabricSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output fabric texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex fabric takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex fabric requires -o <output.png>")
		}

		weave, err := mediatexfoam.ParseTexFabricWeave(weaveStr)
		if err != nil {
			return clikit.Usagef("-weave: %v", err)
		}
		preset, err := mediatexfoam.ParseTexFabricPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tfbrCheckIntRange("width", width, mediatexfoam.MinTexFabricDim, mediatexfoam.MaxTexFabricDim); err != nil {
			return err
		}
		if err := tfbrCheckIntRange("height", height, mediatexfoam.MinTexFabricDim, mediatexfoam.MaxTexFabricDim); err != nil {
			return err
		}
		if err := tfbrCheckIntRange("threads", threads, mediatexfoam.MinTexFabricThreads, mediatexfoam.MaxTexFabricThreads); err != nil {
			return err
		}
		if err := tfbrCheckFloatRange("roughness", roughness, mediatexfoam.MinTexFabricRoughness, mediatexfoam.MaxTexFabricRoughness); err != nil {
			return err
		}

		opts := mediatexfoam.TexFabricOptions{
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

		report, err := mediatexfoam.GenerateTexFabricFile(out, opts)
		if err != nil {
			return err
		}

		doc := tfbrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texfabric"},
			TexFabricReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, weave=%s, preset=%s, threads=%d, heightmap=%t, luma=%.3f, contrast=%.3f)\n",
				report.Output, report.Width, report.Height, report.Weave, report.Preset, report.Threads,
				report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfbrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfbrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
