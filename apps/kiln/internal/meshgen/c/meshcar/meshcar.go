package meshcar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcarCommand = &clikit.Command{
	Name:    "meshcar",
	Summary: "Generate a procedural stylized low-poly vehicle GLB (sedan, sports, suv, police, hovercar)",
	Define:  mcarDefine,
}

type mcarResult struct {
	clikit.Result
	authorcrowd.MeshCarReport
}

func mcarDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshCarOptions()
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
	fs.StringVar(&style, "style", string(defaults.Style), "vehicle `style`: sedan, sports, suv, police, or hovercar; kiln gen mesh policecar is the full version of police and kiln gen mesh hovercar of hovercar")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle length in `metres` (0 = realistic ~4.4m style default)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate headlights, taillights, and police lightbar or hover thrusters")
	fs.StringVar(&bodyColor, "body-color", "", "optional painted car body sRGB `#RRGGBB` colour override")
	fs.StringVar(&glassColor, "glass-color", "", "optional tinted cabin glass sRGB `#RRGGBB` colour override")
	fs.StringVar(&wheelColor, "wheel-color", "", "optional rubber tire sRGB `#RRGGBB` colour override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh car takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh car needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be 0 or a positive finite number, got %v", length)
		}

		opts := authorcrowd.MeshCarOptions{
			Style:      authorcrowd.MeshCarStyle(strings.TrimSpace(style)),
			Length:     length,
			Lit:        lit,
			BodyColor:  bodyColor,
			GlassColor: glassColor,
			WheelColor: wheelColor,
		}

		rep, err := authorcrowd.WriteMeshCarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcarResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshcar"},
			MeshCarReport: rep,
		}
		if !asJSON {
			litLabel := "unlit"
			if rep.Lit {
				litLabel = "lit"
			}
			fmt.Fprintf(a.Stdout, "%s (%s car, %.2fx%.2fx%.2fm, %s, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Length, litLabel,
				len(rep.Materials), rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
