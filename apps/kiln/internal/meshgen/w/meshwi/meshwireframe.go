package meshwi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwireframeCommand = &clikit.Command{
	Name:    "meshwireframe",
	Args:    "<input.glb>",
	Summary: "Convert GLB mesh edges into 3D polygonal wireframe struts and corner hubs",
	Define:  mwfrDefine,
}

type mwfrResult struct {
	clikit.Result
	authorsolidify.MeshWireframeReport
}

func mwfrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorsolidify.DefaultMeshWireframeOptions()
	var (
		radius       float64
		sides        int
		crease       float64
		boundaryOnly bool
		replace      bool
		hubs         bool
		outPath      string
		asJSON       bool
	)

	fs.Float64Var(&radius, "radius", defaults.Radius, "strut tube radius in `metres` (> 0)")
	fs.IntVar(&sides, "sides", defaults.Sides, "cross-section polygon `sides` per strut (3..24)")
	fs.Float64Var(&crease, "crease", defaults.CreaseAngleDeg, "minimum dihedral angle in `degrees` (0..180); skips flatter internal edges such as quad diagonals")
	fs.BoolVar(&boundaryOnly, "boundary-only", defaults.BoundaryOnly, "emit struts only on open boundary edges")
	fs.BoolVar(&replace, "replace", defaults.Replace, "replace original mesh faces with the wireframe cage (false overlays struts on original mesh)")
	fs.BoolVar(&hubs, "hubs", defaults.Hubs, "place octahedral joint hubs at active vertices to seal mitered corners")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshwireframe takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshwireframe needs -o <output.glb>")
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if sides < 3 || sides > 24 {
			return clikit.Usagef("-sides must be in [3, 24], got %d", sides)
		}
		if math.IsNaN(crease) || math.IsInf(crease, 0) || crease < 0 || crease > 180 {
			return clikit.Usagef("-crease must be finite and in [0, 180], got %v", crease)
		}

		opts := authorsolidify.MeshWireframeOptions{
			Radius:         radius,
			Sides:          sides,
			CreaseAngleDeg: crease,
			BoundaryOnly:   boundaryOnly,
			Replace:        replace,
			Hubs:           hubs,
		}

		rep, err := authorsolidify.WireframeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mwfrResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshwireframe"},
			MeshWireframeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d/%d edges, %d hubs, %d -> %d tris, radius=%.4g, sides=%d)\n",
				rep.Output, rep.PrimitivesProcessed, rep.EdgesEmitted, rep.EdgesTotal,
				rep.HubsEmitted, rep.TrianglesBefore, rep.TrianglesAfter, rep.Radius, rep.Sides)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
