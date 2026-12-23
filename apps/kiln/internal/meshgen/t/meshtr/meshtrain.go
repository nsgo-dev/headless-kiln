package meshtr

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtrainCommand = &clikit.Command{
	Name:    "meshtrain",
	Summary: "Generate procedural rail vehicles (steam, boxcar, metro, bullet, tram) with multi-material PBR carbody, bogies, wheels, and optional glowing lights",
	Define:  mtrnTrainDefine,
}

type mtrnTrainResult struct {
	clikit.Result
	authormeshbook.MeshTrainReport
}

func mtrnTrainDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshTrainOptions()
	var (
		style      string
		length     float64
		lit        bool
		bodyColor  string
		trimColor  string
		wheelColor string
		outPath    string
		asJSON     bool
	)

	fs.StringVar(&style, "style", defaults.Style, "rail vehicle `style`: steam, boxcar, metro, bullet, or tram; kiln gen mesh tramcar is the full version of tram")
	fs.Float64Var(&length, "length", defaults.Length, "car `length` in metres (0 uses style default around 11.0m)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate front headlamp and passenger cabin windows")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "primary carbody sRGB `#RRGGBB` color (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim, brass, or livery stripe sRGB `#RRGGBB` color (empty uses style default)")
	fs.StringVar(&wheelColor, "wheel-color", defaults.WheelColor, "bogie, wheel, and underframe sRGB `#RRGGBB` color (empty uses style default)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh train takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh train needs -o <output.glb>")
		}

		opts := authormeshbook.MeshTrainOptions{
			Style:      style,
			Length:     length,
			Lit:        lit,
			BodyColor:  bodyColor,
			TrimColor:  trimColor,
			WheelColor: wheelColor,
		}

		rep, err := authormeshbook.WriteMeshTrainGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh train:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mtrnTrainResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshtrain"},
			MeshTrainReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, lit=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
