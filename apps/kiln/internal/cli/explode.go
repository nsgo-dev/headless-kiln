package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var explodeCommand = &command{
	name:    "explode",
	args:    "<input.glb>",
	summary: "Separate mesh islands or primitives into an exploded view for cage-free AO/normal baking and assembly inspection",
	define:  mexpDefine,
}

type mexpResult struct {
	result
	author.ExplodeReport
}

func mexpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		factor  float64
		axis    string
		by      string
		weldTol float64
		uniform bool
		outPath string
		asJSON  bool
	)

	fs.Float64Var(&factor, "factor", author.DefaultExplodeFactor, "explosion distance `multiplier` (>= 0)")
	fs.StringVar(&axis, "axis", string(author.ExplodeAxisRadial), "explosion direction `mode`: radial, x, y or z")
	fs.StringVar(&by, "by", string(author.ExplodeByIslands), "part partitioning `mode`: islands or primitives")
	fs.Float64Var(&weldTol, "weld-tol", author.DefaultExplodeWeldTol, "spatial weld tolerance in `metres` for island adjacency (> 0)")
	fs.BoolVar(&uniform, "uniform", false, "displace every part by a uniform distance (factor * globalDiag * 0.5)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("explode takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("explode needs -o <output.glb>")
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 {
			return usagef("-factor must be >= 0, got %v", factor)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return usagef("-weld-tol must be > 0, got %v", weldTol)
		}
		parsedAxis, err := author.ParseExplodeAxis(axis)
		if err != nil {
			return usagef("-axis: %v", err)
		}
		parsedBy, err := author.ParseExplodeBy(by)
		if err != nil {
			return usagef("-by: %v", err)
		}

		opts := author.DefaultExplodeOptions()
		opts.Factor = factor
		opts.Axis = parsedAxis
		opts.By = parsedBy
		opts.WeldTol = weldTol
		opts.Uniform = uniform

		rep, err := author.ExplodeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mexpResult{
			result:        result{Version: jsonVersion, Command: "explode"},
			ExplodeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d parts, %d verts, %d tris, axis=%s, by=%s, factor=%.4g, maxDisp=%.4g m)\n",
				rep.Output, rep.PartCount, rep.TotalVertices, rep.TotalTriangles,
				rep.Axis, rep.By, rep.Factor, rep.MaxDisplacement)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
