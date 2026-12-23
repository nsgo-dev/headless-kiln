package meshwi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwindowCommand = &clikit.Command{
	Name:    "meshwindow",
	Summary: "Generate modular casement, arched, shuttered, industrial, and porthole window GLBs",
	Define:  mwndDefine,
}

type mwndResult struct {
	clikit.Result
	authorsolidify.MeshWindowReport
}

func mwndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorsolidify.DefaultMeshWindowOptions()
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
			return clikit.Usagef("gen mesh window takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh window needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "casement", "arched", "shuttered", "industrial", "porthole":
		default:
			return clikit.Usagef("-style must be casement, arched, shuttered, industrial, or porthole, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if panesX < 1 || panesX > 8 {
			return clikit.Usagef("-panes-x must be in [1, 8], got %d", panesX)
		}
		if panesY < 1 || panesY > 8 {
			return clikit.Usagef("-panes-y must be in [1, 8], got %d", panesY)
		}

		opts := authorsolidify.MeshWindowOptions{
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

		rep, err := authorsolidify.WriteMeshWindowGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwndResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshwindow"},
			MeshWindowReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, panes=%dx%d, glass=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.PanesX, rep.PanesY, rep.IncludeGlass, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
