package climatops

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var ExplodeCommand = &cliassemble2.Command{
	Name:    "explode",
	Args:    "<input.glb>",
	Summary: "Separate mesh islands or primitives into an exploded view for cage-free AO/normal baking and assembly inspection",
	Define:  mexpDefine,
}

type MexpResult struct {
	clicore.JSONResult
	authorbuild.ExplodeReport
}

func mexpDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		factor  float64
		axis    string
		by      string
		weldTol float64
		uniform bool
		outPath string
		asJSON  bool
	)

	fs.Float64Var(&factor, "factor", authorbuild.DefaultExplodeFactor, "explosion distance `multiplier` (>= 0)")
	fs.StringVar(&axis, "axis", string(authorbuild.ExplodeAxisRadial), "explosion direction `mode`: radial, x, y or z")
	fs.StringVar(&by, "by", string(authorbuild.ExplodeByIslands), "part partitioning `mode`: islands or primitives")
	fs.Float64Var(&weldTol, "weld-tol", authorbuild.DefaultExplodeWeldTol, "spatial weld tolerance in `metres` for island adjacency (> 0)")
	fs.BoolVar(&uniform, "uniform", false, "displace every part by a uniform distance (factor * globalDiag * 0.5)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("explode takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("explode needs -o <output.glb>")
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 {
			return clicore.Usagef("-factor must be >= 0, got %v", factor)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return clicore.Usagef("-weld-tol must be > 0, got %v", weldTol)
		}
		parsedAxis, err := authorbuild.ParseExplodeAxis(axis)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		parsedBy, err := authorbuild.ParseExplodeBy(by)
		if err != nil {
			return clicore.Usagef("-by: %v", err)
		}

		opts := authorbuild.DefaultExplodeOptions()
		opts.Factor = factor
		opts.Axis = parsedAxis
		opts.By = parsedBy
		opts.WeldTol = weldTol
		opts.Uniform = uniform

		rep, err := authorbuild.ExplodeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := MexpResult{
			JSONResult:    clicore.JSONResult{Version: clicore.JsonVersion, Command: "explode"},
			ExplodeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d parts, %d verts, %d tris, axis=%s, by=%s, factor=%.4g, maxDisp=%.4g m)\n",
				rep.Output, rep.PartCount, rep.TotalVertices, rep.TotalTriangles,
				rep.Axis, rep.By, rep.Factor, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
