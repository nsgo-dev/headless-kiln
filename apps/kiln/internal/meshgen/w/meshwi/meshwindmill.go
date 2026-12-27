package meshwi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwindmillCommand = &clikit.Command{
	Name:    "meshwindmill",
	Summary: "Generate a procedural multi-material windmill or wind turbine GLB (dutch, stone, farm, mediterranean, turbine)",
	Define:  mwmlDefine,
}

type mwmlResult struct {
	clikit.Result
	authorsolidify.MeshWindmillReport
}

func mwmlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorsolidify.DefaultMeshWindmillOptions()
	var (
		outPath     string
		style       string
		height      float64
		bladeLength float64
		blades      int
		angle       float64
		wallColor   string
		roofColor   string
		sailColor   string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "windmill `style`: dutch, stone, farm, mediterranean, or turbine; kiln gen mesh windturbine is the full version of turbine and, as prairie, of farm; kiln gen kit windmill makes a mill's machinery, sluices and wagons, watermills and a whole homestead, with an optional scene")
	fs.Float64Var(&height, "height", defaults.Height, "tower height to rotor hub in `metres` (> 0)")
	fs.Float64Var(&bladeLength, "blade-length", defaults.BladeLength, "sail or blade radius from hub in `metres` (> 0, < height)")
	fs.IntVar(&blades, "blades", defaults.Blades, "number of sails or blades (0 = style default: 4 dutch/stone/mediterranean, 12 farm, 3 turbine)")
	fs.Float64Var(&angle, "angle", defaults.Angle, "initial rotor rotation angle in `degrees`")
	fs.StringVar(&wallColor, "wall-color", "", "optional tower wall/steel sRGB `#RRGGBB` colour override")
	fs.StringVar(&roofColor, "roof-color", "", "optional cap/timber/nacelle sRGB `#RRGGBB` colour override")
	fs.StringVar(&sailColor, "sail-color", "", "optional sail cloth/blade sRGB `#RRGGBB` colour override")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed` (0 = canonical)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh windmill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh windmill needs -o <output.glb>")
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(bladeLength) || math.IsInf(bladeLength, 0) || bladeLength <= 0 {
			return clikit.Usagef("-blade-length must be finite and > 0, got %v", bladeLength)
		}
		if bladeLength >= height {
			return clikit.Usagef("-blade-length (%v) must be less than -height (%v)", bladeLength, height)
		}
		if blades != 0 && (blades < 2 || blades > 36) {
			return clikit.Usagef("-blades must be 0 or in [2, 36], got %d", blades)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}

		opts := authorsolidify.MeshWindmillOptions{
			Style:       authorsolidify.MeshWindmillStyle(strings.TrimSpace(style)),
			Height:      height,
			BladeLength: bladeLength,
			Blades:      blades,
			Angle:       angle,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			SailColor:   sailColor,
			Seed:        seed,
		}

		rep, err := authorsolidify.WriteMeshWindmillGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwmlResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshwindmill"},
			MeshWindmillReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s windmill, h=%.4gm, r=%.4gm, %d blades @ %.4gdeg, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Height, rep.BladeLength, rep.Blades, rep.Angle,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
