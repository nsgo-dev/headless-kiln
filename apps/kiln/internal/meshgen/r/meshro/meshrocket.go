package meshro

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshrocketCommand = &clikit.Command{
	Name:    "meshrocket",
	Summary: "Generate a procedural multi-material rocket, booster, lander, or missile GLB (retro, orbital, booster, lander, missile)",
	Define:  mrktDefine,
}

type mrktResult struct {
	clikit.Result
	authormeshrocket.MeshRocketReport
}

func mrktDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRocketOptions()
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
	fs.StringVar(&style, "style", string(defaults.Style), "rocket `style`: retro, orbital, booster, lander, or missile; kiln gen mesh missile is the full version of missile and kiln gen mesh lander of lander")
	fs.Float64Var(&height, "height", defaults.Height, "overall rocket height in `metres` (0 = style default: 12 retro/booster, 24 orbital, 6.5 lander, 8 missile)")
	fs.IntVar(&fins, "fins", defaults.Fins, "number of radial fins or landing legs (0 = style default: 3 retro, 4 orbital/booster/lander/missile; otherwise 3..6)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "add glowing emissive thruster exhaust and viewport/porthole glow")
	fs.StringVar(&hullColor, "hull-color", "", "optional primary fuselage sRGB `#RRGGBB` colour override")
	fs.StringVar(&trimColor, "trim-color", "", "optional fins, foil, or landing-leg sRGB `#RRGGBB` colour override")
	fs.StringVar(&glowColor, "glow-color", "", "optional thruster exhaust and viewport emissive sRGB `#RRGGBB` colour override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh rocket takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh rocket needs -o <output.glb>")
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0 (0 = style default), got %v", height)
		}
		if fins != 0 && (fins < 3 || fins > 6) {
			return clikit.Usagef("-fins must be 0 or in [3, 6], got %d", fins)
		}

		opts := authormeshrocket.MeshRocketOptions{
			Style:     authormeshrocket.MeshRocketStyle(strings.TrimSpace(style)),
			Height:    height,
			Fins:      fins,
			Lit:       lit,
			HullColor: hullColor,
			TrimColor: trimColor,
			GlowColor: glowColor,
		}

		rep, err := authormeshrocket.WriteMeshRocketGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrktResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshrocket"},
			MeshRocketReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s rocket, h=%.4gm, %d fins, lit=%t, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Height, rep.Fins, rep.Lit,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
