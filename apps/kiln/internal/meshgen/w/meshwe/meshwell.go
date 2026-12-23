package meshwe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwellCommand = &clikit.Command{
	Name:    "meshwell",
	Summary: "Generate procedural RPG wishing well, stone cistern, oriental basin, desert well, and ruined wellhead GLBs",
	Define:  mwelDefine,
}

type mwelResult struct {
	clikit.Result
	authorsolidify.MeshWellReport
}

func mwelDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorsolidify.DefaultMeshWellOptions()
	var (
		outPath    string
		style      string
		radius     float64
		wallHeight float64
		roof       bool
		bucket     bool
		segments   int
		stoneColor string
		woodColor  string
		roofColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "well `style`: village, stone, oriental, desert, or ruined")
	fs.Float64Var(&radius, "radius", defaults.Radius, "outer wellhead `radius` in meters (0.25..5.0)")
	fs.Float64Var(&wallHeight, "wall-height", defaults.WallHeight, "stone wellhead `height` in meters (0.25..4.0)")
	fs.BoolVar(&roof, "roof", true, "include overhead roof/canopy (default true for village/oriental, false for stone/desert/ruined)")
	fs.BoolVar(&bucket, "bucket", defaults.Bucket, "include crank/pulley, hanging rope, and suspended bucket or clay jar")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for circular wellhead (6..64)")
	fs.StringVar(&stoneColor, "stone-color", "", "masonry base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&woodColor, "wood-color", "", "timber base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof/shingle base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic stone jitter and ruin breakage")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh well takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh well needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "village", "stone", "oriental", "desert", "ruined":
		default:
			return clikit.Usagef("-style must be village, stone, oriental, desert, or ruined, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0.25 || radius > 5.0 {
			return clikit.Usagef("-radius must be finite and in [0.25, 5.0], got %v", radius)
		}
		if math.IsNaN(wallHeight) || math.IsInf(wallHeight, 0) || wallHeight < 0.25 || wallHeight > 4.0 {
			return clikit.Usagef("-wall-height must be finite and in [0.25, 4.0], got %v", wallHeight)
		}
		if segments < 6 || segments > 64 {
			return clikit.Usagef("-segments must be in [6, 64], got %d", segments)
		}

		roofExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "roof" {
				roofExplicit = true
			}
		})
		var roofPtr *bool
		if roofExplicit {
			v := roof
			roofPtr = &v
		}

		opts := authorsolidify.MeshWellOptions{
			Style:      style,
			Radius:     radius,
			WallHeight: wallHeight,
			Roof:       roofPtr,
			Bucket:     bucket,
			Segments:   segments,
			StoneColor: stoneColor,
			WoodColor:  woodColor,
			RoofColor:  roofColor,
			Seed:       seed,
		}

		rep, err := authorsolidify.WriteMeshWellGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwelResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshwell"},
			MeshWellReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, roof=%v, bucket=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Roof, rep.Bucket, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
