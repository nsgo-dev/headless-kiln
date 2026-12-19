package clirestored

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var insetCommand = &cliassemble2.Command{
	Name:    "inset",
	Args:    "<input.glb>",
	Summary: "Inset individual triangle faces toward their centroids with optional normal depth extrusion or open wireframe rims",
	Define:  minsDefineInset,
}

type MinsInsetResult struct {
	clicore.JSONResult
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	authormorph.InsetReport
}

func minsDefineInset(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		thickness      float64
		depth          float64
		openInner      bool
		materialIdx    int
		recalcTangents bool
		out            string
		asJSON         bool
	)

	fs.Float64Var(&thickness, "thickness", authormorph.DefaultInsetThickness,
		fmt.Sprintf("inset factor `f` in [%.2f, %.2f] interpolating each triangle vertex toward its centroid", authormorph.MinInsetThickness, authormorph.MaxInsetThickness))
	fs.Float64Var(&depth, "depth", authormorph.DefaultInsetDepth,
		"offset of inner face along its geometric normal in `metres` (positive = raised panel, negative = recessed cavity)")
	fs.BoolVar(&openInner, "open-inner", false,
		"omit the inner triangle to leave a hollow polygonal rim/lattice frame")
	fs.IntVar(&materialIdx, "material", authormorph.DefaultInsetMaterialIndex,
		"optional material `index` (>= 0) to inset; -1 insets all primitives")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true,
		"recompute glTF tangents after inset")
	fs.StringVar(&out, "o", "",
		"output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("inset takes one input .glb file, got %d arguments", len(args))
		}
		if out == "" {
			return clicore.Usagef("inset needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) ||
			thickness < authormorph.MinInsetThickness || thickness > authormorph.MaxInsetThickness {
			return clicore.Usagef("-thickness must be in [%.2f, %.2f], got %v", authormorph.MinInsetThickness, authormorph.MaxInsetThickness, thickness)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) {
			return clicore.Usagef("-depth must be finite, got %v", depth)
		}
		if materialIdx < -1 {
			return clicore.Usagef("-material must be >= -1, got %d", materialIdx)
		}

		inPath := args[0]
		rep, err := authormorph.InsetGLB(inPath, out, authormorph.InsetOptions{
			Thickness:         thickness,
			ThicknessSet:      true,
			Depth:             depth,
			OpenInner:         openInner,
			MaterialIndex:     materialIdx,
			MaterialIndexSet:  true,
			RecalcTangents:    recalcTangents,
			RecalcTangentsSet: true,
		})
		if err != nil {
			return err
		}

		info, err := os.Stat(out)
		if err != nil {
			return err
		}

		doc := MinsInsetResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "inset",
				Diagnostics: []diag.Diagnostic{},
			},
			File:        out,
			Bytes:       int(info.Size()),
			InsetReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (thickness=%.3f depth=%.3fm open-inner=%t tris=%d->%d verts=%d->%d, %d bytes)\n",
				out, rep.Thickness, rep.Depth, rep.OpenInner, rep.TrianglesBefore, rep.TrianglesAfter, rep.VerticesBefore, rep.VerticesAfter, doc.Bytes)
		})
	}
}
