package mesho

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshoptimizeCommand = &clikit.Command{
	Name:    "meshoptimize",
	Args:    "<input.glb>",
	Summary: "Optimize GLB triangle order for GPU post-transform vertex-cache locality (Forsyth ACMR/ATVR), vertex-fetch order, and duplicate vertices",
	Define:  moptDefine,
}

type moptResult struct {
	clikit.Result
	authormeshdecimate.MeshOptimizeReport
}

func moptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdecimate.DefaultMeshOptimizeOptions()
	var (
		optCache  bool
		cacheSize int
		optFetch  bool
		dedup     bool
		outPath   string
		asJSON    bool
	)

	fs.BoolVar(&optCache, "cache", defaults.OptimizeCache, "reorder triangles with Tom Forsyth linear-speed vertex-cache optimization")
	fs.IntVar(&cacheSize, "cache-size", defaults.CacheSize, fmt.Sprintf("simulated GPU vertex-cache size `N` (%d-%d)", authormeshdecimate.MinMeshOptimizeCacheSize, authormeshdecimate.MaxMeshOptimizeCacheSize))
	fs.BoolVar(&optFetch, "fetch", defaults.OptimizeFetch, "reorder vertex buffers by first appearance for sequential GPU vertex-fetch reads")
	fs.BoolVar(&dedup, "dedup", defaults.DeduplicateVerts, "merge identical-attribute vertices and drop unreferenced vertices before cache optimization")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshoptimize takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshoptimize needs -o <output.glb>")
		}
		if cacheSize < authormeshdecimate.MinMeshOptimizeCacheSize || cacheSize > authormeshdecimate.MaxMeshOptimizeCacheSize {
			return clikit.Usagef("-cache-size must be in [%d, %d], got %d",
				authormeshdecimate.MinMeshOptimizeCacheSize, authormeshdecimate.MaxMeshOptimizeCacheSize, cacheSize)
		}

		opts := authormeshdecimate.MeshOptimizeOptions{
			OptimizeCache:    optCache,
			CacheSize:        cacheSize,
			OptimizeFetch:    optFetch,
			DeduplicateVerts: dedup,
		}

		rep, err := authormeshdecimate.OptimizeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := moptResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshoptimize"},
			MeshOptimizeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d submeshes, verts %d->%d, tris=%d, cache=%d, ACMR %.3f->%.3f, ATVR %.3f->%.3f, misses %d->%d)\n",
				rep.Output, rep.Submeshes, rep.InputVertices, rep.OutputVertices, rep.Triangles,
				rep.CacheSize, rep.ACMRBefore, rep.ACMRAfter, rep.ATVRBefore, rep.ATVRAfter,
				rep.CacheMissesBefore, rep.CacheMissesAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
