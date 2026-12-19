package meshre

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshremeshCommand = &clikit.Command{
	Name:    "meshremesh",
	Args:    "<input.glb>",
	Summary: "Isotropically remesh GLB surfaces to uniform target edge lengths (split, collapse, flip, tangential relax)",
	Define:  mrmshDefine,
}

type mrmshResult struct {
	clikit.Result
	authormeshchair.MeshRemeshReport
}

func mrmshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultMeshRemeshOptions()
	var (
		targetEdge       float64
		iterations       int
		smooth           float64
		preserveBorders  bool
		maxTriangles     int
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&targetEdge, "target-edge", defaults.TargetEdge, "target edge `length` in meters (>= 0; 0 uses 0.5 * input mean edge length)")
	fs.IntVar(&iterations, "iterations", defaults.Iterations, "number of split-collapse-flip-relax `passes` in [1..12]")
	fs.Float64Var(&smooth, "smooth", defaults.Smooth, "tangential Laplacian smoothing `weight` per pass in [0.0..0.8]")
	fs.BoolVar(&preserveBorders, "preserve-borders", defaults.PreserveBorders, "lock open boundary vertices during collapse and smoothing")
	fs.IntVar(&maxTriangles, "max-triangles", defaults.MaxTriangles, "safety triangle `cap` in [100..250000] during edge splitting")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth weighted vertex normals after remeshing")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshremesh takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshremesh needs -o <output.glb>")
		}
		if math.IsNaN(targetEdge) || math.IsInf(targetEdge, 0) || targetEdge < 0 {
			return clikit.Usagef("-target-edge must be finite and >= 0, got %v", targetEdge)
		}
		if iterations < 1 || iterations > 12 {
			return clikit.Usagef("-iterations must be in [1..12], got %d", iterations)
		}
		if math.IsNaN(smooth) || math.IsInf(smooth, 0) || smooth < 0.0 || smooth > 0.8 {
			return clikit.Usagef("-smooth must be in [0.0..0.8], got %v", smooth)
		}
		if maxTriangles < 100 || maxTriangles > 250000 {
			return clikit.Usagef("-max-triangles must be in [100..250000], got %d", maxTriangles)
		}

		opts := authormeshchair.MeshRemeshOptions{
			TargetEdge:       targetEdge,
			Iterations:       iterations,
			Smooth:           smooth,
			PreserveBorders:  preserveBorders,
			MaxTriangles:     maxTriangles,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshchair.RemeshMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mrmshResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshremesh"},
			MeshRemeshReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, target=%.4gm, iters=%d, verts=%d->%d, tris=%d->%d, split=%d, collapse=%d, mean=%.4g->%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.TargetEdge, rep.Iterations,
				rep.VerticesBefore, rep.VerticesAfter, rep.TrianglesBefore, rep.TrianglesAfter,
				rep.EdgesSplit, rep.EdgesCollapsed, rep.MeanEdgeBefore, rep.MeanEdgeAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
