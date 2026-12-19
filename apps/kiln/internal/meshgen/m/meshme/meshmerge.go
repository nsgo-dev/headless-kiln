package meshme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmergeCommand = &clikit.Command{
	Name:    "meshmerge",
	Args:    "<in1.glb> <in2.glb> [in3.glb ...]",
	Summary: "Combine multiple GLB assets into one static draw-call-batched GLB with material merging",
	Define:  mmrgModDefine,
}

type mmrgModResult struct {
	clikit.Result
	authormeshobservatory.MeshMergeModReport
}

func mmrgModDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMergeModOptions()
	var (
		outPath          string
		batchByMaterial  bool
		recenter         bool
		dedupVerts       bool
		recomputeNormals bool
		spacing          float64
		asJSON           bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&batchByMaterial, "batch-by-material", defaults.BatchByMaterial, "merge submeshes sharing identical materials into a single draw call")
	fs.BoolVar(&recenter, "recenter", defaults.Recenter, "recenter combined bounds to X/Z = 0 and Y-min = 0 (ground flush)")
	fs.BoolVar(&dedupVerts, "dedup-verts", defaults.DeduplicateVertices, "weld duplicate vertices sharing position, normal and UV")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth area-weighted vertex normals after merging")
	fs.Float64Var(&spacing, "spacing", defaults.Spacing, "optional horizontal +X gap in `metres` between consecutive input bounding boxes (>= 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clikit.Usagef("meshmerge needs at least 1 input GLB file, got 0 arguments")
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshmerge needs -o <output.glb>")
		}
		if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing < 0 {
			return clikit.Usagef("-spacing must be finite and >= 0, got %v", spacing)
		}

		opts := authormeshobservatory.MeshMergeModOptions{
			BatchByMaterial:     batchByMaterial,
			Recenter:            recenter,
			DeduplicateVertices: dedupVerts,
			WeldEpsilon:         defaults.WeldEpsilon,
			RecomputeNormals:    recomputeNormals,
			Spacing:             spacing,
		}

		rep, err := authormeshobservatory.MergeMeshesGLB(args, outPath, opts)
		if err != nil {
			return err
		}

		doc := mmrgModResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshmerge"},
			MeshMergeModReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d files, %d -> %d submeshes, %d draw calls saved, %d verts, %d tris)\n",
				rep.Output, rep.InputFiles, rep.InputSubmeshes, rep.OutputSubmeshes,
				rep.DrawCallsSaved, rep.TotalVertices, rep.TotalTriangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
