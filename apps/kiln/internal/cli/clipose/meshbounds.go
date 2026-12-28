package clipose

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var MeshboundsCommand = &cliassemble2.Command{
	Name:    "meshbounds",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Analyze tight AABB, bounding sphere, PCA OBB, capsule footprint, surface area, and signed volume of a GLB mesh",
	Define:  mbndDefine,
}

type MbndResult struct {
	clicore.JSONResult
	authorsolidify.MeshBoundsReport
}

func mbndDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		perPrimitive    bool
		groundTol       float64
		maxExtent       float64
		maxRadius       float64
		requireGrounded bool
		asJSON          bool
	)

	fs.BoolVar(&perPrimitive, "per-primitive", false, "include per-primitive bounds, sphere, surface area, and signed volume")
	fs.Float64Var(&groundTol, "ground-tol", 1e-3, "maximum |minY| distance in `metres` considered grounded")
	fs.Float64Var(&maxExtent, "max-extent", 0, "fail if any AABB dimension exceeds this limit in `metres` (0 disables)")
	fs.Float64Var(&maxRadius, "max-radius", 0, "fail if bounding sphere radius exceeds this limit in `metres` (0 disables)")
	fs.BoolVar(&requireGrounded, "require-grounded", false, "fail if |minY| exceeds -ground-tol")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshbounds takes one input GLB file, got %d arguments", len(args))
		}
		if math.IsNaN(groundTol) || math.IsInf(groundTol, 0) || groundTol < 0 {
			return clicore.Usagef("-ground-tol must be finite and >= 0, got %v", groundTol)
		}
		if math.IsNaN(maxExtent) || math.IsInf(maxExtent, 0) || maxExtent < 0 {
			return clicore.Usagef("-max-extent must be finite and >= 0, got %v", maxExtent)
		}
		if math.IsNaN(maxRadius) || math.IsInf(maxRadius, 0) || maxRadius < 0 {
			return clicore.Usagef("-max-radius must be finite and >= 0, got %v", maxRadius)
		}

		opts := authorsolidify.DefaultMeshBoundsOptions()
		opts.PerPrimitive = perPrimitive
		opts.GroundTol = groundTol
		opts.MaxExtent = maxExtent
		opts.MaxRadius = maxRadius
		opts.RequireGrounded = requireGrounded

		rep, err := authorsolidify.AnalyzeMeshBoundsGLB(args[0], opts)
		if err != nil {
			return err
		}

		doc := MbndResult{
			JSONResult:       clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshbounds"},
			MeshBoundsReport: rep,
		}
		if !rep.Pass {
			doc.Error = "bounds check failed: " + strings.Join(rep.Violations, "; ")
		}

		if !asJSON {
			mbndPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func mbndPrintReport(a *cliassemble2.App, rep authorsolidify.MeshBoundsReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "meshbounds: %s — %s (%d verts, %d tris, %d prims)\n",
		status, rep.Input, rep.VertexCount, rep.TriangleCount, rep.PrimitiveCount)

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  AABB min:\t[%.4g %.4g %.4g]\tmax:\t[%.4g %.4g %.4g]\n",
		rep.Min[0], rep.Min[1], rep.Min[2], rep.Max[0], rep.Max[1], rep.Max[2])
	fmt.Fprintf(tw, "  AABB size:\t[%.4g %.4g %.4g]\tcenter:\t[%.4g %.4g %.4g]\n",
		rep.Size[0], rep.Size[1], rep.Size[2], rep.Center[0], rep.Center[1], rep.Center[2])
	fmt.Fprintf(tw, "  AABB diag:\t%.4g\tvolume:\t%.4g\tgrounded: %t\n",
		rep.Diagonal, rep.AABBVolume, rep.Grounded)
	fmt.Fprintf(tw, "  Sphere:\tcenter=[%.4g %.4g %.4g]\tradius:\t%.4g\n",
		rep.Sphere.Center[0], rep.Sphere.Center[1], rep.Sphere.Center[2], rep.Sphere.Radius)
	fmt.Fprintf(tw, "  OBB:\textents=[%.4g %.4g %.4g]\tvolume:\t%.4g\tfill: %.3f\n",
		rep.OBB.Extents[0], rep.OBB.Extents[1], rep.OBB.Extents[2], rep.OBB.Volume, rep.OBB.FillRatio)
	fmt.Fprintf(tw, "  Nav/Capsule:\tfootprintR=%.4g\tarea=%.4g\tcapsuleR=%.4g\tcapsuleH=%.4g\n",
		rep.FootprintRadius, rep.FootprintArea, rep.CapsuleRadius, rep.CapsuleHeight)
	fmt.Fprintf(tw, "  Mass props:\tsurfaceArea=%.4g\tsignedVol=%.4g\tcentroid=[%.4g %.4g %.4g]\n",
		rep.SurfaceArea, rep.SignedVolume,
		rep.VolumeCentroid[0], rep.VolumeCentroid[1], rep.VolumeCentroid[2])
	_ = tw.Flush()

	if len(rep.Primitives) > 0 {
		ptw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(ptw, "\nPRIM\tOBJECT\tMATERIAL\tVERTS\tTRIS\tSIZE\tRADIUS\tAREA\tVOLUME")
		for _, p := range rep.Primitives {
			fmt.Fprintf(ptw, "%d\t%s\t%s\t%d\t%d\t[%.4g %.4g %.4g]\t%.4g\t%.4g\t%.4g\n",
				p.Index, p.Object, p.Material, p.VertexCount, p.TriangleCount,
				p.Size[0], p.Size[1], p.Size[2], p.Sphere.Radius, p.SurfaceArea, p.SignedVolume)
		}
		_ = ptw.Flush()
	}

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.Stdout, "\nViolations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.Stdout, "  - %s\n", v)
		}
	}
}
