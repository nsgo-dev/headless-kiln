package meshsl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsliceCommand = &clikit.Command{
	Name:    "meshslice",
	Args:    "<input.glb>",
	Summary: "Bisect a GLB mesh along an axis or custom plane with optional cut-face capping and half separation",
	Define:  mslcDefine,
}

type mslcResult struct {
	clikit.Result
	authorcore.MeshSliceReport
}

func mslcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshSliceOptions()
	var (
		axisStr          string
		normalStr        string
		offset           float64
		keepStr          string
		gap              float64
		capCut           bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&axisStr, "axis", defaults.Axis, "cutting plane normal `axis`: x, y, z or custom (case-insensitive)")
	fs.StringVar(&normalStr, "normal", "", "custom cutting plane normal as `nx,ny,nz` (normalized automatically; implies -axis custom)")
	fs.Float64Var(&offset, "offset", defaults.Offset, "signed plane `offset` along the plane normal in metres")
	fs.StringVar(&keepStr, "keep", defaults.Keep, "which `half` to keep: above, below or both")
	fs.Float64Var(&gap, "gap", defaults.Gap, "separation `gap` (>= 0) along +/-normal when -keep both")
	fs.BoolVar(&capCut, "cap", defaults.Cap, "cap closed cut-plane cross-section loops with outward normals and planar UVs")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute vertex normals after slicing")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshslice takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshslice needs -o <output.glb>")
		}

		axis, err := authorcore.ParseMeshSliceAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		keep, err := authorcore.ParseMeshSliceKeep(keepStr)
		if err != nil {
			return clikit.Usagef("-keep: %v", err)
		}

		var normal [3]float64
		if strings.TrimSpace(normalStr) != "" {
			parsed, err := authorcore.ParseMeshSliceNormal(normalStr)
			if err != nil {
				return clikit.Usagef("-normal: %v", err)
			}
			normal = parsed
			axis = "custom"
		} else if axis == "custom" {
			return clikit.Usagef("-axis custom requires -normal nx,ny,nz")
		}

		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return clikit.Usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < 0 {
			return clikit.Usagef("-gap must be finite and >= 0, got %v", gap)
		}

		opts := authorcore.MeshSliceOptions{
			Axis:             axis,
			Normal:           normal,
			Offset:           offset,
			Keep:             keep,
			Gap:              gap,
			Cap:              capCut,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authorcore.SliceMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mslcResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshslice"},
			MeshSliceReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d -> %d tris, %d split, %d cap, %d loops, keep=%s, axis=%s, offset=%.4g, gap=%.4g)\n",
				rep.Output, rep.InputTriangles, rep.OutputTriangles, rep.SplitTriangles,
				rep.CapTriangles, rep.CutLoops, rep.Keep, rep.Axis, rep.Offset, rep.Gap)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
