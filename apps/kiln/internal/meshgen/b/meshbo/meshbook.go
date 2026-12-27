package meshbo

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbookCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbook",
	Summary: "Generate procedural RPG book and scroll props (tome, open, grimoire, stack, scroll) with multi-material PBR leather, parchment, and brass trim, and arcane spellbooks, closed, stacked, chained, floating, on a lectern or on an altar",
	Define:  mbokDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"spellbook", "closed"}, {"spellbook-stack", "stack"}, {"chained", "chained"}, {"floating", "floating"}, {"lectern", "lectern"}, {"altar", "altar"}},
	Command: mspbCommand,
})

type mbokResult struct {
	clikit.Result
	authormeshbook.MeshBookReport
}

func mbokDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshBookOptions()
	var (
		style      string
		width      float64
		height     float64
		thickness  float64
		count      int
		glow       bool
		coverColor string
		pageColor  string
		trimColor  string
		seed       int64
		outPath    string
		asJSON     bool
	)

	fs.StringVar(&style, "style", defaults.Style, "book prop `style`: tome, open, grimoire, stack, or scroll")
	fs.Float64Var(&width, "width", defaults.Width, "single book `width` in metres (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "single book `height` in metres (> 0)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "single book `thickness` in metres (> 0)")
	fs.IntVar(&count, "count", defaults.Count, "number of books in `stack` style (2..8)")
	fs.BoolVar(&glow, "lit", defaults.Glow, "illuminate arcane centerpiece gem or trim (defaults to true for grimoire unless set)")
	fs.StringVar(&coverColor, "cover-color", defaults.CoverColor, "leather cover or scroll dowel sRGB `#RRGGBB` base color")
	fs.StringVar(&pageColor, "page-color", defaults.PageColor, "parchment page sRGB `#RRGGBB` base color")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "brass clasp, bezel, or wax seal sRGB `#RRGGBB` base color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for stack rotation and size variation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh book takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh book needs -o <output.glb>")
		}

		glowSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lit" {
				glowSet = true
			}
		})
		effectiveGlow := glow
		if !glowSet && strings.EqualFold(strings.TrimSpace(style), "grimoire") {
			effectiveGlow = true
		}

		opts := authormeshbook.MeshBookOptions{
			Style:      style,
			Width:      width,
			Height:     height,
			Thickness:  thickness,
			Count:      count,
			Glow:       effectiveGlow,
			CoverColor: coverColor,
			PageColor:  pageColor,
			TrimColor:  trimColor,
			Seed:       seed,
		}

		rep, err := authormeshbook.WriteMeshBookGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh book:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mbokResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshbook"},
			MeshBookReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.3gx%.3gx%.3gm, count=%d, glow=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Thickness,
				rep.Count, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
