package meshla

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshladderCommand = &clikit.Command{
	Name:    "meshladder",
	Summary: "Generate procedural wooden, steel, caged, rope, and step ladder GLBs",
	Define:  mldrDefine,
}

type mldrResult struct {
	clikit.Result
	authormeshlightmap.MeshLadderReport
}

func mldrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshLadderOptions()
	var (
		outPath   string
		style     string
		height    float64
		width     float64
		rungs     int
		lean      float64
		brackets  bool
		railColor string
		rungColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "ladder `style`: wood, steel, caged, rope, or step")
	fs.Float64Var(&height, "height", defaults.Height, "overall vertical ladder `height` in meters (0.6..30.0)")
	fs.Float64Var(&width, "width", defaults.Width, "ladder `width` between rail centers in meters (0.25..2.0)")
	fs.IntVar(&rungs, "rungs", defaults.Rungs, "number of `rungs` (0 auto-calculates at ~0.3m spacing; 2..100)")
	fs.Float64Var(&lean, "lean", defaults.Lean, "lean angle in `degrees` for wood and steel ladders (0..25)")
	fs.BoolVar(&brackets, "brackets", defaults.Brackets, "add wall standoff mounting brackets on steel and caged ladders")
	fs.StringVar(&railColor, "rail-color", defaults.RailColor, "rail material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&rungColor, "rung-color", defaults.RungColor, "rung material base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic variation on wood and rope ladders")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ladder takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ladder needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wood", "steel", "caged", "rope", "step":
		default:
			return clikit.Usagef("-style must be wood, steel, caged, rope, or step, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.6 || height > 30.0 {
			return clikit.Usagef("-height must be in [0.6, 30.0], got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.25 || width > 2.0 {
			return clikit.Usagef("-width must be in [0.25, 2.0], got %v", width)
		}
		if rungs < 0 || (rungs > 0 && (rungs < 2 || rungs > 100)) {
			return clikit.Usagef("-rungs must be 0 or in [2, 100], got %d", rungs)
		}
		if math.IsNaN(lean) || math.IsInf(lean, 0) || lean < 0 || lean > 25 {
			return clikit.Usagef("-lean must be in [0, 25], got %v", lean)
		}
		if lean > 0 && style != "wood" && style != "steel" {
			return clikit.Usagef("-lean is only supported for wood and steel styles, got %q", style)
		}

		opts := authormeshlightmap.MeshLadderOptions{
			Style:     style,
			Height:    height,
			Width:     width,
			Rungs:     rungs,
			Lean:      lean,
			Brackets:  brackets,
			RailColor: railColor,
			RungColor: rungColor,
			Seed:      seed,
		}

		rep, err := authormeshlightmap.WriteMeshLadderGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mldrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshladder"},
			MeshLadderReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, width=%.2fm, rungs=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Width, rep.Rungs, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
