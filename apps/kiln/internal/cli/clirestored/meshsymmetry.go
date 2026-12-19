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

var MeshsymmetryCommand = &cliassemble2.Command{
	Name:    "meshsymmetry",
	Args:    "<input.glb>",
	Summary: "Clip and symmetrize a mesh across an X, Y or Z plane with center-seam snapping and UV options",
	Define:  msymDefine,
}

type MsymResult struct {
	clicore.JSONResult
	authormeshchair.MeshSymmetryReport
}

func msymDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
			return clicore.Usagef("meshsymmetry takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("meshsymmetry needs -o <output.glb>")
		}
		parsedDir, err := authormeshchair.ParseMeshSymmetryDirection(direction)
		if err != nil {
			return clicore.Usagef("-direction: %v", err)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return clicore.Usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(weld) || math.IsInf(weld, 0) || weld < 0 {
			return clicore.Usagef("-weld must be >= 0 and finite, got %v", weld)
		}
		if math.IsNaN(shiftUV) || math.IsInf(shiftUV, 0) {
			return clicore.Usagef("-shift-uv must be finite, got %v", shiftUV)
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

		doc := MsymResult{
			JSONResult:         clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshsymmetry"},
			MeshSymmetryReport: rep,
		}
		doc.Diagnostics = mirrorBonesDiagnostics(args[0], rep.MirrorBonesReport)
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (direction=%s, offset=%.4g, tris=%d -> %d, snapped=%d%s)\n",
				rep.Output, rep.Direction, rep.Offset,
				rep.InputTriangles, rep.OutputTriangles,
				rep.CenterSnappedVerts, mirrorBonesNote(rep.MirrorBonesReport))
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
