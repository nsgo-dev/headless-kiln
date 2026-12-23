package meshch

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshchandelierCommand = &clikit.Command{
	Name:    "meshchandelier",
	Summary: "Generate procedural overhead chandelier and candelabra lighting fixtures (wheel, gothic, crystal, candelabra, industrial) with PBR frame, wax, and emissive flame materials",
	Define:  mchdDefine,
}

type mchdResult struct {
	clikit.Result
	authormeshbook.MeshChandelierReport
}

func mchdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshChandelierOptions()
	var (
		style       string
		radius      float64
		drop        float64
		lights      int
		tiers       int
		lit         bool
		frameColor  string
		candleColor string
		glowColor   string
		seed        int64
		outPath     string
		asJSON      bool
	)

	fs.StringVar(&style, "style", defaults.Style, "fixture `style`: wheel, gothic, crystal, candelabra, or industrial")
	fs.Float64Var(&radius, "radius", defaults.Radius, "outer ring `radius` in metres (> 0)")
	fs.Float64Var(&drop, "drop", defaults.Drop, "suspension `drop` height in metres (> 0; standing height for candelabra)")
	fs.IntVar(&lights, "lights", defaults.Lights, "number of candles or pendant `lights` around the fixture (4..16)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "number of stacked rings for gothic and crystal `tiers` (1..3)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "generate glowing emissive flames or bulbs (false for unlit fixture)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame material sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&candleColor, "candle-color", defaults.CandleColor, "wax candle or lamp diffuser sRGB `#RRGGBB` base color")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive flame or bulb sRGB `#RRGGBB` glow color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "random `seed` for deterministic candle and cord height variation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chandelier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chandelier needs -o <output.glb>")
		}

		opts := authormeshbook.MeshChandelierOptions{
			Style:       style,
			Radius:      radius,
			Drop:        drop,
			Lights:      lights,
			Tiers:       tiers,
			Lit:         lit,
			FrameColor:  frameColor,
			CandleColor: candleColor,
			GlowColor:   glowColor,
			Seed:        seed,
		}

		rep, err := authormeshbook.WriteMeshChandelierGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh chandelier:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mchdResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshchandelier"},
			MeshChandelierReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, r=%.3gm, drop=%.3gm, lights=%d, tiers=%d, lit=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Radius, rep.Drop, rep.Lights, rep.Tiers,
				rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
