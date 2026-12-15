package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshventCommand = &command{
	name:    "meshvent",
	summary: "Generate procedural HVAC duct, rooftop exhaust fan, AC unit, wall louver, and turbine air shaft GLBs",
	define:  mvntDefine,
}

type mvntResult struct {
	result
	author.MeshVentReport
}

func mvntDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshVentOptions()
	var (
		outPath   string
		style     string
		width     float64
		height    float64
		length    float64
		fanAngle  float64
		grille    bool
		bodyColor string
		trimColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "vent `style`: duct, rooftop, acunit, louver, or turbine")
	fs.Float64Var(&width, "width", defaults.Width, "unit `width` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "unit `height` in meters (0 uses style default)")
	fs.Float64Var(&length, "length", defaults.Length, "unit `length` in meters (0 uses style default)")
	fs.Float64Var(&fanAngle, "fan-angle", defaults.FanAngle, "impeller blade rotation `angle` in degrees")
	fs.BoolVar(&grille, "grille", defaults.Grille, "include front slatted vent grille cover on duct")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "casing material `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim and impeller material `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshvent takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshvent needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "duct", "rooftop", "acunit", "louver", "turbine":
		default:
			return usagef("-style must be duct, rooftop, acunit, louver, or turbine, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(fanAngle) || math.IsInf(fanAngle, 0) {
			return usagef("-fan-angle must be finite, got %v", fanAngle)
		}

		opts := author.MeshVentOptions{
			Style:     style,
			Width:     width,
			Height:    height,
			Length:    length,
			FanAngle:  fanAngle,
			Grille:    grille,
			BodyColor: bodyColor,
			TrimColor: trimColor,
		}

		rep, err := author.WriteMeshVentGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvntResult{
			result:         result{Version: jsonVersion, Command: "meshvent"},
			MeshVentReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, grille=%t, fan=%.1fdeg, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Length, rep.Grille, rep.FanAngle, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
