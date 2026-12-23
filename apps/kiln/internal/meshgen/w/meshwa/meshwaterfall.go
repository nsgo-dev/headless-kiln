package meshwa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwaterfallCommand = &clikit.Command{
	Name:    "meshwaterfall",
	Summary: "Generate procedural cliff, tiered, cave, frozen, and arcane waterfall environment GLBs",
	Define:  mwflDefine,
}

type mwflResult struct {
	clikit.Result
	authormeshweld.MeshWaterfallReport
}

func mwflDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshWaterfallOptions()
	var (
		outPath    string
		preset     string
		width      float64
		height     float64
		depth      float64
		tiers      int
		poolRadius float64
		foamAmount float64
		segments   int
		seed       int64
		rockColor  string
		waterColor string
		foamColor  string
		mossColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "waterfall `preset`: cliff, tiered, cave, frozen, or arcane")
	fs.Float64Var(&width, "width", defaults.Width, "overall cliff and cascade `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall waterfall `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall front-to-back `depth` in meters (> 0)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "cascade step `count` for tiered waterfalls (1..8)")
	fs.Float64Var(&poolRadius, "pool-radius", defaults.PoolRadius, "lower plunge pool `radius` in meters (> 0)")
	fs.Float64Var(&foamAmount, "foam-amount", defaults.FoamAmount, "splash mist and foam `amount` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "subdivision and radial `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for rock and water variation")
	fs.StringVar(&rockColor, "rock-color", defaults.RockColor, "wet cliff and boulder rock `color` in #RRGGBB hex")
	fs.StringVar(&waterColor, "water-color", defaults.WaterColor, "flowing water, ice, or mana `color` in #RRGGBB hex")
	fs.StringVar(&foamColor, "foam-color", defaults.FoamColor, "aerated splash foam and mist `color` in #RRGGBB hex")
	fs.StringVar(&mossColor, "moss-color", defaults.MossColor, "moss, snow, or arcane rune trim `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh waterfall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh waterfall needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cliff", "tiered", "cave", "frozen", "arcane":
		default:
			return clikit.Usagef("-preset must be cliff, tiered, cave, frozen, or arcane, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if tiers < 1 || tiers > 8 {
			return clikit.Usagef("-tiers must be in [1, 8], got %d", tiers)
		}
		if math.IsNaN(poolRadius) || math.IsInf(poolRadius, 0) || poolRadius <= 0 {
			return clikit.Usagef("-pool-radius must be finite and > 0, got %v", poolRadius)
		}
		if math.IsNaN(foamAmount) || math.IsInf(foamAmount, 0) || foamAmount < 0 || foamAmount > 1 {
			return clikit.Usagef("-foam-amount must be in [0, 1], got %v", foamAmount)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshweld.MeshWaterfallOptions{
			Preset:     preset,
			Width:      width,
			Height:     height,
			Depth:      depth,
			Tiers:      tiers,
			PoolRadius: poolRadius,
			FoamAmount: foamAmount,
			Segments:   segments,
			Seed:       seed,
			RockColor:  rockColor,
			WaterColor: waterColor,
			FoamColor:  foamColor,
			MossColor:  mossColor,
		}

		rep, err := authormeshweld.WriteMeshWaterfallGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwflResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshwaterfall"},
			MeshWaterfallReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, height=%.2f, depth=%.2f, tiers=%d, pool=%.2f, foam=%.2f, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Height, rep.Depth, rep.Tiers, rep.PoolRadius, rep.FoamAmount, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
