package meshbar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbarnCommand = &clikit.Command{
	Name:    "meshbarn",
	Summary: "Generate a procedural gambrel barn, grain silo, horse stable, hay shed, or staddle-stone granary GLB",
	Define:  mbrnDefine,
}

type mbrnResult struct {
	clikit.Result
	authormeshbathtub.MeshBarnReport
}

func mbrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBarnOptions()
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		silo      bool
		wallColor string
		roofColor string
		trimColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "building `style`: gambrel, silo, stable, shed, or granary; kiln gen mesh silo is the full version of silo, kiln gen mesh stable of stable and kiln gen mesh granary of granary")
	fs.Float64Var(&width, "width", defaults.Width, "optional footprint width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "optional footprint depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "optional ridge or overall height in `metres` (0 uses style default)")
	fs.BoolVar(&silo, "silo", defaults.Silo, "attach a side cylindrical grain silo next to a gambrel barn")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "optional wall sRGB `#RRGGBB` material colour override")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "optional roof sRGB `#RRGGBB` material colour override")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "optional trim/timber sRGB `#RRGGBB` material colour override")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for subtle architectural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh barn takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh barn needs -o <output.glb>")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := authormeshbathtub.MeshBarnOptions{
			Style:     authormeshbathtub.MeshBarnStyle(strings.TrimSpace(style)),
			Width:     width,
			Depth:     depth,
			Height:    height,
			Silo:      silo,
			WallColor: wallColor,
			RoofColor: roofColor,
			TrimColor: trimColor,
			Seed:      seed,
		}

		rep, err := authormeshbathtub.WriteMeshBarnGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrnResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshbarn"},
			MeshBarnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s barn, %.4g×%.4g×%.4gm, silo=%v, %d verts, %d tris, %d mats, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Silo,
				rep.Vertices, rep.Triangles, len(rep.Materials), rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
