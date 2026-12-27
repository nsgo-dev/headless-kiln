package meshla

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// LampCommand builds the plain lights kiln gen mesh lamp made before each was merged into the kind that makes the same object: the hexagonal style of kiln gen mesh lantern, the gooseneck and scifi-mast styles of streetlamp, the basket-sconce style of torch and the path-light style of bollard.
var LampCommand = &clikit.Command{
	Name:   "meshlantern",
	Define: mlampDefine,
}

type mlampResult struct {
	clikit.Result
	authormeshlightmap.MeshLampReport
}

func mlampDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshLampOptions()
	var (
		outPath      string
		style        string
		height       float64
		bodyColor    string
		glowColor    string
		glowStrength float64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "lighting prop `style`: streetlamp, torch, lantern, bollard, or scifi")
	fs.Float64Var(&height, "height", defaults.Height, "prop `height` in meters (0 uses style default: 3.5 streetlamp/scifi, 1.0 bollard, 0.6 torch, 0.4 lantern)")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "body material base `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive glow `color` in #RRGGBB hex (default depends on style)")
	fs.Float64Var(&glowStrength, "glow-strength", defaults.GlowStrength, "emissive intensity `factor` (>= 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	kind := strings.TrimPrefix(fs.Name(), "kiln ") // the generator that has these styles
	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("%s takes no positional arguments, got %d", kind, len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("%s needs -o <output.glb>", kind)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "streetlamp", "torch", "lantern", "bollard", "scifi":
		default:
			return clikit.Usagef("-style must be streetlamp, torch, lantern, bollard, or scifi, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(glowStrength) || math.IsInf(glowStrength, 0) || glowStrength < 0 {
			return clikit.Usagef("-glow-strength must be finite and >= 0, got %v", glowStrength)
		}

		opts := authormeshlightmap.MeshLampOptions{
			Style:        style,
			Height:       height,
			BodyColor:    bodyColor,
			GlowColor:    glowColor,
			GlowStrength: glowStrength,
		}
		rep, err := authormeshlightmap.WriteMeshLampGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlampResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshlantern"},
			MeshLampReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, glow=%s@%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.GlowColor, rep.GlowStrength,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
