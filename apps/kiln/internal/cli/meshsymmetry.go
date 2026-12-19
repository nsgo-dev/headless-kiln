package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshchair"
	"math"
	"strings"
)

var meshsymmetryCommand = &command{
	name:    "meshsymmetry",
	args:    "<input.glb>",
	summary: "Clip and symmetrize a mesh across an X, Y or Z plane with center-seam snapping and UV options",
	define:  msymDefine,
}

type msymResult struct {
	result
	authormeshchair.MeshSymmetryReport
}

func msymDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		direction        string
		offset           float64
		weld             float64
		mirrorUV         bool
		shiftUV          float64
		recomputeNormals bool
		groups           bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&direction, "direction", authormeshchair.DefaultMeshSymmetryDirection, "symmetry `direction`: +x-to--x, -x-to-+x, +y-to--y, -y-to-+y, +z-to--z or -z-to-+z")
	fs.Float64Var(&offset, "offset", 0, "symmetry plane `coordinate` along the chosen axis in metres")
	fs.Float64Var(&weld, "weld", authormeshchair.DefaultMeshSymmetryWeldEpsilon, "center-plane snap `tolerance` in metres (>= 0)")
	fs.BoolVar(&mirrorUV, "mirror-uv", false, "mirror TEXCOORD_0.u -> 1 - u on the mirrored half")
	fs.Float64Var(&shiftUV, "shift-uv", 0, "optional U `offset` added to the mirrored half UVs (e.g. 1.0 for UDIM+1 baking)")
	fs.BoolVar(&recomputeNormals, "recompute-normals", false, "recompute smooth area-weighted normals across the welded center seam")
	mirrorBonesFlag(fs, &groups)
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshsymmetry takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshsymmetry needs -o <output.glb>")
		}
		parsedDir, err := authormeshchair.ParseMeshSymmetryDirection(direction)
		if err != nil {
			return usagef("-direction: %v", err)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(weld) || math.IsInf(weld, 0) || weld < 0 {
			return usagef("-weld must be >= 0 and finite, got %v", weld)
		}
		if math.IsNaN(shiftUV) || math.IsInf(shiftUV, 0) {
			return usagef("-shift-uv must be finite, got %v", shiftUV)
		}

		opts := authormeshchair.DefaultMeshSymmetryOptions()
		opts.Direction = parsedDir
		opts.Offset = offset
		opts.WeldEpsilon = weld
		opts.WeldEpsilonSet = true
		opts.MirrorUV = mirrorUV
		opts.ShiftUV = shiftUV
		opts.RecomputeNormals = recomputeNormals
		opts.Bones, _ = mirrorBonesMode(fs, groups)

		rep, err := authormeshchair.SymmetrizeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := msymResult{
			result:             result{Version: jsonVersion, Command: "meshsymmetry"},
			MeshSymmetryReport: rep,
		}
		doc.Diagnostics = mirrorBonesDiagnostics(args[0], rep.MirrorBonesReport)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (direction=%s, offset=%.4g, tris=%d -> %d, snapped=%d%s)\n",
				rep.Output, rep.Direction, rep.Offset,
				rep.InputTriangles, rep.OutputTriangles,
				rep.CenterSnappedVerts, mirrorBonesNote(rep.MirrorBonesReport))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
