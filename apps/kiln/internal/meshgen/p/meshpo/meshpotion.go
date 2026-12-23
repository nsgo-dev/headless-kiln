package meshpo

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpotionCommand = &clikit.Command{
	Name:    "meshpotion",
	Summary: "Generate procedural RPG potion flasks and alchemy bottles (round, conical, vial, square, elixir) with translucent glass, glowing inner liquid, and cork stoppers",
	Define:  mptnDefine,
}

type mptnResult struct {
	clikit.Result
	authormeshpotion.MeshPotionReport
}

func mptnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPotionOptions()
	var (
		style       string
		height      float64
		fill        float64
		glow        bool
		cork        bool
		liquidColor string
		glassColor  string
		corkColor   string
		seed        int64
		outPath     string
		asJSON      bool
	)

	fs.StringVar(&style, "style", defaults.Style, "potion bottle `style`: round, conical, vial, square, or elixir")
	fs.Float64Var(&height, "height", defaults.Height, "total bottle `height` including stopper in metres (> 0)")
	fs.Float64Var(&fill, "fill", defaults.Fill, "inner potion liquid `fill` level in [0, 1] (0 produces an empty bottle)")
	fs.BoolVar(&glow, "glow", defaults.Glow, "enable emissive glow on the inner potion liquid material")
	fs.BoolVar(&cork, "cork", defaults.Cork, "include tapered cork or crystal stopper in the bottle neck")
	fs.StringVar(&liquidColor, "liquid-color", defaults.LiquidColor, "inner potion liquid sRGB `#RRGGBB` color")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "outer glass shell sRGB `#RRGGBB` tint color")
	fs.StringVar(&corkColor, "cork-color", defaults.CorkColor, "cork stopper sRGB `#RRGGBB` color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for subtle glass and bubble variation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh potion takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh potion needs -o <output.glb>")
		}

		opts := authormeshpotion.MeshPotionOptions{
			Style:       style,
			Height:      height,
			Fill:        fill,
			Glow:        glow,
			Cork:        cork,
			LiquidColor: liquidColor,
			GlassColor:  glassColor,
			CorkColor:   corkColor,
			Seed:        seed,
		}

		rep, err := authormeshpotion.WriteMeshPotionGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh potion:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mptnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshpotion"},
			MeshPotionReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.3gm, fill=%.2f, glow=%t, cork=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Height, rep.Fill, rep.Glow, rep.Cork,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
