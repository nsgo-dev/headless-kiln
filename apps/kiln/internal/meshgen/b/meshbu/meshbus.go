package meshbu

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbusCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbus",
	Summary: "Generate procedural buses (city, doubledecker, school, coach, shuttle, and transit, double-decker and intercity buses with modeled doors) with multi-material PBR and lit headlights/marquee",
	Define:  mbusDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"transit", "transit"}, {"transit-doubledecker", "doubledecker"}, {"intercity-coach", "coach"}},
	Command: mctbsCommand,
})

type mbusResult struct {
	clikit.Result
	authormeshbook.MeshBusReport
}

func mbusDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshBusOptions()
	var (
		outPath    string
		style      string
		length     float64
		lit        bool
		bodyColor  string
		glassColor string
		trimColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bus `style`: city, doubledecker, school, coach, or shuttle; kiln gen mesh schoolbus is the full version of school")
	fs.Float64Var(&length, "length", defaults.Length, "vehicle `length` in metres (0 = style default: 11.0 city/coach, 10.0 doubledecker/school, 5.5 shuttle)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate headlights, taillights, and destination marquee")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "painted body material sRGB `#RRGGBB` base color (empty = style default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted glass material sRGB `#RRGGBB` base color (empty = style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim/bumper/rub-rail material sRGB `#RRGGBB` base color (empty = style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bus takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bus needs -o <output.glb>")
		}

		lengthSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "length" {
				lengthSet = true
			}
		})
		if lengthSet && length <= 0 {
			return clikit.Usagef("gen mesh bus: -length must be > 0, got %v", length)
		}

		opts := authormeshbook.MeshBusOptions{
			Style:      style,
			Length:     length,
			Lit:        lit,
			BodyColor:  bodyColor,
			GlassColor: glassColor,
			TrimColor:  trimColor,
		}

		rep, err := authormeshbook.WriteMeshBusGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh bus: ") &&
				!strings.Contains(err.Error(), "export glb") &&
				!strings.Contains(err.Error(), "mkdir") &&
				!strings.Contains(err.Error(), "write ") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mbusResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshbus"},
			MeshBusReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, len=%.2gm, lit=%t, %d verts, %d tris, %d mats)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
