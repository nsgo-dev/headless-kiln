package meshbu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbunkerCommand = &clikit.Command{
	Name:    "meshbunker",
	Summary: "Generate grounded procedural military pillbox, shelter, guardhouse, dugout, and sci-fi outpost bunker GLBs",
	Define:  mbnkDefine,
}

type mbnkResult struct {
	clikit.Result
	authormeshcatapult.MeshBunkerReport
}

func mbnkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshBunkerOptions()
	var (
		outPath     string
		style       string
		width       float64
		depth       float64
		height      float64
		slits       int
		wallColor   string
		metalColor  string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bunker `style`: pillbox, shelter, guardhouse, dugout, or scifi; kiln gen mesh silobunker makes missile silo hatches")
	fs.Float64Var(&width, "width", defaults.Width, "bunker footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "bunker footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "bunker total `height` in meters (> 0)")
	fs.IntVar(&slits, "slits", defaults.Slits, "number of firing embrasure `slits` on pillbox/scifi (1..5)")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall concrete/armor base `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "steel door/vent/frame base `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent sandbag/trim/emissive `color` in #RRGGBB hex (default depends on style)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bunker takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bunker needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "pillbox", "shelter", "guardhouse", "dugout", "scifi":
		default:
			return clikit.Usagef("-style must be pillbox, shelter, guardhouse, dugout, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if slits < 1 || slits > 5 {
			return clikit.Usagef("-slits must be between 1 and 5, got %d", slits)
		}

		opts := authormeshcatapult.MeshBunkerOptions{
			Style:       style,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Slits:       slits,
			WallColor:   wallColor,
			MetalColor:  metalColor,
			AccentColor: accentColor,
			Seed:        seed,
		}
		rep, err := authormeshcatapult.WriteMeshBunkerGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbnkResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshbunker"},
			MeshBunkerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, slits=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Slits,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
