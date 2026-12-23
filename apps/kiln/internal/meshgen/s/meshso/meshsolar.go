package meshso

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsolarCommand = &clikit.Command{
	Name:    "meshsolar",
	Summary: "Generate procedural base-building solar panel array, sun-tracking pedestal, rooftop rack, portable camp charger, and spacecraft solar wing GLBs",
	Define:  mslrDefine,
}

type mslrResult struct {
	clikit.Result
	authormeshsplit.MeshSolarReport
}

func mslrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSolarOptions()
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
			return clikit.Usagef("gen mesh solar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh solar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "array", "tracker", "rooftop", "portable", "wing":
		default:
			return clikit.Usagef("-style must be array, tracker, rooftop, portable, or wing, got %q", style)
		}

		if panels < 1 || panels > 6 {
			return clikit.Usagef("-panels must be in [1, 6], got %d", panels)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < 0 || tilt > 75 {
			return clikit.Usagef("-tilt must be finite and in [0, 75], got %v", tilt)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < -180 || yaw > 180 {
			return clikit.Usagef("-yaw must be finite and in [-180, 180], got %v", yaw)
		}

		opts := authormeshsplit.MeshSolarOptions{
			Style:      style,
			Panels:     panels,
			Tilt:       tilt,
			Yaw:        yaw,
			CellColor:  cellColor,
			FrameColor: frameColor,
			BaseColor:  baseColor,
		}

		rep, err := authormeshsplit.WriteMeshSolarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshsolar"},
			MeshSolarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, panels=%d, tilt=%.1f, yaw=%.1f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Panels, rep.Tilt, rep.Yaw, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
