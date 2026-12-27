package meshv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshventCommand = &clikit.Command{
	Name:    "meshvent",
	Summary: "Generate procedural HVAC duct, rooftop exhaust fan, AC unit, wall louver, and turbine air shaft GLBs",
	Define:  mvntDefine,
}

type mvntResult struct {
	clikit.Result
	authormeshweld.MeshVentReport
}

func mvntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshVentOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "vent `style`: duct, rooftop, acunit, louver, or turbine; kiln gen mesh ventduct is the full version of duct and kiln gen mesh airconditioner of acunit")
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
			return clikit.Usagef("gen mesh vent takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh vent needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "duct", "rooftop", "acunit", "louver", "turbine":
		default:
			return clikit.Usagef("-style must be duct, rooftop, acunit, louver, or turbine, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(fanAngle) || math.IsInf(fanAngle, 0) {
			return clikit.Usagef("-fan-angle must be finite, got %v", fanAngle)
		}

		opts := authormeshweld.MeshVentOptions{
			Style:     style,
			Width:     width,
			Height:    height,
			Length:    length,
			FanAngle:  fanAngle,
			Grille:    grille,
			BodyColor: bodyColor,
			TrimColor: trimColor,
		}

		rep, err := authormeshweld.WriteMeshVentGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvntResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshvent"},
			MeshVentReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, grille=%t, fan=%.1fdeg, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Length, rep.Grille, rep.FanAngle, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
