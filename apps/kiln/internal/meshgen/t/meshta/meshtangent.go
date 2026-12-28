package meshta

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtangentCommand = &clikit.Command{
	Name:    "meshtangent",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Compute MikkTSpace vertex tangents with bitangent handedness for normal-mapped GLB assets",
	Define:  mtanModDefine,
}

type mtanModResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshtelevision.MeshTangentReport
}

func mtanModDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshTangentOptions()
	var (
		weightMode       string
		flipHandedness   bool
		recomputeNormals bool
		uvChannel        int
		overwrite        bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&weightMode, "weight", defaults.WeightMode, "triangle tangent weighting `mode`: angle (MikkTSpace), area, or uniform")
	fs.BoolVar(&flipHandedness, "flip-handedness", defaults.FlipHandedness, "negate tangent handedness w (+1 <-> -1) for opposite bitangent sign conventions")
	fs.BoolVar(&recomputeNormals, "recalc-normals", defaults.RecomputeNormals, "recompute smooth angle-weighted vertex normals before tangent generation")
	fs.IntVar(&uvChannel, "channel", defaults.UVChannel, "UV attribute `channel` to derive tangents from (0 or 1)")
	fs.BoolVar(&overwrite, "overwrite", defaults.Overwrite, "recompute tangents on submeshes that already have them (false keeps the input's tangents)")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshtangent takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshtangent needs -o <output.glb>")
		}

		w := strings.ToLower(strings.TrimSpace(weightMode))
		switch w {
		case "angle", "area", "uniform":
		default:
			return clikit.Usagef("-weight must be angle, area, or uniform, got %q", weightMode)
		}
		if uvChannel != 0 && uvChannel != 1 {
			return clikit.Usagef("-channel must be 0 or 1, got %d", uvChannel)
		}

		opts := authormeshtelevision.DefaultMeshTangentOptions()
		opts.WeightMode = w
		opts.FlipHandedness = flipHandedness
		opts.RecomputeNormals = recomputeNormals
		opts.UVChannel = uvChannel
		opts.Overwrite = overwrite

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshtelevision.ComputeMeshTangentGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mtanModResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshtangent"},
			MeshTangentReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d submeshes, %d kept, %d verts, %d tris, weight=%s, uv=%d, +w=%d -w=%d degenUV=%d, avgOrthoErr=%.3g)\n",
				rep.Output, rep.Submeshes, rep.KeptSubmeshes, rep.Vertices, rep.Triangles,
				rep.WeightMode, rep.UVChannel, rep.RightHandedCount, rep.LeftHandedCount,
				rep.DegenerateUVCount, rep.AvgOrthogonalityError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
