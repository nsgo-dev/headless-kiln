package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshchair"
	"math"
	"strings"
)

var meshmirrorCommand = &command{
	name:    "meshmirror",
	args:    "<input.glb>",
	summary: "Mirror a mesh across X, Y and/or Z planes with optional seam clipping, UV flipping and normal recomputation",
	define:  mmirModDefine,
}

type mmirModResult struct {
	result
	authormeshchair.MeshMirrorReport
}

func mmirModDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		axes             string
		plane            float64
		clip             bool
		mergeThreshold   float64
		flipU            bool
		flipV            bool
		recomputeNormals bool
		groups           bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&axes, "axes", authormeshchair.DefaultMeshMirrorAxes, "mirror `axes`: combination of x, y, z (e.g. x, xz, xyz)")
	fs.Float64Var(&plane, "plane", 0.0, "mirror plane `offset` along the mirrored axis in metres")
	fs.BoolVar(&clip, "clip", false, "snap vertices within -merge-threshold of the mirror plane onto the exact plane")
	fs.Float64Var(&mergeThreshold, "merge-threshold", authormeshchair.DefaultMeshMirrorMergeThreshold, "center-plane snap/clip `distance` in metres (>= 0)")
	fs.BoolVar(&flipU, "flip-u", false, "mirror TEXCOORD_0.u -> 1 - u on mirrored copies")
	fs.BoolVar(&flipV, "flip-v", false, "mirror TEXCOORD_0.v -> 1 - v on mirrored copies")
	fs.BoolVar(&recomputeNormals, "recompute-normals", false, "recompute smooth normals across the center seam after mirroring")
	mirrorBonesFlag(fs, &groups)
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshmirror takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshmirror needs -o <output.glb>")
		}
		parsedAxes, err := authormeshchair.ParseMeshMirrorAxes(axes)
		if err != nil {
			return usagef("-axes: %v", err)
		}
		if math.IsNaN(plane) || math.IsInf(plane, 0) {
			return usagef("-plane must be finite, got %v", plane)
		}
		if math.IsNaN(mergeThreshold) || math.IsInf(mergeThreshold, 0) || mergeThreshold < 0 {
			return usagef("-merge-threshold must be >= 0 and finite, got %v", mergeThreshold)
		}

		opts := authormeshchair.DefaultMeshMirrorOptions()
		opts.Axes = parsedAxes
		opts.Plane = plane
		opts.Clip = clip
		opts.MergeThreshold = mergeThreshold
		opts.MergeThresholdSet = true
		opts.FlipU = flipU
		opts.FlipV = flipV
		opts.RecomputeNormals = recomputeNormals
		opts.Bones, _ = mirrorBonesMode(fs, groups)

		rep, err := authormeshchair.MirrorMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mmirModResult{
			result:           result{Version: jsonVersion, Command: "meshmirror"},
			MeshMirrorReport: rep,
		}
		doc.Diagnostics = mirrorBonesDiagnostics(args[0], rep.MirrorBonesReport)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (axes=%s, plane=%.4g, verts=%d -> %d, tris=%d -> %d, clipped=%d%s)\n",
				rep.Output, rep.Axes, rep.Plane,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.VerticesClipped, mirrorBonesNote(rep.MirrorBonesReport))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
