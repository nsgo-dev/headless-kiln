package meshga

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgazeboCommand = &clikit.Command{
	Name:    "meshgazebo",
	Summary: "Generate procedural Victorian park gazebo, East-Asian tea pavilion, classical stone rotunda, wooden garden pergola, and park bandstand GLBs",
	Define:  mgzbDefine,
}

type mgzbResult struct {
	clikit.Result
	authormeshglobe.MeshGazeboReport
}

func mgzbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshGazeboOptions()
	var (
		outPath    string
		style      string
		radius     float64
		height     float64
		sides      int
		railings   bool
		bodyColor  string
		roofColor  string
		floorColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "gazebo `style`: victorian, pavilion, rotunda, pergola, or bandstand; kiln gen mesh bandstand is the full version of bandstand and kiln gen mesh pergola of pergola")
	fs.Float64Var(&radius, "radius", defaults.Radius, "outer pavilion `radius` in meters (0.8..12.0)")
	fs.Float64Var(&height, "height", defaults.Height, "total structure `height` to roof peak in meters (1.8..15.0)")
	fs.IntVar(&sides, "sides", defaults.Sides, "polygonal column `sides` (4..12; 0 uses style default: 8 for victorian/rotunda/bandstand, 6 for pavilion, 4 for pergola)")
	fs.BoolVar(&railings, "railings", defaults.Railings, "include perimeter balustrade railings with an open front entry")
	fs.StringVar(&bodyColor, "body-color", "", "structure base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof/canopy base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&floorColor, "floor-color", "", "floor deck base `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gazebo takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gazebo needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "victorian", "pavilion", "rotunda", "pergola", "bandstand":
		default:
			return clikit.Usagef("-style must be victorian, pavilion, rotunda, pergola, or bandstand, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0.8 || radius > 12.0 {
			return clikit.Usagef("-radius must be finite and in [0.8, 12.0], got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.8 || height > 15.0 {
			return clikit.Usagef("-height must be finite and in [1.8, 15.0], got %v", height)
		}
		if sides != 0 && (sides < 4 || sides > 12) {
			return clikit.Usagef("-sides must be 0 (style default) or in [4, 12], got %d", sides)
		}

		opts := authormeshglobe.MeshGazeboOptions{
			Style:      style,
			Radius:     radius,
			Height:     height,
			Sides:      sides,
			Railings:   railings,
			BodyColor:  bodyColor,
			RoofColor:  roofColor,
			FloorColor: floorColor,
		}

		rep, err := authormeshglobe.WriteMeshGazeboGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgzbResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshgazebo"},
			MeshGazeboReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, sides=%d, railings=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Sides, rep.Railings, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
