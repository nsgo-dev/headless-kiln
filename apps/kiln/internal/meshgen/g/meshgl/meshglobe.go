package meshgl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshglobeCommand = &clikit.Command{
	Name:    "meshglobe",
	Summary: "Generate grounded antique desk/floor globes, armillary spheres, orreries, and holo-planet GLBs",
	Define:  mglbDefine,
}

type mglbResult struct {
	clikit.Result
	authormeshglobe.MeshGlobeReport
}

func mglbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshGlobeOptions()
	var (
		outPath    string
		style      string
		radius     float64
		tilt       float64
		glow       bool
		globeColor string
		metalColor string
		standColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "globe prop `style`: desk, floor, armillary, orrery, or holo; kiln gen mesh orrery is the full version of armillary and orrery")
	fs.Float64Var(&radius, "radius", defaults.Radius, "globe sphere `radius` in meters (0 uses style default: 0.16 desk/armillary, 0.28 floor/orrery/holo)")
	fs.Float64Var(&tilt, "tilt", defaults.Tilt, "axial `tilt` in degrees (0..45)")
	fs.BoolVar(&glow, "lit", defaults.Glow, "illuminate emissive planet/sun material (defaults true for holo and orrery)")
	fs.StringVar(&globeColor, "globe-color", "", "globe sphere base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&metalColor, "metal-color", "", "metal ring/hardware base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&standColor, "stand-color", "", "stand/pedestal base `color` in #RRGGBB hex (default depends on style)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh globe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh globe needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "desk", "floor", "armillary", "orrery", "holo":
		default:
			return clikit.Usagef("-style must be desk, floor, armillary, orrery, or holo, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clikit.Usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < 0 || tilt > 45 {
			return clikit.Usagef("-tilt must be between 0 and 45 degrees, got %v", tilt)
		}

		glowSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lit" {
				glowSet = true
			}
		})

		opts := authormeshglobe.MeshGlobeOptions{
			Style:      style,
			Radius:     radius,
			Tilt:       tilt,
			Glow:       glow,
			GlowSet:    glowSet,
			GlobeColor: globeColor,
			MetalColor: metalColor,
			StandColor: standColor,
		}
		rep, err := authormeshglobe.WriteMeshGlobeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mglbResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshglobe"},
			MeshGlobeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.2fm, tilt=%.1fdeg, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Tilt, rep.Glow,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
