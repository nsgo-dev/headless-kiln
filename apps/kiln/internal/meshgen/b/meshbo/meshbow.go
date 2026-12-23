package meshbo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbowCommand = &clikit.Command{
	Name:    "meshbow",
	Summary: "Generate a procedural recurve, longbow, compound, crossbow, or sci-fi energy bow GLB with draw pose and optional arrow",
	Define:  mbowDefine,
}

type mbowResult struct {
	clikit.Result
	authorcrowd.MeshBowReport
}

func mbowDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshBowOptions()
	var (
		outPath     string
		style       string
		length      float64
		draw        float64
		arrow       bool
		limbColor   string
		gripColor   string
		stringColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "bow `style`: recurve, longbow, compound, crossbow, or scifi; kiln gen mesh crossbow is the full version of crossbow")
	fs.Float64Var(&length, "length", defaults.Length, "bow tip-to-tip height in `metres`, or stock length for crossbow (0 uses style default: 1.45m, 0.85m for crossbow)")
	fs.Float64Var(&draw, "draw", defaults.Draw, "draw pull `factor` in [0, 1] (0 = braced, 1 = full V-draw)")
	fs.BoolVar(&arrow, "arrow", defaults.Arrow, "nock a feathered arrow or crossbow bolt onto the bowstring at the current -draw pose")
	fs.StringVar(&limbColor, "limb-color", "", "override sRGB `#RRGGBB` limb material colour")
	fs.StringVar(&gripColor, "grip-color", "", "override sRGB `#RRGGBB` grip/stock material colour")
	fs.StringVar(&stringColor, "string-color", "", "override sRGB `#RRGGBB` bowstring/plasma material colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bow needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(draw) || math.IsInf(draw, 0) || draw < 0 || draw > 1 {
			return clikit.Usagef("-draw must be in [0, 1], got %v", draw)
		}

		opts := authorcrowd.MeshBowOptions{
			Style:       authorcrowd.MeshBowStyle(strings.TrimSpace(style)),
			Length:      length,
			Draw:        draw,
			Arrow:       arrow,
			LimbColor:   limbColor,
			GripColor:   gripColor,
			StringColor: stringColor,
			Seed:        seed,
		}

		rep, err := authorcrowd.WriteMeshBowGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbowResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshbow"},
			MeshBowReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s bow, %.3gm, draw=%.2f, arrow=%t, %d verts, %d tris, %d mats)\n",
				rep.Output, rep.Style, rep.Length, rep.Draw, rep.Arrow,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
