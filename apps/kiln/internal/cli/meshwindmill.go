package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshwindmillCommand = &command{
	name:    "meshwindmill",
	summary: "Generate a procedural multi-material windmill or wind turbine GLB (dutch, stone, farm, mediterranean, turbine)",
	define:  mwmlDefine,
}

type mwmlResult struct {
	result
	author.MeshWindmillReport
}

func mwmlDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshWindmillOptions()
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
	fs.StringVar(&style, "style", string(defaults.Style), "windmill `style`: dutch, stone, farm, mediterranean, or turbine")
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
			return usagef("meshwindmill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshwindmill needs -o <output.glb>")
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(bladeLength) || math.IsInf(bladeLength, 0) || bladeLength <= 0 {
			return usagef("-blade-length must be finite and > 0, got %v", bladeLength)
		}
		if bladeLength >= height {
			return usagef("-blade-length (%v) must be less than -height (%v)", bladeLength, height)
		}
		if blades != 0 && (blades < 2 || blades > 36) {
			return usagef("-blades must be 0 or in [2, 36], got %d", blades)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return usagef("-angle must be finite, got %v", angle)
		}

		opts := author.MeshWindmillOptions{
			Style:       author.MeshWindmillStyle(strings.TrimSpace(style)),
			Height:      height,
			BladeLength: bladeLength,
			Blades:      blades,
			Angle:       angle,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			SailColor:   sailColor,
			Seed:        seed,
		}

		rep, err := author.WriteMeshWindmillGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwmlResult{
			result:             result{Version: jsonVersion, Command: "meshwindmill"},
			MeshWindmillReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s windmill, h=%.4gm, r=%.4gm, %d blades @ %.4gdeg, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Height, rep.BladeLength, rep.Blades, rep.Angle,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
