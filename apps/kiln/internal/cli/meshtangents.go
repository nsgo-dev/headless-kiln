package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshtangentsCommand = &command{
	name:    "meshtangents",
	args:    "<input.glb>",
	summary: "Compute orthogonalized glTF 2.0 per-vertex TANGENT Vec4 attributes with handedness for normal-mapped GLB meshes",
	define:  mtanDefine,
}

type mtanResult struct {
	result
	author.MeshTangentsReport
}

func mtanDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		angleWeight      bool
		flipHandedness   bool
		recomputeNormals bool
		overwrite        bool
		outPath          string
		asJSON           bool
	)

	fs.BoolVar(&angleWeight, "angle-weight", true, "weight per-triangle tangent contributions by vertex corner angle (false uses triangle area)")
	fs.BoolVar(&flipHandedness, "flip-handedness", false, "invert tangent handedness w (+1 <-> -1) for DirectX vs OpenGL normal-map conventions")
	fs.BoolVar(&recomputeNormals, "recompute-normals", false, "regenerate smooth angle-weighted vertex normals before computing tangents")
	fs.BoolVar(&overwrite, "overwrite", true, "recompute TANGENT on primitives that already have per-vertex tangents")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshtangents takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshtangents needs -o <output.glb>")
		}

		opts := author.DefaultMeshTangentsOptions()
		opts.AngleWeight = angleWeight
		opts.FlipHandedness = flipHandedness
		opts.RecomputeNormals = recomputeNormals
		opts.Overwrite = overwrite

		rep, err := author.ComputeMeshTangentsGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mtanResult{
			result:             result{Version: jsonVersion, Command: "meshtangents"},
			MeshTangentsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d/%d prims updated, %d verts, +w=%d -w=%d fallback=%d, maxOrthoErr=%.3g)\n",
				rep.Output, rep.PrimitivesUpdated, rep.Primitives, rep.Vertices,
				rep.PosHanded, rep.NegHanded, rep.FallbackVertices, rep.MaxOrthoError)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
