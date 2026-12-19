package meshso

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsolidifyCommand = &clikit.Command{
	Name:    "meshsolidify",
	Args:    "<input.glb>",
	Summary: "Add wall thickness, reversed inner shell, and stitched perimeter rims to GLB meshes (Blender Solidify)",
	Define:  msldDefine,
}

type msldResult struct {
	clikit.Result
	authorcore.MeshSolidifyReport
}

func msldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshSolidifyOptions()
	var (
		thickness     float64
		offset        float64
		fillRim       bool
		evenThickness bool
		flipNormals   bool
		outPath       string
		asJSON        bool
	)

	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "shell wall thickness in `metres` (> 0)")
	fs.Float64Var(&offset, "offset", defaults.Offset, "shell placement `offset` in [-1, 1] (-1 inward, 0 centered, +1 outward)")
	fs.BoolVar(&fillRim, "fill-rim", defaults.FillRim, "stitch open boundary edges between outer and inner shells with rim quads")
	fs.BoolVar(&evenThickness, "even", defaults.EvenThickness, "enable even-thickness miter compensation so sharp corners keep uniform wall thickness")
	fs.BoolVar(&flipNormals, "flip-normals", defaults.FlipNormals, "invert the resulting shell winding and vertex normals")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshsolidify takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshsolidify needs -o <output.glb>")
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < -1.0 || offset > 1.0 {
			return clikit.Usagef("-offset must be finite and in [-1, 1], got %v", offset)
		}

		opts := authorcore.MeshSolidifyOptions{
			Thickness:     thickness,
			Offset:        offset,
			FillRim:       fillRim,
			EvenThickness: evenThickness,
			FlipNormals:   flipNormals,
		}

		rep, err := authorcore.SolidifyMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := msldResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshsolidify"},
			MeshSolidifyReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d->%d verts, %d->%d tris, %d boundary edges stitched, %d rim tris, thickness=%.4g, offset=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter, rep.BoundaryEdgesStitched, rep.RimTrianglesAdded,
				rep.Thickness, rep.Offset)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
