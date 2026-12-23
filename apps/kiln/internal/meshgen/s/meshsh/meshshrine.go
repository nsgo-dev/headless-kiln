package meshsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshshrineCommand = &clikit.Command{
	Name:    "meshshrine",
	Summary: "Generate procedural Shinto, wayside, waypoint, forest, and oasis shrine GLBs",
	Define:  mshrnDefine,
}

type mshrnResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshShrineReport
}

func mshrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshShrineOptions()
	var (
		outPath      string
		preset       string
		width        float64
		depth        float64
		height       float64
		steps        int
		lanternCount int
		segments     int
		stoneColor   string
		woodColor    string
		roofColor    string
		glowColor    string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "shrine `preset`: shinto, wayside, waypoint, forest, or oasis")
	fs.Float64Var(&width, "width", defaults.Width, "overall shrine `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall shrine `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall shrine `height` in meters (> 0)")
	fs.IntVar(&steps, "steps", defaults.Steps, "foundation or pathway `steps` count (0..8)")
	fs.IntVar(&lanternCount, "lantern-count", defaults.LanternCount, "flanking lantern, obelisk, or brazier `count` (0..6)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial cylinder and lathe `segments` (6..64)")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "carved stone or sandstone `color` in #RRGGBB hex")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber, ironwork, or gilded trim `color` in #RRGGBB hex")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof tile, slate, copper, or moss `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive lantern, candle, or crystal `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle organic variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shrine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shrine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "shinto", "wayside", "waypoint", "forest", "oasis":
		default:
			return clikit.Usagef("-preset must be shinto, wayside, waypoint, forest, or oasis, got %q", preset)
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
		if steps < 0 || steps > 8 {
			return clikit.Usagef("-steps must be in [0, 8], got %d", steps)
		}
		if lanternCount < 0 || lanternCount > 6 {
			return clikit.Usagef("-lantern-count must be in [0, 6], got %d", lanternCount)
		}
		if segments < 6 || segments > 64 {
			return clikit.Usagef("-segments must be in [6, 64], got %d", segments)
		}

		opts := authormeshshrinkwrap.MeshShrineOptions{
			Preset:       preset,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Steps:        steps,
			LanternCount: lanternCount,
			Segments:     segments,
			StoneColor:   stoneColor,
			WoodColor:    woodColor,
			RoofColor:    roofColor,
			GlowColor:    glowColor,
			Seed:         seed,
		}

		rep, err := authormeshshrinkwrap.WriteMeshShrineGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mshrnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshshrine"},
			MeshShrineReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, steps=%d, lanterns=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Steps, rep.LanternCount, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
