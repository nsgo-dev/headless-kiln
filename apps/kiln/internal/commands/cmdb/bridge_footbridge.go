package cmdb

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mfbrCommand builds the wood-footbridge, stone-footbridge, rope, grated-catwalk and japanese styles of kiln gen mesh bridge, the models kiln gen mesh footbridge made before it was merged into bridge.
var mfbrCommand = &clikit.Command{
	Name:   "bridge",
	Define: mfbrDefine,
}

type mfbrResult struct {
	clikit.Result
	authormeshglobe.MeshFootbridgeReport
}

func mfbrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshFootbridgeOptions()
	var (
		outPath    string
		style      string
		length     float64
		width      float64
		archHeight float64
		railings   bool
		deckColor  string
		railColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bridge `style`: wood, stone, rope, catwalk, or japanese; kiln gen mesh catwalk is the full version of catwalk")
	fs.Float64Var(&length, "length", defaults.Length, "bridge span `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "walkable deck `width` along Z in meters (> 0)")
	fs.Float64Var(&archHeight, "arch-height", defaults.ArchHeight, "mid-span arch rise or rope sag `height` in meters (0..3)")
	fs.BoolVar(&railings, "railings", defaults.Railings, "include side railings or parapet walls")
	fs.StringVar(&deckColor, "deck-color", defaults.DeckColor, "optional deck material `color` in #RRGGBB hex")
	fs.StringVar(&railColor, "railing-color", defaults.RailColor, "optional railing material `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bridge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bridge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wood", "stone", "rope", "catwalk", "japanese":
		default:
			return clikit.Usagef("-style must be wood, stone, rope, catwalk, or japanese, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(archHeight) || math.IsInf(archHeight, 0) || archHeight < 0 || archHeight > 3 {
			return clikit.Usagef("-arch-height must be in [0, 3], got %v", archHeight)
		}

		opts := authormeshglobe.MeshFootbridgeOptions{
			Style:      style,
			Length:     length,
			Width:      width,
			ArchHeight: archHeight,
			Railings:   railings,
			DeckColor:  deckColor,
			RailColor:  railColor,
		}

		rep, err := authormeshglobe.WriteMeshFootbridgeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfbrResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "bridge"},
			MeshFootbridgeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%g, width=%g, arch=%g, railings=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.ArchHeight, rep.Railings, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
