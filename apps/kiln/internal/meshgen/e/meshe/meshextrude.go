package meshe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshextrudeCommand = &clikit.Command{
	Name:    "meshextrude",
	Args:    "<input.glb>",
	Summary: "Extrude individual GLB mesh faces along normals with optional inset tapering and greeble jitter",
	Define:  mextDefine,
}

type mextResult struct {
	clikit.Result
	authormeshfiretruck.MeshExtrudeReport
}

func mextDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshExtrudeOptions()
	var (
		distance float64
		inset    float64
		selStr   string
		minDot   float64
		ratio    float64
		jitter   float64
		seed     int64
		outPath  string
		asJSON   bool
	)

	fs.Float64Var(&distance, "distance", defaults.Distance, "base extrusion distance in `metres` along each face normal (non-zero; positive protrudes, negative recesses)")
	fs.Float64Var(&inset, "inset", defaults.Inset, "cap taper factor toward face centroid in `0..0.95` (0 straight prism, 0.5 frustum, 0.95 sharp spike)")
	fs.StringVar(&selStr, "select", defaults.Select, "face `filter`: all, up, down, sides, or random")
	fs.Float64Var(&minDot, "min-dot", defaults.MinDot, "world-Y normal alignment threshold in `0..1` for up/down selection")
	fs.Float64Var(&ratio, "ratio", defaults.Ratio, "fraction of triangles extruded in `0.01..1.0` when -select random")
	fs.Float64Var(&jitter, "jitter", defaults.Jitter, "seeded height variation factor in `0..1` (distance * (1 + uniform(-jitter, +jitter)))")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for -select random and -jitter")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshextrude takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshextrude needs -o <output.glb>")
		}
		if math.IsNaN(distance) || math.IsInf(distance, 0) || distance == 0 {
			return clikit.Usagef("-distance must be finite and non-zero, got %v", distance)
		}
		if math.IsNaN(inset) || math.IsInf(inset, 0) || inset < 0 || inset > 0.95 {
			return clikit.Usagef("-inset must be in [0, 0.95], got %v", inset)
		}
		sel, err := authormeshfiretruck.ParseMeshExtrudeSelect(selStr)
		if err != nil {
			return clikit.Usagef("-select: %v", err)
		}
		if math.IsNaN(minDot) || math.IsInf(minDot, 0) || minDot < 0 || minDot > 1 {
			return clikit.Usagef("-min-dot must be in [0, 1], got %v", minDot)
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0.01 || ratio > 1.0 {
			return clikit.Usagef("-ratio must be in [0.01, 1.0], got %v", ratio)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0 || jitter > 1 {
			return clikit.Usagef("-jitter must be in [0, 1], got %v", jitter)
		}

		opts := authormeshfiretruck.MeshExtrudeOptions{
			Distance: distance,
			Inset:    inset,
			Select:   sel,
			MinDot:   minDot,
			Ratio:    ratio,
			Jitter:   jitter,
			Seed:     seed,
		}

		rep, err := authormeshfiretruck.ExtrudeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mextResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshextrude"},
			MeshExtrudeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d->%d tris, %d extruded, %d unchanged, distance=%.4g, inset=%.4g, select=%s)\n",
				rep.Output, rep.PrimitivesProcessed, rep.TrianglesBefore, rep.TrianglesAfter,
				rep.FacesExtruded, rep.FacesUnchanged, rep.Distance, rep.Inset, rep.Select)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
