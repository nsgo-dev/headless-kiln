package meshsk

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshskinfixCommand = &clikit.Command{
	Name:    "meshskinfix",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Clean, prune, limit per-vertex bone influences, repair out-of-range joints, and renormalize the skin weights of a rigged model, as kiln rigcheck finds them broken",
	Define:  mskfDefine,
}

type mskfResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshsplit.MeshSkinFixReport
}

func mskfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSkinFixOptions()
	var (
		prune         float64
		maxInfluences int
		fallbackJoint int
		sortDesc      bool
		quantize      int
		weightFormat  string
		outPath       string
		asJSON        bool
	)

	fs.Float64Var(&prune, "prune", defaults.PruneThreshold, "prune bone weights strictly below `threshold` in [0, 0.5]")
	fs.IntVar(&maxInfluences, "max-influences", defaults.MaxInfluences, "maximum bone influences per vertex in `[1, 4]`")
	fs.IntVar(&fallbackJoint, "fallback-joint", defaults.FallbackJoint, "fallback joint `index` (>= 0) assigned to zero-weight vertices")
	fs.BoolVar(&sortDesc, "sort", defaults.SortDescending, "sort each vertex's (joint, weight) pairs descending by weight")
	fs.IntVar(&quantize, "quantize", 0, "snap weights to whole steps of 1/`N` that still sum to 1 (0 disables, e.g. 255 for 8-bit)")
	fs.StringVar(&weightFormat, "weight-format", authormeshsplit.MeshSkinWeightFloat, "WEIGHTS_0 storage `format`: float, or normalized u8 or u16 summing exactly to 255 or 65535 per vertex, which also narrows JOINTS_0 to u8 when joint indices fit")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshskinfix takes one model file, got %d arguments", len(args))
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
		if quantize < 0 {
			return clikit.Usagef("-quantize must be >= 0, got %d", quantize)
		}
		switch weightFormat {
		case authormeshsplit.MeshSkinWeightFloat, authormeshsplit.MeshSkinWeightU8, authormeshsplit.MeshSkinWeightU16:
		default:
			return clikit.Usagef("-weight-format must be float, u8 or u16, got %q", weightFormat)
		}

		opts := authormeshsplit.MeshSkinFixOptions{
			PruneThreshold: prune,
			MaxInfluences:  maxInfluences,
			FallbackJoint:  fallbackJoint,
			SortDescending: sortDesc,
			Quantize:       quantize,
			WeightFormat:   weightFormat,
		}
		// A .gltf is read as it is, since the importers reject the broken weights this repairs.
		src, done := args[0], func() {}
		if !strings.EqualFold(filepath.Ext(src), ".gltf") {
			var err error
			if src, done, err = a.ModelGLB("meshskinfix", src); err != nil {
				return err
			}
		}
		defer done()
		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshsplit.FixMeshSkinGLB(src, model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Input, rep.Output = args[0], model.Path

		doc := mskfResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshskinfix"},
			MeshSkinFixReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d skinned primitives, %d vertices, %d unnormalized, %d zero-weight, %d out-of-range joints, %d pruned, max weight error %.2e -> %.2e)\n",
				rep.Output, rep.SkinnedPrimitives, rep.SkinnedVertices, rep.FixedUnnormalized,
				rep.FixedZeroWeight, rep.FixedOutOfRangeJoint, rep.PrunedWeights,
				rep.MaxWeightErrorBefore, rep.MaxWeightErrorAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
