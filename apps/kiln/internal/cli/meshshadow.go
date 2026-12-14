package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshshadowCommand = &command{
	name:    "meshshadow",
	args:    "<input.glb>",
	summary: "Generate a single-draw-call GPU shadow-caster and depth-prepass proxy GLB",
	define:  mshdwDefine,
}

type mshdwResult struct {
	result
	author.MeshShadowReport
}

func mshdwDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshShadowOptions()
	var (
		outPath     string
		ratio       float64
		targetTris  int
		minTris     int
		weld        float64
		bias        float64
		minPartTris int
		material    string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.Float64Var(&ratio, "ratio", defaults.Ratio, "target fraction of welded triangles to retain in (0, 1]")
	fs.IntVar(&targetTris, "target-tris", defaults.TargetTris, "explicit target triangle `count` (>= 0; overrides -ratio when > 0)")
	fs.IntVar(&minTris, "min-tris", defaults.MinTris, "minimum triangle `count` preserved during decimation (>= 1)")
	fs.Float64Var(&weld, "weld", defaults.WeldEpsilon, "spatial vertex weld radius in `meters` (>= 0)")
	fs.Float64Var(&bias, "bias", defaults.Bias, "inward normal shadow `bias` in [-0.5, 0.5] (positive shrinks inward)")
	fs.IntVar(&minPartTris, "min-part-tris", defaults.MinPartTris, "drop loose connected parts with fewer than this many `triangles` (>= 0)")
	fs.StringVar(&material, "material", defaults.MaterialName, "single matte material `name` for the shadow proxy")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshshadow takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshshadow needs -o <output.glb>")
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 0 || ratio > 1.0 {
			return usagef("-ratio must be in (0, 1], got %v", ratio)
		}
		if targetTris < 0 {
			return usagef("-target-tris must be >= 0, got %d", targetTris)
		}
		if minTris < 1 {
			return usagef("-min-tris must be >= 1, got %d", minTris)
		}
		if math.IsNaN(weld) || math.IsInf(weld, 0) || weld < 0 {
			return usagef("-weld must be finite and >= 0, got %v", weld)
		}
		if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < -0.5 || bias > 0.5 {
			return usagef("-bias must be in [-0.5, 0.5], got %v", bias)
		}
		if minPartTris < 0 {
			return usagef("-min-part-tris must be >= 0, got %d", minPartTris)
		}

		opts := author.MeshShadowOptions{
			Ratio:        ratio,
			TargetTris:   targetTris,
			MinTris:      minTris,
			WeldEpsilon:  weld,
			Bias:         bias,
			MinPartTris:  minPartTris,
			MaterialName: material,
		}

		rep, err := author.BuildMeshShadowGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mshdwResult{
			result:           result{Version: jsonVersion, Command: "meshshadow"},
			MeshShadowReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout,
				"%s (submeshes %d->%d, verts %d->%d [-%.1f%%], tris %d->%d [-%.1f%%], dropped=%d, bias=%.4g, %d->%d bytes)\n",
				rep.Output,
				rep.InputSubmeshes, rep.OutputSubmeshes,
				rep.InputVertices, rep.OutputVertices, rep.VertexReductionPct,
				rep.InputTriangles, rep.OutputTriangles, rep.TriangleReductionPct,
				rep.DroppedParts, rep.Bias,
				rep.InputBytes, rep.OutputBytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
