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
)

var animspeedscaleCommand = &cliassemble2.Command{
	Name:    "animspeedscale",
	Args:    "<input.glb>",
	Summary: "Scale playback speed or retime GLB animation clips to an exact target duration",
	Define:  asscDefine,
}

type asscResult struct {
	clicore.JSONResult
	*animslice.AnimSpeedScaleReport
}

func asscDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		speed      float64
		duration   float64
		clip       string
		rebaseZero bool
		reverse    bool
		asJSON     bool
	)
	defaults := animslice.DefaultAnimSpeedScaleOptions()
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.Float64Var(&speed, "speed", defaults.Speed, "playback speed `multiplier` (> 0; 2.0 halves duration, 0.5 doubles duration)")
	fs.Float64Var(&duration, "duration", defaults.TargetDuration, "exact target clip duration in `seconds` (> 0; overrides -speed)")
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (default all clips)")
	fs.BoolVar(&rebaseZero, "rebase-zero", false, "shift each processed clip's start time to 0.0 before scaling")
	fs.BoolVar(&reverse, "reverse", false, "reverse keyframe playback order and mirror timestamps")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animspeedscale takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animspeedscale input %q must be a .glb file", in)
		}
		if out == "" {
			return clicore.Usagef("animspeedscale requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
			return clicore.Usagef("-speed must be finite and > 0, got %g", speed)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration < 0 {
			return clicore.Usagef("-duration must be finite and >= 0, got %g", duration)
		}

		doc := asscResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animspeedscale"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animslice.ScaleAnimSpeedGLB(in, out, animslice.AnimSpeedScaleOptions{
			Speed:          speed,
			TargetDuration: duration,
			Clip:           clip,
			RebaseZero:     rebaseZero,
			Reverse:        reverse,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimSpeedScaleReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animspeedscale: clips=%d speed=%.3gx duration=%.3fs reverse=%t\n",
				rep.ProcessedClips, rep.Speed, rep.TargetDuration, rep.Reverse)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %q %.3fs -> %.3fs (%.3gx) keys=%d channels=%d\n",
					c.Name, c.OrigDuration, c.NewDuration, c.EffectiveSpeed, c.Keyframes, c.Channels)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
