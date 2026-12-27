package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animsnapCommand = &cliassemble2.Command{
	Name:    "animsnap",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Snap animation keyframes onto a frame grid and optionally switch samplers to stepped hold; to stack a stepped hold with other curve modifiers or keep it to a frame range use kiln fcurve",
	Define:  asnpDefine,
}

type asnpResult struct {
	clicore.JSONResult
	*animrootmotion.AnimSnapReport
}

func asnpDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.Float64Var(&fps, "fps", 30, "target frame-grid `rate` in Hz (1..240)")
	fs.IntVar(&step, "step", 1, "snap to every N-th `frame` (1..12; 1=on 1s, 2=on 2s, 3=on 3s)")
	fs.StringVar(&mode, "mode", "nearest", "timestamp rounding `mode`: nearest, floor, or ceil")
	fs.BoolVar(&stepped, "stepped", false, "switch snapped sampler interpolation to glTF STEP (constant hold)")
	fs.BoolVar(&dedup, "merge-keys", true, "collapse duplicate keyframes that land on the same snapped timestamp")
	fs.StringVar(&channels, "channels", "all", "comma-separated target `channels`: all, translation, rotation, scale, weights")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animsnap takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animsnap", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animsnap requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be between 1 and 240, got %v", fps)
		}
		if step < 1 || step > 12 {
			return clicore.Usagef("-step must be between 1 and 12, got %d", step)
		}
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "nearest", "floor", "ceil":
		default:
			return clicore.Usagef("-mode must be nearest, floor, or ceil, got %q", mode)
		}

		doc := asnpResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animsnap"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animrootmotion.SnapAnimGLB(src, out, animrootmotion.AnimSnapOptions{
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
		rep.Input = in

		doc.AnimSnapReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animsnap: clips=%d channels=%d keys=%d->%d dedup=-%d maxShift=%.3fms fps=%g step=%d stepped=%t\n",
				rep.ClipsProcessed, rep.ChannelsSnapped, rep.KeyframesBefore, rep.KeyframesAfter,
				rep.DuplicatesRemoved, rep.MaxTimeShiftMs, rep.FPS, rep.Step, rep.Stepped)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
