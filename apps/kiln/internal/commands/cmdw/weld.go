package cmdw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var WeldCommand = &clikit.Command{
	Name:    "weld",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Weld coincident vertices by distance while preserving hard-edge normals and UV seams",
	Define:  mwldDefine,
}

type mwldResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshweld.WeldReport
}

func mwldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		dist           float64
		normalDeg      float64
		uvTol          float64
		ignoreUV       bool
		recalcNormals  bool
		recalcTangents bool
		mode           string
		keepDegen      bool
		outPath        string
		asJSON         bool
	)

	fs.Float64Var(&dist, "weld-tol", authormeshweld.DefaultWeldDistance, "spatial merge threshold in `meters` (>0)")
	fs.Float64Var(&normalDeg, "normal-angle", authormeshweld.DefaultWeldNormalDeg, "maximum normal angle difference in `degrees` (0-180; 180 ignores normals)")
	fs.Float64Var(&uvTol, "uv-tol", authormeshweld.DefaultWeldUVTol, "maximum UV distance to allow welding (`<0` ignores UVs)")
	fs.BoolVar(&ignoreUV, "ignore-uv", false, "weld vertices across UV seams regardless of -uv-tol")
	fs.BoolVar(&recalcNormals, "recalc-normals", false, "recompute area-weighted smooth normals after welding")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after welding")
	fs.StringVar(&mode, "mode", authormeshweld.WeldModeAll, "Blender Weld `mode`: all merges every vertex pair within -weld-tol, connected merges only the ends of edges shorter than -weld-tol so touching shells stay apart")
	fs.BoolVar(&keepDegen, "keep-degenerates", false, "keep the triangles welding collapses instead of dropping them, so the triangle count and order stay as they were")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("weld takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("-o output GLB path is required")
		}
		if math.IsNaN(dist) || math.IsInf(dist, 0) || dist <= 0 {
			return clikit.Usagef("-weld-tol must be > 0, got %v", dist)
		}
		if math.IsNaN(normalDeg) || math.IsInf(normalDeg, 0) || normalDeg < 0 || normalDeg > 180 {
			return clikit.Usagef("-normal-angle must be in [0, 180], got %v", normalDeg)
		}
		if math.IsNaN(uvTol) || math.IsInf(uvTol, 0) {
			return clikit.Usagef("-uv-tol must be finite, got %v", uvTol)
		}
		if mode != authormeshweld.WeldModeAll && mode != authormeshweld.WeldModeConnected {
			return clikit.Usagef("-mode must be all or connected, got %q", mode)
		}

		opts := authormeshweld.WeldOptions{
			Distance:        dist,
			NormalDeg:       normalDeg,
			UVTol:           uvTol,
			IgnoreUV:        ignoreUV,
			RecalcNormals:   recalcNormals,
			RecalcTangents:  recalcTangents,
			Mode:            mode,
			KeepDegenerates: keepDegen,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshweld.WeldMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mwldResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "weld"},
			WeldReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "weld %s -> %s: verts %d->%d (merged %d, %.1f%%), tris %d->%d (degen %d)\n",
				rep.Input, rep.Output,
				rep.VerticesBefore, rep.VerticesAfter, rep.VerticesMerged, rep.ReductionPct,
				rep.TrianglesBefore, rep.TrianglesAfter, rep.DegeneratesRemoved)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
