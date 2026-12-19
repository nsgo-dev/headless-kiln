package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var animinfoCommand = &cliassemble2.Command{
	Name:    "animinfo",
	Args:    "<input.glb>",
	Summary: "Inspect GLB animation clips, bone channels, keyframes, FPS, loop continuity, and CI budget gates",
	Define:  ainfDefine,
}

type ainfResult struct {
	clicore.JSONResult
	*animcore.AnimInfoReport
}

func ainfDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip         string
		requireClips bool
		maxKeyframes int
		maxDuration  float64
		requireLoop  bool
		asJSON       bool
	)

	fs.StringVar(&clip, "clip", "", "inspect a single animation clip by `name` or index (all clips when omitted)")
	fs.BoolVar(&requireClips, "require-clips", false, "fail if the GLB contains no animation clips")
	fs.IntVar(&maxKeyframes, "max-keyframes", 0, "fail if total keyframes across inspected clips exceeds `N` (0 disables)")
	fs.Float64Var(&maxDuration, "max-duration", 0, "fail if any inspected clip duration exceeds `seconds` (0 disables)")
	fs.BoolVar(&requireLoop, "require-loop", false, "fail if any inspected clip is not loopable within 1e-3 tolerance")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animinfo takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animinfo input %q must be a .glb file", in)
		}
		if maxKeyframes < 0 {
			return clicore.Usagef("-max-keyframes must be >= 0, got %d", maxKeyframes)
		}
		if math.IsNaN(maxDuration) || math.IsInf(maxDuration, 0) || maxDuration < 0 {
			return clicore.Usagef("-max-duration must be finite and >= 0, got %v", maxDuration)
		}

		doc := ainfResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animinfo"},
		}

		rep, err := animcore.InspectAnimGLB(in, animcore.AnimInfoOptions{
			Clip:         clip,
			RequireClips: requireClips,
			MaxKeyframes: maxKeyframes,
			MaxDuration:  maxDuration,
			RequireLoop:  requireLoop,
		})
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		doc.AnimInfoReport = &rep
		if !rep.Pass {
			doc.Error = fmt.Sprintf("animinfo budget gate failed: %s", strings.Join(rep.Violations, "; "))
		}
		if !asJSON {
			ainfPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func ainfPrintReport(a *cliassemble2.App, rep animcore.AnimInfoReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "animinfo: %s — %s (%d clips, %d skins, %d joints, %d channels, %d keyframes, %d anim bytes, %d file bytes)\n",
		status, rep.InputPath, rep.ClipCount, rep.SkinCount, rep.JointCount,
		rep.TotalChannels, rep.TotalKeyframes, rep.EstimatedAnimBytes, rep.FileBytes)

	if len(rep.Clips) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "\nIDX\tCLIP\tRANGE(s)\tDUR(s)\tFPS\tCH(T/R/S/W)\tKEYS(MAX)\tBYTES\tLOOP\tINTERP\tNODES")
		for _, c := range rep.Clips {
			loopStr := "no"
			if c.IsLoopable {
				loopStr = "yes"
			}
			fmt.Fprintf(tw, "%d\t%s\t%.4g..%.4g\t%.4g\t%.4g\t%d(%d/%d/%d/%d)\t%d(%d)\t%d\t%s\t%s\t%s\n",
				c.Index, c.Name, c.StartTime, c.EndTime, c.Duration, c.EstimatedFPS,
				c.Channels, c.TranslationChannels, c.RotationChannels, c.ScaleChannels, c.WeightChannels,
				c.TotalKeyframes, c.MaxChannelKeyframes, c.EstimatedBytes,
				loopStr, strings.Join(c.Interpolations, ","), strings.Join(c.TargetNodes, ","))
		}
		_ = tw.Flush()
	}

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.Stdout, "\nViolations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.Stdout, "  - %s\n", v)
		}
	}
}
