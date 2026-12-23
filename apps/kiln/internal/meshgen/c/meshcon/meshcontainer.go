package meshcon

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcontainerCommand = &clikit.Command{
	Name:    "meshcontainer",
	Summary: "Generate procedural ISO shipping containers, walkthrough open-door cargo boxes, tanktainers, and sci-fi drop-freight pods",
	Define:  mcntDefine,
}

type mcntResult struct {
	clikit.Result
	authormeshdam.MeshContainerReport
}

func mcntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshContainerOptions()
	var (
		style     string
		length    float64
		width     float64
		height    float64
		doorAngle float64
		ribs      int
		bodyColor string
		trimColor string
		seed      int64
		outPath   string
		asJSON    bool
	)

	fs.StringVar(&style, "style", defaults.Style, "container `style`: iso20, iso40, open, tank, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "container `length` in metres (0 uses style default)")
	fs.Float64Var(&width, "width", defaults.Width, "container `width` in metres (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "container `height` in metres (0 uses style default)")
	fs.Float64Var(&doorAngle, "door-angle", defaults.DoorAngle, "rear double-door opening `angle` in degrees (0..160; default 110 for open, 0 otherwise)")
	fs.IntVar(&ribs, "ribs", defaults.Ribs, "number of side corrugation or structural `ribs` per side (2..64)")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "painted steel body sRGB `#RRGGBB` base color")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "metallic hardware and corner trim sRGB `#RRGGBB` base color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for subtle procedural variation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh container takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh container needs -o <output.glb>")
		}

		doorAngleSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "door-angle" {
				doorAngleSet = true
			}
		})

		opts := authormeshdam.MeshContainerOptions{
			Style:        style,
			Length:       length,
			Width:        width,
			Height:       height,
			DoorAngle:    doorAngle,
			DoorAngleSet: doorAngleSet,
			Ribs:         ribs,
			BodyColor:    bodyColor,
			TrimColor:    trimColor,
			Seed:         seed,
		}

		rep, err := authormeshdam.WriteMeshContainerGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh container:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mcntResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshcontainer"},
			MeshContainerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.3gx%.3gx%.3gm, door=%.0fdeg, ribs=%d, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.Height,
				rep.DoorAngle, rep.Ribs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
