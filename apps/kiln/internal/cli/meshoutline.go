package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshoutlineCommand = &command{
	name:    "meshoutline",
	args:    "<input.glb>",
	summary: "Generate a crack-free inverted-hull anime/cel-shaded outline shell along welded smooth normals for GLB meshes",
	define:  moutDefine,
}

type moutResult struct {
	result
	author.MeshOutlineReport
}

func moutDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshOutlineOptions()
	var (
		thickness float64
		relative  bool
		color     string
		material  string
		shellOnly bool
		outPath   string
		asJSON    bool
	)

	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "outline extrusion `distance` in metres (> 0, or fraction of bbox diagonal with -relative)")
	fs.BoolVar(&relative, "relative", defaults.Relative, "scale -thickness proportionally by the input bounding-box diagonal")
	fs.StringVar(&color, "color", defaults.Color, "outline material sRGB `#RRGGBB` base color")
	fs.StringVar(&material, "material", defaults.MaterialName, "outline material `name`")
	fs.BoolVar(&shellOnly, "shell-only", defaults.ShellOnly, "output only the inverted-hull outline shell without original submeshes")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshoutline takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshoutline needs -o <output.glb>")
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return usagef("-thickness must be finite and > 0, got %v", thickness)
		}

		opts := author.MeshOutlineOptions{
			Thickness:    thickness,
			Relative:     relative,
			Color:        color,
			MaterialName: material,
			ShellOnly:    shellOnly,
		}

		rep, err := author.OutlineMeshGLB(args[0], outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "color") {
				return usagef("%v", err)
			}
			return err
		}

		doc := moutResult{
			result:            result{Version: jsonVersion, Command: "meshoutline"},
			MeshOutlineReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d->%d tris, outline=%d, thickness=%.4g, color=%s, material=%s, shellOnly=%t)\n",
				rep.Output, rep.InputTriangles, rep.OutputTriangles, rep.OutlineTriangles,
				rep.EffectiveThickness, rep.Color, rep.MaterialName, rep.ShellOnly)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
