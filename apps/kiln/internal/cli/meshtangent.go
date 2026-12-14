package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshtangentCommand = &command{
	name:    "meshtangent",
	args:    "<input.glb>",
	summary: "Compute Gram-Schmidt orthogonalized vertex tangents with bitangent handedness for normal-mapped GLB assets",
	define:  mtanModDefine,
}

type mtanModResult struct {
	result
	author.MeshTangentReport
}

func mtanModDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshTangentOptions()
	var (
		weightMode       string
		flipHandedness   bool
		recomputeNormals bool
		uvChannel        int
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&weightMode, "weight", defaults.WeightMode, "triangle tangent weighting `mode`: angle, area, or uniform")
	fs.BoolVar(&flipHandedness, "flip-handedness", defaults.FlipHandedness, "negate tangent handedness w (+1 <-> -1) for opposite bitangent sign conventions")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth angle-weighted vertex normals before tangent generation")
	fs.IntVar(&uvChannel, "uv-channel", defaults.UVChannel, "UV attribute `channel` to derive tangents from (0 or 1)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshtangent takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshtangent needs -o <output.glb>")
		}

		w := strings.ToLower(strings.TrimSpace(weightMode))
		switch w {
		case "angle", "area", "uniform":
		default:
			return usagef("-weight must be angle, area, or uniform, got %q", weightMode)
		}
		if uvChannel != 0 && uvChannel != 1 {
			return usagef("-uv-channel must be 0 or 1, got %d", uvChannel)
		}

		opts := author.DefaultMeshTangentOptions()
		opts.WeightMode = w
		opts.FlipHandedness = flipHandedness
		opts.RecomputeNormals = recomputeNormals
		opts.UVChannel = uvChannel

		rep, err := author.ComputeMeshTangentGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mtanModResult{
			result:            result{Version: jsonVersion, Command: "meshtangent"},
			MeshTangentReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d submeshes, %d verts, %d tris, weight=%s, uv=%d, +w=%d -w=%d degenUV=%d, avgOrthoErr=%.3g)\n",
				rep.Output, rep.Submeshes, rep.Vertices, rep.Triangles,
				rep.WeightMode, rep.UVChannel, rep.RightHandedCount, rep.LeftHandedCount,
				rep.DegenerateUVCount, rep.AvgOrthogonalityError)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
