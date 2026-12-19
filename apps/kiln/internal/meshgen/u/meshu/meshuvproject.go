package meshu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshuvprojectCommand = &clikit.Command{
	Name:    "meshuvproject",
	Args:    "<input.glb>",
	Summary: "Project clean TEXCOORD_0 UVs (box, planar, cylindrical, or spherical) onto GLB meshes with optional tangent recomputation",
	Define:  muvpDefine,
}

type muvpResult struct {
	clikit.Result
	authormeshchest.MeshUVProjectReport
}

func muvpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshUVProjectOptions()
	var (
		modeStr           string
		axisStr           string
		scale             float64
		normalize         bool
		recomputeTangents bool
		outPath           string
		asJSON            bool
	)

	fs.StringVar(&modeStr, "mode", defaults.Mode, "UV projection `mode`: box, planar, cylindrical, or spherical")
	fs.StringVar(&axisStr, "axis", defaults.Axis, "primary projection `axis`: x, y, or z (used by planar, cylindrical, and spherical)")
	fs.Float64Var(&scale, "scale", defaults.Scale, "world-space UV tiling `scale` in tiles per metre (> 0)")
	fs.BoolVar(&normalize, "normalize", defaults.Normalize, "remap projected UVs into [0, 1]^2")
	fs.BoolVar(&recomputeTangents, "recompute-tangents", defaults.RecomputeTangents, "recompute per-vertex TANGENT attributes after projecting UVs")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshuvproject takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshuvproject needs -o <output.glb>")
		}
		mode, err := authormeshchest.ParseMeshUVProjectMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		axis, err := authormeshchest.ParseMeshUVProjectAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := authormeshchest.MeshUVProjectOptions{
			Mode:              mode,
			Axis:              axis,
			Scale:             scale,
			Normalize:         normalize,
			RecomputeTangents: recomputeTangents,
		}

		rep, err := authormeshchest.UVProjectMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := muvpResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshuvproject"},
			MeshUVProjectReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, verts %d->%d, %d tris, mode=%s, axis=%s, uv=[%.4g,%.4g]..[%.4g,%.4g])\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesBefore, rep.VerticesAfter, rep.Triangles,
				rep.Mode, rep.Axis, rep.UVMin[0], rep.UVMin[1], rep.UVMax[0], rep.UVMax[1])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
