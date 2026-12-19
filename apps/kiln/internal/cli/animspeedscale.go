package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"math"
	"path/filepath"
	"strings"
)

var animspeedscaleCommand = &command{
	name:    "animspeedscale",
	args:    "<input.glb>",
	summary: "Scale playback speed or retime GLB animation clips to an exact target duration",
	define:  asscDefine,
}

type asscResult struct {
	result
	*animslice.AnimSpeedScaleReport
}

func asscDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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
			return usagef("animspeedscale takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animspeedscale input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animspeedscale requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
			return usagef("-speed must be finite and > 0, got %g", speed)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration < 0 {
			return usagef("-duration must be finite and >= 0, got %g", duration)
		}

		doc := asscResult{
			result: result{Version: jsonVersion, Command: "animspeedscale"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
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
			fmt.Fprintf(a.stdout, "animspeedscale: clips=%d speed=%.3gx duration=%.3fs reverse=%t\n",
				rep.ProcessedClips, rep.Speed, rep.TargetDuration, rep.Reverse)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %q %.3fs -> %.3fs (%.3gx) keys=%d channels=%d\n",
					c.Name, c.OrigDuration, c.NewDuration, c.EffectiveSpeed, c.Keyframes, c.Channels)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
