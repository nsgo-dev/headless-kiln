package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"math"
	"path/filepath"
	"strings"
)

var animsnapCommand = &command{
	name:    "animsnap",
	args:    "<input.glb>",
	summary: "Snap animation keyframes onto a frame grid and optionally switch samplers to stepped hold",
	define:  asnpDefine,
}

type asnpResult struct {
	result
	*animrootmotion.AnimSnapReport
}

func asnpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		fps      float64
		step     int
		mode     string
		stepped  bool
		dedup    bool
		channels string
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (all clips when omitted)")
	fs.Float64Var(&fps, "fps", 30, "target frame-grid `rate` in Hz (1..240)")
	fs.IntVar(&step, "step", 1, "snap to every N-th `frame` (1..12; 1=on 1s, 2=on 2s, 3=on 3s)")
	fs.StringVar(&mode, "mode", "nearest", "timestamp rounding `mode`: nearest, floor, or ceil")
	fs.BoolVar(&stepped, "stepped", false, "switch snapped sampler interpolation to glTF STEP (constant hold)")
	fs.BoolVar(&dedup, "dedup", true, "collapse duplicate keyframes that land on the same snapped timestamp")
	fs.StringVar(&channels, "channels", "all", "comma-separated target `channels`: all, translation, rotation, scale, weights")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animsnap takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animsnap input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animsnap requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < 1 || fps > 240 {
			return usagef("-fps must be between 1 and 240, got %v", fps)
		}
		if step < 1 || step > 12 {
			return usagef("-step must be between 1 and 12, got %d", step)
		}
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "nearest", "floor", "ceil":
		default:
			return usagef("-mode must be nearest, floor, or ceil, got %q", mode)
		}

		doc := asnpResult{
			result: result{Version: jsonVersion, Command: "animsnap"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animrootmotion.SnapAnimGLB(in, out, animrootmotion.AnimSnapOptions{
			Clip:          clip,
			FPS:           fps,
			Step:          step,
			Mode:          mode,
			Stepped:       stepped,
			Dedup:         dedup,
			DedupExplicit: true,
			Channels:      channels,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimSnapReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animsnap: clips=%d channels=%d keys=%d->%d dedup=-%d maxShift=%.3fms fps=%g step=%d stepped=%t\n",
				rep.ClipsProcessed, rep.ChannelsSnapped, rep.KeyframesBefore, rep.KeyframesAfter,
				rep.DuplicatesRemoved, rep.MaxTimeShiftMs, rep.FPS, rep.Step, rep.Stepped)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
