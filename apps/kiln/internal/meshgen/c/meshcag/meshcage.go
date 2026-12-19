package meshcag

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcageCommand = &clikit.Command{
	Name:    "meshcage",
	Args:    "<low.glb>",
	Summary: "Generate a topology-preserving smooth-normal baking cage for a low-poly GLB mesh",
	Define:  mcagDefine,
}

type mcagResult struct {
	clikit.Result
	authormeshcatapult.MeshCageReport
}

func mcagDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCageOptions()
	var (
		outPath          string
		highPath         string
		push             float64
		relative         bool
		margin           float64
		maxPush          float64
		smoothPasses     int
		recomputeNormals bool
		asJSON           bool
	)

	fs.StringVar(&outPath, "o", "", "output cage GLB `file` (required)")
	fs.StringVar(&highPath, "high", defaults.HighPath, "optional high-poly source GLB `file` for automatic envelope fitting")
	fs.Float64Var(&push, "push", defaults.Push, "base outward extrusion `distance` along welded smooth normals (>= 0)")
	fs.BoolVar(&relative, "relative", defaults.Relative, "scale -push by the low-poly bounding box diagonal")
	fs.Float64Var(&margin, "margin", defaults.Margin, "extra clearance `distance` beyond high-poly protrusions during auto-fit (>= 0)")
	fs.Float64Var(&maxPush, "max-push", defaults.MaxPush, "maximum per-vertex push `distance` in metres (0 disables clamping)")
	fs.IntVar(&smoothPasses, "smooth-passes", defaults.SmoothPasses, "Laplacian smoothing `passes` on per-vertex push scalar (0-16)")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth cage vertex normals after extrusion")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshcage takes one low-poly GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshcage needs -o <output.glb>")
		}
		if math.IsNaN(push) || math.IsInf(push, 0) || push < 0 {
			return clikit.Usagef("-push must be finite and >= 0, got %v", push)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return clikit.Usagef("-margin must be finite and >= 0, got %v", margin)
		}
		if math.IsNaN(maxPush) || math.IsInf(maxPush, 0) || maxPush < 0 {
			return clikit.Usagef("-max-push must be finite and >= 0, got %v", maxPush)
		}
		if smoothPasses < 0 || smoothPasses > 16 {
			return clikit.Usagef("-smooth-passes must be in [0, 16], got %d", smoothPasses)
		}

		opts := authormeshcatapult.MeshCageOptions{
			Push:             push,
			Relative:         relative,
			HighPath:         strings.TrimSpace(highPath),
			Margin:           margin,
			MaxPush:          maxPush,
			SmoothPasses:     smoothPasses,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshcatapult.BuildMeshCageGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mcagResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshcage"},
			MeshCageReport: rep,
		}
		if !asJSON {
			if rep.UsedHighPoly {
				fmt.Fprintf(a.Stdout, "%s (%d verts, %d tris, push=%.4g..%.4g avg=%.4g, enclosed=%d/%d)\n",
					rep.Output, rep.Vertices, rep.Triangles, rep.MinPush, rep.MaxPush, rep.AvgPush,
					rep.EnclosedHighVerts, rep.TotalHighVerts)
			} else {
				fmt.Fprintf(a.Stdout, "%s (%d verts, %d tris, push=%.4g..%.4g avg=%.4g)\n",
					rep.Output, rep.Vertices, rep.Triangles, rep.MinPush, rep.MaxPush, rep.AvgPush)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
