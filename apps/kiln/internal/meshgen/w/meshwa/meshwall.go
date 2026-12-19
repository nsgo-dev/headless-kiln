package meshwa

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwallCommand = &clikit.Command{
	Name:    "meshwall",
	Summary: "Generate modular game-level wall pieces (solid, doorway, window, archway, corner) with optional trim moldings and seamless world-space UVs",
	Define:  mwllDefine,
}

type mwllResult struct {
	clikit.Result
	authormeshbook.MeshWallReport
}

func mwllDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshWallOptions()
	var (
		style         string
		width         float64
		height        float64
		thickness     float64
		openingWidth  float64
		openingHeight float64
		sillHeight    float64
		trim          bool
		uvScale       float64
		color         string
		trimColor     string
		outPath       string
		asJSON        bool
	)

	fs.StringVar(&style, "style", defaults.Style, "wall module `style`: solid, doorway, window, archway, or corner")
	fs.Float64Var(&width, "width", defaults.Width, "wall `width` in metres (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "wall `height` in metres (> 0)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "wall `thickness` in metres (> 0)")
	fs.Float64Var(&openingWidth, "opening-width", defaults.OpeningWidth, "opening `width` in metres (0 uses style default: 1.2 doorway/archway, 1.4 window)")
	fs.Float64Var(&openingHeight, "opening-height", defaults.OpeningHeight, "opening `height` in metres (0 uses style default: 2.2 doorway/archway, 1.2 window)")
	fs.Float64Var(&sillHeight, "sill-height", defaults.SillHeight, "window sill `height` in metres (>= 0)")
	fs.BoolVar(&trim, "trim", defaults.Trim, "add baseboard, crown molding, and opening frame casing in a dedicated trim material")
	fs.Float64Var(&uvScale, "uv-scale", defaults.UVScale, "metres per world-space UV repeat (> 0)")
	fs.StringVar(&color, "color", defaults.Color, "wall material sRGB `#RRGGBB` base color")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim material sRGB `#RRGGBB` base color")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("meshwall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshwall needs -o <output.glb>")
		}

		opts := authormeshbook.MeshWallOptions{
			Style:         style,
			Width:         width,
			Height:        height,
			Thickness:     thickness,
			OpeningWidth:  openingWidth,
			OpeningHeight: openingHeight,
			SillHeight:    sillHeight,
			Trim:          trim,
			UVScale:       uvScale,
			Color:         color,
			TrimColor:     trimColor,
		}

		rep, err := authormeshbook.WriteMeshWallGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "meshwall:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mwllResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshwall"},
			MeshWallReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.3gx%.3gx%.3gm, trim=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Thickness,
				rep.Trim, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
