package meshte

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtelescopeCommand = &clikit.Command{
	Name:    "meshtelescope",
	Summary: "Generate grounded procedural telescope, spyglass, viewfinder, and sensor scope GLBs",
	Define:  mtlsDefine,
}

type mtlsResult struct {
	clikit.Result
	authormeshtelevision.MeshTelescopeReport
}

func mtlsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshTelescopeOptions()
	var (
		outPath    string
		style      string
		height     float64
		elevation  float64
		extend     float64
		tubeColor  string
		standColor string
		lensColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "telescope `style`: brass, spyglass, observatory, viewfinder, or scifi; kiln gen mesh spyglass is the full version of spyglass and kiln gen mesh observatory builds a dome around the telescope")
	fs.Float64Var(&height, "height", defaults.Height, "overall instrument `height` in meters (0 uses style default: 1.5 tripod/pedestal, 0.45 spyglass length)")
	fs.Float64Var(&elevation, "elev", defaults.Elevation, "tube pitch aim `angle` in degrees (-20..75)")
	fs.Float64Var(&extend, "extend", defaults.Extend, "telescoping drawtube extension `factor` (0..1)")
	fs.StringVar(&tubeColor, "tube-color", defaults.TubeColor, "optical tube base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&standColor, "stand-color", defaults.StandColor, "tripod/stand/grip base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&lensColor, "lens-color", defaults.LensColor, "optical glass lens `color` in #RRGGBB hex (default depends on style)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh telescope takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh telescope needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "brass", "spyglass", "observatory", "viewfinder", "scifi":
		default:
			return clikit.Usagef("-style must be brass, spyglass, observatory, viewfinder, or scifi, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < -20 || elevation > 75 {
			return clikit.Usagef("-elev must be in [-20, 75], got %v", elevation)
		}
		if math.IsNaN(extend) || math.IsInf(extend, 0) || extend < 0 || extend > 1 {
			return clikit.Usagef("-extend must be in [0, 1], got %v", extend)
		}

		opts := authormeshtelevision.MeshTelescopeOptions{
			Style:      style,
			Height:     height,
			Elevation:  elevation,
			Extend:     extend,
			TubeColor:  tubeColor,
			StandColor: standColor,
			LensColor:  lensColor,
		}
		rep, err := authormeshtelevision.WriteMeshTelescopeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtlsResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshtelescope"},
			MeshTelescopeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, elev=%.1fdeg, extend=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Elevation, rep.Extend,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
