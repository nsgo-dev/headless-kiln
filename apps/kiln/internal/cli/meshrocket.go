package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshrocketCommand = &command{
	name:    "meshrocket",
	summary: "Generate a procedural multi-material rocket, booster, lander, or missile GLB (retro, orbital, booster, lander, missile)",
	define:  mrktDefine,
}

type mrktResult struct {
	result
	author.MeshRocketReport
}

func mrktDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshRocketOptions()
	var (
		outPath   string
		style     string
		height    float64
		fins      int
		lit       bool
		hullColor string
		trimColor string
		glowColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "rocket `style`: retro, orbital, booster, lander, or missile")
	fs.Float64Var(&height, "height", defaults.Height, "overall rocket height in `metres` (0 = style default: 12 retro/booster, 24 orbital, 6.5 lander, 8 missile)")
	fs.IntVar(&fins, "fins", defaults.Fins, "number of radial fins or landing legs (0 = style default: 3 retro, 4 orbital/booster/lander/missile; otherwise 3..6)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "add glowing emissive thruster exhaust and viewport/porthole glow")
	fs.StringVar(&hullColor, "hull-color", "", "optional primary fuselage sRGB `#RRGGBB` colour override")
	fs.StringVar(&trimColor, "trim-color", "", "optional fins, foil, or landing-leg sRGB `#RRGGBB` colour override")
	fs.StringVar(&glowColor, "glow-color", "", "optional thruster exhaust and viewport emissive sRGB `#RRGGBB` colour override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshrocket takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshrocket needs -o <output.glb>")
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return usagef("-height must be finite and >= 0 (0 = style default), got %v", height)
		}
		if fins != 0 && (fins < 3 || fins > 6) {
			return usagef("-fins must be 0 or in [3, 6], got %d", fins)
		}

		opts := author.MeshRocketOptions{
			Style:     author.MeshRocketStyle(strings.TrimSpace(style)),
			Height:    height,
			Fins:      fins,
			Lit:       lit,
			HullColor: hullColor,
			TrimColor: trimColor,
			GlowColor: glowColor,
		}

		rep, err := author.WriteMeshRocketGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrktResult{
			result:           result{Version: jsonVersion, Command: "meshrocket"},
			MeshRocketReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s rocket, h=%.4gm, %d fins, lit=%t, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Height, rep.Fins, rep.Lit,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
