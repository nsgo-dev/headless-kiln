package meshta

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtangentsCommand = &clikit.Command{
	Name:    "meshtangents",
	Args:    "<input.glb>",
	Summary: "Compute MikkTSpace glTF 2.0 per-vertex TANGENT Vec4 attributes with handedness for normal-mapped GLB meshes",
	Define:  mtanDefine,
}

type mtanResult struct {
	clikit.Result
	authormeshchest.MeshTangentsReport
}

func mtanDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		angleWeight      bool
		flipHandedness   bool
		recomputeNormals bool
		overwrite        bool
		outPath          string
		asJSON           bool
	)

	fs.BoolVar(&angleWeight, "angle-weight", true, "compute MikkTSpace tangents (false weights Gram-Schmidt tangents by triangle area)")
	fs.BoolVar(&flipHandedness, "flip-handedness", false, "invert tangent handedness w (+1 <-> -1) for DirectX vs OpenGL normal-map conventions")
	fs.BoolVar(&recomputeNormals, "recompute-normals", false, "regenerate smooth angle-weighted vertex normals before computing tangents")
	fs.BoolVar(&overwrite, "overwrite", true, "recompute TANGENT on primitives that already have per-vertex tangents")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshtangents takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshtangents needs -o <output.glb>")
		}

		opts := authormeshchest.DefaultMeshTangentsOptions()
		opts.AngleWeight = angleWeight
		opts.FlipHandedness = flipHandedness
		opts.RecomputeNormals = recomputeNormals
		opts.Overwrite = overwrite

		rep, err := authormeshchest.ComputeMeshTangentsGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mtanResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshtangents"},
			MeshTangentsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d/%d prims updated, %d verts, +w=%d -w=%d fallback=%d, maxOrthoErr=%.3g)\n",
				rep.Output, rep.PrimitivesUpdated, rep.Primitives, rep.Vertices,
				rep.PosHanded, rep.NegHanded, rep.FallbackVertices, rep.MaxOrthoError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
