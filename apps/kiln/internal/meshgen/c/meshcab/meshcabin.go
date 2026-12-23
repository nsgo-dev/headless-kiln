package meshcab

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcabinCommand = &clikit.Command{
	Name:    "meshcabin",
	Summary: "Generate a procedural log cabin, alpine A-frame chalet, Tudor cottage, desert adobe house, or Nordic longhouse GLB",
	Define:  mcbxDefine,
}

type mcbxResult struct {
	clikit.Result
	authorcrowd.MeshCabinReport
}

func mcbxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshCabinOptions()
	var (
		outPath     string
		style       string
		width       float64
		depth       float64
		height      float64
		chimney     bool
		lit         bool
		wallColor   string
		roofColor   string
		windowColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "building `style`: log, aframe, cottage, adobe, or longhouse")
	fs.Float64Var(&width, "width", defaults.Width, "footprint width along X in `metres` in [2.4, 30.0]")
	fs.Float64Var(&depth, "depth", defaults.Depth, "footprint depth along Z in `metres` in [2.4, 40.0]")
	fs.Float64Var(&height, "height", defaults.Height, "peak roof height above Y=0 in `metres` in [2.2, 20.0]")
	fs.BoolVar(&chimney, "chimney", defaults.Chimney, "add a stone/brick chimney stack or stove flue rising past the roof eaves")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate warm interior window glass panes for night scenes")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "base sRGB `#RRGGBB` colour for primary walls (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "base sRGB `#RRGGBB` colour for roof shingles/slates/parapet (empty uses style default)")
	fs.StringVar(&windowColor, "window-color", defaults.WindowColor, "base sRGB `#RRGGBB` colour for window glass panes (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for subtle architectural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cabin takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cabin needs -o <output.glb>")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 2.4 || width > 30.0 {
			return clikit.Usagef("-width must be finite and in [2.4, 30.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 2.4 || depth > 40.0 {
			return clikit.Usagef("-depth must be finite and in [2.4, 40.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 2.2 || height > 20.0 {
			return clikit.Usagef("-height must be finite and in [2.2, 20.0], got %v", height)
		}

		opts := authorcrowd.MeshCabinOptions{
			Style:       authorcrowd.MeshCabinStyle(strings.TrimSpace(style)),
			Width:       width,
			Depth:       depth,
			Height:      height,
			Chimney:     chimney,
			Lit:         lit,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			WindowColor: windowColor,
			Seed:        seed,
		}

		rep, err := authorcrowd.WriteMeshCabinGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcbxResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcabin"},
			MeshCabinReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s cabin, %.4gx%.4gx%.4gm, chimney=%t, lit=%t, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Chimney, rep.Lit,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
