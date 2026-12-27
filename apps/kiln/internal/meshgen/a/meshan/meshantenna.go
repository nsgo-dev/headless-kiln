package meshan

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshantennaCommand = &clikit.Command{
	Name:    "meshantenna",
	Summary: "Generate procedural rooftop Yagi, cellular, military, broadcast, and sci-fi antenna GLBs",
	Define:  mantDefine,
}

type mantResult struct {
	clikit.Result
	authormeshbathtub.MeshAntennaReport
}

func mantDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshAntennaOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "antenna `style`: yagi, cell, military, broadcast, or scifi; kiln gen mesh radiotower is the full version of cell and broadcast")
	fs.Float64Var(&height, "height", defaults.Height, "overall antenna mast `height` in meters (0 uses style default: 3.5 yagi/military, 10.0 cell/broadcast, 6.0 scifi; range 0.8..60.0)")
	fs.IntVar(&elements, "elements", defaults.Elements, "number of Yagi cross-rods, sector panels, radials, dipole bays, or emitter rings (3..12)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate top aviation/signal beacon light")
	fs.StringVar(&mastColor, "mast-color", defaults.MastColor, "mast/structure material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&panelColor, "panel-color", defaults.PanelColor, "panel/radome material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "beacon/signal light material `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh antenna takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh antenna needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "yagi", "cell", "military", "broadcast", "scifi":
		default:
			return clikit.Usagef("-style must be yagi, cell, military, broadcast, or scifi, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < 0.8 || height > 60.0)) {
			return clikit.Usagef("-height must be 0 or in [0.8, 60.0], got %v", height)
		}
		if elements < 3 || elements > 12 {
			return clikit.Usagef("-elements must be in [3, 12], got %d", elements)
		}

		opts := authormeshbathtub.MeshAntennaOptions{
			Style:      style,
			Height:     height,
			Elements:   elements,
			Lit:        lit,
			MastColor:  mastColor,
			PanelColor: panelColor,
			GlowColor:  glowColor,
		}

		rep, err := authormeshbathtub.WriteMeshAntennaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mantResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshantenna"},
			MeshAntennaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, elements=%d, lit=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Elements, rep.Lit, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
