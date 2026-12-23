package meshsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshshieldCommand = &clikit.Command{
	Name:    "meshshield",
	Summary: "Generate centered procedural RPG shield GLBs (heater, round, kite, tower, scifi)",
	Define:  mshlDefine,
}

type mshlResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshShieldReport
}

func mshlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshShieldOptions()
	var (
		outPath   string
		style     string
		width     float64
		height    float64
		curvature float64
		thickness float64
		faceColor string
		rimColor  string
		gripColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "shield `style`: heater, round, kite, tower, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "shield `width` in meters (0 uses style default; heater/kite 0.6, round 0.7, tower 0.65, scifi 0.75)")
	fs.Float64Var(&height, "height", defaults.Height, "shield `height` in meters (0 uses style default; heater/kite 0.8, round 0.7, tower 1.2, scifi 0.9)")
	fs.Float64Var(&curvature, "curvature", defaults.Curvature, "horizontal cylindrical bow `depth` along +Z in [0, 0.5]")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "shield body `thickness` in meters (> 0)")
	fs.StringVar(&faceColor, "face-color", defaults.FaceColor, "shield face base `color` as sRGB #RRGGBB")
	fs.StringVar(&rimColor, "rim-color", defaults.RimColor, "shield metallic rim `color` as sRGB #RRGGBB")
	fs.StringVar(&gripColor, "grip-color", defaults.GripColor, "rear grip handle `color` as sRGB #RRGGBB")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shield takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shield needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "heater", "round", "kite", "tower", "scifi":
		default:
			return clikit.Usagef("-style must be heater, round, kite, tower, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(curvature) || math.IsInf(curvature, 0) || curvature < 0 || curvature > 0.5 {
			return clikit.Usagef("-curvature must be in [0, 0.5], got %v", curvature)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}

		opts := authormeshshrinkwrap.MeshShieldOptions{
			Style:     style,
			Width:     width,
			Height:    height,
			Curvature: curvature,
			Thickness: thickness,
			FaceColor: faceColor,
			RimColor:  rimColor,
			GripColor: gripColor,
		}

		rep, err := authormeshshrinkwrap.WriteMeshShieldGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mshlResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshshield"},
			MeshShieldReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fm, curvature=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Curvature, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
