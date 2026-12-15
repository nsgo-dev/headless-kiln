package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcinemaCommand = &command{
	name:    "meshcinema",
	summary: "Generate procedural urban cinema and movie theater GLBs (artdeco, drivein, multiplex, indie, cyberpunk)",
	define:  mcnmDefine,
}

type mcnmResult struct {
	result
	author.MeshCinemaReport
}

func mcnmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCinemaOptions()
	var (
		outPath      string
		preset       string
		width        float64
		depth        float64
		height       float64
		marqueeDepth float64
		bladeHeight  float64
		posters      int
		segments     int
		seed         int64
		wallColor    string
		marqueeColor string
		trimColor    string
		glassColor   string
		neonColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "cinema `preset`: artdeco, drivein, multiplex, indie, or cyberpunk")
	fs.Float64Var(&width, "width", defaults.Width, "building or screen `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building or lot `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "main facade or screen `height` in meters (> 0)")
	fs.Float64Var(&marqueeDepth, "marquee-depth", defaults.MarqueeDepth, "cantilevered marquee or canopy `depth` in meters (> 0)")
	fs.Float64Var(&bladeHeight, "blade-height", defaults.BladeHeight, "vertical neon blade sign `height` in meters (>= 0)")
	fs.IntVar(&posters, "posters", defaults.Posters, "number of movie poster lightboxes or speaker pairs `count` (0..12)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curved atrium, LED wall, and cylindrical `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle architectural variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "facade wall `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&marqueeColor, "marquee-color", defaults.MarqueeColor, "marquee or canopy `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "architectural trim and frame `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted lobby and atrium glass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&neonColor, "neon-color", defaults.NeonColor, "emissive neon, bulb, and screen `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshcinema takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcinema needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "artdeco", "drivein", "multiplex", "indie", "cyberpunk":
		default:
			return usagef("-preset must be artdeco, drivein, multiplex, indie, or cyberpunk, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(marqueeDepth) || math.IsInf(marqueeDepth, 0) || marqueeDepth <= 0 {
			return usagef("-marquee-depth must be finite and > 0, got %v", marqueeDepth)
		}
		if math.IsNaN(bladeHeight) || math.IsInf(bladeHeight, 0) || bladeHeight < 0 {
			return usagef("-blade-height must be finite and >= 0, got %v", bladeHeight)
		}
		if posters < 0 || posters > 12 {
			return usagef("-posters must be in [0, 12], got %d", posters)
		}
		if segments < 6 || segments > 48 {
			return usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := author.MeshCinemaOptions{
			Preset:       preset,
			Width:        width,
			Depth:        depth,
			Height:       height,
			MarqueeDepth: marqueeDepth,
			BladeHeight:  bladeHeight,
			Posters:      posters,
			Segments:     segments,
			Seed:         seed,
			WallColor:    wallColor,
			MarqueeColor: marqueeColor,
			TrimColor:    trimColor,
			GlassColor:   glassColor,
			NeonColor:    neonColor,
		}

		rep, err := author.WriteMeshCinemaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnmResult{
			result:           result{Version: jsonVersion, Command: "meshcinema"},
			MeshCinemaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, %.1fx%.1fx%.1fm, posters=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Posters, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
