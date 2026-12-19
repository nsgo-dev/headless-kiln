package meshwe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshweldCommand = &clikit.Command{
	Name:    "meshweld",
	Args:    "<input.glb>",
	Summary: "Merge duplicate and nearly-coincident GLB mesh vertices by distance while optionally preserving UV and normal seams",
	Define:  mwldmDefine,
}

type mwldmResult struct {
	clikit.Result
	authormeshweld.MeshWeldReport
}

func mwldmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshWeldOptions()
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
	fs.StringVar(&mode, "mode", authormeshweld.WeldModeAll, "Blender Weld `mode`: all merges every vertex pair within -distance, connected merges only the ends of edges shorter than -distance so touching shells stay apart")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshweld takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshweld needs -o <output.glb>")
		}
		if math.IsNaN(distance) || math.IsInf(distance, 0) || distance <= 0 {
			return clikit.Usagef("-distance must be finite and > 0, got %v", distance)
		}
		if math.IsNaN(uvThreshold) || math.IsInf(uvThreshold, 0) || uvThreshold < 0 {
			return clikit.Usagef("-uv-threshold must be finite and >= 0, got %v", uvThreshold)
		}
		if math.IsNaN(normalAngle) || math.IsInf(normalAngle, 0) || normalAngle < 0 || normalAngle > 180 {
			return clikit.Usagef("-normal-angle must be finite and in [0, 180], got %v", normalAngle)
		}
		if mode != authormeshweld.WeldModeAll && mode != authormeshweld.WeldModeConnected {
			return clikit.Usagef("-mode must be all or connected, got %q", mode)
		}

		opts := authormeshweld.MeshWeldOptions{
			Distance:         distance,
			RespectUVs:       respectUVs,
			RespectNormals:   respectNormals,
			UVThreshold:      uvThreshold,
			NormalAngleDeg:   normalAngle,
			DropDegenerates:  dropDegenerates,
			RecomputeNormals: recomputeNormals,
			Mode:             mode,
		}

		rep, err := authormeshweld.MeshWeldGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mwldmResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshweld"},
			MeshWeldReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, verts %d->%d, merged=%d, tris %d->%d, degen=%d, dist=%.6g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesBefore, rep.VerticesAfter,
				rep.VerticesMerged, rep.TrianglesBefore, rep.TrianglesAfter,
				rep.DegeneratesDropped, rep.Distance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
