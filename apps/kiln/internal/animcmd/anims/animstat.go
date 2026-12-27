package anims

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var AnimstatCommand = &clikit.Command{
	Name:    "animstat",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Report a model's animation clips: length, keys, constant tracks, motion range, loop closure and bone coverage, and what is wrong with them, with gates for CI",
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
		checkLoop    bool
		warnKeys     int
		constantTol  float64
		strict       bool
		loopPosTol   float64
		loopRotTol   float64
		asJSON       bool
	)

	fs.StringVar(&clip, "clip", "", "inspect a single animation clip by `name` or 0-based index (all clips when omitted)")
	fs.BoolVar(&requireClips, "require-clips", false, "fail if the GLB contains no animation clips")
	fs.IntVar(&maxClips, "max-clips", 0, "fail if inspected clip count exceeds `N` (0 disables)")
	fs.Float64Var(&maxDuration, "max-duration", 0, "fail if any inspected clip duration exceeds `seconds` (0 disables)")
	fs.IntVar(&maxKeyframes, "max-keyframes", 0, "fail if any inspected clip total keyframes exceeds `N` (0 disables)")
	fs.IntVar(&warnKeys, "warn-channel-keyframes", animcore.DefaultAnimWarnChannelKeys, "warn about a channel with more than `N` keyframes")
	fs.Float64Var(&constantTol, "constant-tol", animcore.DefaultAnimConstantTol, "count a channel as constant when no key differs from its first by more than `tolerance`")
	fs.IntVar(&maxTotalKeys, "max-total-keyframes", 0, "fail if total keyframes across inspected clips exceeds `N` (0 disables)")
	fs.BoolVar(&requireLoop, "require-loop", false, "fail if any inspected clip is not loop-closed within tolerances; kiln animloop closes one")
	fs.BoolVar(&checkLoop, "check-loop", false, "warn about each inspected clip that is not loop-closed within tolerances, where -require-loop fails")
	fs.Float64Var(&loopPosTol, "loop-pos-tol", animcore.DefaultLoopPosTol, "maximum translation loop-closure error in `metres`, also the limit for scale and morph weights")
	fs.Float64Var(&loopRotTol, "loop-rot-tol", animcore.DefaultLoopRotTolDeg, "maximum rotation loop-closure error in `degrees`")
	fs.BoolVar(&strict, "strict", false, "exit non-zero when an issue in the report is an error, such as key times that do not increase")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animstat takes one .glb file, got %d argument(s)", len(args))
		}
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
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
		if warnKeys < 1 {
			return clikit.Usagef("-warn-channel-keyframes must be >= 1, got %d", warnKeys)
		}
		if math.IsNaN(constantTol) || math.IsInf(constantTol, 0) || constantTol < 0 {
			return clikit.Usagef("-constant-tol must be finite and >= 0, got %v", constantTol)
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
			CheckLoop:         checkLoop,
			WarnChannelKeys:   warnKeys,
			ConstantTol:       constantTol,
		})
		if err != nil {
			if rep.Input == "" { // nothing could be read
				return a.Fail(asJSON, &doc, &doc.Result, err)
			}
			doc.Error = err.Error()
		}
		rep.Input = in
		doc.AnimStatReport = &rep
		if strict && err == nil && !rep.Pass {
			errCount := 0
			for _, iss := range rep.Issues {
				if iss.Severity == diag.Error {
					errCount++
				}
			}
			doc.Error = fmt.Sprintf("animstat: %d error issue(s) (-strict)", errCount)
		}

		stdout := a.Stdout
		if err := report.Write(stdout, asttRun(in, rep)); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		if !asJSON {
			asttPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// asttRun returns the issues as a -report run; an issue names its clip and, for a channel, the node it animates.
func asttRun(path string, rep animcore.AnimStatReport) *clireport.Run {
	run := &clireport.Run{Command: "animstat", Inputs: []string{path}, Describe: asttDescribe}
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

func asttDescribe(code string) clireport.Rule {
	short := clireport.Humanize(code)
	return clireport.Rule{Short: short, Full: "kiln animstat issue " + code + ": " + strings.ToLower(short) + " in the model's animation clips."}
}

func asttPrintReport(a *clikit.IO, rep animcore.AnimStatReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "animstat: %s — %s (%d clips, %d channels, %d constant, %d keys, %.4gs total, %d nodes, %d skins, %d joints, %d issues, %d bytes)\n",
		status, rep.Input, rep.ClipCount, rep.TotalChannels, rep.ConstantChannels, rep.TotalKeyframes, rep.TotalDurationSec,
		rep.NodeCount, rep.SkinCount, rep.JointCount, len(rep.Issues), rep.GLBBytes)

	if len(rep.Clips) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "\nCLIP\tIDX\tDUR(s)\tCH(T/R/S/W)\tCONST\tKEYS\tAVG\tFPS\tNODES\tPOS_DELTA(m)\tROT_DELTA(deg)\tLOOP_POS\tLOOP_ROT\tLOOP_SCALE\tLOOP\tROOT_DELTA(m)\tINTERP")
		for _, c := range rep.Clips {
			loopStr := "no"
			if c.LoopClosed {
				loopStr = "yes"
			}
			fmt.Fprintf(tw, "%s\t%d\t%.4g\t%d(%d/%d/%d/%d)\t%d\t%d\t%.4g\t%.4g\t%d\t%.4g\t%.4g\t%.4g\t%.4g\t%.4g\t%s\t%.3f,%.3f,%.3f\t%s\n",
				c.Name, c.Index, c.DurationSec,
				c.Channels, c.TranslationChannels, c.RotationChannels, c.ScaleChannels, c.WeightChannels,
				c.ConstantChannels, c.TotalKeyframes, c.AvgKeyframesPerChannel, c.EstimatedFPS, c.ActiveNodes,
				c.MaxPosDelta, c.MaxRotDeltaDeg, c.LoopPosError, c.LoopRotErrorDeg, c.LoopScaleError,
				loopStr, c.RootDelta[0], c.RootDelta[1], c.RootDelta[2], strings.Join(c.Interpolations, ","))
		}
		_ = tw.Flush()
	}

	asttPrintIssues(a, rep.Issues)

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.Stdout, "\nViolations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.Stdout, "  - %s\n", v)
		}
	}
}

