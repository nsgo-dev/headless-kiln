package meshsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshskinfixCommand = &clikit.Command{
	Name:    "meshskinfix",
	Args:    "<input.glb>",
	Summary: "Clean, prune, limit per-vertex bone influences, repair out-of-range joints, and renormalize skin weights in a rigged GLB",
	Define:  mskfDefine,
}

type mskfResult struct {
	clikit.Result
	authormeshsplit.MeshSkinFixReport
}

func mskfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSkinFixOptions()
	var (
		prune         float64
		maxInfluences int
		fallbackJoint int
		sortDesc      bool
		outPath       string
		asJSON        bool
	)

	fs.Float64Var(&prune, "prune", defaults.PruneThreshold, "prune bone weights strictly below `threshold` in [0, 0.5]")
	fs.IntVar(&maxInfluences, "max-influences", defaults.MaxInfluences, "maximum bone influences per vertex in `[1, 4]`")
	fs.IntVar(&fallbackJoint, "fallback-joint", defaults.FallbackJoint, "fallback joint `index` (>= 0) assigned to zero-weight vertices")
	fs.BoolVar(&sortDesc, "sort", defaults.SortDescending, "sort each vertex's (joint, weight) pairs descending by weight")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshskinfix takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshskinfix needs -o <output.glb>")
		}
		if math.IsNaN(prune) || math.IsInf(prune, 0) || prune < 0 || prune > 0.5 {
			return clikit.Usagef("-prune must be finite and in [0, 0.5], got %v", prune)
		}
		if maxInfluences < 1 || maxInfluences > 4 {
			return clikit.Usagef("-max-influences must be in [1, 4], got %d", maxInfluences)
		}
		if fallbackJoint < 0 || fallbackJoint > math.MaxUint16 {
			return clikit.Usagef("-fallback-joint must be in [0, %d], got %d", math.MaxUint16, fallbackJoint)
		}

		opts := authormeshsplit.MeshSkinFixOptions{
			PruneThreshold: prune,
			MaxInfluences:  maxInfluences,
			FallbackJoint:  fallbackJoint,
			SortDescending: sortDesc,
		}
		rep, err := authormeshsplit.FixMeshSkinGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mskfResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshskinfix"},
			MeshSkinFixReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d skinned primitives, %d vertices, %d unnormalized, %d zero-weight, %d out-of-range joints, %d pruned, max weight error %.2e -> %.2e)\n",
				rep.Output, rep.SkinnedPrimitives, rep.SkinnedVertices, rep.FixedUnnormalized,
				rep.FixedZeroWeight, rep.FixedOutOfRangeJoint, rep.PrunedWeights,
				rep.MaxWeightErrorBefore, rep.MaxWeightErrorAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
