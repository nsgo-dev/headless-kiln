package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshskirtCommand = &command{
	name:    "meshskirt",
	args:    "<input.glb>",
	summary: "Extrude a downward grounding skirt along open mesh boundary edges",
	define:  mskrDefine,
}

type mskrResult struct {
	result
	author.MeshSkirtReport
}

func mskrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSkirtOptions()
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
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshskirt takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshskirt needs -o <output.glb>")
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(taper) || math.IsInf(taper, 0) || taper < -0.5 || taper > 0.5 {
			return usagef("-taper must be finite and in [-0.5, 0.5], got %v", taper)
		}
		if math.IsNaN(maxHeight) || math.IsInf(maxHeight, 0) || maxHeight < 0 {
			return usagef("-max-height must be finite and >= 0, got %v", maxHeight)
		}

		opts := author.MeshSkirtOptions{
			Depth:      depth,
			FlatBottom: flatBottom,
			Taper:      taper,
			MaxHeight:  maxHeight,
			CapBottom:  capBottom,
		}

		rep, err := author.SkirtMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mskrResult{
			result:          result{Version: jsonVersion, Command: "meshskirt"},
			MeshSkirtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, %d/%d boundary edges skirted, +%d skirt tris, %d->%d tris, bottomY=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.EdgesSkirted, rep.BoundaryEdgesFound,
				rep.SkirtTrianglesAdded, rep.TrianglesBefore, rep.TrianglesAfter, rep.BottomElevation)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
