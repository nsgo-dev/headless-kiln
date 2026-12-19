package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorsolidify"
	"math"
	"strings"
)

var meshbevelCommand = &command{
	name:    "meshbevel",
	args:    "<input.glb>",
	summary: "Bevel sharp crease edges with chamfer strips and corner fills (Blender Bevel)",
	define:  mbvlModDefine,
}

type mbvlModResult struct {
	result
	authorsolidify.MeshBevelReport
}

func mbvlModDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := authorsolidify.DefaultMeshBevelOptions()
	var (
		width         float64
		angleDeg      float64
		clampOverlap  bool
		smoothNormals bool
		outPath       string
		asJSON        bool
	)

	fs.Float64Var(&width, "width", defaults.Width, "bevel inset/chamfer distance in `metres` (> 0)")
	fs.Float64Var(&angleDeg, "angle", defaults.AngleDeg, "dihedral angle threshold in `degrees` (0..180); edges steeper than this are beveled")
	fs.BoolVar(&clampOverlap, "clamp-overlap", defaults.ClampOverlap, "clamp bevel offsets per face and edge to prevent overlapping or inverted triangles")
	fs.BoolVar(&smoothNormals, "smooth-normals", defaults.SmoothNormals, "recompute area-weighted smooth normals across bevel strips")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshbevel takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshbevel needs -o <output.glb>")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg < 0 || angleDeg > 180 {
			return usagef("-angle must be finite and in [0, 180], got %v", angleDeg)
		}

		opts := authorsolidify.MeshBevelOptions{
			Width:         width,
			AngleDeg:      angleDeg,
			ClampOverlap:  clampOverlap,
			SmoothNormals: smoothNormals,
		}

		rep, err := authorsolidify.BevelMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mbvlModResult{
			result:          result{Version: jsonVersion, Command: "meshbevel"},
			MeshBevelReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, %d crease edges, %d corners, %d->%d tris, width=%.4g, angle=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.CreaseEdgesBeveled, rep.CornersFilled,
				rep.TrianglesBefore, rep.TrianglesAfter, rep.Width, rep.AngleDeg)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