// asttPrintIssues prints the issues as a table, without the failed gates, which the violations list. Of the issues of one kind in one clip it prints the first few and counts the rest, since a clip can have one for every channel.
func asttPrintIssues(a *clikit.IO, issues []animcore.AnimStatIssue) {
	const maxRows = 5
	type kind struct{ code, clip string }
	count := map[kind]int{}
	for _, iss := range issues {
		count[kind{iss.Code, iss.Clip}]++
	}
	dash := func(s string) string {
		if s == "" {
			return "-"
		}
		return s
	}
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	shown := map[kind]int{}
	header := false
	for _, iss := range issues {
		if iss.Gate {
			continue
		}
		if !header {
			fmt.Fprintln(tw, "\nSEVERITY\tCODE\tCLIP\tCHANNEL\tNODE\tMESSAGE")
			header = true
		}
		k := kind{iss.Code, iss.Clip}
		shown[k]++
		switch {
		case shown[k] == maxRows && count[k] > maxRows:
			fmt.Fprintf(tw, "%s\t%s\t%s\t-\t-\t%d more; -json lists them all\n", strings.ToUpper(iss.Severity), iss.Code, dash(iss.Clip), count[k]-maxRows+1)
		case shown[k] <= maxRows:
			channel := "-"
			if iss.Channel >= 0 {
				channel = strconv.Itoa(iss.Channel)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", strings.ToUpper(iss.Severity), iss.Code, dash(iss.Clip), channel, dash(iss.NodeName), iss.Message)
		}
	}
	_ = tw.Flush()
}
