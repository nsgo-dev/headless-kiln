package meshi

import (
	"flag"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshinfoCommand = &clikit.Command{
	Name:    "meshinfo",
	Args:    "<input.glb>",
	Summary: "Inspect GLB geometry, topology, watertightness, UV bounds, surface area, volume, and game-asset budget gates",
	Define:  minfoDefine,
}

type minfoResult struct {
	clikit.Result
	authormeshlightmap.MeshInfoReport
}

func minfoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		maxTris           int
		maxVerts          int
		requireWatertight bool
		requireUVs        bool
		requireUnitUV     bool
		noNonManifold     bool
		asJSON            bool
	)

	fs.IntVar(&maxTris, "max-tris", 0, "fail if triangle count exceeds `N` (0 disables)")
	fs.IntVar(&maxVerts, "max-verts", 0, "fail if vertex count exceeds `N` (0 disables)")
	fs.BoolVar(&requireWatertight, "require-watertight", false, "fail if mesh is not watertight")
	fs.BoolVar(&requireUVs, "require-uvs", false, "fail if mesh has no UV coordinates")
	fs.BoolVar(&requireUnitUV, "require-unit-uv", false, "fail if any UV vertex lies outside [0, 1] x [0, 1]")
	fs.BoolVar(&noNonManifold, "no-nonmanifold", false, "fail if mesh has any non-manifold edges")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshinfo takes one input GLB file, got %d arguments", len(args))
		}
		if maxTris < 0 {
			return clikit.Usagef("-max-tris must be >= 0, got %d", maxTris)
		}
		if maxVerts < 0 {
			return clikit.Usagef("-max-verts must be >= 0, got %d", maxVerts)
		}

		opts := authormeshlightmap.DefaultMeshInfoOptions()
		opts.MaxTriangles = maxTris
		opts.MaxVertices = maxVerts
		opts.RequireWatertight = requireWatertight
		opts.RequireUVs = requireUVs
		opts.RequireUnitUV = requireUnitUV
		opts.NoNonManifold = noNonManifold

		rep, err := authormeshlightmap.InspectMeshGLB(args[0], opts)
		if err != nil {
			return err
		}

		doc := minfoResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshinfo"},
			MeshInfoReport: rep,
		}
		if !rep.Pass {
			doc.Error = "meshinfo check failed: " + strings.Join(rep.Violations, "; ")
		}

		if !asJSON {
			minfoPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func minfoPrintReport(a *clikit.IO, rep authormeshlightmap.MeshInfoReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "meshinfo: %s — %s (%d bytes)\n", status, rep.Input, rep.FileBytes)

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  Geometry:\tsubmeshes=%d\tverts=%d (unique %d)\ttris=%d (degenerate %d)\n",
		rep.Submeshes, rep.Vertices, rep.UniquePositions, rep.Triangles, rep.DegenerateTriangles)
	fmt.Fprintf(tw, "  Topology:\tedges=%d\tboundary=%d\tnon-manifold=%d\twatertight=%t\tcomponents=%d\n",
		rep.Edges, rep.BoundaryEdges, rep.NonManifoldEdges, rep.Watertight, rep.ConnectedComponents)
	fmt.Fprintf(tw, "  Bounds:\tmin=[%.4g %.4g %.4g]\tmax=[%.4g %.4g %.4g]\n",
		rep.Bounds.Min[0], rep.Bounds.Min[1], rep.Bounds.Min[2],
		rep.Bounds.Max[0], rep.Bounds.Max[1], rep.Bounds.Max[2])
	fmt.Fprintf(tw, "  Size/Center:\tsize=[%.4g %.4g %.4g]\tcenter=[%.4g %.4g %.4g]\n",
		rep.Bounds.Size[0], rep.Bounds.Size[1], rep.Bounds.Size[2],
		rep.Bounds.Center[0], rep.Bounds.Center[1], rep.Bounds.Center[2])
	fmt.Fprintf(tw, "  Metrics:\tarea=%.4g\tsignedVol=%.4g\tabsVol=%.4g\n",
		rep.SurfaceArea, rep.SignedVolume, rep.AbsVolume)
	fmt.Fprintf(tw, "  Attributes:\tnormals=%t\tuvs=%t (outOfUnitBox=%d)\tvcolors=%t\n",
		rep.HasNormals, rep.HasUVs, rep.UVOutOfUnitBox, rep.HasVertexColors)
	fmt.Fprintf(tw, "  Scene:\tmaterials=%d\ttextures=%d\tskins=%d\tanimations=%d\n",
		rep.Materials, rep.Textures, rep.Skins, rep.Animations)
	if len(rep.MaterialNames) > 0 {
		fmt.Fprintf(tw, "  Materials:\t%s\n", strings.Join(rep.MaterialNames, ", "))
	}
	_ = tw.Flush()

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.Stdout, "\nViolations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.Stdout, "  - %s\n", v)
		}
	}
}
