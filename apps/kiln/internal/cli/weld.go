package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var weldCommand = &command{
	name:    "weld",
	args:    "<input.glb>",
	summary: "Weld coincident vertices by distance while preserving hard-edge normals and UV seams",
	define:  mwldDefine,
}

type mwldResult struct {
	result
	author.WeldReport
}

func mwldDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		dist           float64
		normalDeg      float64
		uvTol          float64
		ignoreUV       bool
		recalcNormals  bool
		recalcTangents bool
		mode           string
		outPath        string
		asJSON         bool
	)

	fs.Float64Var(&dist, "dist", author.DefaultWeldDistance, "spatial merge threshold in `meters` (>0)")
	fs.Float64Var(&normalDeg, "normal-deg", author.DefaultWeldNormalDeg, "maximum normal angle difference in `degrees` (0-180; 180 ignores normals)")
	fs.Float64Var(&uvTol, "uv-tol", author.DefaultWeldUVTol, "maximum UV distance to allow welding (`<0` ignores UVs)")
	fs.BoolVar(&ignoreUV, "ignore-uv", false, "weld vertices across UV seams regardless of -uv-tol")
	fs.BoolVar(&recalcNormals, "recalc-normals", false, "recompute area-weighted smooth normals after welding")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after welding")
	fs.StringVar(&mode, "mode", author.WeldModeAll, "Blender Weld `mode`: all merges every vertex pair within -dist, connected merges only the ends of edges shorter than -dist so touching shells stay apart")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("weld takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("-o output GLB path is required")
		}
		if math.IsNaN(dist) || math.IsInf(dist, 0) || dist <= 0 {
			return usagef("-dist must be > 0, got %v", dist)
		}
		if math.IsNaN(normalDeg) || math.IsInf(normalDeg, 0) || normalDeg < 0 || normalDeg > 180 {
			return usagef("-normal-deg must be in [0, 180], got %v", normalDeg)
		}
		if math.IsNaN(uvTol) || math.IsInf(uvTol, 0) {
			return usagef("-uv-tol must be finite, got %v", uvTol)
		}
		if mode != author.WeldModeAll && mode != author.WeldModeConnected {
			return usagef("-mode must be all or connected, got %q", mode)
		}

		opts := author.WeldOptions{
			Distance:       dist,
			NormalDeg:      normalDeg,
			UVTol:          uvTol,
			IgnoreUV:       ignoreUV,
			RecalcNormals:  recalcNormals,
			RecalcTangents: recalcTangents,
			Mode:           mode,
		}

		rep, err := author.WeldMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mwldResult{
			result:     result{Version: jsonVersion, Command: "weld"},
			WeldReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "weld %s -> %s: verts %d->%d (merged %d, %.1f%%), tris %d->%d (degen %d)\n",
				rep.Input, rep.Output,
				rep.VerticesBefore, rep.VerticesAfter, rep.VerticesMerged, rep.ReductionPct,
				rep.TrianglesBefore, rep.TrianglesAfter, rep.DegeneratesRemoved)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
