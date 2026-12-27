package meshbi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbikeCommand = &clikit.Command{
	Name:    "meshbike",
	Summary: "Generate procedural bicycle, sportbike, chopper, scooter, and cyberpunk light-cycle GLBs (bicycle, sport, chopper, scooter, lightcycle)",
	Define:  mbikDefine,
}

type mbikResult struct {
	clikit.Result
	authorseamrepair.MeshBikeReport
}

func mbikDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBikeOptions()
	var (
		outPath    string
		style      string
		length     float64
		lit        bool
		basket     bool
		frameColor string
		trimColor  string
		glowColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "vehicle `style`: bicycle, sport, chopper, scooter, or lightcycle; kiln gen mesh scooter is the full version of scooter; kiln gen mesh cyberbike is the full version of lightcycle")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (0 uses realistic style default, else 0.4..10.0)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate headlight, taillight, and lightcycle neon wheel rims")
	fs.BoolVar(&basket, "basket", defaults.Basket, "add front wire basket on bicycle or rear delivery box on scooter")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "painted frame or fairing `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "chrome rim, fork, and exhaust `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "headlight and neon rim glow `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bike takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bike needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "bicycle", "sport", "chopper", "scooter", "lightcycle":
		default:
			return clikit.Usagef("-style must be bicycle, sport, chopper, scooter, or lightcycle, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 || (length > 0 && (length < 0.4 || length > 10.0)) {
			return clikit.Usagef("-length must be 0 or in [0.4, 10.0], got %v", length)
		}

		opts := authorseamrepair.MeshBikeOptions{
			Style:      style,
			Length:     length,
			Lit:        lit,
			Basket:     basket,
			FrameColor: frameColor,
			TrimColor:  trimColor,
			GlowColor:  glowColor,
		}

		rep, err := authorseamrepair.WriteMeshBikeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbikResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshbike"},
			MeshBikeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, lit=%t, basket=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit, rep.Basket, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
