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
	Summary: "Generate procedural retro, Japanese candy, cyberpunk and racing simulator arcade cabinet GLBs",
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

		material string
		width    float64
		depth    float64
		height   float64
		stool    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "arcade `style`: upright, candy, cocktail, pinball, racing, one of "+strings.Join(marcbStyleNames, ", ")+", the woodgrain T-molding upright, sit-down candy cab and cyberpunk neon pod sized by -width, -depth and -height, or one of "+strings.Join(marbStyleNames, ", ")+", the classic marquee upright, Astro City candy cabinet with -stool and sit-down racing simulator pod; kiln gen mesh pinball is the full version of pinball")
	fs.IntVar(&players, "players", defaults.Players, "control `players` (1 or 2 joystick/button clusters on upright/candy/cocktail; player stations, default 2, with "+strings.Join(marbStyleNames, ", ")+")")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate emissive CRT screen and marquee (false = powered off); not with "+strings.Join(marbStyleNames, ", "))
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "cabinet body `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "bezel, deck, and trim `color` in #RRGGBB hex")
	fs.StringVar(&screenColor, "screen-color", defaults.ScreenColor, "emissive CRT screen `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle proportion and control variation")
	fs.StringVar(&material, "material", "", "material `preset` with "+strings.Join(marcbStyleNames, ", ")+": woodgrain, candywhite, obsidian, retrored, or neon (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "cabinet `width` along X in meters with "+strings.Join(marcbStyleNames, ", ")+" (0.45..1.60) or "+strings.Join(marbStyleNames, ", ")+" (0.40..2.60); 0 uses style default")
	fs.Float64Var(&depth, "depth", 0, "cabinet `depth` along Z in meters with "+strings.Join(marcbStyleNames, ", ")+" (0.50..1.60) or "+strings.Join(marbStyleNames, ", ")+" (0.40..2.80); 0 uses style default")
	fs.Float64Var(&height, "height", 0, "cabinet `height` along Y in meters with "+strings.Join(marcbStyleNames, ", ")+" (1.10..2.60) or "+strings.Join(marbStyleNames, ", ")+" (0.80..2.60); 0 uses style default")
	fs.BoolVar(&stool, "stool", true, "include matching cushioned arcade stool(s) with -style astro-candy")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh arcade takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh arcade needs -o <output.glb>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})
		style = strings.ToLower(strings.TrimSpace(style))
		if marcbStyles[style] != "" {
			return marcbRun(a, set, marcbArgs{style: style, material: material, width: width, depth: depth, height: height, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		if marbStyles[style] != "" {
			return marbRun(a, set, marbArgs{style: style, width: width, depth: depth, height: height, players: players, stool: stool, seed: seed, out: outPath, asJSON: asJSON})
		}
		switch style {
		case "upright", "candy", "cocktail", "pinball", "racing":
		default:
			return clikit.Usagef("-style must be upright, candy, cocktail, pinball, racing, %s, or %s, got %q", strings.Join(marcbStyleNames, ", "), strings.Join(marbStyleNames, ", "), style)
		}
		for _, name := range []string{"material", "width", "depth", "height", "stool"} {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -style %s", name, style)
			}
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
