package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var rigcheckCommand = &command{
	name:    "rigcheck",
	args:    "<input.glb|.gltf>",
	summary: "Audit game-engine rig/skinning integrity and optionally auto-repair vertex weights",
	define:  defineRigCheck,
}

type rigcheckResult struct {
	result
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animbvh.RigCheckReport
}

func defineRigCheck(a *app, fs *flag.FlagSet) func(args []string) error {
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

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("rigcheck takes one .glb or .gltf file, got %d arguments", len(args))
		}
		inPath := args[0]
		ext := strings.ToLower(filepath.Ext(inPath))
		if ext != ".glb" && ext != ".gltf" {
			return usagef("rigcheck input %q must end with .glb or .gltf", inPath)
		}
		if maxBones < 1 {
			return usagef("-max-bones must be >= 1, got %d", maxBones)
		}
		if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance <= 0 {
			return usagef("-tolerance must be finite and > 0, got %g", tolerance)
		}
		if fix {
			if strings.TrimSpace(out) == "" {
				return usagef("-fix requires -o <out.glb>")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o %q must end with .glb", out)
			}
		} else if strings.TrimSpace(out) != "" {
			return usagef("-o requires -fix")
		}

		doc := rigcheckResult{
			result: result{Version: jsonVersion, Command: "rigcheck"},
			Input:  inPath,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		data, err := os.ReadFile(inPath)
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

		if !asJSON {
			printRigCheckReport(a, inPath, doc.Output, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func printRigCheckReport(a *app, inPath, outPath string, rep animbvh.RigCheckReport) {
	if len(rep.Issues) > 0 {
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "SEVERITY\tCODE\tCOUNT\tMESSAGE")
		for _, iss := range rep.Issues {
			fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", strings.ToUpper(string(iss.Severity)), iss.Code, iss.Count, iss.Message)
		}
		_ = tw.Flush()
	}
	if rep.HumanoidCoverage != nil {
		fmt.Fprintf(a.stdout, "humanoid: %d/%d core bones (%s, confidence %.2f)\n",
			rep.HumanoidCoverage.CoreMapped, rep.HumanoidCoverage.CoreTotal,
			rep.HumanoidCoverage.DetectedConvention, rep.HumanoidCoverage.Confidence)
	}
	if rep.Fixed != nil && outPath != "" {
		fmt.Fprintf(a.stdout, "fixed: %s (primitives=%d, clamped=%d, merged=%d, normalized=%d, zero-assigned=%d, oor-clamped=%d)\n",
			outPath, rep.Fixed.RepairedPrimitives, rep.Fixed.ClampedWeights, rep.Fixed.MergedDuplicateSlots,
			rep.Fixed.NormalizedVertices, rep.Fixed.ZeroWeightAssigned, rep.Fixed.OutOfRangeClamped)
	}
	fmt.Fprintf(a.stdout, "rigcheck %s: %s (skins=%d, joints=%d, skinned-primitives=%d, vertices=%d, max-influences=%d)\n",
		inPath, strings.ToUpper(string(rep.Status)), rep.Skins, rep.Joints,
		rep.SkinnedPrimitives, rep.SkinnedVertices, rep.MaxActiveInfluences)
}
