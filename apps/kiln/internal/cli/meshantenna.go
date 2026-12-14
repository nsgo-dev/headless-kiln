package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshantennaCommand = &command{
	name:    "meshantenna",
	summary: "Generate procedural rooftop Yagi, cellular, military, broadcast, and sci-fi antenna GLBs",
	define:  mantDefine,
}

type mantResult struct {
	result
	author.MeshAntennaReport
}

func mantDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshAntennaOptions()
	var (
		outPath    string
		style      string
		height     float64
		elements   int
		lit        bool
		mastColor  string
		panelColor string
		glowColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "antenna `style`: yagi, cell, military, broadcast, or scifi")
	fs.Float64Var(&height, "height", defaults.Height, "overall antenna mast `height` in meters (0 uses style default: 3.5 yagi/military, 10.0 cell/broadcast, 6.0 scifi; range 0.8..60.0)")
	fs.IntVar(&elements, "elements", defaults.Elements, "number of Yagi cross-rods, sector panels, radials, dipole bays, or emitter rings (3..12)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate top aviation/signal beacon light")
	fs.StringVar(&mastColor, "mast-color", defaults.MastColor, "mast/structure material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&panelColor, "panel-color", defaults.PanelColor, "panel/radome material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "beacon/signal light material `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshantenna takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshantenna needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "yagi", "cell", "military", "broadcast", "scifi":
		default:
			return usagef("-style must be yagi, cell, military, broadcast, or scifi, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < 0.8 || height > 60.0)) {
			return usagef("-height must be 0 or in [0.8, 60.0], got %v", height)
		}
		if elements < 3 || elements > 12 {
			return usagef("-elements must be in [3, 12], got %d", elements)
		}

		opts := author.MeshAntennaOptions{
			Style:      style,
			Height:     height,
			Elements:   elements,
			Lit:        lit,
			MastColor:  mastColor,
			PanelColor: panelColor,
			GlowColor:  glowColor,
		}

		rep, err := author.WriteMeshAntennaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mantResult{
			result:            result{Version: jsonVersion, Command: "meshantenna"},
			MeshAntennaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, height=%.2fm, elements=%d, lit=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Elements, rep.Lit, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
