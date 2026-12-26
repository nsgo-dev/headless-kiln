package anims

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var AnimstatCommand = &clikit.Command{
	Name:    "animstat",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Inspect animation clips, motion range, loop closure, and CI/CD budgets in a GLB",
	Define:  asttDefine,
}

type asttResult struct {
	clikit.Result
	*animcore.AnimStatReport
}

func asttDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		clip         string
		maxClips     int
		maxDuration  float64
		maxKeyframes int
		maxTotalKeys int
		requireClips bool
		requireLoop  bool
		loopPosTol   float64
		loopRotTol   float64
		asJSON       bool
	)

	fs.StringVar(&clip, "clip", "", "inspect a single animation clip by `name` or 0-based index (all clips when omitted)")
	fs.BoolVar(&requireClips, "require-clips", false, "fail if the GLB contains no animation clips")
	fs.IntVar(&maxClips, "max-clips", 0, "fail if inspected clip count exceeds `N` (0 disables)")
	fs.Float64Var(&maxDuration, "max-duration", 0, "fail if any inspected clip duration exceeds `seconds` (0 disables)")
	fs.IntVar(&maxKeyframes, "max-keyframes", 0, "fail if any inspected clip total keyframes exceeds `N` (0 disables)")
	fs.IntVar(&maxTotalKeys, "max-total-keyframes", 0, "fail if total keyframes across inspected clips exceeds `N` (0 disables)")
	fs.BoolVar(&requireLoop, "require-loop", false, "fail if any inspected clip is not loop-closed within tolerances")
	fs.Float64Var(&loopPosTol, "loop-pos-tol", animcore.DefaultLoopPosTol, "maximum translation loop-closure error in `metres`")
	fs.Float64Var(&loopRotTol, "loop-rot-tol", animcore.DefaultLoopRotTolDeg, "maximum rotation loop-closure error in `degrees`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animstat takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.ModelGLB("animstat", in)
		if err != nil {
			return err
		}
		defer done()
		if maxClips < 0 {
			return clikit.Usagef("-max-clips must be >= 0, got %d", maxClips)
		}
		if math.IsNaN(maxDuration) || math.IsInf(maxDuration, 0) || maxDuration < 0 {
			return clikit.Usagef("-max-duration must be finite and >= 0, got %v", maxDuration)
		}
		if maxKeyframes < 0 {
			return clikit.Usagef("-max-keyframes must be >= 0, got %d", maxKeyframes)
		}
		if maxTotalKeys < 0 {
			return clikit.Usagef("-max-total-keyframes must be >= 0, got %d", maxTotalKeys)
		}
		if math.IsNaN(loopPosTol) || math.IsInf(loopPosTol, 0) || loopPosTol < 0 {
			return clikit.Usagef("-loop-pos-tol must be finite and >= 0, got %v", loopPosTol)
		}
		if math.IsNaN(loopRotTol) || math.IsInf(loopRotTol, 0) || loopRotTol < 0 {
			return clikit.Usagef("-loop-rot-tol must be finite and >= 0, got %v", loopRotTol)
		}

		doc := asttResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "animstat"},
		}

		rep, err := animcore.InspectAnimStatGLB(src, animcore.AnimStatOptions{
			Clip:              clip,
			MaxClips:          maxClips,
			MaxDuration:       maxDuration,
			MaxKeyframes:      maxKeyframes,
			MaxTotalKeyframes: maxTotalKeys,
			RequireClips:      requireClips,
			RequireLoop:       requireLoop,
			LoopPosTol:        loopPosTol,
			LoopPosTolSet:     true,
			LoopRotTolDeg:     loopRotTol,
			LoopRotTolSet:     true,
		})
		if err != nil {
			if len(rep.Violations) > 0 {
				doc.AnimStatReport = &rep
				if !asJSON {
					asttPrintReport(a, rep)
				}
			}
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}
		rep.Input = in

		doc.AnimStatReport = &rep
		if !asJSON {
			asttPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func asttPrintReport(a *clikit.IO, rep animcore.AnimStatReport) {
	status := "PASS"
	if len(rep.Violations) > 0 {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "animstat: %s — %s (%d clips, %d channels, %d keys, %.4gs total, %d nodes, %d skins, %d bytes)\n",
		status, rep.Input, rep.ClipCount, rep.TotalChannels, rep.TotalKeyframes, rep.TotalDurationSec,
		rep.NodeCount, rep.SkinCount, rep.GLBBytes)

	if len(rep.Clips) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "\nCLIP\tIDX\tDUR(s)\tCH(T/R/S/W)\tKEYS\tAVG\tFPS\tNODES\tPOS_DELTA(m)\tROT_DELTA(deg)\tLOOP_POS\tLOOP_ROT\tLOOP\tINTERP")
		for _, c := range rep.Clips {
			loopStr := "no"
			if c.LoopClosed {
				loopStr = "yes"
			}
			fmt.Fprintf(tw, "%s\t%d\t%.4g\t%d(%d/%d/%d/%d)\t%d\t%.4g\t%.4g\t%d\t%.4g\t%.4g\t%.4g\t%.4g\t%s\t%s\n",
				c.Name, c.Index, c.DurationSec,
				c.Channels, c.TranslationChannels, c.RotationChannels, c.ScaleChannels, c.WeightChannels,
				c.TotalKeyframes, c.AvgKeyframesPerChannel, c.EstimatedFPS, c.ActiveNodes,
				c.MaxPosDelta, c.MaxRotDeltaDeg, c.LoopPosError, c.LoopRotErrorDeg,
				loopStr, strings.Join(c.Interpolations, ","))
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
