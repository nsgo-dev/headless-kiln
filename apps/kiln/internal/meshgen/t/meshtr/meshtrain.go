package meshtr

import (
	"cmp"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// MeshtrainTypes are the types of kiln gen mesh train that MeshtrainCommand builds. The first two are the engine's boxcar and tram, whose names the types of cmdt.TrainCommand have.
var MeshtrainTypes = []string{"steel-boxcar", "streetcar", "steam", "metro", "bullet"}

// mtrnStyles are the engine's names of the types that have another.
var mtrnStyles = map[string]string{"steel-boxcar": "boxcar", "streetcar": "tram"}

// MeshtrainCommand is the builder of MeshtrainTypes: cars in one piece, sized by -length and in colors of one's own.
var MeshtrainCommand = &clikit.Command{
	Name:    "meshtrain",
	Summary: "Generate rail cars in one piece (steel boxcar, streetcar, steam, metro and bullet trains) with a length, colors and lit windows",
	Define:  mtrnTrainDefine,
}

type mtrnTrainResult struct {
	clikit.Result
	Type string `json:"type"`
	File string `json:"file"`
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

	fs.StringVar(&style, "type", MeshtrainTypes[0], "rail vehicle `type`: "+strings.Join(MeshtrainTypes, ", ")+"; kiln gen mesh subwaytrain is the full version of metro")
	fs.Float64Var(&length, "length", defaults.Length, "car `length` in metres (0 uses the type's default, around 11.0m)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate front headlamp and passenger cabin windows")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "primary carbody sRGB `#RRGGBB` color (empty uses the type's default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim, brass, or livery stripe sRGB `#RRGGBB` color (empty uses the type's default)")
	fs.StringVar(&wheelColor, "wheel-color", defaults.WheelColor, "bogie, wheel, and underframe sRGB `#RRGGBB` color (empty uses the type's default)")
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

		style = strings.ToLower(strings.TrimSpace(style))
		if !slices.Contains(MeshtrainTypes, style) {
			return clikit.Usagef("-type must be one of %s, got %q", strings.Join(MeshtrainTypes, ", "), style)
		}

		opts := authormeshbook.MeshTrainOptions{
			Style:      cmp.Or(mtrnStyles[style], style),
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

		rep.Style = style
		doc := mtrnTrainResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshtrain"},
			Type:            style,
			File:            rep.Output,
			MeshTrainReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (type=%s, length=%.2fm, lit=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
