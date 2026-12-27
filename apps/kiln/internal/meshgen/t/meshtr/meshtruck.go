package meshtr

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtruckCommand = &clikit.Command{
	Name:    "meshtruck",
	Summary: "Generate procedural commercial and utility trucks (pickup, semi, dump, military, fire) as multi-material PBR GLB",
	Define:  mthkDefine,
}

type mthkResult struct {
	clikit.Result
	authormeshbook.MeshTruckReport
}

func mthkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshTruckOptions()
	var (
		outPath    string
		style      string
		length     float64
		bedAngle   float64
		lit        bool
		bodyColor  string
		trimColor  string
		wheelColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "truck `style`: pickup, semi, dump, military, or fire; kiln gen mesh dumptruck is the full version of dump and kiln gen mesh firetruck of fire; kiln gen mesh cargotruck, kiln gen mesh boxtruck and kiln gen mesh flatbedtruck make other bodies")
	fs.Float64Var(&length, "length", defaults.Length, "overall truck `length` in metres (0 uses style default: 5.4m pickup, 7.2m semi/dump/military, 8.5m fire)")
	fs.Float64Var(&bedAngle, "bed-angle", defaults.BedAngle, "dump bed tilt `angle` in degrees in [0, 45] (used by dump style)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate headlights, taillights, and fire-truck emergency lightbar")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "painted cab/body material sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "chrome/steel trim material sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&wheelColor, "wheel-color", defaults.WheelColor, "rubber tire material sRGB `#RRGGBB` base color (empty uses default dark rubber)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh truck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh truck needs -o <output.glb>")
		}

		opts := authormeshbook.MeshTruckOptions{
			Style:      style,
			Length:     length,
			BedAngle:   bedAngle,
			Lit:        lit,
			BodyColor:  bodyColor,
			TrimColor:  trimColor,
			WheelColor: wheelColor,
		}

		rep, err := authormeshbook.WriteMeshTruckGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh truck: ") &&
				!strings.Contains(err.Error(), "export glb") &&
				!strings.Contains(err.Error(), "mkdir") &&
				!strings.Contains(err.Error(), "write ") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mthkResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshtruck"},
			MeshTruckReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %.2fm, %d verts, %d tris, bed-angle=%.1f, lit=%t)\n",
				rep.Output, rep.Style, rep.Length, rep.Vertices, rep.Triangles,
				rep.BedAngle, rep.Lit)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
