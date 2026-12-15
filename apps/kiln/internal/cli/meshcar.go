package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcarCommand = &command{
	name:    "meshcar",
	summary: "Generate a procedural stylized low-poly vehicle GLB (sedan, sports, suv, police, hovercar)",
	define:  mcarDefine,
}

type mcarResult struct {
	result
	author.MeshCarReport
}

func mcarDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCarOptions()
	var (
		outPath    string
		style      string
		length     float64
		lit        bool
		bodyColor  string
		glassColor string
		wheelColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "vehicle `style`: sedan, sports, suv, police, or hovercar")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle length in `metres` (0 = realistic ~4.4m style default)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate headlights, taillights, and police lightbar or hover thrusters")
	fs.StringVar(&bodyColor, "body-color", "", "optional painted car body sRGB `#RRGGBB` colour override")
	fs.StringVar(&glassColor, "glass-color", "", "optional tinted cabin glass sRGB `#RRGGBB` colour override")
	fs.StringVar(&wheelColor, "wheel-color", "", "optional rubber tire sRGB `#RRGGBB` colour override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshcar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcar needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return usagef("-length must be 0 or a positive finite number, got %v", length)
		}

		opts := author.MeshCarOptions{
			Style:      author.MeshCarStyle(strings.TrimSpace(style)),
			Length:     length,
			Lit:        lit,
			BodyColor:  bodyColor,
			GlassColor: glassColor,
			WheelColor: wheelColor,
		}

		rep, err := author.WriteMeshCarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcarResult{
			result:        result{Version: jsonVersion, Command: "meshcar"},
			MeshCarReport: rep,
		}
		if !asJSON {
			litLabel := "unlit"
			if rep.Lit {
				litLabel = "lit"
			}
			fmt.Fprintf(a.stdout, "%s (%s car, %.2fx%.2fx%.2fm, %s, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Length, litLabel,
				len(rep.Materials), rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
