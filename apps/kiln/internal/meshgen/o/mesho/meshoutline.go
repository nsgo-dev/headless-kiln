package mesho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshoutlineCommand = &clikit.Command{
	Name:    "meshoutline",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Generate a crack-free inverted-hull anime/cel-shaded outline shell along welded smooth normals for GLB meshes",
	Define:  moutDefine,
}

type moutResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshbook.MeshOutlineReport
}

func moutDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshOutlineOptions()
	var (
		thickness float64
		relative  bool
		color     string
		material  string
		shellOnly bool
		weldTol   float64
		outPath   string
		asJSON    bool
	)

	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "outline extrusion `distance` in metres (> 0, or fraction of bbox diagonal with -relative)")
	fs.BoolVar(&relative, "relative", defaults.Relative, "scale -thickness proportionally by the input bounding-box diagonal")
	fs.StringVar(&color, "color", defaults.Color, "outline material sRGB `#RRGGBB` base color")
	fs.StringVar(&material, "material", defaults.MaterialName, "outline material `name`")
	fs.BoolVar(&shellOnly, "shell-only", defaults.ShellOnly, "output only the inverted-hull outline shell without original submeshes")
	fs.Float64Var(&weldTol, "weld-tol", authormeshbook.DefaultMeshOutlineWeldTol, "spatial weld tolerance in `metres` joining coincident vertices before smooth normals are averaged, so corners stay closed (> 0)")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshoutline takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshoutline needs -o <output.glb>")
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return clikit.Usagef("-weld-tol must be finite and > 0, got %v", weldTol)
		}

		opts := authormeshbook.MeshOutlineOptions{
			Thickness:    thickness,
			Relative:     relative,
			Color:        color,
			MaterialName: material,
			ShellOnly:    shellOnly,
			WeldTol:      weldTol,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshbook.OutlineMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			if strings.Contains(err.Error(), "color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}
		rep.Output = model.Path

		doc := moutResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshoutline", Diagnostics: rep.Warnings},
			MeshOutlineReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d->%d tris, outline=%d, thickness=%.4g, color=%s, material=%s, shellOnly=%t)\n",
				rep.Output, rep.InputTriangles, rep.OutputTriangles, rep.OutlineTriangles,
				rep.EffectiveThickness, rep.Color, rep.MaterialName, rep.ShellOnly)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
