package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"
)

var animauditCommand = &command{
	name:    "animaudit",
	args:    "<input.glb>",
	summary: "Inspect animation clips, keyframe budgets, constant tracks, quaternion health, loop seams, and bone coverage in a .glb",
	define:  aaudDefine,
}

type aaudResult struct {
	result
	*animimport.AnimAuditReport
}

func aaudDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName    string
		maxKeys     int
		constantTol float64
		checkLoop   bool
		strict      bool
		asJSON      bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` to audit (default all clips)")
	fs.IntVar(&maxKeys, "max-keys", animimport.DefaultAnimAuditMaxKeys, "per-channel keyframe budget `threshold` before warning")
	fs.Float64Var(&constantTol, "constant-tol", animimport.DefaultAnimAuditConstantTol, "value `tolerance` for detecting constant/redundant channels")
	fs.BoolVar(&checkLoop, "check-loop", false, "warn when start/end loop seam exceeds 0.01 m or 2.0 deg")
	fs.BoolVar(&strict, "strict", false, "exit non-zero when the audit fails (for CI gating)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animaudit takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animaudit input %q must be a .glb file", in)
		}
		if maxKeys < 1 {
			return usagef("-max-keys must be >= 1, got %d", maxKeys)
		}
		if math.IsNaN(constantTol) || math.IsInf(constantTol, 0) || constantTol < 0 {
			return usagef("-constant-tol must be finite and >= 0, got %g", constantTol)
		}

		doc := aaudResult{
			result: result{Version: jsonVersion, Command: "animaudit"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animimport.AuditAnimGLB(in, animimport.AnimAuditOptions{
			Clip:              clipName,
			MaxKeysPerChannel: maxKeys,
			ConstantTol:       constantTol,
			CheckLoop:         checkLoop,
		})
		if err != nil {
			return fail(err)
		}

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

		if !asJSON {
			aaudPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func aaudPrintReport(a *app, rep animimport.AnimAuditReport) {
	if len(rep.Clips) > 0 {
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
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
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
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
	fmt.Fprintf(a.stdout, "animaudit %s: %s (clips=%d, skins=%d, joints=%d, channels=%d, keys=%d, constant=%d, issues=%d)\n",
		rep.Input, verdict, rep.ClipCount, rep.SkinCount, rep.JointCount,
		rep.TotalChannels, rep.TotalKeyframes, rep.ConstantChannels, len(rep.Issues))
}
