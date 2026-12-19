package clirestored

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var symmetrizeCommand = &cliassemble2.Command{
	Name:    "symmetrize",
	Args:    "<input.glb>",
	Summary: "Clip a GLB mesh along a symmetry plane, mirror the kept half with reversed winding and reflected normals, and weld seam vertices into a watertight symmetrical mesh",
	Define:  symmDefine,
}

type SymmResult struct {
	clicore.JSONResult
	authormeshchair.SymmetrizeReport
}

func symmDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
			return clicore.Usagef("symmetrize takes one input GLB file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("-o is required")
		}
		dir, err := authormeshchair.ParseSymmetrizeDir(dirStr)
		if err != nil {
			return clicore.Usagef("-dir: %v", err)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return clicore.Usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol < 0 {
			return clicore.Usagef("-weld-tol must be finite and >= 0, got %v", weldTol)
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

		doc := SymmResult{
			JSONResult:       clicore.JSONResult{Version: clicore.JsonVersion, Command: "symmetrize"},
			SymmetrizeReport: rep,
		}
		doc.Diagnostics = mirrorBonesDiagnostics(inPath, rep.MirrorBonesReport)
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (dir=%s, offset=%.4g, verts %d->%d, tris %d->%d, welded=%d%s, bounds=[%.4g, %.4g, %.4g]..[%.4g, %.4g, %.4g])\n",
				rep.Output,
				rep.Direction,
				rep.Offset,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.SeamVerticesWelded, mirrorBonesNote(rep.MirrorBonesReport),
				rep.BoundsMin[0], rep.BoundsMin[1], rep.BoundsMin[2],
				rep.BoundsMax[0], rep.BoundsMax[1], rep.BoundsMax[2])
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
