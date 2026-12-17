package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshweldCommand = &command{
	name:    "meshweld",
	args:    "<input.glb>",
	summary: "Merge duplicate and nearly-coincident GLB mesh vertices by distance while optionally preserving UV and normal seams",
	define:  mwldmDefine,
}

type mwldmResult struct {
	result
	author.MeshWeldReport
}

func mwldmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshWeldOptions()
	var (
		distance         float64
		respectUVs       bool
		respectNormals   bool
		uvThreshold      float64
		normalAngle      float64
		dropDegenerates  bool
		recomputeNormals bool
		mode             string
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&distance, "distance", defaults.Distance, "spatial merge threshold in meters (> 0)")
	fs.BoolVar(&respectUVs, "respect-uvs", defaults.RespectUVs, "only weld vertices whose TEXCOORD_0 coordinates match within -uv-threshold")
	fs.BoolVar(&respectNormals, "respect-normals", defaults.RespectNormals, "only weld vertices whose normals are within -normal-angle degrees")
	fs.Float64Var(&uvThreshold, "uv-threshold", defaults.UVThreshold, "2D UV distance tolerance when -respect-uvs is enabled (>= 0)")
	fs.Float64Var(&normalAngle, "normal-angle", defaults.NormalAngleDeg, "normal angle tolerance in degrees [0, 180] when -respect-normals is enabled")
	fs.BoolVar(&dropDegenerates, "drop-degenerates", defaults.DropDegenerates, "drop triangles whose welded vertex indices collapse")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after welding")
	fs.StringVar(&mode, "mode", author.WeldModeAll, "Blender Weld `mode`: all merges every vertex pair within -distance, connected merges only the ends of edges shorter than -distance so touching shells stay apart")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshweld takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshweld needs -o <output.glb>")
		}
		if math.IsNaN(distance) || math.IsInf(distance, 0) || distance <= 0 {
			return usagef("-distance must be finite and > 0, got %v", distance)
		}
		if math.IsNaN(uvThreshold) || math.IsInf(uvThreshold, 0) || uvThreshold < 0 {
			return usagef("-uv-threshold must be finite and >= 0, got %v", uvThreshold)
		}
		if math.IsNaN(normalAngle) || math.IsInf(normalAngle, 0) || normalAngle < 0 || normalAngle > 180 {
			return usagef("-normal-angle must be finite and in [0, 180], got %v", normalAngle)
		}
		if mode != author.WeldModeAll && mode != author.WeldModeConnected {
			return usagef("-mode must be all or connected, got %q", mode)
		}

		opts := author.MeshWeldOptions{
			Distance:         distance,
			RespectUVs:       respectUVs,
			RespectNormals:   respectNormals,
			UVThreshold:      uvThreshold,
			NormalAngleDeg:   normalAngle,
			DropDegenerates:  dropDegenerates,
			RecomputeNormals: recomputeNormals,
			Mode:             mode,
		}

		rep, err := author.MeshWeldGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mwldmResult{
			result:         result{Version: jsonVersion, Command: "meshweld"},
			MeshWeldReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, verts %d->%d, merged=%d, tris %d->%d, degen=%d, dist=%.6g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesBefore, rep.VerticesAfter,
				rep.VerticesMerged, rep.TrianglesBefore, rep.TrianglesAfter,
				rep.DegeneratesDropped, rep.Distance)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
