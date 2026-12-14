package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcrateCommand = &command{
	name:    "meshcrate",
	summary: "Generate procedural storage and loot prop GLBs (crate, barrel, chest, pallet, scifi)",
	define:  mcrtDefine,
}

type mcrtResult struct {
	result
	author.MeshCrateReport
}

func mcrtDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCrateOptions()
	var (
		outPath   string
		style     string
		width     float64
		height    float64
		depth     float64
		color     string
		trimColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "prop `style`: crate, barrel, chest, pallet, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "prop `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "prop `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "prop `depth` in meters (> 0)")
	fs.StringVar(&color, "color", "", "optional primary body `color` override in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", "", "optional trim or metal band `color` override in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshcrate takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcrate needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "crate", "barrel", "chest", "pallet", "scifi":
		default:
			return usagef("-style must be crate, barrel, chest, pallet, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}

		opts := author.MeshCrateOptions{
			Style:     style,
			Width:     width,
			Height:    height,
			Depth:     depth,
			Color:     color,
			TrimColor: trimColor,
		}

		rep, err := author.WriteMeshCrateGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrtResult{
			result:          result{Version: jsonVersion, Command: "meshcrate"},
			MeshCrateReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, %.2fx%.2fx%.2fm, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
