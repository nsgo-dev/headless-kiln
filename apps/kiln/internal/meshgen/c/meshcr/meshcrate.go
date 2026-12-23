package meshcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcrateCommand = &clikit.Command{
	Name:    "meshcrate",
	Summary: "Generate procedural storage and loot prop GLBs (crate, barrel, chest, pallet, scifi)",
	Define:  mcrtDefine,
}

type mcrtResult struct {
	clikit.Result
	authormeshdam.MeshCrateReport
}

func mcrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCrateOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "prop `style`: crate, barrel, chest, pallet, or scifi; kiln gen mesh barrel and kiln gen mesh chest are the full versions of barrel and chest")
	fs.Float64Var(&width, "width", defaults.Width, "prop `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "prop `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "prop `depth` in meters (> 0)")
	fs.StringVar(&color, "body-color", "", "optional primary body `color` override in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", "", "optional trim or metal band `color` override in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crate takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crate needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "crate", "barrel", "chest", "pallet", "scifi":
		default:
			return clikit.Usagef("-style must be crate, barrel, chest, pallet, or scifi, got %q", style)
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

		opts := authormeshdam.MeshCrateOptions{
			Style:     style,
			Width:     width,
			Height:    height,
			Depth:     depth,
			Color:     color,
			TrimColor: trimColor,
		}

		rep, err := authormeshdam.WriteMeshCrateGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrtResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcrate"},
			MeshCrateReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
