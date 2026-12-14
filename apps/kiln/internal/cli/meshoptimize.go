package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshoptimizeCommand = &command{
	name:    "meshoptimize",
	args:    "<input.glb>",
	summary: "Optimize GLB triangle order for GPU post-transform vertex-cache locality (Forsyth ACMR/ATVR), vertex-fetch order, and duplicate vertices",
	define:  moptDefine,
}

type moptResult struct {
	result
	author.MeshOptimizeReport
}

func moptDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshOptimizeOptions()
	var (
		optCache  bool
		cacheSize int
		optFetch  bool
		dedup     bool
		outPath   string
		asJSON    bool
	)

	fs.BoolVar(&optCache, "cache", defaults.OptimizeCache, "reorder triangles with Tom Forsyth linear-speed vertex-cache optimization")
	fs.IntVar(&cacheSize, "cache-size", defaults.CacheSize, fmt.Sprintf("simulated GPU vertex-cache size `N` (%d-%d)", author.MinMeshOptimizeCacheSize, author.MaxMeshOptimizeCacheSize))
	fs.BoolVar(&optFetch, "fetch", defaults.OptimizeFetch, "reorder vertex buffers by first appearance for sequential GPU vertex-fetch reads")
	fs.BoolVar(&dedup, "dedup", defaults.DeduplicateVerts, "merge identical-attribute vertices and drop unreferenced vertices before cache optimization")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshoptimize takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshoptimize needs -o <output.glb>")
		}
		if cacheSize < author.MinMeshOptimizeCacheSize || cacheSize > author.MaxMeshOptimizeCacheSize {
			return usagef("-cache-size must be in [%d, %d], got %d",
				author.MinMeshOptimizeCacheSize, author.MaxMeshOptimizeCacheSize, cacheSize)
		}

		opts := author.MeshOptimizeOptions{
			OptimizeCache:    optCache,
			CacheSize:        cacheSize,
			OptimizeFetch:    optFetch,
			DeduplicateVerts: dedup,
		}

		rep, err := author.OptimizeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := moptResult{
			result:             result{Version: jsonVersion, Command: "meshoptimize"},
			MeshOptimizeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d submeshes, verts %d->%d, tris=%d, cache=%d, ACMR %.3f->%.3f, ATVR %.3f->%.3f, misses %d->%d)\n",
				rep.Output, rep.Submeshes, rep.InputVertices, rep.OutputVertices, rep.Triangles,
				rep.CacheSize, rep.ACMRBefore, rep.ACMRAfter, rep.ATVRBefore, rep.ATVRAfter,
				rep.CacheMissesBefore, rep.CacheMissesAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
