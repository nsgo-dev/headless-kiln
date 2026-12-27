package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animposeCommand = &cliassemble2.Command{
	Name:    "animpose",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Extract a single animation pose as a static pose clip or baked rest pose; to rebind a skinned mesh in the pose, save it as a file, or mask, blend or mirror it, use kiln pose",
	Define:  aposDefine,
}

type aposResult struct {
	clicore.JSONResult
	*animslice.AnimPoseReport
}

func aposDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip       string
		sampleTime float64
		phase      float64
		modeStr    string
		name       string
		duration   float64
		appendTo   bool
		stripAnims bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&clip, "clip", "", "source animation clip `name` or 0-based index (clip 0 when omitted)")
	fs.Float64Var(&sampleTime, "t", 0, "sample instant in `seconds` (clamped to [0, duration]; excludes -phase)")
	fs.Float64Var(&phase, "phase", 0, "normalized sample phase in `[0,1]` (e.g. 0.5 for mid-pose; excludes -t)")
	fs.StringVar(&modeStr, "mode", string(animslice.AnimPoseModeClip), "output `mode`: clip or rest")
	fs.StringVar(&name, "name", "", "output clip `name` in clip mode (default <clip>_pose)")
	fs.Float64Var(&duration, "duration", 0.033333, "static pose clip duration in `seconds` in clip mode (1 frame at 30fps)")
	fs.BoolVar(&appendTo, "append", true, "keep the existing clips and append the pose clip in clip mode (false keeps only the pose clip); commands that add clips default to true, ones that rewrite clips to false")
	fs.BoolVar(&stripAnims, "strip-anims", false, "strip all animations when baking rest pose in rest mode")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animpose takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animpose", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animpose requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		var hasTime, hasPhase bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "t":
				hasTime = true
			case "phase":
				hasPhase = true
			}
		})

		if hasTime && hasPhase {
			return clicore.Usagef("-t and -phase are mutually exclusive")
		}
		if math.IsNaN(sampleTime) || math.IsInf(sampleTime, 0) {
			return clicore.Usagef("-t must be finite, got %v", sampleTime)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) || (hasPhase && (phase < 0 || phase > 1)) {
			return clicore.Usagef("-phase must be finite and in [0, 1], got %v", phase)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration < 0 {
			return clicore.Usagef("-duration must be finite and >= 0, got %v", duration)
		}
		mode, err := animslice.ParseAnimPoseMode(modeStr)
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		doc := aposResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animpose"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animslice.ExtractAnimPoseGLB(src, out, animslice.AnimPoseOptions{
			Clip:           clip,
			Time:           sampleTime,
			HasTime:        hasTime,
			Phase:          phase,
			HasPhase:       hasPhase,
			Mode:           mode,
			Name:           name,
			Duration:       duration,
			Append:         appendTo,
			AppendExplicit: true,
			StripAnims:     stripAnims,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimPoseReport = &rep
		if !asJSON {
			if rep.Mode == animslice.AnimPoseModeClip {
				fmt.Fprintf(a.Stdout, "animpose: mode=clip clip=%s t=%.3fs (phase=%.3f) -> %s (dur=%.6gs append=%t channels=%d nodes=%d total=%d)\n",
					rep.SourceClip, rep.SampleTime, rep.SamplePhase, rep.OutputClip, rep.OutputDuration, rep.Append, rep.ChannelsPosed, rep.NodesPosed, rep.TotalAnimations)
			} else {
				fmt.Fprintf(a.Stdout, "animpose: mode=rest clip=%s t=%.3fs (phase=%.3f) stripAnims=%t channels=%d nodes=%d total=%d\n",
					rep.SourceClip, rep.SampleTime, rep.SamplePhase, rep.StripAnims, rep.ChannelsPosed, rep.NodesPosed, rep.TotalAnimations)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
