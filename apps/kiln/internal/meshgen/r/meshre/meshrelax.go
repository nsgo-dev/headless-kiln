package meshre

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshrelaxCommand = &clikit.Command{
	Name:    "meshrelax",
	Args:    "<input.glb>",
	Summary: "Smooth or relax GLB meshes with seam-welded Taubin or Laplacian passes",
	Define:  mrlxDefine,
}

type mrlxResult struct {
	clikit.Result
	authormeshrocket.MeshRelaxReport
}

func mrlxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRelaxOptions()
	var (
		methodStr        string
		iterations       int
		factor           float64
		axesStr          string
		pinBoundaries    bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&methodStr, "method", defaults.Method, "smoothing `method`: taubin (volume-preserving) or laplacian")
	fs.IntVar(&iterations, "iterations", defaults.Iterations, "number of smoothing `iterations` (1..100)")
	fs.Float64Var(&factor, "factor", defaults.Factor, "smoothing step `lambda` (0.01..1.0)")
	fs.StringVar(&axesStr, "axes", defaults.Axes, "spatial `axes` mask: combination of x, y, z (case-insensitive)")
	fs.BoolVar(&pinBoundaries, "pin-boundaries", defaults.PinBoundaries, "lock open boundary edges so terrain tiles and shells keep border alignment")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after relaxing")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshrelax takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshrelax needs -o <output.glb>")
		}
		method, err := authormeshrocket.ParseMeshRelaxMethod(methodStr)
		if err != nil {
			return clikit.Usagef("-method: %v", err)
		}
		if iterations < 1 || iterations > 100 {
			return clikit.Usagef("-iterations must be in [1, 100], got %d", iterations)
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0.01 || factor > 1.0 {
			return clikit.Usagef("-factor must be finite and in [0.01, 1.0], got %v", factor)
		}
		axes, err := authormeshrocket.ParseMeshRelaxAxes(axesStr)
		if err != nil {
			return clikit.Usagef("-axes: %v", err)
		}

		opts := authormeshrocket.MeshRelaxOptions{
			Method:           method,
			Iterations:       iterations,
			Factor:           factor,
			Axes:             axes,
			PinBoundaries:    pinBoundaries,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshrocket.RelaxMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mrlxResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshrelax"},
			MeshRelaxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, %d unique, %d pinned, method=%s, iter=%d, factor=%.4g, axes=%s, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.UniquePositions,
				rep.BoundaryVerticesPinned, rep.Method, rep.Iterations, rep.Factor, rep.Axes, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
