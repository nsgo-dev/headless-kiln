package meshcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcreaseCommand = &clikit.Command{
	Name:    "meshcrease",
	Args:    "<input.glb>",
	Summary: "Split smoothing groups along sharp crease edges and compute weighted auto-smooth vertex normals",
	Define:  mcrsDefine,
}

type mcrsResult struct {
	clikit.Result
	authorcore.MeshCreaseReport
}

func mcrsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshCreaseOptions()
	var (
		angleDeg          float64
		weight            string
		preserveUVSeams   bool
		recomputeTangents bool
		outPath           string
		asJSON            bool
	)

	fs.Float64Var(&angleDeg, "angle", defaults.AngleDeg, "crease angle threshold in `degrees` (0..180; 0 flat, 180 fully smooth)")
	fs.StringVar(&weight, "weight", defaults.Weight, "normal weighting scheme inside each smoothing group (`area-angle`, `area`, or `uniform`)")
	fs.BoolVar(&preserveUVSeams, "preserve-uv-seams", defaults.PreserveUVSeams, "keep distinct vertices across UV seam boundaries when smoothing normals")
	fs.BoolVar(&recomputeTangents, "recompute-tangents", defaults.RecomputeTangents, "refresh per-vertex glTF TANGENT vectors when TANGENT is present")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshcrease takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshcrease needs -o <output.glb>")
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg < 0 || angleDeg > 180 {
			return clikit.Usagef("-angle must be finite and in [0, 180], got %v", angleDeg)
		}
		w := strings.ToLower(strings.TrimSpace(weight))
		switch w {
		case "area-angle", "area", "uniform":
		default:
			return clikit.Usagef("-weight must be area-angle, area, or uniform, got %q", weight)
		}

		opts := authorcore.MeshCreaseOptions{
			AngleDeg:          angleDeg,
			Weight:            w,
			PreserveUVSeams:   preserveUVSeams,
			RecomputeTangents: recomputeTangents,
		}

		rep, err := authorcore.CreaseMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrsResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshcrease"},
			MeshCreaseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, verts %d->%d, tris=%d, crease=%d, smooth=%d, angle=%.1f, weight=%s)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesBefore, rep.VerticesAfter,
				rep.Triangles, rep.CreaseEdges, rep.SmoothEdges, rep.AngleDeg, rep.Weight)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
