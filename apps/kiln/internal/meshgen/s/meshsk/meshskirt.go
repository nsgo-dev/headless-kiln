package meshsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshskirtCommand = &clikit.Command{
	Name:    "meshskirt",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Extrude a downward grounding skirt along open mesh boundary edges",
	Define:  mskrDefine,
}

type mskrResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authorcore.MeshSkirtReport
}

func mskrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshSkirtOptions()
	var (
		depth      float64
		flatBottom bool
		taper      float64
		maxHeight  float64
		capBottom  bool
		outPath    string
		asJSON     bool
	)

	fs.Float64Var(&depth, "depth", defaults.Depth, "downward skirt drop distance in `metres` (> 0)")
	fs.BoolVar(&flatBottom, "flat-bottom", defaults.FlatBottom, "align skirt bottom to a flat horizontal plane at minY - depth (false follows terrain contour)")
	fs.Float64Var(&taper, "taper", defaults.Taper, "horizontal skirt bottom `taper` in [-0.5, 0.5] (> 0 flares outward, < 0 tucks inward)")
	fs.Float64Var(&maxHeight, "max-height", defaults.MaxHeight, "only skirt open edges within `metres` of minY (0 disables filtering)")
	fs.BoolVar(&capBottom, "cap-bottom", defaults.CapBottom, "close the underside of a flat-bottom skirt with a flat bottom cap polygon fan")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshskirt takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshskirt needs -o <output.glb>")
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(taper) || math.IsInf(taper, 0) || taper < -0.5 || taper > 0.5 {
			return clikit.Usagef("-taper must be finite and in [-0.5, 0.5], got %v", taper)
		}
		if math.IsNaN(maxHeight) || math.IsInf(maxHeight, 0) || maxHeight < 0 {
			return clikit.Usagef("-max-height must be finite and >= 0, got %v", maxHeight)
		}

		opts := authorcore.MeshSkirtOptions{
			Depth:      depth,
			FlatBottom: flatBottom,
			Taper:      taper,
			MaxHeight:  maxHeight,
			CapBottom:  capBottom,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authorcore.SkirtMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mskrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshskirt", Diagnostics: rep.Warnings},
			MeshSkirtReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d/%d boundary edges skirted, +%d skirt tris, %d->%d tris, bottomY=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.EdgesSkirted, rep.BoundaryEdgesFound,
				rep.SkirtTrianglesAdded, rep.TrianglesBefore, rep.TrianglesAfter, rep.BottomElevation)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
