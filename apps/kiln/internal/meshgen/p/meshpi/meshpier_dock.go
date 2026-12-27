package meshpi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mdckCommand builds the roped, jetty, tdock, pontoon and quay styles of kiln gen mesh pier, the models kiln gen mesh dock made before it was merged into pier.
var mdckCommand = &clikit.Command{
	Name:   "meshpier",
	Define: mdckDefine,
}

type mdckResult struct {
	clikit.Result
	authorcrowd.MeshDockReport
}

func mdckDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshDockOptions()
	var (
		outPath     string
		style       string
		length      float64
		width       float64
		deckHeight  float64
		bollards    bool
		ropes       bool
		woodColor   string
		pilingColor string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "dock `style`: pier, jetty, tdock, pontoon, or quay")
	fs.Float64Var(&length, "length", defaults.Length, "dock span along Z in `metres` in [1.0, 80.0]")
	fs.Float64Var(&width, "width", defaults.Width, "deck width along X in `metres` in [0.8, 30.0]")
	fs.Float64Var(&deckHeight, "deck-height", defaults.DeckHeight, "deck surface elevation above Y=0 in `metres` in [0.4, 12.0]")
	fs.BoolVar(&bollards, "bollards", defaults.Bollards, "add mooring bollards, cleats, or iron rings along deck edges")
	fs.BoolVar(&ropes, "ropes", defaults.Ropes, "add catenary guard ropes between posts or coiled mooring rope accents")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "base sRGB `#RRGGBB` colour for deck planks or quay masonry")
	fs.StringVar(&pilingColor, "piling-color", defaults.PilingColor, "base sRGB `#RRGGBB` colour for pilings, framing, floats, or fenders")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "base sRGB `#RRGGBB` colour for ropes, bollards, rings, or bumpers")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic plank and piling variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pier needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 1.0 || length > 80.0 {
			return clikit.Usagef("-length must be finite and in [1.0, 80.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.8 || width > 30.0 {
			return clikit.Usagef("-width must be finite and in [0.8, 30.0], got %v", width)
		}
		if math.IsNaN(deckHeight) || math.IsInf(deckHeight, 0) || deckHeight < 0.4 || deckHeight > 12.0 {
			return clikit.Usagef("-deck-height must be finite and in [0.4, 12.0], got %v", deckHeight)
		}

		opts := authorcrowd.MeshDockOptions{
			Style:       authorcrowd.MeshDockStyle(strings.TrimSpace(style)),
			Length:      length,
			Width:       width,
			DeckHeight:  deckHeight,
			Bollards:    bollards,
			Ropes:       ropes,
			WoodColor:   woodColor,
			PilingColor: pilingColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authorcrowd.WriteMeshDockGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdckResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshpier"},
			MeshDockReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.4gx%.4gm, deck=%.4gm, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.DeckHeight,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
