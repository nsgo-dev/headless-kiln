package meshga

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgatehouseCommand = &clikit.Command{
	Name:    "meshgatehouse",
	Summary: "Generate a procedural multi-material castle, drawbridge, palisade, eastern, or sci-fi gatehouse GLB",
	Define:  mgthDefine,
}

type mgthResult struct {
	clikit.Result
	authorcrowd.MeshGatehouseReport
}

func mgthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshGatehouseOptions()
	var (
		outPath   string
		style     string
		width     float64
		height    float64
		open      float64
		wallColor string
		gateColor string
		trimColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "gatehouse `style`: castle, drawbridge, palisade, eastern, or scifi; kiln gen mesh drawbridge is the full version of drawbridge")
	fs.Float64Var(&width, "width", defaults.Width, "overall gatehouse span in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "tower parapet height in `metres` (> 0)")
	fs.Float64Var(&open, "open", defaults.Open, "gate/portcullis/drawbridge opening `factor` in [0, 1] (0 = sealed shut, 1 = fully open)")
	fs.StringVar(&wallColor, "wall-color", "", "optional masonry/log/pylon wall sRGB `#RRGGBB` colour override")
	fs.StringVar(&gateColor, "gate-color", "", "optional portcullis/drawbridge/door sRGB `#RRGGBB` colour override")
	fs.StringVar(&trimColor, "trim-color", "", "optional iron/roof/accent trim sRGB `#RRGGBB` colour override")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic stone/timber variation `seed` (0 = canonical)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gatehouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gatehouse needs -o <output.glb>")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := authorcrowd.MeshGatehouseOptions{
			Style:     authorcrowd.MeshGatehouseStyle(strings.TrimSpace(style)),
			Width:     width,
			Height:    height,
			Open:      open,
			WallColor: wallColor,
			GateColor: gateColor,
			TrimColor: trimColor,
			Seed:      seed,
		}

		rep, err := authorcrowd.WriteMeshGatehouseGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgthResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshgatehouse"},
			MeshGatehouseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s gatehouse, %.4gm x %.4gm, open=%.4g, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Open,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
