package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshdecimateCommand = &command{
	name:    "meshdecimate",
	args:    "<input.glb>",
	summary: "Decimate GLB meshes with Garland-Heckbert QEM edge collapses for LOD generation (Blender Decimate modifier)",
	define:  mdcmDefine,
}

type mdcmResult struct {
	result
	author.MeshDecimateReport
}

func mdcmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshDecimateOptions()
	var (
		ratio            float64
		targetTris       int
		maxError         float64
		preserveBorders  bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&ratio, "ratio", defaults.Ratio, "target fraction of original triangles to retain in [0.01..1.0]")
	fs.IntVar(&targetTris, "target-tris", defaults.TargetTris, "explicit target triangle `count` (>= 0; overrides -ratio when > 0)")
	fs.Float64Var(&maxError, "max-error", defaults.MaxError, "maximum quadric `error` threshold (>= 0; stops early when exceeded)")
	fs.BoolVar(&preserveBorders, "preserve-borders", defaults.PreserveBorders, "lock open boundary edges so terrain tiles and skirts keep crisp perimeters")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth weighted vertex normals after decimation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshdecimate takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshdecimate needs -o <output.glb>")
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0.01 || ratio > 1.0 {
			return usagef("-ratio must be in [0.01..1.0], got %v", ratio)
		}
		if targetTris < 0 {
			return usagef("-target-tris must be >= 0, got %d", targetTris)
		}
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return usagef("-max-error must be >= 0, got %v", maxError)
		}

		opts := author.MeshDecimateOptions{
			Ratio:            ratio,
			TargetTris:       targetTris,
			MaxError:         maxError,
			PreserveBorders:  preserveBorders,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := author.DecimateMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mdcmResult{
			result:             result{Version: jsonVersion, Command: "meshdecimate"},
			MeshDecimateReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, verts=%d->%d, tris=%d->%d, ratio=%.3f, collapsed=%d)\n",
				rep.Output, rep.PrimitivesProcessed,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.ReductionRatio, rep.EdgesCollapsed)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
