package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var manifoldCommand = &command{
	name:    "manifold",
	args:    "<input.glb>",
	summary: "Audit mesh topology for manifoldness and watertightness, and optionally repair degenerate and duplicate triangles",
	define:  mnfdDefine,
}

type mnfdResult struct {
	result
	author.ManifoldReport
}

func mnfdDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		weldTol float64
		minArea float64
		repair  bool
		strict  bool
		out     string
		asJSON  bool
	)
	fs.Float64Var(&weldTol, "weld-tol", author.DefaultManifoldWeldTol, "spatial quantization tolerance in `metres` for stitching split-normal and UV-seam vertices")
	fs.Float64Var(&minArea, "min-area", author.DefaultManifoldMinArea, "degenerate triangle area threshold in `m^2`")
	fs.BoolVar(&repair, "repair", false, "strip degenerate and duplicate triangles and NaN/Inf vertices when writing -o")
	fs.BoolVar(&strict, "strict", false, "exit non-zero if the mesh is not both watertight and manifold")
	fs.StringVar(&out, "o", "", "optional repaired output GLB `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("manifold takes one input .glb file, got %d arguments", len(args))
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol < 0 {
			return usagef("-weld-tol must be >= 0 and finite, got %v", weldTol)
		}
		if math.IsNaN(minArea) || math.IsInf(minArea, 0) || minArea < 0 {
			return usagef("-min-area must be >= 0 and finite, got %v", minArea)
		}

		outPath := strings.TrimSpace(out)
		repairSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "repair" {
				repairSet = true
			}
		})
		if repair && outPath == "" {
			return usagef("-repair requires -o <out.glb>")
		}
		if outPath != "" {
			if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
				return usagef("-o %q must end with .glb", outPath)
			}
			if !repairSet {
				repair = true
			}
		}

		inPath := args[0]
		opts := author.ManifoldOptions{
			WeldTol: weldTol,
			MinArea: minArea,
			Repair:  repair,
		}

		rep, err := author.AuditManifoldGLB(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := mnfdResult{
			result:         result{Version: jsonVersion, Command: "manifold"},
			ManifoldReport: rep,
		}
		if strict && (!rep.Watertight || !rep.Manifold) {
			doc.Error = fmt.Sprintf(
				"manifold check failed: watertight=%t manifold=%t (boundary=%d non-manifold=%d inconsistent=%d degen=%d dups=%d nan=%d)",
				rep.Watertight, rep.Manifold, rep.BoundaryEdges, rep.NonManifoldEdges,
				rep.InconsistentEdges, rep.DegenerateTriangles, rep.DuplicateTriangles, rep.NaNVertices,
			)
		}

		if !asJSON {
			mnfdPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func mnfdPrintReport(a *app, rep author.ManifoldReport) {
	status := "OK"
	if !rep.Watertight || !rep.Manifold {
		status = "ISSUES"
	}
	fmt.Fprintf(a.stdout,
		"%s %s (watertight=%t manifold=%t, verts=%d unique=%d nan=%d, tris=%d edges=%d, boundary=%d non-manifold=%d inconsistent=%d, degen=%d dups=%d, shells=%d euler=%d vol=%.6g)\n",
		status, rep.Input, rep.Watertight, rep.Manifold,
		rep.Vertices, rep.UniquePositions, rep.NaNVertices,
		rep.Triangles, rep.Edges,
		rep.BoundaryEdges, rep.NonManifoldEdges, rep.InconsistentEdges,
		rep.DegenerateTriangles, rep.DuplicateTriangles,
		rep.Shells, rep.EulerChar, rep.SignedVolume,
	)
	if rep.Output != "" {
		fmt.Fprintf(a.stdout, "repaired: %s (removed-triangles=%d)\n", rep.Output, rep.RemovedTriangles)
	}
}
