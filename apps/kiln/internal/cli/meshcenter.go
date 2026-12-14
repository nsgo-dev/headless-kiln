package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcenterCommand = &command{
	name:    "meshcenter",
	args:    "<input.glb>",
	summary: "Center a GLB mesh to the origin, anchor it vertically, and optionally fit it to a target meter size",
	define:  mctrDefine,
}

type mctrResult struct {
	result
	author.MeshCenterReport
}

func mctrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCenterOptions()
	var (
		anchorStr  string
		modeStr    string
		fitSize    float64
		fitAxisStr string
		offsetX    float64
		offsetY    float64
		offsetZ    float64
		outPath    string
		asJSON     bool
	)

	fs.StringVar(&anchorStr, "anchor", defaults.Anchor, "vertical Y `anchor`: bottom (minY=0), center (midY=0), top (maxY=0) or keep")
	fs.StringVar(&modeStr, "mode", defaults.Mode, "horizontal XZ centering `mode`: bounds (bounding-box midpoint), centroid (mean vertex) or keep")
	fs.Float64Var(&fitSize, "fit-size", defaults.FitSize, "optional uniform target size in `metres` (0 disables scaling)")
	fs.StringVar(&fitAxisStr, "fit-axis", defaults.FitAxis, "extent `axis` matched by -fit-size: max, x, y or z")
	fs.Float64Var(&offsetX, "offset-x", 0, "post-centering world X offset in `metres`")
	fs.Float64Var(&offsetY, "offset-y", 0, "post-centering world Y offset in `metres`")
	fs.Float64Var(&offsetZ, "offset-z", 0, "post-centering world Z offset in `metres`")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshcenter takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcenter needs -o <output.glb>")
		}

		anchor, err := author.ParseMeshCenterAnchor(anchorStr)
		if err != nil {
			return usagef("-anchor: %v", err)
		}
		mode, err := author.ParseMeshCenterMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(fitSize) || math.IsInf(fitSize, 0) || fitSize < 0 {
			return usagef("-fit-size must be non-negative and finite, got %v", fitSize)
		}
		fitAxis, err := author.ParseMeshCenterFitAxis(fitAxisStr)
		if err != nil {
			return usagef("-fit-axis: %v", err)
		}
		for _, fc := range []struct {
			name string
			val  float64
		}{
			{"-offset-x", offsetX},
			{"-offset-y", offsetY},
			{"-offset-z", offsetZ},
		} {
			if math.IsNaN(fc.val) || math.IsInf(fc.val, 0) {
				return usagef("%s must be finite, got %v", fc.name, fc.val)
			}
		}

		opts := author.MeshCenterOptions{
			Anchor:  anchor,
			Mode:    mode,
			FitSize: fitSize,
			FitAxis: fitAxis,
			Offset:  [3]float64{offsetX, offsetY, offsetZ},
		}

		rep, err := author.CenterMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mctrResult{
			result:           result{Version: jsonVersion, Command: "meshcenter"},
			MeshCenterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, %d verts, anchor=%s, mode=%s, scale=%.4g, size=[%.4g %.4g %.4g])\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed,
				rep.Anchor, rep.Mode, rep.ScaleApplied,
				rep.SizeAfter[0], rep.SizeAfter[1], rep.SizeAfter[2])
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
