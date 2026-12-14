package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var mesharchCommand = &command{
	name:    "mesharch",
	summary: "Generate freestanding Roman, Gothic, Torii, ruin, and sci-fi archway GLBs",
	define:  marcDefine,
}

type marcResult struct {
	result
	author.MeshArchReport
}

func marcDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshArchOptions()
	var (
		outPath   string
		style     string
		span      float64
		height    float64
		depth     float64
		segments  int
		color     string
		trimColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "archway `style`: roman, gothic, torii, ruin, or scifi")
	fs.Float64Var(&span, "span", defaults.Span, "clear inner opening `span` between piers in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "total archway `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "front-to-back archway `depth` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve `segments` along the arch ring (4..48)")
	fs.StringVar(&color, "color", "", "optional body `color` override in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", "", "optional trim/keystone/glow `color` override in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` (used by ruin style)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("mesharch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("mesharch needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "roman", "gothic", "torii", "ruin", "scifi":
		default:
			return usagef("-style must be roman, gothic, torii, ruin, or scifi, got %q", style)
		}

		if math.IsNaN(span) || math.IsInf(span, 0) || span <= 0 {
			return usagef("-span must be finite and > 0, got %v", span)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if segments < 4 || segments > 48 {
			return usagef("-segments must be in [4, 48], got %d", segments)
		}

		opts := author.MeshArchOptions{
			Style:     style,
			Span:      span,
			Height:    height,
			Depth:     depth,
			Segments:  segments,
			Color:     color,
			TrimColor: trimColor,
			Seed:      seed,
		}

		rep, err := author.WriteMeshArchGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marcResult{
			result:         result{Version: jsonVersion, Command: "mesharch"},
			MeshArchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, span=%g, height=%g, depth=%g, segments=%d, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Span, rep.Height, rep.Depth, rep.Segments, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
