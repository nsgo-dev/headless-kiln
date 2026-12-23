package meshro

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshroofCommand = &clikit.Command{
	Name:    "meshroof",
	Summary: "Generate modular architectural roof GLBs (gable, hip, shed, pagoda, dome)",
	Define:  mrofDefine,
}

type mrofResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshRoofReport
}

func mrofDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshRoofOptions()
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		overhang  float64
		thickness float64
		trim      bool
		uvScale   float64
		color     string
		trimColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "roof `style`: gable, hip, shed, pagoda, or dome")
	fs.Float64Var(&width, "width", defaults.Width, "building footprint `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building footprint `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "roof peak `height` above Y=0 in meters (> 0)")
	fs.Float64Var(&overhang, "overhang", defaults.Overhang, "horizontal eaves `overhang` beyond footprint in meters (>= 0)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "roof slab `thickness` in meters (> 0)")
	fs.BoolVar(&trim, "trim", defaults.Trim, "add ridge beam, fascia, or drum trim in a separate trim material")
	fs.Float64Var(&uvScale, "uv-scale", defaults.UVScale, "world-space shingle/tile UV `scale` (> 0)")
	fs.StringVar(&color, "base-color", defaults.Color, "roof material base `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim material base `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh roof takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh roof needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "gable", "hip", "shed", "pagoda", "dome":
		default:
			return clikit.Usagef("-style must be gable, hip, shed, pagoda, or dome, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(overhang) || math.IsInf(overhang, 0) || overhang < 0 {
			return clikit.Usagef("-overhang must be finite and >= 0, got %v", overhang)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if math.IsNaN(uvScale) || math.IsInf(uvScale, 0) || uvScale <= 0 {
			return clikit.Usagef("-uv-scale must be finite and > 0, got %v", uvScale)
		}

		opts := authormeshshrinkwrap.MeshRoofOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Overhang:  overhang,
			Thickness: thickness,
			Trim:      trim,
			UVScale:   uvScale,
			Color:     color,
			TrimColor: trimColor,
		}

		rep, err := authormeshshrinkwrap.WriteMeshRoofGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrofResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshroof"},
			MeshRoofReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, overhang=%.2fm, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Overhang, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
