package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

var animstatCommand = &command{
	name:    "animstat",
	args:    "<input.glb>",
	summary: "Inspect animation clips, motion range, loop closure, and CI/CD budgets in a GLB",
	define:  asttDefine,
}

type asttResult struct {
	result
	*anim.AnimStatReport
}

func asttDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip         string
		maxClips     int
		maxDuration  float64
		maxKeyframes int
		requireLoop  bool
		loopPosTol   float64
		loopRotTol   float64
		asJSON       bool
	)

	fs.StringVar(&clip, "clip", "", "inspect a single animation clip `name` (all clips when omitted)")
	fs.IntVar(&maxClips, "max-clips", 0, "fail if inspected clip count exceeds `N` (0 disables)")
	fs.Float64Var(&maxDuration, "max-duration", 0, "fail if any inspected clip duration exceeds `seconds` (0 disables)")
	fs.IntVar(&maxKeyframes, "max-keyframes", 0, "fail if any inspected clip total keyframes exceeds `N` (0 disables)")
	fs.BoolVar(&requireLoop, "require-loop", false, "fail if any inspected clip is not loop-closed within tolerances")
	fs.Float64Var(&loopPosTol, "loop-pos-tol", 1e-3, "maximum translation loop-closure error in `metres`")
	fs.Float64Var(&loopRotTol, "loop-rot-tol", 1.0, "maximum rotation loop-closure error in `degrees`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animstat takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animstat input %q must be a .glb file", in)
		}
		if maxClips < 0 {
			return usagef("-max-clips must be >= 0, got %d", maxClips)
		}
		if math.IsNaN(maxDuration) || math.IsInf(maxDuration, 0) || maxDuration < 0 {
			return usagef("-max-duration must be finite and >= 0, got %v", maxDuration)
		}
		if maxKeyframes < 0 {
			return usagef("-max-keyframes must be >= 0, got %d", maxKeyframes)
		}
		if math.IsNaN(loopPosTol) || math.IsInf(loopPosTol, 0) || loopPosTol < 0 {
			return usagef("-loop-pos-tol must be finite and >= 0, got %v", loopPosTol)
		}
		if math.IsNaN(loopRotTol) || math.IsInf(loopRotTol, 0) || loopRotTol < 0 {
			return usagef("-loop-rot-tol must be finite and >= 0, got %v", loopRotTol)
		}

		doc := asttResult{
			result: result{Version: jsonVersion, Command: "animstat"},
		}

		rep, err := anim.InspectAnimStatGLB(in, anim.AnimStatOptions{
			Clip:          clip,
			MaxClips:      maxClips,
			MaxDuration:   maxDuration,
			MaxKeyframes:  maxKeyframes,
			RequireLoop:   requireLoop,
			LoopPosTol:    loopPosTol,
			LoopPosTolSet: true,
			LoopRotTolDeg: loopRotTol,
			LoopRotTolSet: true,
		})
		if err != nil {
			if len(rep.Violations) > 0 {
				doc.AnimStatReport = &rep
				if !asJSON {
					asttPrintReport(a, rep)
				}
			}
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		doc.AnimStatReport = &rep
		if !asJSON {
			asttPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func asttPrintReport(a *app, rep anim.AnimStatReport) {
	status := "PASS"
	if len(rep.Violations) > 0 {
		status = "FAIL"
	}
	fmt.Fprintf(a.stdout, "animstat: %s — %s (%d clips, %d channels, %d keys, %.4gs total, %d nodes, %d skins, %d bytes)\n",
		status, rep.Input, rep.ClipCount, rep.TotalChannels, rep.TotalKeyframes, rep.TotalDurationSec,
		rep.NodeCount, rep.SkinCount, rep.GLBBytes)

	if len(rep.Clips) > 0 {
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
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
		fmt.Fprintln(a.stdout, "\nViolations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.stdout, "  - %s\n", v)
		}
	}
}
