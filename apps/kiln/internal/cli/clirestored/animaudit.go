package clirestored

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
)

var animauditCommand = &cliassemble2.Command{
	Name:    "animaudit",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Inspect animation clips, keyframe budgets, constant tracks, quaternion health, loop seams, and bone coverage in a .glb",
	Define:  aaudDefine,
}

type aaudResult struct {
	clicore.JSONResult
	*animimport.AnimAuditReport
}

func aaudDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName    string
		maxKeys     int
		constantTol float64
		checkLoop   bool
		loopPosTol  float64
		loopRotTol  float64
		strict      bool
		asJSON      bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index to audit (default all clips)")
	fs.IntVar(&maxKeys, "max-keys", animimport.DefaultAnimAuditMaxKeys, "per-channel keyframe budget `threshold` before warning")
	fs.Float64Var(&constantTol, "constant-tol", animimport.DefaultAnimAuditConstantTol, "value `tolerance` for detecting constant/redundant channels")
	fs.BoolVar(&checkLoop, "check-loop", false, "warn when a clip's start and end poses differ by more than -loop-pos-tol or -loop-rot-tol, as kiln animstat -require-loop does")
	fs.Float64Var(&loopPosTol, "loop-pos-tol", animcore.DefaultLoopPosTol, "-check-loop: maximum translation loop-closure error in `metres`")
	fs.Float64Var(&loopRotTol, "loop-rot-tol", animcore.DefaultLoopRotTolDeg, "-check-loop: maximum rotation loop-closure error in `degrees`")
	fs.BoolVar(&strict, "strict", false, "exit non-zero when the audit fails (for CI gating)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animaudit takes one .glb file, got %d argument(s)", len(args))
		}
		if err := report.Validate(asJSON); err != nil {
			return clicore.Usagef("%v", err)
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animaudit", in)
		if err != nil {
			return err
		}
		defer done()
		if maxKeys < 1 {
			return clicore.Usagef("-max-keys must be >= 1, got %d", maxKeys)
		}
		if math.IsNaN(constantTol) || math.IsInf(constantTol, 0) || constantTol < 0 {
			return clicore.Usagef("-constant-tol must be finite and >= 0, got %g", constantTol)
		}
		for name, v := range map[string]float64{"loop-pos-tol": loopPosTol, "loop-rot-tol": loopRotTol} {
			if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
				return clicore.Usagef("-%s must be finite and > 0, got %g", name, v)
			}
			if clicore.FlagSet(fs, name) && !checkLoop {
				return clicore.Usagef("-%s needs -check-loop", name)
			}
		}

		doc := aaudResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animaudit"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animimport.AuditAnimGLB(src, animimport.AnimAuditOptions{
			Clip:              clipName,
			MaxKeysPerChannel: maxKeys,
			ConstantTol:       constantTol,
			CheckLoop:         checkLoop,
			LoopPosTol:        loopPosTol,
			LoopRotTolDeg:     loopRotTol,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimAuditReport = &rep
		if strict && !rep.Pass {
			errCount := 0
			for _, iss := range rep.Issues {
				if iss.Severity == "error" {
					errCount++
				}
			}
			doc.Error = fmt.Sprintf("animaudit failed with %d error issue(s)", errCount)
		}

		stdout := a.Stdout
		if err := report.Write(stdout, aaudRun(in, rep)); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		if !asJSON {
			aaudPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// aaudRun returns the audit's issues as a -report run; an issue names its clip and, for a channel, the node it animates.
func aaudRun(path string, rep animimport.AnimAuditReport) *clireport.Run {
	run := &clireport.Run{Command: "animaudit", Inputs: []string{path}, Describe: describeAnimAudit}
	for _, iss := range rep.Issues {
		f := clireport.Finding{Rule: iss.Code, Severity: iss.Severity, Message: iss.Message, File: path, Category: "animation"}
		if iss.Clip != "" {
			f.Logical = append(f.Logical, clireport.Logical{Name: iss.Clip, Kind: "object"})
		}
		if iss.NodeName != "" || iss.Channel >= 0 {
			l := clireport.Logical{Name: iss.NodeName, Kind: "object"}
			if iss.Channel >= 0 {
				l.FullyQualifiedName = fmt.Sprintf("channels[%d]", iss.Channel)
			}
			f.Logical = append(f.Logical, l)
		}
		run.Findings = append(run.Findings, f)
	}
	return run
}

func describeAnimAudit(code string) clireport.Rule {
	return clireport.Rule{Short: clireport.Humanize(code), Full: "kiln animaudit issue " + code + ": " + strings.ToLower(clireport.Humanize(code)) + " in an animation clip of the model."}
}

func aaudPrintReport(a *cliassemble2.App, rep animimport.AnimAuditReport) {
	if len(rep.Clips) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "CLIP\tDURATION\tFPS\tCHANNELS\tKEYS\tCONST\tNODES\tLOOP_POS\tLOOP_ROT\tROOT_DELTA")
		for _, c := range rep.Clips {
			name := c.Name
			if strings.TrimSpace(name) == "" {
				name = "(unnamed)"
			}
			fmt.Fprintf(tw, "%s\t%.3fs\t%.1f\t%d\t%d\t%d\t%d\t%.4fm\t%.2fdeg\t[%.3f,%.3f,%.3f]\n",
				name, c.Duration, c.EstimatedFPS, c.Channels, c.TotalKeyframes, c.ConstantChannels,
				c.AnimatedNodes, c.LoopMaxPosErr, c.LoopMaxRotErrDeg,
				c.RootDelta[0], c.RootDelta[1], c.RootDelta[2])
		}
		_ = tw.Flush()
	}

	if len(rep.Issues) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "SEVERITY\tCODE\tCLIP\tCHANNEL\tNODE\tMESSAGE")
		for _, iss := range rep.Issues {
			chStr := "-"
			if iss.Channel >= 0 {
				chStr = fmt.Sprintf("%d", iss.Channel)
			}
			nodeStr := iss.NodeName
			if nodeStr == "" {
				nodeStr = "-"
			}
			clipStr := iss.Clip
			if clipStr == "" {
				clipStr = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
				strings.ToUpper(iss.Severity), iss.Code, clipStr, chStr, nodeStr, iss.Message)
		}
		_ = tw.Flush()
	}

	verdict := "PASS"
	if !rep.Pass {
		verdict = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "animaudit %s: %s (clips=%d, skins=%d, joints=%d, channels=%d, keys=%d, constant=%d, issues=%d)\n",
		rep.Input, verdict, rep.ClipCount, rep.SkinCount, rep.JointCount,
		rep.TotalChannels, rep.TotalKeyframes, rep.ConstantChannels, len(rep.Issues))
}
