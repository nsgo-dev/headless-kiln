package meshsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshshadowCommand = &clikit.Command{
	Name:    "meshshadow",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Generate a single-draw-call GPU shadow-caster and depth-prepass proxy GLB",
	Define:  mshdwDefine,
}

type mshdwResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshshrinkwrap.MeshShadowReport
}

func mshdwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshShadowOptions()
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

	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.Float64Var(&ratio, "ratio", defaults.Ratio, "target fraction of welded triangles to retain in (0, 1]")
	fs.IntVar(&targetTris, "target-tris", defaults.TargetTris, "explicit target triangle `count` (>= 0; overrides -ratio when > 0)")
	fs.IntVar(&minTris, "min-tris", defaults.MinTris, "minimum triangle `count` preserved during decimation (>= 1)")
	fs.Float64Var(&weld, "weld-tol", defaults.WeldEpsilon, "spatial vertex weld radius in `meters` (>= 0)")
	fs.Float64Var(&bias, "bias", defaults.Bias, "inward normal shadow `bias` in [-0.5, 0.5] (positive shrinks inward)")
	fs.IntVar(&minPartTris, "min-part-tris", defaults.MinPartTris, "drop loose connected parts with fewer than this many `triangles` (>= 0)")
	fs.StringVar(&material, "material", defaults.MaterialName, "single matte material `name` for the shadow proxy")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshshadow takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshshadow needs -o <output.glb>")
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 0 || ratio > 1.0 {
			return clikit.Usagef("-ratio must be in (0, 1], got %v", ratio)
		}
		if targetTris < 0 {
			return clikit.Usagef("-target-tris must be >= 0, got %d", targetTris)
		}
		if minTris < 1 {
			return clikit.Usagef("-min-tris must be >= 1, got %d", minTris)
		}
		if math.IsNaN(weld) || math.IsInf(weld, 0) || weld < 0 {
			return clikit.Usagef("-weld-tol must be finite and >= 0, got %v", weld)
		}
		if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < -0.5 || bias > 0.5 {
			return clikit.Usagef("-bias must be in [-0.5, 0.5], got %v", bias)
		}
		if minPartTris < 0 {
			return clikit.Usagef("-min-part-tris must be >= 0, got %d", minPartTris)
		}

		opts := authormeshshrinkwrap.MeshShadowOptions{
			Ratio:        ratio,
			TargetTris:   targetTris,
			MinTris:      minTris,
			WeldEpsilon:  weld,
			Bias:         bias,
			MinPartTris:  minPartTris,
			MaterialName: material,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshshrinkwrap.BuildMeshShadowGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mshdwResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshshadow"},
			MeshShadowReport: rep,
		}
		target := max(targetTris, minTris)
		if targetTris == 0 {
			target = max(int(math.Round(ratio*float64(rep.InputTriangles))), minTris)
		}
		if d := clikit.TargetMissed(args[0], rep.OutputTriangles, target, "drop small pieces with -min-part-tris, or rebuild the model as one surface with kiln remesh first"); d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (submeshes %d->%d, verts %d->%d [-%.1f%%], tris %d->%d [-%.1f%%], dropped=%d, bias=%.4g, %d->%d bytes)\n",
				rep.Output,
				rep.InputSubmeshes, rep.OutputSubmeshes,
				rep.InputVertices, rep.OutputVertices, rep.VertexReductionPct,
				rep.InputTriangles, rep.OutputTriangles, rep.TriangleReductionPct,
				rep.DroppedParts, rep.Bias,
				rep.InputBytes, rep.OutputBytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
