package meshcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcrystalCommand = &clikit.Command{
	Name:    "meshcrystal",
	Summary: "Generate procedural cave crystal clusters, mana spires, geodes, ore nodes and floating arcane shards",
	Define:  mcryDefine,
}

type mcryResult struct {
	clikit.Result
	authormeshdam.MeshCrystalReport
}

func mcryDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCrystalOptions()
	var (
		outPath      string
		style        string
		height       float64
		shards       int
		sides        int
		glow         bool
		base         bool
		small        bool
		crystalColor string
		baseColor    string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "crystal `style`: cluster, spire, geode, ore or floating; kiln gen kit crystal makes a cluster and a hollow geode in named mineral colors, and runestones, portals and lanterns, with an optional cavern scene")
	fs.Float64Var(&height, "height", defaults.Height, "overall height in `metres` (> 0)")
	fs.IntVar(&shards, "shards", defaults.Shards, "number of crystal `prisms` or ore nuggets (1..24)")
	fs.IntVar(&sides, "sides", defaults.Sides, "prism cross-section `sides` (4..8)")
	fs.BoolVar(&glow, "lit", defaults.Glow, "add emissive glow to the crystal material")
	fs.BoolVar(&base, "base", defaults.Base, "generate faceted bedrock or boulder base submesh")
	fs.BoolVar(&small, "small", defaults.Small, "grow many small crystals about the large ones of a cluster, spire or geode that has its base")
	fs.StringVar(&crystalColor, "crystal-color", defaults.CrystalColor, "crystal `#RRGGBB` sRGB hex color")
	fs.StringVar(&baseColor, "base-color", defaults.BaseColor, "rock base `#RRGGBB` sRGB hex color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for shard angles, heights and rock facets")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh crystal takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crystal needs -o <output.glb>")
		}
		switch strings.ToLower(strings.TrimSpace(style)) {
		case "cluster", "spire", "geode", "ore", "floating":
		default:
			return clikit.Usagef("-style must be cluster, spire, geode, ore or floating, got %q", style)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if shards < 1 || shards > 24 {
			return clikit.Usagef("-shards must be in [1, 24], got %d", shards)
		}
		if sides < 4 || sides > 8 {
			return clikit.Usagef("-sides must be in [4, 8], got %d", sides)
		}

		opts := authormeshdam.MeshCrystalOptions{
			Style:        style,
			Height:       height,
			Shards:       shards,
			Sides:        sides,
			Glow:         glow,
			Base:         base,
			Small:        small,
			CrystalColor: crystalColor,
			BaseColor:    baseColor,
			Seed:         seed,
		}

		rep, err := authormeshdam.GenerateMeshCrystalGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcryResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshcrystal"},
			MeshCrystalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, shards=%d, sides=%d, glow=%t, base=%t, small=%d, vertices=%d, triangles=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Shards, rep.Sides, rep.Glow, rep.Base, rep.Small,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
