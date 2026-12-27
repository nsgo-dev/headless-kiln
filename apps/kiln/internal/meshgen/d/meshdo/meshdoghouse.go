package meshdo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdoghouseCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshdoghouse",
	Summary: "Generate procedural backyard wooden doghouse, cottage kennel, rabbit hutch, and modern pet pavilion GLBs, and a hound kennel, a medieval hunting kennel and a military K9 kennel with a chainlink run",
	Define:  mdghDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"hound", "doghouse"}, {"medieval-kennel", "medieval"}, {"military-kennel", "military"}},
	Command: mknlCommand,
})

type mdghResult struct {
	clikit.Result
	authormeshfiretruck.MeshDoghouseReport
}

func mdghDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshDoghouseOptions()
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		bowl      bool
		wallColor string
		roofColor string
		trimColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "shelter `style`: classic, cottage, hutch, or modern; kiln gen mesh henhouse makes chicken coops")
	fs.Float64Var(&width, "width", 0, "structure `width` in meters (0 uses style default; otherwise 0.3..6.0)")
	fs.Float64Var(&depth, "depth", 0, "structure `depth` in meters (0 uses style default; otherwise 0.3..6.0)")
	fs.Float64Var(&height, "height", 0, "structure `height` in meters (0 uses style default; otherwise 0.3..6.0)")
	fs.BoolVar(&bowl, "bowl", defaults.Bowl, "include a pet food/water bowl near the front entrance")
	fs.StringVar(&wallColor, "wall-color", "", "wall base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", "", "trim/frame base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle plank variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh doghouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh doghouse needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "classic", "cottage", "hutch", "modern":
		case "coop":
			return clikit.Usagef("-style coop is now its own generator: run kiln gen mesh henhouse")
		default:
			return clikit.Usagef("-style must be classic, cottage, hutch, or modern, got %q", style)
		}

		for _, dim := range []struct {
			name string
			val  float64
		}{
			{"-width", width},
			{"-depth", depth},
			{"-height", height},
		} {
			if math.IsNaN(dim.val) || math.IsInf(dim.val, 0) || (dim.val != 0 && (dim.val < 0.3 || dim.val > 6.0)) {
				return clikit.Usagef("%s must be 0 or in [0.3, 6.0], got %v", dim.name, dim.val)
			}
		}

		opts := authormeshfiretruck.MeshDoghouseOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Bowl:      bowl,
			WallColor: wallColor,
			RoofColor: roofColor,
			TrimColor: trimColor,
			Seed:      seed,
		}

		rep, err := authormeshfiretruck.WriteMeshDoghouseGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdghResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshdoghouse"},
			MeshDoghouseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, bowl=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Bowl, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
