package meshto

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtowerCommand = &clikit.Command{
	Name:    "meshtower",
	Summary: "Generate a procedural castle, watchtower, wizard spire, lighthouse, or sci-fi guard tower GLB",
	Define:  mtwrDefine,
}

type mtwrResult struct {
	clikit.Result
	authorcrowd.MeshTowerReport
}

func mtwrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshTowerOptions()
	var (
		outPath     string
		style       string
		height      float64
		radius      float64
		roof        bool
		merlons     int
		wallColor   string
		roofColor   string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "tower `style`: castle, watchtower, wizard, lighthouse, or scifi; kiln gen mesh watchtower is the full version of watchtower; kiln gen mesh lighthouse is the full version of lighthouse")
	fs.Float64Var(&height, "height", defaults.Height, "total tower height in `metres` (> 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base tower radius in `metres` (> 0)")
	fs.BoolVar(&roof, "roof", defaults.Roof, "add conical/pitched/domed roof cap; false leaves open battlement or lookout deck")
	fs.IntVar(&merlons, "merlons", defaults.Merlons, "number of battlement merlons around the castle parapet in [6, 24]")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "optional wall sRGB `#RRGGBB` material colour override")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "optional roof sRGB `#RRGGBB` material colour override")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "optional trim/accent sRGB `#RRGGBB` material colour override")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic architectural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tower needs -o <output.glb>")
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if merlons < 6 || merlons > 24 {
			return clikit.Usagef("-merlons must be in [6, 24], got %d", merlons)
		}

		opts := authorcrowd.MeshTowerOptions{
			Style:       authorcrowd.MeshTowerStyle(strings.TrimSpace(style)),
			Height:      height,
			Radius:      radius,
			Roof:        roof,
			Merlons:     merlons,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authorcrowd.WriteMeshTowerGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtwrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshtower"},
			MeshTowerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s tower, h=%.4gm, r=%.4gm, roof=%v, %d verts, %d tris, %d mats, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Height, rep.Radius, rep.Roof,
				rep.Vertices, rep.Triangles, len(rep.Materials), rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
