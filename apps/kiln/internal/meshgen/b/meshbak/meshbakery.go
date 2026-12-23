package meshbak

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbakeryCommand = &clikit.Command{
	Name:    "meshbakery",
	Summary: "Generate procedural bakery shopfront building GLBs (parisian, medieval, victorian, pizzeria, modern)",
	Define:  mbkrDefine,
}

type mbkrResult struct {
	clikit.Result
	authormeshbathtub.MeshBakeryReport
}

func mbkrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBakeryOptions()
	var (
		outPath      string
		preset       string
		width        float64
		depth        float64
		height       float64
		awningDepth  float64
		chimney      bool
		tables       int
		segments     int
		seed         int64
		wallColor    string
		awningAColor string
		awningBColor string
		roofColor    string
		glassColor   string
		glowColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "bakery `preset`: parisian, medieval, victorian, pizzeria, or modern")
	fs.Float64Var(&width, "width", defaults.Width, "building frontage `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "main wall/eave `height` in meters (> 0)")
	fs.Float64Var(&awningDepth, "awning-depth", defaults.AwningDepth, "shopfront awning or canopy projection `depth` in meters (>= 0)")
	fs.BoolVar(&chimney, "chimney", defaults.Chimney, "include bakehouse chimney or oven exhaust flue")
	fs.IntVar(&tables, "tables", defaults.Tables, "number of outdoor sidewalk bistro `tables` (0..6)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and curve tessellation `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for pastry, firewood, and table variation")
	fs.StringVar(&wallColor, "wall-color", "", "masonry/stucco wall `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&awningAColor, "awning-a-color", "", "primary awning stripe `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&awningBColor, "awning-b-color", "", "secondary awning stripe `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof slate/shingle/tile `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", "", "display window glass tint `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glowColor, "glow-color", "", "warm interior display and pendant light emissive `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bakery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bakery needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "parisian", "medieval", "victorian", "pizzeria", "modern":
		default:
			return clikit.Usagef("-preset must be parisian, medieval, victorian, pizzeria, or modern, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(awningDepth) || math.IsInf(awningDepth, 0) || awningDepth < 0 {
			return clikit.Usagef("-awning-depth must be finite and >= 0, got %v", awningDepth)
		}
		if tables < 0 || tables > 6 {
			return clikit.Usagef("-tables must be in [0, 6], got %d", tables)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshbathtub.MeshBakeryOptions{
			Preset:       preset,
			Width:        width,
			Depth:        depth,
			Height:       height,
			AwningDepth:  awningDepth,
			Chimney:      chimney,
			Tables:       tables,
			Segments:     segments,
			Seed:         seed,
			WallColor:    wallColor,
			AwningAColor: awningAColor,
			AwningBColor: awningBColor,
			RoofColor:    roofColor,
			GlassColor:   glassColor,
			GlowColor:    glowColor,
		}

		rep, err := authormeshbathtub.WriteMeshBakeryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbkrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshbakery"},
			MeshBakeryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2f, awning=%.2f, chimney=%t, tables=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.AwningDepth, rep.Chimney, rep.Tables, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
