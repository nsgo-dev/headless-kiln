package meshtr

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// MeshtreeStyles are the trees MeshtreeCommand builds.
var MeshtreeStyles = []string{"pine", "oak", "palm", "birch", "deadwood"}

// MeshtreeCommand is the builder of kiln gen mesh tree -build solid: a trunk under closed low-poly foliage.
var MeshtreeCommand = &clikit.Command{
	Name:    "meshtree",
	Summary: "Generate stylized low-poly trees with solid foliage (pine, oak, palm, birch, deadwood)",
	Define:  mtreDefine,
}

type mtreResult struct {
	clikit.Result
	Style string `json:"style"`
	Build string `json:"build"`
	File  string `json:"file"`
	authormeshuvcopy.MeshTreeReport
}

func mtreDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTreeOptions()
	var (
		outPath     string
		species     string
		height      float64
		trunkRadius float64
		crownRadius float64
		windColors  bool
		barkColor   string
		leafColor   string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&species, "style", defaults.Species, "tree `style`: "+strings.Join(MeshtreeStyles, ", "))
	fs.Float64Var(&height, "height", defaults.Height, "total tree `height` in meters (> 0)")
	fs.Float64Var(&trunkRadius, "trunk-radius", defaults.TrunkRadius, "base trunk `radius` in meters (> 0)")
	fs.Float64Var(&crownRadius, "crown-radius", defaults.CrownRadius, "foliage crown `radius` in meters (> 0)")
	fs.BoolVar(&windColors, "wind-colors", defaults.WindColors, "write COLOR_0 wind-sway weights (R=height, G=radial flutter), which viewers multiply into the base color")
	fs.StringVar(&barkColor, "bark-color", defaults.BarkColor, "optional bark `color` override in #RRGGBB hex")
	fs.StringVar(&leafColor, "leaf-color", defaults.LeafColor, "optional foliage `color` override in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tree takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tree needs -o <output.glb>")
		}

		species = strings.ToLower(strings.TrimSpace(species))
		if !slices.Contains(MeshtreeStyles, species) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(MeshtreeStyles, ", "), species)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(trunkRadius) || math.IsInf(trunkRadius, 0) || trunkRadius <= 0 {
			return clikit.Usagef("-trunk-radius must be finite and > 0, got %v", trunkRadius)
		}
		if math.IsNaN(crownRadius) || math.IsInf(crownRadius, 0) || crownRadius <= 0 {
			return clikit.Usagef("-crown-radius must be finite and > 0, got %v", crownRadius)
		}

		opts := authormeshuvcopy.MeshTreeOptions{
			Species:     species,
			Height:      height,
			TrunkRadius: trunkRadius,
			CrownRadius: crownRadius,
			WindColors:  windColors,
			BarkColor:   barkColor,
			LeafColor:   leafColor,
			Seed:        seed,
		}

		rep, err := authormeshuvcopy.WriteMeshTreeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtreResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshtree"},
			Style:          rep.Species,
			Build:          "solid",
			File:           rep.Output,
			MeshTreeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (species=%s, height=%.2f, submeshes=%d, verts=%d, tris=%d, seed=%d)\n",
				rep.Output, rep.Species, rep.Height, rep.Submeshes, rep.Vertices, rep.Triangles, rep.Seed)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
