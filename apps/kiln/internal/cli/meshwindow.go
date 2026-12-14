package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshwindowCommand = &command{
	name:    "meshwindow",
	summary: "Generate modular casement, arched, shuttered, industrial, and porthole window GLBs",
	define:  mwndDefine,
}

type mwndResult struct {
	result
	author.MeshWindowReport
}

func mwndDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshWindowOptions()
	var (
		outPath      string
		style        string
		width        float64
		height       float64
		depth        float64
		panesX       int
		panesY       int
		includeGlass bool
		frameColor   string
		glassColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "window `style`: casement, arched, shuttered, industrial, or porthole")
	fs.Float64Var(&width, "width", defaults.Width, "window `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "window `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "frame `depth` in meters (> 0)")
	fs.IntVar(&panesX, "panes-x", defaults.PanesX, "horizontal mullion `panes` (1..8)")
	fs.IntVar(&panesY, "panes-y", defaults.PanesY, "vertical mullion `panes` (1..8)")
	fs.BoolVar(&includeGlass, "glass", defaults.IncludeGlass, "include translucent glass submesh")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame material `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "glass material `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshwindow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshwindow needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "casement", "arched", "shuttered", "industrial", "porthole":
		default:
			return usagef("-style must be casement, arched, shuttered, industrial, or porthole, got %q", style)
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
		if panesX < 1 || panesX > 8 {
			return usagef("-panes-x must be in [1, 8], got %d", panesX)
		}
		if panesY < 1 || panesY > 8 {
			return usagef("-panes-y must be in [1, 8], got %d", panesY)
		}

		opts := author.MeshWindowOptions{
			Style:        style,
			Width:        width,
			Height:       height,
			Depth:        depth,
			PanesX:       panesX,
			PanesY:       panesY,
			IncludeGlass: includeGlass,
			FrameColor:   frameColor,
			GlassColor:   glassColor,
		}

		rep, err := author.WriteMeshWindowGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwndResult{
			result:           result{Version: jsonVersion, Command: "meshwindow"},
			MeshWindowReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, panes=%dx%d, glass=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.PanesX, rep.PanesY, rep.IncludeGlass, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
