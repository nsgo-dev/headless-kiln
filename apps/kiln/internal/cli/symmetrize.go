package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshchair"
	"math"
	"strings"
)

var symmetrizeCommand = &command{
	name:    "symmetrize",
	args:    "<input.glb>",
	summary: "Clip a GLB mesh along a symmetry plane, mirror the kept half with reversed winding and reflected normals, and weld seam vertices into a watertight symmetrical mesh",
	define:  symmDefine,
}

type symmResult struct {
	result
	authormeshchair.SymmetrizeReport
}

func symmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		dirStr         string
		offset         float64
		weldTol        float64
		mirrorUV       bool
		recalcTangents bool
		groups         bool
		out            string
		asJSON         bool
	)

	fs.StringVar(&dirStr, "dir", string(authormeshchair.SymmetrizeXToNegX), "symmetry `direction`: x-to-neg-x, neg-x-to-x, y-to-neg-y, neg-y-to-y, z-to-neg-z or neg-z-to-z")
	fs.Float64Var(&offset, "offset", 0, "symmetry plane `offset` along the chosen axis in metres")
	fs.Float64Var(&weldTol, "weld-tol", authormeshchair.DefaultSymmetrizeWeldTol, "seam snapping and welding `tolerance` in metres (>= 0)")
	fs.BoolVar(&mirrorUV, "mirror-uv", false, "flip UVs as u = 1 - u on the mirrored half (default false shares overlapping UV space)")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after symmetrizing")
	mirrorBonesFlag(fs, &groups)
	fs.StringVar(&out, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("symmetrize takes one input GLB file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("-o is required")
		}
		dir, err := authormeshchair.ParseSymmetrizeDir(dirStr)
		if err != nil {
			return usagef("-dir: %v", err)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol < 0 {
			return usagef("-weld-tol must be finite and >= 0, got %v", weldTol)
		}

		inPath := args[0]
		bones, _ := mirrorBonesMode(fs, groups)
		rep, err := authormeshchair.SymmetrizeGLB(inPath, out, authormeshchair.SymmetrizeOptions{
			Direction:      dir,
			Offset:         offset,
			WeldTol:        weldTol,
			MirrorUV:       mirrorUV,
			RecalcTangents: recalcTangents,
			Bones:          bones,
		})
		if err != nil {
			return err
		}

		doc := symmResult{
			result:           result{Version: jsonVersion, Command: "symmetrize"},
			SymmetrizeReport: rep,
		}
		doc.Diagnostics = mirrorBonesDiagnostics(inPath, rep.MirrorBonesReport)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (dir=%s, offset=%.4g, verts %d->%d, tris %d->%d, welded=%d%s, bounds=[%.4g, %.4g, %.4g]..[%.4g, %.4g, %.4g])\n",
				rep.Output,
				rep.Direction,
				rep.Offset,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.SeamVerticesWelded, mirrorBonesNote(rep.MirrorBonesReport),
				rep.BoundsMin[0], rep.BoundsMin[1], rep.BoundsMin[2],
				rep.BoundsMax[0], rep.BoundsMax[1], rep.BoundsMax[2])
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
