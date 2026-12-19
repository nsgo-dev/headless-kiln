package meshle

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/meshopt"
)

var MeshletsCommand = &clikit.Command{
	Name:    "meshlets",
	Args:    "<model.glb|.gltf>",
	Summary: "Split every triangle primitive into mesh-shader meshlets with bounding spheres and backface cones, optionally a Nanite-style cluster LOD DAG, in a <model>.meshlets.json sidecar",
	Define:  meshletsDefine,
}

type meshletsResult struct {
	clikit.Result
	authormeshdecimate.MeshletReport
}

func meshletsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdecimate.DefaultMeshletOptions()
	var (
		opts    = defaults
		outPath string
		colors  string
		asJSON  bool
	)
	fs.IntVar(&opts.MaxVertices, "max-vertices", defaults.MaxVertices, fmt.Sprintf("vertices per meshlet `N` (3-%d)", meshopt.MaxMeshletVertices))
	fs.IntVar(&opts.MaxTriangles, "max-triangles", defaults.MaxTriangles, fmt.Sprintf("triangles per meshlet `N`, a multiple of 4 (4-%d)", meshopt.MaxMeshletTriangles))
	fs.Float64Var(&opts.ConeWeight, "cone-weight", defaults.ConeWeight, "0-1: favour normal coherence (tighter culling cones) over spatial compactness")
	fs.BoolVar(&opts.LOD, "lod", false, "also build a cluster LOD DAG: groups simplified by half with locked borders, with per-cluster and parent errors for watertight cuts")
	fs.StringVar(&outPath, "o", "", "sidecar JSON `file` (default <model>.meshlets.json)")
	fs.StringVar(&colors, "colors", "", "also write a copy of the model coloured by meshlet to this GLB `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshlets takes one input model, got %d arguments", len(args))
		}
		if err := meshopt.ValidateMeshletLimits(opts.MaxVertices, opts.MaxTriangles); err != nil {
			return clikit.Usagef("%v", err)
		}
		if opts.ConeWeight < 0 || opts.ConeWeight > 1 {
			return clikit.Usagef("-cone-weight must be in [0, 1], got %g", opts.ConeWeight)
		}
		rep, err := authormeshdecimate.BuildMeshletsGLB(args[0], strings.TrimSpace(outPath), strings.TrimSpace(colors), opts)
		if err != nil {
			return err
		}
		doc := meshletsResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshlets"},
			MeshletReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d primitives, %d triangles, %d meshlets, fill v=%.0f%% t=%.0f%%, cone cutoff %.3f, %d cullable, radius mean %.4g max %.4g)\n",
				rep.Output, rep.Primitives, rep.Triangles, rep.Meshlets, rep.VertexFill*100, rep.TriangleFill*100,
				rep.ConeCutoff, rep.Cullable, rep.MeanRadius, rep.MaxRadius)
			if l := rep.LOD; l != nil {
				fmt.Fprintf(a.Stdout, "lod: %d clusters, %d groups, %d roots, triangles per level %v, max error %.4g\n",
					l.Clusters, l.Groups, l.Roots, l.LevelTriangles, l.MaxError)
			}
			if rep.Colors != "" {
				fmt.Fprintln(a.Stdout, rep.Colors)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
