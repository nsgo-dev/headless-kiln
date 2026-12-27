package meshfu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshfurnaceCommand = &clikit.Command{
	Name:    "meshfurnace",
	Summary: "Generate procedural survival stone smelter, brick kiln, blast furnace, crucible, or dwarven furnace GLB stations",
	Define:  mfrnDefine,
}

type mfrnResult struct {
	clikit.Result
	authormeshglobe.MeshFurnaceReport
}

func mfrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshFurnaceOptions()
	var (
		outPath    string
		style      string
		height     float64
		radius     float64
		lit        bool
		bodyColor  string
		metalColor string
		fireColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "furnace `style`: stone, kiln, blast, crucible, or dwarven; kiln gen mesh kiln is the full version of kiln")
	fs.Float64Var(&height, "height", defaults.Height, "overall furnace `height` in metres ([0.5, 12.0])")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base furnace `radius` in metres ([0.2, 5.0])")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate glowing emissive molten core and coals inside the firebox")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "primary stone, brick, or steel body sRGB `#RRGGBB` color")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "iron trim, bands, pipes, and grate sRGB `#RRGGBB` color")
	fs.StringVar(&fireColor, "fire-color", defaults.FireColor, "glowing molten core and embers sRGB `#RRGGBB` color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for organic stone, brick, and coal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh furnace takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh furnace needs -o <output.glb>")
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < authormeshglobe.MinMeshFurnaceHeight || height > authormeshglobe.MaxMeshFurnaceHeight {
			return clikit.Usagef("-height must be finite and in [%g, %g], got %v", authormeshglobe.MinMeshFurnaceHeight, authormeshglobe.MaxMeshFurnaceHeight, height)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < authormeshglobe.MinMeshFurnaceRadius || radius > authormeshglobe.MaxMeshFurnaceRadius {
			return clikit.Usagef("-radius must be finite and in [%g, %g], got %v", authormeshglobe.MinMeshFurnaceRadius, authormeshglobe.MaxMeshFurnaceRadius, radius)
		}

		opts := authormeshglobe.MeshFurnaceOptions{
			Style:      style,
			Height:     height,
			Radius:     radius,
			Lit:        lit,
			BodyColor:  bodyColor,
			MetalColor: metalColor,
			FireColor:  fireColor,
			Seed:       seed,
		}

		rep, err := authormeshglobe.BuildMeshFurnaceGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrnResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshfurnace"},
			MeshFurnaceReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.3gm, radius=%.3gm, lit=%v, %d verts, %d tris, mats=%s)\n",
				rep.Output, rep.Style, rep.Height, rep.Radius, rep.Lit,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
