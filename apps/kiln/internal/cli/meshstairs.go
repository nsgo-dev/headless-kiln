package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshstairsCommand = &command{
	name:    "meshstairs",
	summary: "Generate procedural modular game staircases (straight, l-turn, u-turn, spiral) with world-space UVs and optional railings",
	define:  mstrDefine,
}

type mstrResult struct {
	result
	author.MeshStairsReport
}

func mstrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshStairsOptions()
	var (
		outPath   string
		layout    string
		steps     int
		width     float64
		height    float64
		depth     float64
		solid     bool
		railings  bool
		spiralDeg float64
		color     string
		railColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&layout, "layout", defaults.Layout, "staircase `layout`: straight, l-turn, u-turn, or spiral")
	fs.IntVar(&steps, "steps", defaults.Steps, "number of stair `steps` in [2, 128]")
	fs.Float64Var(&width, "width", defaults.Width, "stair tread `width` in metres (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "total vertical `height` in metres (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "per-step tread `depth` in metres (> 0)")
	fs.BoolVar(&solid, "solid", defaults.Solid, "extrude solid underside down to Y=0 (false for floating treads)")
	fs.BoolVar(&railings, "railings", defaults.Railings, "add side handrails and vertical support posts in a distinct railing material")
	fs.Float64Var(&spiralDeg, "spiral-deg", defaults.SpiralDeg, "total sweep `degrees` around +Y for spiral staircases (non-zero)")
	fs.StringVar(&color, "color", defaults.Color, "stairs material sRGB `#RRGGBB` base color")
	fs.StringVar(&railColor, "rail-color", defaults.RailColor, "railing material sRGB `#RRGGBB` base color")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshstairs takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshstairs needs -o <output.glb>")
		}

		opts := author.MeshStairsOptions{
			Layout:    layout,
			Steps:     steps,
			Width:     width,
			Height:    height,
			Depth:     depth,
			Solid:     solid,
			Railings:  railings,
			SpiralDeg: spiralDeg,
			Color:     color,
			RailColor: railColor,
		}

		rep, err := author.WriteMeshStairsGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "meshstairs: ") &&
				!strings.Contains(err.Error(), "export glb") &&
				!strings.Contains(err.Error(), "mkdir") &&
				!strings.Contains(err.Error(), "write ") {
				return usagef("%v", err)
			}
			return err
		}

		doc := mstrResult{
			result:           result{Version: jsonVersion, Command: "meshstairs"},
			MeshStairsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s, %d steps, %d verts, %d tris, rise=%.3gm, run=%.3gm, solid=%t, railings=%t)\n",
				rep.Output, rep.Layout, rep.Steps, rep.Vertices, rep.Triangles,
				rep.StepRise, rep.StepRun, rep.Solid, rep.Railings)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
