package cmdm

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var ManifoldCommand = &clikit.Command{
	Name:    "manifold",
	Args:    "<input.glb>",
	Summary: "Audit mesh topology for manifoldness and watertightness, and optionally repair degenerate and duplicate triangles",
	Define:  mnfdDefine,
}

type mnfdResult struct {
	clikit.Result
	authormeshcolorbake.ManifoldReport
}

func mnfdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		weldTol float64
		minArea float64
		repair  bool
		strict  bool
		out     string
		asJSON  bool
	)
	fs.Float64Var(&weldTol, "weld-tol", authormeshcolorbake.DefaultManifoldWeldTol, "spatial quantization tolerance in `metres` for stitching split-normal and UV-seam vertices")
	fs.Float64Var(&minArea, "min-area", authormeshcolorbake.DefaultManifoldMinArea, "degenerate triangle area threshold in `m^2`")
	fs.BoolVar(&repair, "repair", false, "strip degenerate and duplicate triangles and NaN/Inf vertices when writing -o")
	fs.BoolVar(&strict, "strict", false, "exit non-zero if the mesh is not both watertight and manifold")
	fs.StringVar(&out, "o", "", "optional repaired output GLB `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("manifold takes one input .glb file, got %d arguments", len(args))
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol < 0 {
			return clikit.Usagef("-weld-tol must be >= 0 and finite, got %v", weldTol)
		}
		if math.IsNaN(minArea) || math.IsInf(minArea, 0) || minArea < 0 {
			return clikit.Usagef("-min-area must be >= 0 and finite, got %v", minArea)
		}

		outPath := strings.TrimSpace(out)
		repairSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "repair" {
				repairSet = true
			}
		})
		if repair && outPath == "" {
			return clikit.Usagef("-repair requires -o <out.glb>")
		}
		if outPath != "" {
			if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
				return clikit.Usagef("-o %q must end with .glb", outPath)
			}
			if !repairSet {
				repair = true
			}
		}

		inPath := args[0]
		opts := authormeshcolorbake.ManifoldOptions{
			WeldTol: weldTol,
			MinArea: minArea,
			Repair:  repair,
		}

		rep, err := authormeshcolorbake.AuditManifoldGLB(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := mnfdResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "manifold"},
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
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mnfdPrintReport(a *clikit.IO, rep authormeshcolorbake.ManifoldReport) {
	status := "OK"
	if !rep.Watertight || !rep.Manifold {
		status = "ISSUES"
	}
	fmt.Fprintf(a.Stdout,
		"%s %s (watertight=%t manifold=%t, verts=%d unique=%d nan=%d, tris=%d edges=%d, boundary=%d non-manifold=%d inconsistent=%d, degen=%d dups=%d, shells=%d euler=%d vol=%.6g)\n",
		status, rep.Input, rep.Watertight, rep.Manifold,
		rep.Vertices, rep.UniquePositions, rep.NaNVertices,
		rep.Triangles, rep.Edges,
		rep.BoundaryEdges, rep.NonManifoldEdges, rep.InconsistentEdges,
		rep.DegenerateTriangles, rep.DuplicateTriangles,
		rep.Shells, rep.EulerChar, rep.SignedVolume,
	)
	if rep.Output != "" {
		fmt.Fprintf(a.Stdout, "repaired: %s (removed-triangles=%d)\n", rep.Output, rep.RemovedTriangles)
	}
}
