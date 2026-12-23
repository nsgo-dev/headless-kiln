package meshar

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MesharcadeCommand = &clikit.Command{
	Name:    "mesharcade",
	Summary: "Generate procedural retro arcade cabinet GLBs (upright, candy, cocktail, pinball, racing)",
	Define:  macdDefine,
}

type macdResult struct {
	clikit.Result
	authormeshbathtub.MeshArcadeReport
}

func macdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshArcadeOptions()
	var (
		outPath     string
		style       string
		players     int
		lit         bool
		bodyColor   string
		trimColor   string
		screenColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "arcade `style`: upright, candy, cocktail, pinball, or racing")
	fs.IntVar(&players, "players", defaults.Players, "control `players` (1 or 2 joystick/button clusters on upright/candy/cocktail)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate emissive CRT screen and marquee (false = powered off)")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "cabinet body `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "bezel, deck, and trim `color` in #RRGGBB hex")
	fs.StringVar(&screenColor, "screen-color", defaults.ScreenColor, "emissive CRT screen `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle proportion and control variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh arcade takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh arcade needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "upright", "candy", "cocktail", "pinball", "racing":
		default:
			return clikit.Usagef("-style must be upright, candy, cocktail, pinball, or racing, got %q", style)
		}

		if players < 1 || players > 2 {
			return clikit.Usagef("-players must be 1 or 2, got %d", players)
		}

		opts := authormeshbathtub.MeshArcadeOptions{
			Style:       style,
			Players:     players,
			Lit:         lit,
			BodyColor:   bodyColor,
			TrimColor:   trimColor,
			ScreenColor: screenColor,
			Seed:        seed,
		}

		rep, err := authormeshbathtub.WriteMeshArcadeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := macdResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "mesharcade"},
			MeshArcadeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, players=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Players, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
