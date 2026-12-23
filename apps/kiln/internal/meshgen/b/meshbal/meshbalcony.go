package meshbal

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbalconyCommand = &clikit.Command{
	Name:    "meshbalcony",
	Summary: "Generate modular iron, stone, modern, fireescape, and medieval balcony GLBs",
	Define:  mblcDefine,
}

type mblcResult struct {
	clikit.Result
	authormeshbathtub.MeshBalconyReport
}

func mblcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBalconyOptions()
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		railHeight float64
		corbels    bool
		deckColor  string
		railColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "balcony `style`: iron, stone, modern, fireescape, or medieval")
	fs.Float64Var(&width, "width", defaults.Width, "balcony `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "balcony `depth` projection from wall in meters (> 0)")
	fs.Float64Var(&railHeight, "rail-height", defaults.RailHeight, "railing `height` above deck floor in meters (> 0)")
	fs.BoolVar(&corbels, "corbels", defaults.Corbels, "include underside wall-support corbels, struts, or knee-braces")
	fs.StringVar(&deckColor, "deck-color", defaults.DeckColor, "deck slab material `color` in #RRGGBB hex")
	fs.StringVar(&railColor, "rail-color", defaults.RailColor, "railing material `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh balcony takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh balcony needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "iron", "stone", "modern", "fireescape", "medieval":
		default:
			return clikit.Usagef("-style must be iron, stone, modern, fireescape, or medieval, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(railHeight) || math.IsInf(railHeight, 0) || railHeight <= 0 {
			return clikit.Usagef("-rail-height must be finite and > 0, got %v", railHeight)
		}

		opts := authormeshbathtub.MeshBalconyOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			RailHeight: railHeight,
			Corbels:    corbels,
			DeckColor:  deckColor,
			RailColor:  railColor,
		}

		rep, err := authormeshbathtub.WriteMeshBalconyGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblcResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshbalcony"},
			MeshBalconyReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, corbels=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.RailHeight, rep.Corbels, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
