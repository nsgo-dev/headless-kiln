package cliassemble3

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var RigcheckCommand = &cliassemble2.Command{
	Name:    "rigcheck",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "Audit game-engine rig/skinning integrity and optionally auto-repair vertex weights",
	Define:  defineRigCheck,
}

type rigcheckResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animbvh.RigCheckReport
}

func defineRigCheck(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		maxBones  int
		tolerance float64
		humanoid  bool
		strict    bool
		fix       bool
		out       string
		asJSON    bool
	)
	fs.IntVar(&maxBones, "max-bones", animbvh.DefaultRigCheckMaxBones, "maximum allowed bone count `N` (e.g. 64 for mobile, 128 for desktop)")
	fs.Float64Var(&tolerance, "tolerance", animbvh.DefaultRigCheckTolerance, "vertex weight sum normalization `tolerance`")
	fs.BoolVar(&humanoid, "humanoid", false, "warn when core humanoid bones are missing")
	fs.BoolVar(&strict, "strict", false, "exit non-zero when rig status is fail (for CI gating)")
	fs.BoolVar(&fix, "fix", false, "repair vertex skin weights and write the fixed .glb to -o")
	fs.StringVar(&out, "o", "", "output `file` (.glb) when -fix is set")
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
		if fix {
			if strings.TrimSpace(out) == "" {
				return clicore.Usagef("-fix requires -o <out.glb>")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		} else if strings.TrimSpace(out) != "" {
			return clicore.Usagef("-o requires -fix")
		}

		doc := rigcheckResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "rigcheck"},
			Input:      inPath,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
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

		var rep animbvh.RigCheckReport
		if fix {
			outBytes, fixRep, err := animbvh.FixRigGLB(data, opts)
			if err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(out, outBytes); err != nil {
				return fail(err)
			}
			doc.Output = out
			rep = fixRep
		} else {
			checkRep, err := animbvh.CheckRig(data, opts)
			if err != nil {
				return fail(err)
			}
			rep = checkRep
		}

		doc.RigCheckReport = &rep
		if strict && rep.Status == animbvh.RigCheckStatusFail {
			errCount := 0
			for _, iss := range rep.Issues {
				if iss.Severity == animbvh.RigCheckError {
					errCount++
				}
			}
			doc.Error = fmt.Sprintf("rigcheck failed with %d error issue(s)", errCount)
		}

		stdout := a.Stdout
		if err := report.Write(stdout, rigcheckRun(inPath, rep)); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		if !asJSON {
			printRigCheckReport(a, inPath, doc.Output, rep)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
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

func printRigCheckReport(a *cliassemble2.App, inPath, outPath string, rep animbvh.RigCheckReport) {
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
	if rep.Fixed != nil && outPath != "" {
		fmt.Fprintf(a.Stdout, "fixed: %s (primitives=%d, clamped=%d, merged=%d, normalized=%d, zero-assigned=%d, oor-clamped=%d)\n",
			outPath, rep.Fixed.RepairedPrimitives, rep.Fixed.ClampedWeights, rep.Fixed.MergedDuplicateSlots,
			rep.Fixed.NormalizedVertices, rep.Fixed.ZeroWeightAssigned, rep.Fixed.OutOfRangeClamped)
	}
	fmt.Fprintf(a.Stdout, "rigcheck %s: %s (skins=%d, joints=%d, skinned-primitives=%d, vertices=%d, max-influences=%d)\n",
		inPath, strings.ToUpper(string(rep.Status)), rep.Skins, rep.Joints,
		rep.SkinnedPrimitives, rep.SkinnedVertices, rep.MaxActiveInfluences)
}
