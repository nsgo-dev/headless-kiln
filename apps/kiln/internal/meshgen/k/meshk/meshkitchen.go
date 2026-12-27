package meshk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshkitchenCommand = &clikit.Command{
	Name:    "meshkitchen",
	Summary: "Generate procedural kitchen counter, stove, fridge, island, and tavern bar GLBs",
	Define:  mktnDefine,
}

type mktnResult struct {
	clikit.Result
	authormeshlightmap.MeshKitchenReport
}

func mktnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshKitchenOptions()
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		bodyColor  string
		topColor   string
		metalColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "kitchen prop `style`: counter, stove, fridge, island, or bar; kiln gen mesh kitchenisland is the full version of island; kiln gen mesh oven is the full version of stove; kiln gen mesh fridge is the full version of fridge; kiln gen mesh tavernbar is the full version of bar")
	fs.Float64Var(&width, "width", defaults.Width, "unit `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "unit `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "unit `height` in meters (0 uses style default)")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "cabinet or enamel body base `color` in #RRGGBB hex")
	fs.StringVar(&topColor, "top-color", defaults.TopColor, "countertop or ledge base `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "hardware and metal base `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh kitchen takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh kitchen needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case authormeshlightmap.MeshKitchenStyleCounter,
			authormeshlightmap.MeshKitchenStyleStove,
			authormeshlightmap.MeshKitchenStyleFridge,
			authormeshlightmap.MeshKitchenStyleIsland,
			authormeshlightmap.MeshKitchenStyleBar:
		default:
			return clikit.Usagef("-style must be counter, stove, fridge, island, or bar, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := authormeshlightmap.MeshKitchenOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			BodyColor:  bodyColor,
			TopColor:   topColor,
			MetalColor: metalColor,
			Seed:       seed,
		}

		rep, err := authormeshlightmap.WriteMeshKitchenGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mktnResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshkitchen"},
			MeshKitchenReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
