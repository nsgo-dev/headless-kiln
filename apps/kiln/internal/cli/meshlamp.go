package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshlampCommand = &command{
	name:    "meshlamp",
	summary: "Generate grounded game lighting prop GLBs with emissive glow materials",
	define:  mlampDefine,
}

type mlampResult struct {
	result
	author.MeshLampReport
}

func mlampDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshLampOptions()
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

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshlamp takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshlamp needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "streetlamp", "torch", "lantern", "bollard", "scifi":
		default:
			return usagef("-style must be streetlamp, torch, lantern, bollard, or scifi, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(glowStrength) || math.IsInf(glowStrength, 0) || glowStrength < 0 {
			return usagef("-glow-strength must be finite and >= 0, got %v", glowStrength)
		}

		opts := author.MeshLampOptions{
			Style:        style,
			Height:       height,
			BodyColor:    bodyColor,
			GlowColor:    glowColor,
			GlowStrength: glowStrength,
		}
		rep, err := author.WriteMeshLampGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlampResult{
			result:         result{Version: jsonVersion, Command: "meshlamp"},
			MeshLampReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, height=%.2fm, glow=%s@%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.GlowColor, rep.GlowStrength,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
