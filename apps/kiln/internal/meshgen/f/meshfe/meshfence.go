package meshfe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshfenceCommand = &clikit.Command{
	Name:    "meshfence",
	Summary: "Generate modular picket, wrought-iron, ranch-rail, stone-wall, and roadblock barrier GLBs",
	Define:  mfncDefine,
}

type mfncResult struct {
	clikit.Result
	authormeshfiretruck.MeshFenceReport
}

func mfncDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshFenceOptions()
	var (
		outPath   string
		style     string
		length    float64
		height    float64
		segments  int
		pickets   int
		color     string
		postColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "fence `style`: picket, iron, rail, stone, or barrier")
	fs.Float64Var(&length, "length", defaults.Length, "segment `length` along X in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "fence `height` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "number of repeated fence `bays` (1..32)")
	fs.IntVar(&pickets, "pickets", defaults.Pickets, "pickets or bars per bay for picket/iron styles (2..64)")
	fs.StringVar(&color, "panel-color", defaults.Color, "panel or body material `color` in #RRGGBB hex")
	fs.StringVar(&postColor, "post-color", defaults.PostColor, "post or trim material `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fence takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fence needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "picket", "iron", "rail", "stone", "barrier":
		default:
			return clikit.Usagef("-style must be picket, iron, rail, stone, or barrier, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if segments < 1 || segments > 32 {
			return clikit.Usagef("-segments must be in [1, 32], got %d", segments)
		}
		if pickets < 2 || pickets > 64 {
			return clikit.Usagef("-pickets must be in [2, 64], got %d", pickets)
		}

		opts := authormeshfiretruck.MeshFenceOptions{
			Style:     style,
			Length:    length,
			Height:    height,
			Segments:  segments,
			Pickets:   pickets,
			Rails:     defaults.Rails,
			Color:     color,
			PostColor: postColor,
		}

		rep, err := authormeshfiretruck.WriteMeshFenceGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfncResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshfence"},
			MeshFenceReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, segments=%d, totalLength=%.2fm, height=%.2fm, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Segments, rep.TotalLength, rep.Height, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
