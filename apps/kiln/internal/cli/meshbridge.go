package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshcolorbake"
	"math"
	"strings"
)

var meshbridgeCommand = &command{
	name:    "meshbridge",
	args:    "<input.glb>",
	summary: "Bridge open boundary edge loops with smooth multi-segment rings",
	define:  mbrgDefine,
}

type mbrgResult struct {
	result
	authormeshcolorbake.MeshBridgeReport
}

func mbrgDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcolorbake.DefaultMeshBridgeOptions()
	var (
		segments         int
		smooth           float64
		twist            int
		allPairs         bool
		recomputeNormals bool
		merge            bool
		mergeFactor      float64
		outPath          string
		asJSON           bool
	)

	fs.IntVar(&segments, "segments", defaults.Segments, "number of longitudinal bridge `segments` in [1, 64]")
	fs.Float64Var(&smooth, "smooth", defaults.Smooth, "cubic Hermite / bulge profile `smooth` factor in [-1, 1] (> 0 curves outward, < 0 pinches inward)")
	fs.IntVar(&twist, "twist", defaults.Twist, "integer vertex `twist` offset around Loop B")
	fs.BoolVar(&allPairs, "all-pairs", defaults.AllPairs, "greedily bridge all mutually closest open boundary loop pairs instead of only the closest pair")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth area-weighted normals on the bridged geometry")
	fs.BoolVar(&merge, "merge", defaults.Merge, "weld each loop pair onto one shared ring instead of adding faces (loops need equal vertex counts)")
	fs.Float64Var(&mergeFactor, "merge-factor", defaults.MergeFactor, "merged ring position `factor` in [0, 1] from Loop A to Loop B")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshbridge takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshbridge needs -o <output.glb>")
		}
		if segments < 1 || segments > 64 {
			return usagef("-segments must be in [1, 64], got %d", segments)
		}
		if math.IsNaN(smooth) || math.IsInf(smooth, 0) || smooth < -1 || smooth > 1 {
			return usagef("-smooth must be finite and in [-1, 1], got %v", smooth)
		}

		if math.IsNaN(mergeFactor) || mergeFactor < 0 || mergeFactor > 1 {
			return usagef("-merge-factor must be in [0, 1], got %v", mergeFactor)
		}

		opts := authormeshcolorbake.MeshBridgeOptions{
			Segments:         segments,
			Smooth:           smooth,
			Twist:            twist,
			AllPairs:         allPairs,
			RecomputeNormals: recomputeNormals,
			Merge:            merge,
			MergeFactor:      mergeFactor,
		}

		rep, err := authormeshcolorbake.BridgeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrgResult{
			result:           result{Version: jsonVersion, Command: "meshbridge"},
			MeshBridgeReport: rep,
		}
		if !asJSON && merge {
			fmt.Fprintf(a.stdout, "%s (%d loops, %d pairs merged, %d vertices moved, factor=%.4g)\n",
				rep.Output, rep.DetectedLoops, rep.BridgedPairs, rep.MergedVertices, mergeFactor)
		} else if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d loops, %d pairs bridged, +%d tris, %d->%d tris, segments=%d, smooth=%.4g, twist=%d)\n",
				rep.Output, rep.DetectedLoops, rep.BridgedPairs, rep.AddedTriangles,
				rep.InputTriangles, rep.OutputTriangles, rep.Segments, rep.Smooth, rep.Twist)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
