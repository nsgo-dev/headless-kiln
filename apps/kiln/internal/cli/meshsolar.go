package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshsolarCommand = &command{
	name:    "meshsolar",
	summary: "Generate procedural base-building solar panel array, sun-tracking pedestal, rooftop rack, portable camp charger, and spacecraft solar wing GLBs",
	define:  mslrDefine,
}

type mslrResult struct {
	result
	author.MeshSolarReport
}

func mslrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSolarOptions()
	var (
		outPath    string
		style      string
		panels     int
		tilt       float64
		yaw        float64
		cellColor  string
		frameColor string
		baseColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "solar generator `style`: array, tracker, rooftop, portable, or wing")
	fs.IntVar(&panels, "panels", defaults.Panels, "number of side-by-side panel `modules` (1..6)")
	fs.Float64Var(&tilt, "tilt", defaults.Tilt, "panel pitch tilt `angle` in degrees (0..75)")
	fs.Float64Var(&yaw, "yaw", defaults.Yaw, "azimuth `rotation` in degrees for tracker style (-180..180)")
	fs.StringVar(&cellColor, "cell-color", "", "photovoltaic silicon cell `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&frameColor, "frame-color", "", "aluminum/frame rail `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&baseColor, "base-color", "", "concrete/steel/hull base `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshsolar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshsolar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "array", "tracker", "rooftop", "portable", "wing":
		default:
			return usagef("-style must be array, tracker, rooftop, portable, or wing, got %q", style)
		}

		if panels < 1 || panels > 6 {
			return usagef("-panels must be in [1, 6], got %d", panels)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < 0 || tilt > 75 {
			return usagef("-tilt must be finite and in [0, 75], got %v", tilt)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < -180 || yaw > 180 {
			return usagef("-yaw must be finite and in [-180, 180], got %v", yaw)
		}

		opts := author.MeshSolarOptions{
			Style:      style,
			Panels:     panels,
			Tilt:       tilt,
			Yaw:        yaw,
			CellColor:  cellColor,
			FrameColor: frameColor,
			BaseColor:  baseColor,
		}

		rep, err := author.WriteMeshSolarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslrResult{
			result:          result{Version: jsonVersion, Command: "meshsolar"},
			MeshSolarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, panels=%d, tilt=%.1f, yaw=%.1f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Panels, rep.Tilt, rep.Yaw, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
