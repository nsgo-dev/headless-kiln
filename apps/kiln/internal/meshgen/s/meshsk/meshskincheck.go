package meshsk

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshskincheckCommand = &clikit.Command{
	Name:    "meshskincheck",
	Args:    "<input.glb>",
	Summary: "Validate rigged GLB bone weights, joint index bounds, influence counts, unused joints, and GPU skinning joint budgets",
	Define:  mskcDefine,
}

type mskcResult struct {
	clikit.Result
	authormeshsplit.MeshSkinCheckReport
}

func mskcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSkinCheckOptions()
	var (
		tolerance     float64
		maxJoints     int
		requireSkin   bool
		strictWeights bool
		asJSON        bool
	)

	fs.Float64Var(&tolerance, "tolerance", defaults.Tolerance, "maximum allowed |sum(weights) - 1.0| per skinned vertex")
	fs.IntVar(&maxJoints, "max-joints", defaults.MaxJoints, "fail if total joint count exceeds `N` (0 disables)")
	fs.BoolVar(&requireSkin, "require-skin", defaults.RequireSkin, "fail if the GLB has no skins")
	fs.BoolVar(&strictWeights, "strict-weights", defaults.StrictWeights, "fail on unnormalized, zero, negative, NaN weights or out-of-range joint indices")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshskincheck takes one input GLB file, got %d arguments", len(args))
		}
		if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance <= 0 {
			return clikit.Usagef("-tolerance must be finite and > 0, got %v", tolerance)
		}
		if maxJoints < 0 {
			return clikit.Usagef("-max-joints must be >= 0, got %d", maxJoints)
		}

		opts := authormeshsplit.MeshSkinCheckOptions{
			Tolerance:     tolerance,
			MaxJoints:     maxJoints,
			RequireSkin:   requireSkin,
			StrictWeights: strictWeights,
		}

		rep, err := authormeshsplit.CheckMeshSkinGLB(args[0], opts)
		if err != nil {
			return err
		}

		doc := mskcResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshskincheck"},
			MeshSkinCheckReport: rep,
		}
		if !rep.Pass {
			doc.Error = "meshskincheck failed: " + strings.Join(rep.Violations, "; ")
		}

		if !asJSON {
			mskcPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mskcPrintReport(a *clikit.IO, rep authormeshsplit.MeshSkinCheckReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "meshskincheck: %s — %s (%d bytes)\n", status, rep.Input, rep.FileBytes)

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  Rig:\tskins=%d\tjoints=%d (used %d, unused %d)\n",
		rep.SkinCount, rep.TotalJoints, rep.UsedJoints, rep.UnusedJoints)
	fmt.Fprintf(tw, "  Primitives:\tskinned=%d (verts %d)\tunskinned=%d\n",
		rep.SkinnedPrimitives, rep.SkinnedVertices, rep.UnskinnedPrimitives)
	fmt.Fprintf(tw, "  Weights:\tunnormalized=%d\tzero=%d\tnegative=%d\tnan=%d\toutOfRangeJoints=%d\n",
		rep.UnnormalizedVertices, rep.ZeroWeightVertices, rep.NegativeWeightVertices, rep.NaNWeightVertices, rep.OutOfRangeJointVerts)
	fmt.Fprintf(tw, "  Influences:\tmaxSumErr=%.6g\tmaxPerVert=%d\tavgPerVert=%.2f\n",
		rep.MaxWeightSumError, rep.MaxInfluencesPerVert, rep.AvgInfluencesPerVert)
	if len(rep.JointNames) > 0 {
		fmt.Fprintf(tw, "  Joints:\t%s\n", strings.Join(rep.JointNames, ", "))
	}
	_ = tw.Flush()

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.Stdout, "\nViolations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.Stdout, "  - %s\n", v)
		}
	}
}
