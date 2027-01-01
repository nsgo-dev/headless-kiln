package cliassemble3

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
)

var RigcheckCommand = &cliassemble2.Command{
	Name:    "rigcheck",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "Audit a rig's integrity and how it bends: turn every joint through its normal range, report each piece's bones and stretch, and fail solid pieces that bend and limbs that drag another along; kiln meshskinfix repairs the skin weights it finds broken",
	Define:  defineRigCheck,
}

type rigcheckResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	*animbvh.RigCheckReport
}

func defineRigCheck(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		maxBones  int
		tolerance float64
		humanoid  bool
		strict    bool
		asJSON    bool
	)
	fs.IntVar(&maxBones, "max-bones", animbvh.DefaultRigCheckMaxBones, "maximum allowed bone count `N` (e.g. 64 for mobile, 128 for desktop)")
	fs.Float64Var(&tolerance, "tolerance", animbvh.DefaultRigCheckTolerance, "vertex weight sum normalization `tolerance`")
	fs.BoolVar(&humanoid, "humanoid", false, "warn when core humanoid bones are missing")
	fs.BoolVar(&strict, "strict", false, "exit non-zero when rig status is fail (for CI gating)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("rigcheck takes one model file, got %d arguments", len(args))
		}
		if err := report.Validate(asJSON); err != nil {
			return clicore.Usagef("%v", err)
		}
		inPath := args[0]
		if !clicore.IsMeshModel(inPath) {
			return clicore.Usagef("rigcheck input %q must be a model file (%s)", inPath, clicore.ModelArgExts)
		}
		if maxBones < 1 {
			return clicore.Usagef("-max-bones must be >= 1, got %d", maxBones)
		}
		if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance <= 0 {
			return clicore.Usagef("-tolerance must be finite and > 0, got %g", tolerance)
		}

		doc := rigcheckResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "rigcheck"},
			Input:      inPath,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		data, err := climesh.ReadModelGLTF(inPath)
		if err != nil {
			return fail(err)
		}

		opts := animbvh.RigCheckOptions{
			MaxBones:  maxBones,
			Tolerance: tolerance,
			Humanoid:  humanoid,
			BaseDir:   filepath.Dir(inPath),
		}

		rep, err := animbvh.CheckRig(data, opts)
		if err != nil {
			return fail(err)
		}
		rigcheckPaint(inPath, &rep)
		fix := rigcheckFix(inPath, &rep)

		doc.RigCheckReport = &rep
		if strict && rep.Status == animbvh.RigCheckStatusFail {
			errCount := 0
			for _, iss := range rep.Issues {
				if iss.Severity == animbvh.RigCheckError {
					errCount++
				}
			}
			doc.Error = fmt.Sprintf("rigcheck failed with %d error issue(s)", errCount)
			if fix != "" {
				doc.Error += "; repair the skin weights with " + fix
			}
		}

		stdout := a.Stdout
		if err := report.Write(stdout, rigcheckRun(inPath, rep)); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		if !asJSON {
			printRigCheckReport(a, inPath, fix, rep)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// rigcheckPaint adds a warning to rep when a clip of the model at path pulls painted colours apart, which no weight is wrong for: a stripe painted across an armpit smears as the arm goes up.
func rigcheckPaint(path string, rep *animbvh.RigCheckReport) {
	// What keeps a model from loading or playing is among the issues already, or kiln check's to report.
	doc, err := climesh.LoadGLTFDocument(path)
	if err != nil {
		return
	}
	worst, seen, err := animclipedit.FindPaintedStretch(doc)
	if err != nil || !seen {
		return
	}
	rep.Add(animbvh.RigCheckIssue{
		Severity: animbvh.RigCheckWarn,
		Code:     "painted_edge_stretched",
		Count:    worst.Edges,
		Message:  fmt.Sprintf("clip %q pulls painted colours apart at %.2f s: %d edge(s) across them grow to over %d times their length, up to %.1f times at %.2f,%.2f,%.2f between %s", worst.Clip, worst.Time, worst.Edges, animclipedit.PaintedStretchLimit, worst.Ratio, worst.At[0], worst.At[1], worst.At[2], strings.Join(worst.Bones, " and ")),
		Fix:      "end the painted stripe clear of the fold, or make it a `band` of its own in the sculpt",
	})
}

// rigcheckFix sets the Fix of the issues kiln meshskinfix repairs in the model at path and returns the command, empty when there are none.
func rigcheckFix(path string, rep *animbvh.RigCheckReport) string {
	fix := ""
	for i := range rep.Issues {
		switch rep.Issues[i].Code {
		case "out_of_range_joint", "non_finite_weight", "negative_weight", "zero_weight_vertex", "unnormalized_weight", "duplicate_joint_slot":
			fix = "kiln meshskinfix " + path + " -o <fixed.glb>"
			rep.Issues[i].Fix = fix
		case "solid_piece_bends":
			rep.Issues[i].Fix = "kiln rig <the unskinned model>, which binds each solid piece to one bone, or -bind <piece>=<Bone> to move one"
		case "crossed_limb_weight":
			rep.Issues[i].Fix = "kiln rig <the unskinned model>, or build the sculpt again: both part limbs that only lie close together"
		}
	}
	return fix
}

// rigcheckRun returns the check's issues as a -report run; an issue counts the joints, weights or primitives it found, so its message carries the count.
func rigcheckRun(path string, rep animbvh.RigCheckReport) *clireport.Run {
	run := &clireport.Run{Command: "rigcheck", Inputs: []string{path}, Describe: describeRigCheck}
	for _, iss := range rep.Issues {
		run.Findings = append(run.Findings, clireport.Finding{Rule: iss.Code, Severity: string(iss.Severity), Message: iss.Message, File: path, Category: "rig"})
	}
	return run
}

func describeRigCheck(code string) clireport.Rule {
	return clireport.Rule{Short: clireport.Humanize(code), Full: "kiln rigcheck issue " + code + ": " + strings.ToLower(clireport.Humanize(code)) + " in the model's skins or skin weights."}
}

func printRigCheckReport(a *cliassemble2.App, inPath, fix string, rep animbvh.RigCheckReport) {
	if len(rep.Issues) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "SEVERITY\tCODE\tCOUNT\tMESSAGE")
		for _, iss := range rep.Issues {
			fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", strings.ToUpper(string(iss.Severity)), iss.Code, iss.Count, iss.Message)
		}
		_ = tw.Flush()
	}
	if rep.HumanoidCoverage != nil {
		fmt.Fprintf(a.Stdout, "humanoid: %d/%d core bones (%s, confidence %.2f)\n",
			rep.HumanoidCoverage.CoreMapped, rep.HumanoidCoverage.CoreTotal,
			rep.HumanoidCoverage.DetectedConvention, rep.HumanoidCoverage.Confidence)
	}
	for _, iss := range rep.Issues {
		if iss.Fix != "" && iss.Fix != fix {
			fmt.Fprintf(a.Stdout, "%s: %s\n", iss.Code, iss.Fix)
		}
	}
	if rep.PieceCount > 0 {
		what := "piece(s)"
		if rep.Jointed {
			what = "separate solid pieces"
		}
		how := "all rigid on one bone"
		if bending := rep.PieceCount - rep.RigidPieces; bending > 0 {
			how = fmt.Sprintf("%d rigid on one bone, %d bending: 99%% of the edges of each that bends stretch no more than %.0f%% as each joint turns through its normal range", rep.RigidPieces, bending, 100*rep.MaxStretch)
		}
		fmt.Fprintf(a.Stdout, "bend: %d %s, %s (-json lists the pieces)\n", rep.PieceCount, what, how)
	}
	if fix != "" {
		fmt.Fprintf(a.Stdout, "repair the skin weights with %s\n", fix)
	}
	fmt.Fprintf(a.Stdout, "rigcheck %s: %s (skins=%d, joints=%d, skinned-primitives=%d, vertices=%d, max-influences=%d)\n",
		inPath, strings.ToUpper(string(rep.Status)), rep.Skins, rep.Joints,
		rep.SkinnedPrimitives, rep.SkinnedVertices, rep.MaxActiveInfluences)
}
